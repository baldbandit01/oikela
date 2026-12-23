//go:build linux

package managedhome

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type LocalStorageMirrorAgent struct{}

func (LocalStorageMirrorAgent) Observe(ctx context.Context) (StorageMirrorObservation, error) {
	return ObserveLocalStorageMirror(ctx)
}

func (LocalStorageMirrorAgent) Create(ctx context.Context, plan StorageMirrorPlan, approved *StorageMirrorObservation) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("storage mirror creation requires scoped administrator access")
	}
	if len(storageMirrorPoolMarker(plan)) != 31 {
		return fmt.Errorf("storage mirror ownership marker is invalid")
	}
	// Recheck immediately before invoking the irreversible pool command. No
	// force option is used; ZFS must independently accept both blank disks.
	observation, err := ObserveLocalStorageMirror(ctx)
	if err != nil {
		return err
	}
	if !mirrorCreationTargetsMatch(observation, plan, approved) {
		return fmt.Errorf("storage mirror targets changed immediately before creation")
	}
	return runZpoolMirrorCreate(ctx, plan, plan.Disks)
}

func runZpoolMirrorCreate(ctx context.Context, plan StorageMirrorPlan, members [2]string) error {
	args := []string{"create", "-o", "ashift=12", "-o", "comment=" + storageMirrorPoolMarker(plan),
		"-O", "mountpoint=none", "-O", "canmount=off", plan.PoolName, "mirror", members[0], members[1]}
	if output, err := exec.CommandContext(ctx, "zpool", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("OpenZFS refused mirror creation: %w (%s)", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func (LocalStorageMirrorAgent) Readback(ctx context.Context, pool string) (StorageMirrorState, error) {
	health, err := exec.CommandContext(ctx, "zpool", "list", "-H", "-o", "health", pool).Output()
	if err != nil {
		return StorageMirrorState{}, fmt.Errorf("storage pool health could not be read")
	}
	marker, err := exec.CommandContext(ctx, "zpool", "get", "-H", "-o", "value", "comment", pool).Output()
	if err != nil {
		return StorageMirrorState{}, fmt.Errorf("storage pool ownership marker could not be read")
	}
	status, err := exec.CommandContext(ctx, "zpool", "status", "-P", pool).Output()
	if err != nil {
		return StorageMirrorState{}, fmt.Errorf("storage mirror members could not be read")
	}
	members, err := parseStorageMirrorStatus(status, pool)
	if err != nil {
		return StorageMirrorState{}, err
	}
	return StorageMirrorState{PoolName: pool, Health: strings.TrimSpace(string(health)),
		OperationMarker: strings.TrimSpace(string(marker)), Members: members}, nil
}

// ReadCapacity uses only local, numeric OpenZFS inventory commands. The
// caller binds their results to the completed mirror record and host.
func (LocalStorageMirrorAgent) ReadCapacity(ctx context.Context, pool string) (StorageCapacitySources, error) {
	if pool != "oikela" {
		return StorageCapacitySources{}, fmt.Errorf("unknown managed storage pool")
	}
	pools, err := exec.CommandContext(ctx, "zpool", "list", "-H", "-p", "-o", "name,size,alloc,free").Output()
	if err != nil || len(pools) > 1<<20 {
		return StorageCapacitySources{}, fmt.Errorf("storage pool capacity could not be read")
	}
	root, err := exec.CommandContext(ctx, "zfs", "list", "-H", "-p", "-o", "name,used,available,quota,reservation,refquota,refreservation", pool).Output()
	if err != nil || len(root) > 1<<20 {
		return StorageCapacitySources{}, fmt.Errorf("root dataset capacity could not be read")
	}
	objects, err := exec.CommandContext(ctx, "zfs", "list", "-H", "-p", "-r", "-t", "all", "-o", "name,type", pool).Output()
	if err != nil || len(objects) > 1<<20 {
		return StorageCapacitySources{}, fmt.Errorf("storage dataset inventory could not be read")
	}
	return StorageCapacitySources{Pools: pools, Root: root, Objects: objects}, nil
}

func parseStorageMirrorStatus(output []byte, pool string) ([2]string, error) {
	var rows [][]string
	inConfig := false
	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if !inConfig {
			if len(fields) >= 2 && fields[0] == "NAME" && fields[1] == "STATE" {
				inConfig = true
			}
			continue
		}
		if len(fields) == 0 {
			continue
		}
		if fields[0] == "errors:" {
			break
		}
		rows = append(rows, fields)
	}
	if len(rows) != 4 || len(rows[0]) < 2 || rows[0][0] != pool || rows[0][1] != "ONLINE" ||
		len(rows[1]) < 2 || rows[1][0] != "mirror-0" || rows[1][1] != "ONLINE" {
		return [2]string{}, fmt.Errorf("storage mirror topology is unexpected")
	}
	var members [2]string
	for index := 0; index < 2; index++ {
		row := rows[index+2]
		if len(row) < 2 || row[1] != "ONLINE" {
			return [2]string{}, fmt.Errorf("storage mirror member is not online")
		}
		member := strings.TrimSuffix(row[0], "-part1")
		if !validFreshStableID(member) {
			return [2]string{}, fmt.Errorf("storage mirror member identity is uncertain")
		}
		members[index] = member
	}
	return members, nil
}
