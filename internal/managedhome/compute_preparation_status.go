package managedhome

import (
	"context"
	"fmt"
	"os"
)

// PreparedComputeCheckpoint is a read-only, private installer checkpoint.
// It is not an allocation or permission to create a network or home.
type PreparedComputeCheckpoint struct {
	MachineID, HostName, PoolName string
	CPUThreads, MemoryBytes       uint64
	Completed                     bool
}

// ObservePreparedComputeCheckpoint joins two independently durable, reviewed
// stages on the same empty host. A missing or uncertain stage cannot advance
// installation. The caller must revalidate before any subsequent effect.
func ObservePreparedComputeCheckpoint(ctx context.Context, packages DebianPackagePlan, pool ComputePoolPlan,
	packageAgent DebianPackageAgent, computeAgent ComputeCapacityAgent,
	packageStore, poolStore DurableOperationStore) (PreparedComputeCheckpoint, error) {
	if packages.Role != "compute-platform" || packages.MachineID == "" || packages.MachineID != pool.MachineID {
		return PreparedComputeCheckpoint{}, fmt.Errorf("reviewed compute package and pool plans must select the same host")
	}
	if _, ok := poolStore.(*FileDurableOperationStore); ok && os.Geteuid() != 0 {
		return PreparedComputeCheckpoint{}, fmt.Errorf("compute preparation status requires scoped administrator access to the root-owned pool journal")
	}
	packageStatus, err := ObserveCompletedDebianPackageStage(ctx, packages, packageAgent, packageStore)
	if err != nil {
		return PreparedComputeCheckpoint{}, fmt.Errorf("compute package stage is not verified: %w", err)
	}
	if !packageStatus.Completed {
		return PreparedComputeCheckpoint{}, fmt.Errorf("compute package stage is not completed")
	}
	capacity, err := ObserveEmptyComputeCapacity(ctx, pool, computeAgent, poolStore)
	if err != nil {
		return PreparedComputeCheckpoint{}, fmt.Errorf("owned empty compute pool and physical capacity are not verified: %w", err)
	}
	if capacity.MachineID != packageStatus.MachineID || capacity.CPUThreads == 0 || capacity.MemoryBytes == 0 {
		return PreparedComputeCheckpoint{}, fmt.Errorf("compute capacity or target identity changed")
	}
	// Keep the package check fresh after the pool readback. This still is a
	// point-in-time progress view, not a transaction or effect authorization.
	if second, err := ObserveCompletedDebianPackageStage(ctx, packages, packageAgent, packageStore); err != nil || !second.Completed {
		return PreparedComputeCheckpoint{}, fmt.Errorf("compute package stage changed during readback")
	}
	return PreparedComputeCheckpoint{MachineID: capacity.MachineID, HostName: capacity.HostName,
		PoolName: capacity.PoolName, CPUThreads: capacity.CPUThreads, MemoryBytes: capacity.MemoryBytes, Completed: true}, nil
}
