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

type StorageMirrorState struct {
	PoolName, Health, OperationMarker string
	Members                           [2]string
}

type StorageMirrorAgent interface {
	Observe(context.Context) (StorageMirrorObservation, error)
	Create(context.Context, StorageMirrorPlan, *StorageMirrorObservation) error
	Readback(context.Context, string) (StorageMirrorState, error)
}

// ApplyStorageMirrorPlan accepts only the exact, fresh, explicitly approved
// selection. It records intent before creating the pool. A retry verifies a
// pool carrying the same creation marker instead of creating it again.
func ApplyStorageMirrorPlan(ctx context.Context, plan StorageMirrorPlan, approval string, agent StorageMirrorAgent, store DurableOperationStore) error {
	return ApplyStorageMirrorPlanWithEvidence(ctx, plan, approval, nil, agent, store)
}

// ApplyStorageMirrorPlanWithEvidence accepts the original private observation
// only for an interrupted, journal-bound operation whose host changed in the
// observed memory total. The disk inventory must remain byte-for-byte equal.
func ApplyStorageMirrorPlanWithEvidence(ctx context.Context, plan StorageMirrorPlan, approval string, approved *StorageMirrorObservation, agent StorageMirrorAgent, store DurableOperationStore) error {
	if approval == "" || approval != plan.ObservationDigest || len(approval) != 64 ||
		plan.PoolName != "oikela" || plan.MachineID == "" || plan.HostName == "" ||
		!validFreshStableID(plan.RootDisk) || !validFreshStableID(plan.Disks[0]) ||
		!validFreshStableID(plan.Disks[1]) || plan.Disks[0] == plan.Disks[1] ||
		plan.RootDisk == plan.Disks[0] || plan.RootDisk == plan.Disks[1] {
		return fmt.Errorf("an exact reviewed mirror plan and approval are required")
	}
	if _, err := hex.DecodeString(plan.ObservationDigest); err != nil {
		return fmt.Errorf("the reviewed mirror digest is invalid")
	}
	if !reflect.DeepEqual(plan.Steps, storageMirrorSteps()) {
		return fmt.Errorf("the reviewed mirror impact statement changed")
	}
	planBinding, err := storageMirrorPlanBinding(plan)
	if err != nil {
		return err
	}
	unlock, err := store.Lock()
	if err != nil {
		return err
	}
	defer unlock()
	record, loadErr := store.Load()
	if loadErr != nil && !errors.Is(loadErr, os.ErrNotExist) {
		return loadErr
	}
	if loadErr == nil && (record.Digest != planBinding || (record.Phase != "applying" && record.Phase != "done")) {
		return fmt.Errorf("another or uncertain mirror operation is recorded")
	}
	if approved != nil && loadErr != nil {
		return fmt.Errorf("the original observation requires a matching operation journal")
	}
	if approved != nil {
		approvedPlan, err := ReviewStorageMirror(*approved, plan.Disks)
		if err != nil || !reflect.DeepEqual(approvedPlan, plan) {
			return fmt.Errorf("the original observation does not reproduce the reviewed plan")
		}
	}
	observation, err := agent.Observe(ctx)
	if err != nil {
		return err
	}
	if observation.Host.MachineID != plan.MachineID || observation.Host.Name != plan.HostName ||
		!mirrorHostIdentityMatches(observation.Host, plan) {
		return fmt.Errorf("storage host or disk identities changed")
	}
	if len(observation.Pools) == 1 && observation.Pools[0] == plan.PoolName && loadErr == nil {
		if err := verifyStorageMirror(ctx, plan, agent); err != nil {
			return err
		}
		if record.Phase == "done" {
			return nil
		}
		return store.Save(DurableOperationRecord{Digest: planBinding, Phase: "done"})
	}
	if len(observation.Pools) != 0 || (loadErr == nil && record.Phase == "done") {
		return fmt.Errorf("storage pool state changed from the reviewed operation")
	}
	if !mirrorCreationTargetsMatch(observation, plan, approved) {
		// An applying journal proves intent, not ownership of any partitions
		// left by a failed OpenZFS command. Never reuse a partial layout.
		return fmt.Errorf("storage mirror targets changed; stop without writing and reconcile the partial state")
	}
	if errors.Is(loadErr, os.ErrNotExist) {
		if err := store.Save(DurableOperationRecord{Digest: planBinding, Phase: "applying"}); err != nil {
			return err
		}
	}
	err = agent.Create(ctx, plan, approved)
	if err != nil {
		return fmt.Errorf("storage mirror creation stopped; reconcile the same reviewed operation: %w", err)
	}
	after, err := agent.Observe(ctx)
	if err != nil || !mirrorHostIdentityMatches(after.Host, plan) || after.Host.Name != plan.HostName ||
		after.Host.MachineID != plan.MachineID || len(after.Pools) != 1 || after.Pools[0] != plan.PoolName {
		return fmt.Errorf("created storage mirror could not be verified")
	}
	if err := verifyStorageMirror(ctx, plan, agent); err != nil {
		return err
	}
	return store.Save(DurableOperationRecord{Digest: planBinding, Phase: "done"})
}

