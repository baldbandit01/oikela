package managedhome

import (
	"context"
	"fmt"
)

// EmptyPlatformCheckpoint is a private, point-in-time installer progress view.
// It neither grants an allocation nor proves effective household access.
type EmptyPlatformCheckpoint struct {
	MachineID, HostName, PoolName, NetworkName string
	CPUThreads, MemoryBytes                    uint64
	Completed                                  bool
}

// ObserveEmptyPlatformCheckpoint joins three existing reviewed stages. Each
// stage verifies its own durable record and current local readback. The caller
// must revalidate before any subsequent effect.
func ObserveEmptyPlatformCheckpoint(ctx context.Context, packages DebianPackagePlan, pool ComputePoolPlan,
	network ManagedNetworkIsolationPlan, packageAgent DebianPackageAgent, computeAgent ComputeCapacityAgent,
	networkAgent ManagedNetworkIsolationAgent, packageStore, poolStore, creationStore, isolationStore DurableOperationStore) (EmptyPlatformCheckpoint, error) {
	if packages.MachineID == "" || packages.MachineID != pool.MachineID || packages.MachineID != network.Network.MachineID ||
		pool.HostName == "" || pool.HostName != network.Network.HostName || pool.ServerName != network.Network.ServerName {
		return EmptyPlatformCheckpoint{}, fmt.Errorf("reviewed compute and network plans must select the same host")
	}
	compute, err := ObservePreparedComputeCheckpoint(ctx, packages, pool, packageAgent, computeAgent, packageStore, poolStore)
	if err != nil {
		return EmptyPlatformCheckpoint{}, fmt.Errorf("compute preparation is not verified: %w", err)
	}
	if !compute.Completed {
		return EmptyPlatformCheckpoint{}, fmt.Errorf("compute preparation is not completed")
	}
	isolation, err := ObserveCompletedManagedNetworkIsolation(ctx, network, networkAgent, creationStore, isolationStore)
	if err != nil {
		return EmptyPlatformCheckpoint{}, fmt.Errorf("private network isolation is not verified: %w", err)
	}
	if !isolation.Completed {
		return EmptyPlatformCheckpoint{}, fmt.Errorf("private network isolation is not completed")
	}
	if compute.MachineID != isolation.MachineID || compute.HostName != isolation.HostName ||
		compute.CPUThreads == 0 || compute.MemoryBytes == 0 {
		return EmptyPlatformCheckpoint{}, fmt.Errorf("compute and private network identities or capacity changed")
	}
	// The network check runs after the compute journals have been unlocked.
	current, err := ObservePreparedComputeCheckpoint(ctx, packages, pool, packageAgent, computeAgent, packageStore, poolStore)
	if err != nil {
		return EmptyPlatformCheckpoint{}, fmt.Errorf("compute recheck after network verification failed: %w", err)
	}
	if current != compute {
		return EmptyPlatformCheckpoint{}, fmt.Errorf("compute capacity or identity changed during network verification")
	}
	return EmptyPlatformCheckpoint{MachineID: compute.MachineID, HostName: compute.HostName,
		PoolName: compute.PoolName, NetworkName: isolation.NetworkName,
		CPUThreads: compute.CPUThreads, MemoryBytes: compute.MemoryBytes, Completed: true}, nil
}
