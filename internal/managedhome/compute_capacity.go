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

// EmptyComputeCapacity describes physical totals on an owned, empty compute
// host. It grants no allocation: host reserves and usable capacity are unknown.
type EmptyComputeCapacity struct {
	HostName, MachineID, PoolName string
	CPUThreads, MemoryBytes       uint64
	DeclaredCPU, DeclaredMemory   uint64
	ReservePolicyKnown            bool
}

type ComputeCapacityAgent interface {
	ComputePoolAgent
	ReadCompute(context.Context) (server, resources, instances []byte, err error)
}

// ObserveEmptyComputeCapacity binds current native Incus results to a completed
// Oikela pool operation. Only an empty host is supported in this first stage.
func ObserveEmptyComputeCapacity(ctx context.Context, plan ComputePoolPlan, agent ComputeCapacityAgent, store DurableOperationStore) (EmptyComputeCapacity, error) {
	if plan.PoolName != "oikela" || plan.HostName == "" || plan.MachineID == "" || plan.ServerName != plan.HostName || len(plan.ObservationDigest) != 64 {
		return EmptyComputeCapacity{}, fmt.Errorf("the original reviewed compute pool plan is required")
	}
	if file, ok := store.(*FileDurableOperationStore); ok {
		for _, name := range []string{file.Dir, filepath.Join(file.Dir, "operation.lock"), filepath.Join(file.Dir, "operation.json")} {
			if _, err := os.Lstat(name); err != nil {
				return EmptyComputeCapacity{}, fmt.Errorf("the completed private compute pool record is required")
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
		return EmptyComputeCapacity{}, err
	}
	defer unlock()
	data, err := json.Marshal(plan)
	if err != nil {
		return EmptyComputeCapacity{}, err
	}
	binding := sha256.Sum256(data)
	record, err := store.Load()
	if err != nil || record.Digest != hex.EncodeToString(binding[:]) || record.Phase != "done" || record.Allocation != "" {
		return EmptyComputeCapacity{}, fmt.Errorf("the completed Oikela compute pool operation is required")
	}
	current, err := agent.Observe(ctx)
	if err != nil || !computePoolHostMatches(current, plan) || current.Host.Name != plan.HostName || current.Host.MachineID != plan.MachineID ||
		len(current.Pools) != 1 || current.Pools[0] != plan.PoolName || !computePoolDiskIsBtrfs(current.Host, plan.Disk) {
		return EmptyComputeCapacity{}, fmt.Errorf("compute host, disk or pool inventory changed")
	}
	if err := verifyComputePool(ctx, plan, agent); err != nil {
		return EmptyComputeCapacity{}, err
	}
	server, resources, instances, err := agent.ReadCompute(ctx)
	if err != nil {
		return EmptyComputeCapacity{}, err
	}
	physical, err := ParseIncusCompute(server, resources, plan.ServerName)
	if err != nil {
		return EmptyComputeCapacity{}, err
	}
	// This stage requires an empty all-projects inventory, including rows
	// located elsewhere. The general allocation parser filters by location,
	// which must not turn a changed inventory into proof of an empty host.
	var allProjects []json.RawMessage
	if err := incusMetadata(instances, &allProjects); err != nil || allProjects == nil || len(allProjects) != 0 {
		return EmptyComputeCapacity{}, fmt.Errorf("compute instances require reconciliation")
	}
	allocations, err := ParseIncusAllocations(instances, plan.ServerName, nil)
	if err != nil || len(allocations.Instances) != 0 {
		return EmptyComputeCapacity{}, fmt.Errorf("compute allocations require reconciliation")
	}
	return EmptyComputeCapacity{HostName: plan.HostName, MachineID: plan.MachineID, PoolName: plan.PoolName,
		CPUThreads: physical.CPUThreads, MemoryBytes: physical.MemoryBytes}, nil
}
