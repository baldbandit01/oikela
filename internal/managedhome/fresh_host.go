package managedhome

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// FreshHost is a read-only observation of a dedicated Debian host. It is not
// evidence of authority to change that host or initialize any disk.
type FreshHost struct {
	Name, MachineID, OSID, VersionID, Architecture string
	CPUThreads, MemoryBytes                        uint64
	IncusPresent, ZFSPresent                       bool
	Disks                                          []FreshDisk
}

// FreshDisk retains the lsblk parent/child relationship. StableID is a
// verified /dev/disk/by-id link to this whole disk, not an enumeration name.
type FreshDisk struct {
	Name, Path, Type, FSType, StableID string
	SizeBytes                          uint64
	ReadOnly, Removable                bool
	Mountpoints                        []string
	Children                           []FreshDisk
	SignaturesChecked, HasSignatures   bool
}

type freshBlock struct {
	Name        string       `json:"name"`
	Path        string       `json:"path"`
	Type        string       `json:"type"`
	Size        uint64       `json:"size"`
	FSType      *string      `json:"fstype"`
	Mountpoints []*string    `json:"mountpoints"`
	ReadOnly    bool         `json:"ro"`
	Removable   bool         `json:"rm"`
	Children    []freshBlock `json:"children"`
}

// ParseFreshBlockDevices accepts the exact read-only lsblk JSON projection
// requested by the host observer. Unknown fields and malformed relationships
// stop preparation rather than being interpreted as blank disks.
func ParseFreshBlockDevices(data []byte) ([]FreshDisk, error) {
	if err := incusUniqueKeys(data); err != nil {
		return nil, fmt.Errorf("disk inventory is ambiguous: %w", err)
	}
	var response struct {
		BlockDevices []freshBlock `json:"blockdevices"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&response); err != nil || len(response.BlockDevices) == 0 {
		return nil, fmt.Errorf("disk inventory could not be read")
	}
	seen := make(map[string]bool)
	var convert func(freshBlock) (FreshDisk, error)
	convert = func(b freshBlock) (FreshDisk, error) {
		if b.Name == "" || b.Path != "/dev/"+b.Name || b.Type == "" || b.Size == 0 || seen[b.Path] {
			return FreshDisk{}, fmt.Errorf("disk inventory contains an ambiguous device")
		}
		seen[b.Path] = true
		disk := FreshDisk{Name: b.Name, Path: b.Path, Type: b.Type, SizeBytes: b.Size, ReadOnly: b.ReadOnly, Removable: b.Removable}
		if b.FSType != nil {
			disk.FSType = *b.FSType
		}
		for _, mount := range b.Mountpoints {
			if mount != nil {
				disk.Mountpoints = append(disk.Mountpoints, *mount)
			}
		}
		for _, child := range b.Children {
			parsed, err := convert(child)
			if err != nil {
				return FreshDisk{}, err
			}
			disk.Children = append(disk.Children, parsed)
		}
		return disk, nil
	}
	disks := make([]FreshDisk, 0, len(response.BlockDevices))
	for _, block := range response.BlockDevices {
		if block.Type != "disk" {
			return nil, fmt.Errorf("disk inventory contains an unexpected top-level device")
		}
		disk, err := convert(block)
		if err != nil {
			return nil, err
		}
		disks = append(disks, disk)
	}
	return disks, nil
}

// FreshPairSelection identifies disks by stable links supplied by the
// operator. Listing a disk never implies permission to erase it.
type FreshPairSelection struct {
	ComputeDisk  string
	StorageDisks [2]string
}

type FreshPreparationPlan struct {
	ObservationDigest        string
	ComputeName, StorageName string
	ComputeDisk              string
	StorageDisks             [2]string
	Steps                    []string
}

// ReviewFreshPair creates a preview only. An eventual apply must collect a
// new observation and require an exact digest and explicit authorization.
func ReviewFreshPair(compute, storage FreshHost, selection FreshPairSelection) (FreshPreparationPlan, error) {
	if compute.Name == "" || storage.Name == "" || compute.Name == storage.Name || compute.MachineID == "" ||
		storage.MachineID == "" || compute.MachineID == storage.MachineID {
		return FreshPreparationPlan{}, fmt.Errorf("the two hosts must have independent verified identities")
	}
	for _, host := range []FreshHost{compute, storage} {
		if host.OSID != "debian" || host.VersionID != "13" || host.Architecture != "x86_64" ||
			host.CPUThreads == 0 || host.MemoryBytes == 0 || host.IncusPresent || host.ZFSPresent {
			return FreshPreparationPlan{}, fmt.Errorf("the selected host is not a fresh supported Debian 13 machine")
		}
	}
	computeCandidates, err := freshCandidates(compute)
	if err != nil || len(computeCandidates) != 1 {
		return FreshPreparationPlan{}, fmt.Errorf("review the compute system and workload disks")
	}
	storageCandidates, err := freshCandidates(storage)
	if err != nil || len(storageCandidates) != 2 {
		return FreshPreparationPlan{}, fmt.Errorf("review the storage system and mirror disks")
	}
	if selection.ComputeDisk != computeCandidates[0].StableID || selection.StorageDisks[0] == selection.StorageDisks[1] ||
		selection.StorageDisks[0] == "" || selection.StorageDisks[1] == "" ||
		!containsFreshID(storageCandidates, selection.StorageDisks[0]) || !containsFreshID(storageCandidates, selection.StorageDisks[1]) {
		return FreshPreparationPlan{}, fmt.Errorf("select the observed workload disk and two distinct mirror disks")
	}
	input, err := json.Marshal(struct {
		Compute, Storage FreshHost
		Selection        FreshPairSelection
	}{compute, storage, selection})
	if err != nil {
		return FreshPreparationPlan{}, err
	}
	sum := sha256.Sum256(input)
	return FreshPreparationPlan{
		ObservationDigest: hex.EncodeToString(sum[:]),
		ComputeName:       compute.Name, StorageName: storage.Name,
		ComputeDisk: selection.ComputeDisk, StorageDisks: selection.StorageDisks,
		Steps: []string{
			"Install and verify Incus on the dedicated compute machine.",
			"Initialize the selected blank workload disk for Oikela workloads. This will erase that disk after separate confirmation.",
			"Install and verify OpenZFS on the separate storage machine.",
			"Initialize the two selected blank disks as a mirror. This will erase both disks after separate confirmation.",
			"Install platform software on the operating systems, but do not erase, repartition or assign either system disk as workload or mirror storage. Leave upstream infrastructure unchanged.",
		},
	}, nil
}

func containsFreshID(disks []FreshDisk, id string) bool {
	for _, disk := range disks {
		if disk.StableID == id {
			return true
		}
	}
	return false
}

func freshCandidates(host FreshHost) ([]FreshDisk, error) {
	if len(host.Disks) == 0 {
		return nil, fmt.Errorf("disk inventory is empty")
	}
	var candidates []FreshDisk
	rootCount := 0
	seenIDs := map[string]bool{}
	seenPaths := map[string]bool{}
	for _, disk := range host.Disks {
		if disk.Type != "disk" || disk.Path != "/dev/"+disk.Name || disk.SizeBytes == 0 || disk.ReadOnly || disk.Removable || seenPaths[disk.Path] {
			return nil, fmt.Errorf("disk inventory is ambiguous")
		}
		seenPaths[disk.Path] = true
		hasRoot := freshMountCount(disk, "/")
		rootCount += hasRoot
		if hasRoot > 0 {
			if !validFreshStableID(disk.StableID) || seenIDs[disk.StableID] {
				return nil, fmt.Errorf("the operating system disk identity is ambiguous")
			}
			seenIDs[disk.StableID] = true
			continue
		}
		if len(disk.Children) > 0 || disk.FSType != "" || len(disk.Mountpoints) > 0 ||
			!disk.SignaturesChecked || disk.HasSignatures || !validFreshStableID(disk.StableID) || seenIDs[disk.StableID] {
			return nil, fmt.Errorf("an additional disk has data or uncertain identity")
		}
		seenIDs[disk.StableID] = true
		candidates = append(candidates, disk)
	}
	if rootCount != 1 {
		return nil, fmt.Errorf("the operating system disk could not be identified")
	}
	return candidates, nil
}

func validFreshStableID(id string) bool {
	const prefix = "/dev/disk/by-id/"
	name := strings.TrimPrefix(id, prefix)
	return strings.HasPrefix(id, prefix) && name != "" && !strings.Contains(name, "/") && filepath.Clean(id) == id
}

func freshMountCount(disk FreshDisk, target string) int {
	count := 0
	for _, mount := range disk.Mountpoints {
		if mount == target {
			count++
		}
	}
	for _, child := range disk.Children {
		count += freshMountCount(child, target)
	}
	return count
}
