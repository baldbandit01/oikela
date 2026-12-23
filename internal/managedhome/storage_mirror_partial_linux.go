//go:build linux

package managedhome

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	zfsDataPartitionType     = "6a898cc3-1dd2-11b2-99a6-080020736631"
	zfsReservedPartitionType = "6a945a3b-1dd2-11b2-99a6-080020736631"
)

var zfsPartialLabel = regexp.MustCompile(`^zfs-[a-f0-9]{16}$`)

type mirrorPartialBlock struct {
	Name, Path, Type            string
	Size                        uint64
	FSType, PartType, PartLabel *string
	Mountpoints                 []*string
	ReadOnly                    bool `json:"ro"`
	Removable                   bool `json:"rm"`
	Children                    []mirrorPartialBlock
}

// parseStorageMirrorPartialLayout accepts only the exact two-partition GPT
// layout OpenZFS left after it began preparing the selected whole disks. It
// deliberately treats any other partition or filesystem as unowned data.
func parseStorageMirrorPartialLayout(data []byte, host FreshHost, plan StorageMirrorPlan) ([2]string, error) {
	if err := incusUniqueKeys(data); err != nil {
		return [2]string{}, fmt.Errorf("partial disk inventory is ambiguous")
	}
	var response struct {
		BlockDevices []mirrorPartialBlock `json:"blockdevices"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&response); err != nil || decoder.Decode(new(any)) != io.EOF || len(response.BlockDevices) != 2 {
		return [2]string{}, fmt.Errorf("partial disk inventory is ambiguous")
	}
	blocks := map[string]mirrorPartialBlock{}
	for _, disk := range response.BlockDevices {
		if _, duplicate := blocks[disk.Path]; duplicate {
			return [2]string{}, fmt.Errorf("partial disk path repeats")
		}
		blocks[disk.Path] = disk
	}
	var partitions [2]string
	for index, identity := range plan.Disks {
		var original FreshDisk
		for _, disk := range host.Disks {
			if disk.StableID == identity {
				original = disk
				break
			}
		}
		block, found := blocks[original.Path]
		if !found || original.Path == "" || block.Name != original.Name || block.Type != "disk" || block.Size != original.SizeBytes || block.Size <= 10<<20 ||
			block.ReadOnly || block.Removable || !emptyPartialValue(block.FSType) || !emptyPartialMounts(block.Mountpoints) || len(block.Children) != 2 {
			return [2]string{}, fmt.Errorf("partial disk differs from the selected whole disk")
		}
		first, reserved := block.Children[0], block.Children[1]
		if first.Name != partitionName(block.Name, 1) || first.Path != "/dev/"+first.Name || first.Type != "part" ||
			first.Size != block.Size-(10<<20) || first.ReadOnly || first.Removable || !emptyPartialValue(first.FSType) ||
			!emptyPartialMounts(first.Mountpoints) || len(first.Children) != 0 || first.PartType == nil ||
			strings.ToLower(*first.PartType) != zfsDataPartitionType || first.PartLabel == nil || !zfsPartialLabel.MatchString(*first.PartLabel) {
			return [2]string{}, fmt.Errorf("partial ZFS data partition differs from the expected layout")
		}
		if reserved.Name != partitionName(block.Name, 9) || reserved.Path != "/dev/"+reserved.Name || reserved.Type != "part" ||
			reserved.Size != 8<<20 || reserved.ReadOnly || reserved.Removable || !emptyPartialValue(reserved.FSType) ||
			!emptyPartialMounts(reserved.Mountpoints) || len(reserved.Children) != 0 || reserved.PartType == nil ||
			strings.ToLower(*reserved.PartType) != zfsReservedPartitionType || !emptyPartialValue(reserved.PartLabel) {
			return [2]string{}, fmt.Errorf("partial ZFS reserved partition differs from the expected layout")
		}
		partitions[index] = identity + "-part1"
	}
	return partitions, nil
}

func partitionName(disk string, number int) string {
	separator := ""
	if len(disk) > 0 && disk[len(disk)-1] >= '0' && disk[len(disk)-1] <= '9' {
		separator = "p"
	}
	return fmt.Sprintf("%s%s%d", disk, separator, number)
}

func emptyPartialValue(value *string) bool { return value == nil || *value == "" }
func emptyPartialMounts(mounts []*string) bool {
	for _, mount := range mounts {
		if mount != nil {
			return false
		}
	}
	return true
}

func (LocalStorageMirrorAgent) PartialReady(ctx context.Context, plan StorageMirrorPlan, observation StorageMirrorObservation) (bool, error) {
	if len(observation.Pools) != 0 || observation.Host.MachineID != plan.MachineID || !mirrorHostIdentityMatches(observation.Host, plan) {
		return false, nil
	}
	paths := make([]string, 0, 2)
	for _, identity := range plan.Disks {
		found := false
		for _, disk := range observation.Host.Disks {
			if disk.StableID == identity {
				paths = append(paths, disk.Path)
				found = true
				break
			}
		}
		if !found {
			return false, nil
		}
	}
	args := append([]string{"-J", "-b", "-o", "NAME,PATH,TYPE,SIZE,FSTYPE,MOUNTPOINTS,PARTTYPE,PARTLABEL,RO,RM"}, paths...)
	data, err := exec.CommandContext(ctx, "lsblk", args...).Output()
	if err != nil {
		return false, fmt.Errorf("partial disk topology could not be read: %w", err)
	}
	partitions, err := parseStorageMirrorPartialLayout(data, observation.Host, plan)
	if err != nil {
		return false, nil
	}
	for index, identity := range plan.Disks {
		for _, suffix := range []string{"-part1", "-part9"} {
			resolved, err := filepath.EvalSymlinks(identity + suffix)
			if err != nil || resolved != partitionNamePath(paths[index], suffix) {
				return false, nil
			}
			output, err := exec.CommandContext(ctx, "wipefs", "-n", identity+suffix).Output()
			if err != nil {
				return false, fmt.Errorf("partial partition signatures could not be read: %w", err)
			}
			if len(strings.TrimSpace(string(output))) != 0 {
				return false, nil
			}
		}
		labels, err := exec.CommandContext(ctx, "zdb", "-l", partitions[index]).CombinedOutput()
		if err == nil || !emptyZFSLabels(labels) {
			return false, nil
		}
	}
	imports, err := exec.CommandContext(ctx, "zpool", "import").CombinedOutput()
	if strings.TrimSpace(string(imports)) != "no pools available to import" {
		return false, nil
	}
	if err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok || exit.ExitCode() != 1 {
			return false, nil
		}
	}
	if ctx.Err() != nil {
		return false, nil
	}
	return true, nil
}

func partitionNamePath(parent, suffix string) string {
	name := strings.TrimPrefix(parent, "/dev/")
	if suffix == "-part1" {
		return "/dev/" + partitionName(name, 1)
	}
	return "/dev/" + partitionName(name, 9)
}

func emptyZFSLabels(output []byte) bool {
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) != 4 {
		return false
	}
	for index, line := range lines {
		if line != fmt.Sprintf("failed to unpack label %d", index) {
			return false
		}
	}
	return true
}

func (agent LocalStorageMirrorAgent) ResumePartial(ctx context.Context, plan StorageMirrorPlan) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("partial mirror continuation requires scoped administrator access")
	}
	observation, err := agent.Observe(ctx)
	if err != nil {
		return err
	}
	ready, err := agent.PartialReady(ctx, plan, observation)
	if err != nil || !ready {
		return fmt.Errorf("partial mirror state changed before continuation")
	}
	return runZpoolMirrorCreate(ctx, plan, [2]string{plan.Disks[0] + "-part1", plan.Disks[1] + "-part1"})
}