// mirrorCreationTargetsMatch is used both before saving intent and by the
// native agent immediately before invoking zpool create.
func mirrorCreationTargetsMatch(current StorageMirrorObservation, plan StorageMirrorPlan, approved *StorageMirrorObservation) bool {
	if approved != nil {
		return mirrorApprovedObservationMatches(*approved, current, plan)
	}
	refreshed, err := ReviewStorageMirror(current, plan.Disks)
	return err == nil && reflect.DeepEqual(refreshed, plan)
}

func mirrorApprovedObservationMatches(approved, current StorageMirrorObservation, plan StorageMirrorPlan) bool {
	approvedPlan, err := ReviewStorageMirror(approved, plan.Disks)
	if err != nil || !reflect.DeepEqual(approvedPlan, plan) {
		return false
	}
	if _, err := ReviewStorageMirror(current, plan.Disks); err != nil {
		return false
	}
	// The saved digest included MemTotal. Debian can report a different total
	// after reboot, while every disk, mount, signature and host identity stays
	// the same. This narrow comparison permits that single volatile field.
	current.Host.MemoryBytes = approved.Host.MemoryBytes
	return reflect.DeepEqual(current, approved)
}

func storageMirrorPlanBinding(plan StorageMirrorPlan) (string, error) {
	data, err := json.Marshal(plan)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func mirrorHostIdentityMatches(host FreshHost, plan StorageMirrorPlan) bool {
	if host.OSID != "debian" || host.VersionID != "13" || host.Architecture != "x86_64" || !host.ZFSPresent || host.IncusPresent || len(host.Disks) != 3 {
		return false
	}
	rootCount := 0
	seen := map[string]bool{}
	for _, disk := range host.Disks {
		if disk.Type != "disk" || !validFreshStableID(disk.StableID) || seen[disk.StableID] {
			return false
		}
		seen[disk.StableID] = true
		if freshMountCount(disk, "/") > 0 {
			rootCount++
			if disk.StableID != plan.RootDisk {
				return false
			}
		}
	}
	return rootCount == 1 && seen[plan.RootDisk] && seen[plan.Disks[0]] && seen[plan.Disks[1]]
}

func verifyStorageMirror(ctx context.Context, plan StorageMirrorPlan, agent StorageMirrorAgent) error {
	state, err := agent.Readback(ctx, plan.PoolName)
	if err != nil || state.PoolName != plan.PoolName || state.Health != "ONLINE" ||
		state.OperationMarker != storageMirrorPoolMarker(plan) ||
		!sameMirrorMembers(state.Members, plan.Disks) {
		return fmt.Errorf("storage mirror ownership, health or members could not be verified")
	}
	return nil
}

// OpenZFS limits the pool comment property to 32 characters. A 24-hex-digit
// digest prefix supplies 96 bits for the pool readback marker; the private
// journal separately binds the entire reviewed plan at full SHA-256 length.
func storageMirrorPoolMarker(plan StorageMirrorPlan) string {
	if len(plan.ObservationDigest) != 64 {
		return ""
	}
	return "oikela:" + plan.ObservationDigest[:24]
}

func sameMirrorMembers(actual, expected [2]string) bool {
	return (actual[0] == expected[0] && actual[1] == expected[1]) ||
		(actual[0] == expected[1] && actual[1] == expected[0])
}
