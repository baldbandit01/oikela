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

// ComputeDriverRefreshPlan is a private preview of refreshing an empty local
// Incus daemon after Oikela has installed its Btrfs tools.
type ComputeDriverRefreshPlan struct {
	Before ComputePoolObservation
	Digest string
	Steps  []string
}

func computeDriverRefreshSteps() []string {
	return []string{
		"Confirm this dedicated Debian 13 compute host has no Incus pools or instances and one blank workload disk.",
		"Restart only its local Incus service so it can discover the installed Btrfs driver.",
		"Verify the Btrfs driver and unchanged host, disk, pool and instance inventory.",
	}
}

func ReviewComputeDriverRefresh(before ComputePoolObservation) (ComputeDriverRefreshPlan, error) {
	host := before.Host
	if host.Name == "" || host.MachineID == "" || host.OSID != "debian" || host.VersionID != "13" ||
		host.Architecture != "x86_64" || !host.IncusPresent || host.ZFSPresent ||
		before.ServerName != host.Name || before.InstanceCount != 0 || len(before.Pools) != 0 ||
		!containsString(before.Drivers, "dir") || containsString(before.Drivers, "btrfs") {
		return ComputeDriverRefreshPlan{}, fmt.Errorf("select an empty fresh Debian 13 Incus compute host whose Btrfs driver is unavailable")
	}
	if candidates, err := freshCandidates(host); err != nil || len(candidates) != 1 {
		return ComputeDriverRefreshPlan{}, fmt.Errorf("the blank workload disk is not uniquely verified")
	}
	plan := ComputeDriverRefreshPlan{Before: before, Steps: computeDriverRefreshSteps()}
	data, err := json.Marshal(plan)
	if err != nil {
		return ComputeDriverRefreshPlan{}, err
	}
	sum := sha256.Sum256(data)
	plan.Digest = hex.EncodeToString(sum[:])
	return plan, nil
}

type ComputeDriverRefreshAgent interface {
	Observe(context.Context) (ComputePoolObservation, error)
	Refresh(context.Context, ComputeDriverRefreshPlan) error
}

func ApplyComputeDriverRefresh(ctx context.Context, plan ComputeDriverRefreshPlan, approval string, agent ComputeDriverRefreshAgent, store DurableOperationStore) error {
	if approval == "" || approval != plan.Digest || len(approval) != 64 || !reflect.DeepEqual(plan.Steps, computeDriverRefreshSteps()) {
		return fmt.Errorf("an exact reviewed driver refresh plan and approval are required")
	}
	approved, err := ReviewComputeDriverRefresh(plan.Before)
	if err != nil || !reflect.DeepEqual(approved, plan) {
		return fmt.Errorf("the driver refresh plan changed after review")
	}
	data, err := json.Marshal(plan)
	if err != nil {
		return err
	}
	binding := sha256.Sum256(data)
	recordDigest := hex.EncodeToString(binding[:])
	unlock, err := store.Lock()
	if err != nil {
		return err
	}
	defer unlock()
	record, loadErr := store.Load()
	if loadErr != nil && !errors.Is(loadErr, os.ErrNotExist) {
		return loadErr
	}
	if loadErr == nil && (record.Digest != recordDigest || record.Allocation != "" || (record.Phase != "applying" && record.Phase != "done")) {
		return fmt.Errorf("another or uncertain driver refresh is recorded")
	}
	current, err := agent.Observe(ctx)
	if err != nil || !computeDriverRefreshTargetMatches(current, plan.Before) {
		return fmt.Errorf("compute host or Incus inventory changed")
	}
	if containsString(current.Drivers, "btrfs") {
		if errors.Is(loadErr, os.ErrNotExist) {
			return fmt.Errorf("the Btrfs driver appeared without this operation; review the host again")
		}
		if record.Phase == "done" {
			return nil
		}
		return store.Save(DurableOperationRecord{Digest: recordDigest, Phase: "done"})
	}
	if loadErr == nil && record.Phase == "done" {
		return fmt.Errorf("the completed Btrfs driver is no longer available")
	}
	if !reflect.DeepEqual(current, plan.Before) {
		return fmt.Errorf("the driver refresh target changed before restart")
	}
	if errors.Is(loadErr, os.ErrNotExist) {
		if err := store.Save(DurableOperationRecord{Digest: recordDigest, Phase: "applying"}); err != nil {
			return err
		}
	}
	if err := agent.Refresh(ctx, plan); err != nil {
		return fmt.Errorf("Incus driver refresh stopped; reconcile the same operation: %w", err)
	}
	after, err := agent.Observe(ctx)
	if err != nil || !computeDriverRefreshTargetMatches(after, plan.Before) || !containsString(after.Drivers, "btrfs") {
		return fmt.Errorf("the Btrfs driver or empty compute target could not be verified")
	}
	return store.Save(DurableOperationRecord{Digest: recordDigest, Phase: "done"})
}

func computeDriverRefreshTargetMatches(current, before ComputePoolObservation) bool {
	return current.Host.Name == before.Host.Name && current.Host.MachineID == before.Host.MachineID &&
		current.Host.OSID == before.Host.OSID && current.Host.VersionID == before.Host.VersionID &&
		current.Host.Architecture == before.Host.Architecture && current.Host.IncusPresent && !current.Host.ZFSPresent &&
		current.ServerName == before.ServerName && current.InstanceCount == 0 && len(current.Pools) == 0 &&
		reflect.DeepEqual(current.Host.Disks, before.Host.Disks)
}
