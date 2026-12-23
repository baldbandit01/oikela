package managedhome

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
)

// ComputePoolObservation combines disk identity with the local Incus server.
// It is private host evidence, not permission to erase the selected disk.
type ComputePoolObservation struct {
	Host          FreshHost
	ServerName    string
	Drivers       []string
	Pools         []string
	InstanceCount int
}

type ComputePoolPlan struct {
	HostName, MachineID, ServerName, RootDisk, Disk, PoolName string
	RootSizeBytes, DiskSizeBytes                              uint64
	ObservationDigest                                         string
	Steps                                                     []string
}

func computePoolSteps() []string {
	return []string{
		"Confirm this dedicated compute machine and its selected blank workload disk.",
		"Create Oikela's Incus Btrfs workload pool on the selected disk. This erases that disk.",
		"Verify the pool, its disk and its ownership marker. Never assign or erase the operating system disk.",
	}
}

// ReviewComputePool requires exactly one blank data disk and an empty Incus
// server. Existing pools or workloads need reconciliation before preparation.
func ReviewComputePool(observation ComputePoolObservation, selected string) (ComputePoolPlan, error) {
	host := observation.Host
	if host.Name == "" || host.MachineID == "" || host.OSID != "debian" || host.VersionID != "13" ||
		host.Architecture != "x86_64" || !host.IncusPresent || host.ZFSPresent ||
		observation.ServerName != host.Name || observation.InstanceCount != 0 || len(observation.Pools) != 0 ||
		!containsString(observation.Drivers, "btrfs") {
		return ComputePoolPlan{}, fmt.Errorf("select an empty dedicated Debian 13 Incus compute host with the Btrfs driver")
	}
	candidates, err := freshCandidates(host)
	if err != nil || len(candidates) != 1 || selected != candidates[0].StableID {
		return ComputePoolPlan{}, fmt.Errorf("select the observed blank workload disk, excluding the system disk")
	}
	root := ""
	var rootSize uint64
	for _, disk := range host.Disks {
		if freshMountCount(disk, "/") == 1 {
			root = disk.StableID
			rootSize = disk.SizeBytes
		}
	}
	if !validFreshStableID(root) || root == selected {
		return ComputePoolPlan{}, fmt.Errorf("the operating system disk identity is uncertain")
	}
	input, err := json.Marshal(struct {
		Observation ComputePoolObservation
		Selected    string
	}{observation, selected})
	if err != nil {
		return ComputePoolPlan{}, err
	}
	sum := sha256.Sum256(input)
	return ComputePoolPlan{HostName: host.Name, MachineID: host.MachineID,
		ServerName: observation.ServerName, RootDisk: root, Disk: selected,
		RootSizeBytes: rootSize, DiskSizeBytes: candidates[0].SizeBytes,
		PoolName: "oikela", ObservationDigest: hex.EncodeToString(sum[:]), Steps: computePoolSteps()}, nil
}

