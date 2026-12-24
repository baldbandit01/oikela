package managedhome

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// DebianPackageStageStatus confirms one completed, owned package stage. It is
// a readback for installation progress, not permission for another effect.
type DebianPackageStageStatus struct {
	Role, MachineID string
	PackageCount    int
	Completed       bool
}

// ObserveCompletedDebianPackageStage verifies the original reviewed plan,
// private journal and installed versions without simulating or installing.
// Missing or uncertain records never count as completion.
func ObserveCompletedDebianPackageStage(ctx context.Context, plan DebianPackagePlan, agent DebianPackageAgent, store DurableOperationStore) (DebianPackageStageStatus, error) {
	if _, ok := store.(*FileDurableOperationStore); ok && os.Geteuid() != 0 {
		return DebianPackageStageStatus{}, fmt.Errorf("package status requires scoped administrator access to the original root-owned journal")
	}
	return observeCompletedPackageStageWithVerifiedOwner(ctx, plan, agent, store)
}

// The file owner gate above is tested separately; this core also permits
// unprivileged synthetic file fixtures to exercise the journal readback.
func observeCompletedPackageStageWithVerifiedOwner(ctx context.Context, plan DebianPackagePlan, agent DebianPackageAgent, store DurableOperationStore) (DebianPackageStageStatus, error) {
	if err := verifyDebianPackagePlan(plan, plan.Digest); err != nil {
		return DebianPackageStageStatus{}, err
	}
	identity, err := agent.Identity(ctx)
	if err != nil || identity != (DebianHostIdentity{plan.MachineID, plan.OSID, plan.VersionID, plan.Architecture, plan.Kernel}) {
		return DebianPackageStageStatus{}, fmt.Errorf("the reviewed Debian host identity changed")
	}
	if file, ok := store.(*FileDurableOperationStore); ok {
		for _, name := range []string{file.Dir, filepath.Join(file.Dir, "operation.lock"), filepath.Join(file.Dir, "operation.json")} {
			if _, err := os.Lstat(name); err != nil {
				return DebianPackageStageStatus{}, fmt.Errorf("the completed private package operation is required")
			}
		}
	}
	var unlock func()
	if file, ok := store.(*FileDurableOperationStore); ok {
		unlock, err = file.LockExisting()
	} else {
		unlock, err = store.Lock()
	}
	if err != nil {
		return DebianPackageStageStatus{}, err
	}
	defer unlock()
	record, err := store.Load()
	if err != nil || record.Digest != plan.Digest || record.Phase != "done" || record.Allocation != "" {
		return DebianPackageStageStatus{}, fmt.Errorf("the completed Oikela package operation is required")
	}
	if err := verifyDebianInstalled(ctx, plan, agent); err != nil {
		return DebianPackageStageStatus{}, err
	}
	return DebianPackageStageStatus{Role: plan.Role, MachineID: plan.MachineID, PackageCount: len(plan.Install), Completed: true}, nil
}
