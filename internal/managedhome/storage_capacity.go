package managedhome

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// StorageCapacitySources are private read-only OpenZFS command results.
type StorageCapacitySources struct {
	Pools, Root, Objects []byte
}

type StorageCapacityAgent interface {
	Observe(context.Context) (StorageMirrorObservation, error)
	Readback(context.Context, string) (StorageMirrorState, error)
	ReadCapacity(context.Context, string) (StorageCapacitySources, error)
}

// EmptyStorageCapacity is a verified empty-mirror snapshot, not an allocation
// approval. Pool free and root available remain distinct; usable capacity
// cannot be selected until the reserve policy is approved.
type EmptyStorageCapacity struct {
	HostName, MachineID, PoolName     string
	PoolSize, PoolAllocated, PoolFree uint64
	RootUsed, RootAvailable           uint64
	Assigned, Reserved                uint64
	ReservePolicyKnown                bool
}

// ObserveEmptyStorageCapacity binds the native readback to the original
// completed mirror. Any child dataset, volume or snapshot blocks the empty
// inventory rather than being silently counted as unassigned space.
func ObserveEmptyStorageCapacity(ctx context.Context, plan StorageMirrorPlan, agent StorageCapacityAgent, store DurableOperationStore) (EmptyStorageCapacity, error) {
	if plan.PoolName != "oikela" || plan.HostName == "" || plan.MachineID == "" ||
		len(plan.ObservationDigest) != 64 {
		return EmptyStorageCapacity{}, fmt.Errorf("the original reviewed mirror plan is required")
	}
	if file, ok := store.(*FileDurableOperationStore); ok {
		for _, name := range []string{file.Dir, filepath.Join(file.Dir, "operation.lock"), filepath.Join(file.Dir, "operation.json")} {
			if _, err := os.Lstat(name); err != nil {
				return EmptyStorageCapacity{}, fmt.Errorf("the completed private mirror record is required")
			}
		}
	}
	var unlock func()
	var err error
	if file, ok := store.(*FileDurableOperationStore); ok {
		unlock, err = file.LockExisting()
	} else {
		unlock, err = store.Lock()
	}
	if err != nil {
		return EmptyStorageCapacity{}, err
	}
	defer unlock()
	binding, err := storageMirrorPlanBinding(plan)
	if err != nil {
		return EmptyStorageCapacity{}, err
	}
	record, err := store.Load()
	if err != nil || record.Digest != binding || record.Phase != "done" || record.Allocation != "" {
		return EmptyStorageCapacity{}, fmt.Errorf("the completed Oikela mirror operation is required")
	}
	current, err := agent.Observe(ctx)
	if err != nil || current.Host.Name != plan.HostName || current.Host.MachineID != plan.MachineID ||
		!mirrorHostIdentityMatches(current.Host, plan) || len(current.Pools) != 1 || current.Pools[0] != plan.PoolName {
		return EmptyStorageCapacity{}, fmt.Errorf("storage host or pool inventory changed")
	}
	checkMirror := func() error {
		state, err := agent.Readback(ctx, plan.PoolName)
		if err != nil || state.PoolName != plan.PoolName || state.Health != "ONLINE" ||
			state.OperationMarker != storageMirrorPoolMarker(plan) || !sameMirrorMembers(state.Members, plan.Disks) {
			return fmt.Errorf("mirror ownership, health or members changed")
		}
		return nil
	}
	if err := checkMirror(); err != nil {
		return EmptyStorageCapacity{}, err
	}
	sources, err := agent.ReadCapacity(ctx, plan.PoolName)
	if err != nil {
		return EmptyStorageCapacity{}, err
	}
	if len(zfsLines(sources.Pools)) != 1 {
		return EmptyStorageCapacity{}, fmt.Errorf("storage pool inventory changed during capacity observation")
	}
	pool, err := ParseZFSPools(sources.Pools, plan.PoolName)
	if err != nil {
		return EmptyStorageCapacity{}, err
	}
	if string(sources.Objects) != plan.PoolName+"\tfilesystem\n" {
		return EmptyStorageCapacity{}, fmt.Errorf("storage contains datasets or other objects requiring ownership reconciliation")
	}
	root, err := parseEmptyZFSRoot(sources.Root, plan.PoolName)
	if err != nil || root.Used > pool.Allocated || root.Available > pool.Free {
		return EmptyStorageCapacity{}, fmt.Errorf("root dataset capacity is ambiguous")
	}
	// The journal lock cannot prevent external changes between ZFS commands.
	if err := checkMirror(); err != nil {
		return EmptyStorageCapacity{}, err
	}
	return EmptyStorageCapacity{HostName: plan.HostName, MachineID: plan.MachineID, PoolName: plan.PoolName,
		PoolSize: pool.Size, PoolAllocated: pool.Allocated, PoolFree: pool.Free,
		RootUsed: root.Used, RootAvailable: root.Available}, nil
}

func parseEmptyZFSRoot(output []byte, pool string) (ZFSDataset, error) {
	fields := strings.Split(strings.TrimSuffix(string(output), "\n"), "\t")
	if len(fields) != 7 || fields[0] != pool {
		return ZFSDataset{}, fmt.Errorf("root dataset inventory is incomplete")
	}
	used, okUsed := zfsBytes(fields[1])
	available, okAvailable := zfsBytes(fields[2])
	if !okUsed || !okAvailable || !zfsUnsetOrZero(fields[3]) || !zfsUnsetOrZero(fields[4]) ||
		!zfsUnsetOrZero(fields[5]) || !zfsUnsetOrZero(fields[6]) {
		return ZFSDataset{}, fmt.Errorf("root dataset capacity or limits changed")
	}
	return ZFSDataset{Name: pool, Used: used, Available: available}, nil
}

func zfsUnsetOrZero(value string) bool { return value == "0" || value == "none" || value == "-" }
