package managedhome

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
)

// ManagedNetworkCompletion is a private, read-only installer checkpoint. It
// does not assert effective household reachability or permit workload attach.
type ManagedNetworkCompletion struct {
	MachineID, HostName, NetworkName string
	Completed                        bool
}

// ObserveCompletedManagedNetworkIsolation requires both original operation
// records and a current, unchanged isolated bridge. It never writes a journal
// or calls the Incus update operation.
func ObserveCompletedManagedNetworkIsolation(ctx context.Context, plan ManagedNetworkIsolationPlan,
	agent ManagedNetworkIsolationAgent, creation, isolation DurableOperationStore) (ManagedNetworkCompletion, error) {
	for _, store := range []DurableOperationStore{creation, isolation} {
		if _, ok := store.(*FileDurableOperationStore); ok && os.Geteuid() != 0 {
			return ManagedNetworkCompletion{}, fmt.Errorf("network status requires scoped administrator access to the root-owned journals")
		}
	}
	return observeCompletedNetworkWithVerifiedOwner(ctx, plan, agent, creation, isolation)
}

// The public owner gate is separate so synthetic file journals can exercise
// the readback without privileged test infrastructure.
func observeCompletedNetworkWithVerifiedOwner(ctx context.Context, plan ManagedNetworkIsolationPlan,
	agent ManagedNetworkIsolationAgent, creation, isolation DurableOperationStore) (ManagedNetworkCompletion, error) {
	if same, err := sameOperationDirectory(creation, isolation); err != nil || same {
		return ManagedNetworkCompletion{}, fmt.Errorf("network creation and isolation need distinct existing journals")
	}
	unlockCreation, err := lockExistingNetworkRecord(creation, nil)
	if err != nil {
		return ManagedNetworkCompletion{}, err
	}
	defer unlockCreation()
	unlockIsolation, err := lockExistingNetworkRecord(isolation, creation)
	if err != nil {
		return ManagedNetworkCompletion{}, err
	}
	defer unlockIsolation()
	refreshed, routing, err := reviewManagedNetworkIsolationLocked(ctx, plan.Network, agent, creation)
	if err != nil || !reflect.DeepEqual(refreshed, plan) || routing != "false" {
		return ManagedNetworkCompletion{}, fmt.Errorf("reviewed isolated bridge or upstream has changed")
	}
	record, err := isolation.Load()
	if err != nil || record.Digest != plan.Digest || record.Phase != "done" || record.Allocation != plan.Allocation {
		return ManagedNetworkCompletion{}, fmt.Errorf("the completed private network isolation operation is required")
	}
	return ManagedNetworkCompletion{MachineID: plan.Network.MachineID, HostName: plan.Network.HostName,
		NetworkName: plan.Network.NetworkName, Completed: true}, nil
}

func lockExistingNetworkRecord(store, other DurableOperationStore) (func(), error) {
	if file, ok := store.(*FileDurableOperationStore); ok {
		for _, name := range []string{file.Dir, filepath.Join(file.Dir, "operation.lock"), filepath.Join(file.Dir, "operation.json")} {
			if _, err := os.Lstat(name); err != nil {
				return nil, fmt.Errorf("the existing private network operation record is required")
			}
		}
		if first, ok := other.(*FileDurableOperationStore); ok {
			return file.lockExistingDistinctFrom(first)
		}
		return file.LockExisting()
	}
	return store.Lock()
}
