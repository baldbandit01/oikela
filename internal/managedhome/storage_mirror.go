package managedhome

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// StorageMirrorObservation is private, read-only evidence collected after
// OpenZFS package installation. Pool names and device identities are local to
// the selected, verified host.
type StorageMirrorObservation struct {
	Host  FreshHost
	Pools []string
}

type StorageMirrorPlan struct {
	HostName, MachineID, RootDisk, PoolName string
	Disks                                   [2]string
	ObservationDigest                       string
	Steps                                   []string
}

// ReviewStorageMirror requires two explicitly selected blank data disks on a
// dedicated, already package-prepared storage host. It never grants erase
// permission; an apply must reobserve and require exact approval.
func ReviewStorageMirror(observation StorageMirrorObservation, selected [2]string) (StorageMirrorPlan, error) {
	host := observation.Host
	if host.Name == "" || host.MachineID == "" || host.OSID != "debian" || host.VersionID != "13" ||
		host.Architecture != "x86_64" || !host.ZFSPresent || host.IncusPresent || len(observation.Pools) != 0 {
		return StorageMirrorPlan{}, fmt.Errorf("select a dedicated Debian 13 storage host with OpenZFS and no existing pool")
	}
	candidates, err := freshCandidates(host)
	if err != nil || len(candidates) != 2 {
		return StorageMirrorPlan{}, fmt.Errorf("review the system disk and two blank mirror disks")
	}
	if selected[0] == "" || selected[1] == "" || selected[0] == selected[1] ||
		!containsFreshID(candidates, selected[0]) || !containsFreshID(candidates, selected[1]) {
		return StorageMirrorPlan{}, fmt.Errorf("select two distinct observed mirror disks, excluding the system disk")
	}
	root := ""
	for _, disk := range host.Disks {
		if freshMountCount(disk, "/") == 1 {
			root = disk.StableID
		}
	}
	if !validFreshStableID(root) {
		return StorageMirrorPlan{}, fmt.Errorf("the system disk identity is uncertain")
	}
	input, err := json.Marshal(struct {
		Observation StorageMirrorObservation
		Selected    [2]string
	}{observation, selected})
	if err != nil {
		return StorageMirrorPlan{}, err
	}
	sum := sha256.Sum256(input)
	return StorageMirrorPlan{
		HostName: host.Name, MachineID: host.MachineID, RootDisk: root,
		PoolName: "oikela", Disks: selected, ObservationDigest: hex.EncodeToString(sum[:]),
		Steps: storageMirrorSteps(),
	}, nil
}

func storageMirrorSteps() []string {
	return []string{
		"Confirm that the selected storage machine and both blank data disks belong to this installation.",
		"Create an Oikela-managed OpenZFS mirror on the two selected data disks. This erases both selected disks.",
		"Verify the pool and both mirror members after creation. Do not erase or assign the operating system disk as storage.",
	}
}
