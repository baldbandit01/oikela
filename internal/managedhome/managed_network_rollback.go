package managedhome

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// ManagedNetworkRollbackPlan describes a possible future removal. Review has
// no deletion effect and the plan is not an approval to perform one.
type ManagedNetworkRollbackPlan struct {
	Network         ManagedNetworkPlan
	IsolationDigest string
	Allocation      string
	Digest          string
	Steps           []string
}

type ManagedNetworkRollbackAgent interface {
	ManagedNetworkIsolationAgent
	ActiveLeases(context.Context, string) (int, error)
}

func rollbackSteps() []string {
	return []string{
		"Remove only the recorded Oikela bridge and its DHCP service in a separately approved operation.",
		"Leave the upstream connection, other networks and host storage in place.",
		"Verify the bridge is still unused and all original records and allocations still match before any removal.",
	}
}

// ReviewManagedNetworkRollback accepts only the completed creation and
// isolation operations and an unused bridge. A missing private record path
// must not be created by the store's locking implementation.
func ReviewManagedNetworkRollback(ctx context.Context, original ManagedNetworkPlan, agent ManagedNetworkRollbackAgent, creation, isolation DurableOperationStore) (ManagedNetworkRollbackPlan, error) {
	for _, store := range []DurableOperationStore{creation, isolation} {
		if file, ok := store.(*FileDurableOperationStore); ok {
			for _, name := range []string{file.Dir, filepath.Join(file.Dir, "operation.lock"), filepath.Join(file.Dir, "operation.json")} {
				if _, err := os.Lstat(name); err != nil {
					return ManagedNetworkRollbackPlan{}, fmt.Errorf("both existing private network operation records are required")
				}
			}
		}
	}
	if same, err := sameOperationDirectory(creation, isolation); err != nil || same {
		return ManagedNetworkRollbackPlan{}, fmt.Errorf("distinct network operation records are required")
	}
	unlockCreation, err := lockNetworkReviewStore(creation)
	if err != nil {
		return ManagedNetworkRollbackPlan{}, err
	}
	defer unlockCreation()
	unlockIsolation, err := lockNetworkReviewStore(isolation)
	if err != nil {
		return ManagedNetworkRollbackPlan{}, err
	}
	defer unlockIsolation()
	policy, routing, err := reviewManagedNetworkIsolationLocked(ctx, original, agent, creation)
	if err != nil || routing != "false" {
		return ManagedNetworkRollbackPlan{}, fmt.Errorf("completed isolated Oikela bridge is required")
	}
	record, err := isolation.Load()
	if err != nil || record.Phase != "done" || record.Digest != policy.Digest || record.Allocation != policy.Allocation {
		return ManagedNetworkRollbackPlan{}, fmt.Errorf("completed isolation operation is required")
	}
	// Re-observe after reading both journals so current use, route, and bridge
	// ownership all belong to the final decision rather than an older sample.
	allocation, routing, err := verifiedIsolationRead(ctx, original, agent)
	if err != nil || allocation != policy.Allocation || routing != "false" {
		return ManagedNetworkRollbackPlan{}, fmt.Errorf("isolated bridge or upstream changed")
	}
	state, err := agent.Readback(ctx, original)
	if err != nil || state.Project != "default" || state.UsedBy == nil || len(*state.UsedBy) != 0 {
		return ManagedNetworkRollbackPlan{}, fmt.Errorf("bridge project or Incus use is unknown or nonempty")
	}
	leasing, err := agent.ActiveLeases(ctx, original.NetworkName)
	if err != nil || leasing != 0 {
		return ManagedNetworkRollbackPlan{}, fmt.Errorf("bridge DHCP use is unknown or nonempty")
	}
	binding, err := managedNetworkPlanBinding(original)
	if err != nil {
		return ManagedNetworkRollbackPlan{}, err
	}
	material, err := json.Marshal(struct{ Creation, Isolation, Allocation string }{binding, policy.Digest, allocation})
	if err != nil {
		return ManagedNetworkRollbackPlan{}, err
	}
	sum := sha256.Sum256(material)
	return ManagedNetworkRollbackPlan{Network: original, IsolationDigest: policy.Digest, Allocation: allocation,
		Digest: hex.EncodeToString(sum[:]), Steps: rollbackSteps()}, nil
}

func lockNetworkReviewStore(store DurableOperationStore) (func(), error) {
	if file, ok := store.(*FileDurableOperationStore); ok {
		return file.LockExisting()
	}
	return store.Lock()
}