func containsString(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

type ComputePoolState struct {
	Name, Driver, Source, BackingUUID, Description, Status string
}

type ComputePoolAgent interface {
	Observe(context.Context) (ComputePoolObservation, error)
	Create(context.Context, ComputePoolPlan) error
	Readback(context.Context, ComputePoolPlan) (ComputePoolState, error)
}

// ApplyComputePoolPlan records intent before any create. A matching existing
// pool is accepted only with the same durable journal and creation marker.
// A partial disk with no pool is never retried automatically.
func ApplyComputePoolPlan(ctx context.Context, plan ComputePoolPlan, approval string, agent ComputePoolAgent, store DurableOperationStore) error {
	if approval == "" || approval != plan.ObservationDigest || len(approval) != 64 ||
		plan.PoolName != "oikela" || plan.HostName == "" || plan.MachineID == "" ||
		plan.ServerName != plan.HostName || !validFreshStableID(plan.RootDisk) ||
		!validFreshStableID(plan.Disk) || plan.RootDisk == plan.Disk ||
		plan.RootSizeBytes == 0 || plan.DiskSizeBytes == 0 ||
		!reflect.DeepEqual(plan.Steps, computePoolSteps()) {
		return fmt.Errorf("an exact reviewed compute pool plan and approval are required")
	}
	if _, err := hex.DecodeString(plan.ObservationDigest); err != nil {
		return fmt.Errorf("the reviewed compute pool digest is invalid")
	}
	data, err := json.Marshal(plan)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	binding := hex.EncodeToString(sum[:])
	unlock, err := store.Lock()
	if err != nil {
		return err
	}
	defer unlock()
	record, loadErr := store.Load()
	if loadErr != nil && !errors.Is(loadErr, os.ErrNotExist) {
		return loadErr
	}
	if loadErr == nil && (record.Digest != binding || (record.Phase != "applying" && record.Phase != "done")) {
		return fmt.Errorf("another or uncertain compute pool operation is recorded")
	}
	observation, err := agent.Observe(ctx)
	if err != nil {
		return err
	}
	if !computePoolHostMatches(observation, plan) {
		return fmt.Errorf("compute host or disk identities changed")
	}
	if len(observation.Pools) == 1 && observation.Pools[0] == plan.PoolName && loadErr == nil {
		if !computePoolDiskIsBtrfs(observation.Host, plan.Disk) {
			return fmt.Errorf("compute pool backing disk is not verified as Btrfs")
		}
		if err := verifyComputePool(ctx, plan, agent); err != nil {
			return err
		}
		if record.Phase == "done" {
			return nil
		}
		return store.Save(DurableOperationRecord{Digest: binding, Phase: "done"})
	}
	if len(observation.Pools) != 0 || (loadErr == nil && record.Phase == "done") {
		return fmt.Errorf("compute pool state changed from the reviewed operation")
	}
	refreshed, err := ReviewComputePool(observation, plan.Disk)
	if err != nil || !reflect.DeepEqual(refreshed, plan) {
		return fmt.Errorf("compute pool target changed; stop without writing and reconcile partial state")
	}
	if errors.Is(loadErr, os.ErrNotExist) {
		if err := store.Save(DurableOperationRecord{Digest: binding, Phase: "applying"}); err != nil {
			return err
		}
	}
	if err := agent.Create(ctx, plan); err != nil {
		return fmt.Errorf("compute pool creation stopped; reconcile the same reviewed operation: %w", err)
	}
	after, err := agent.Observe(ctx)
	if err != nil || !computePoolHostMatches(after, plan) || len(after.Pools) != 1 || after.Pools[0] != plan.PoolName {
		return fmt.Errorf("created compute pool could not be observed")
	}
	if !computePoolDiskIsBtrfs(after.Host, plan.Disk) {
		return fmt.Errorf("created compute pool backing disk is not verified as Btrfs")
	}
	if err := verifyComputePool(ctx, plan, agent); err != nil {
		return err
	}
	return store.Save(DurableOperationRecord{Digest: binding, Phase: "done"})
}

func computePoolHostMatches(observation ComputePoolObservation, plan ComputePoolPlan) bool {
	host := observation.Host
	if host.Name != plan.HostName || host.MachineID != plan.MachineID || host.OSID != "debian" ||
		host.VersionID != "13" || host.Architecture != "x86_64" || !host.IncusPresent || host.ZFSPresent ||
		observation.ServerName != plan.ServerName || observation.InstanceCount != 0 ||
		!containsString(observation.Drivers, "btrfs") || len(host.Disks) != 2 {
		return false
	}
	root, data := false, false
	for _, disk := range host.Disks {
		if disk.Type != "disk" || !validFreshStableID(disk.StableID) || disk.ReadOnly || disk.Removable {
			return false
		}
		if disk.StableID == plan.RootDisk && disk.SizeBytes == plan.RootSizeBytes && freshMountCount(disk, "/") == 1 {
			root = true
		} else if disk.StableID == plan.Disk && disk.SizeBytes == plan.DiskSizeBytes && freshMountCount(disk, "/") == 0 {
			data = true
		} else {
			return false
		}
	}
	return root && data
}

func computePoolDiskIsBtrfs(host FreshHost, selected string) bool {
	for _, disk := range host.Disks {
		if disk.StableID != selected {
			continue
		}
		if disk.FSType == "btrfs" && len(disk.Children) == 0 &&
			disk.SignaturesChecked && disk.HasSignatures {
			return true
		}
		return disk.FSType == "" && !disk.SignaturesChecked && !disk.HasSignatures && len(disk.Children) == 1 &&
			disk.Children[0].Type == "part" && disk.Children[0].FSType == "btrfs" &&
			len(disk.Children[0].Children) == 0
	}
	return false
}

func verifyComputePool(ctx context.Context, plan ComputePoolPlan, agent ComputePoolAgent) error {
	pool, err := agent.Readback(ctx, plan)
	if err != nil || pool.Name != plan.PoolName || pool.Driver != "btrfs" ||
		!validCanonicalUUID(pool.Source) || pool.Source != pool.BackingUUID ||
		pool.Description != "oikela:"+plan.ObservationDigest || pool.Status != "Created" {
		return fmt.Errorf("compute pool ownership, source or health could not be verified")
	}
	return nil
}

func validCanonicalUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for index, char := range value {
		if index == 8 || index == 13 || index == 18 || index == 23 {
			if char != '-' {
				return false
			}
			continue
		}
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f')) {
			return false
		}
	}
	return true
}
