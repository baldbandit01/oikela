package managedhome

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
)

// ManagedNetworkIsolationPlan is a second, explicit operation for the bridge
// created by ManagedNetworkPlan. The original creation record remains intact.
type ManagedNetworkIsolationPlan struct {
	Network    ManagedNetworkPlan
	Allocation string
	Digest     string
	Steps      []string
}

type ManagedNetworkIsolationAgent interface {
	Observe(context.Context) (ManagedNetworkObservation, error)
	Readback(context.Context, ManagedNetworkPlan) (ManagedNetworkState, error)
	DisableRouting(context.Context, ManagedNetworkIsolationPlan) error
}

func managedIsolationSteps() []string {
	return []string{
		"Confirm the existing Oikela bridge, its approved creation record and empty workload inventory.",
		"Disable routing in and out of that bridge while keeping its DHCP and private address.",
		"Verify unchanged upstream and bridge allocation; test effective allowed and denied paths before attaching a home.",
	}
}

func managedNetworkPlanBinding(plan ManagedNetworkPlan) (string, error) {
	data, err := json.Marshal(plan)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// ReviewManagedNetworkIsolation is read-only. It requires the completed
// creation journal; a lookalike bridge alone cannot be adopted.
func ReviewManagedNetworkIsolation(ctx context.Context, original ManagedNetworkPlan, agent ManagedNetworkIsolationAgent, creation DurableOperationStore) (ManagedNetworkIsolationPlan, error) {
	unlock, err := creation.Lock()
	if err != nil {
		return ManagedNetworkIsolationPlan{}, err
	}
	defer unlock()
	plan, _, err := reviewManagedNetworkIsolationLocked(ctx, original, agent, creation)
	return plan, err
}

func reviewManagedNetworkIsolationLocked(ctx context.Context, original ManagedNetworkPlan, agent ManagedNetworkIsolationAgent, creation DurableOperationStore) (ManagedNetworkIsolationPlan, string, error) {
	if original.NetworkName != "oikela0" || original.HostName == "" || original.MachineID == "" ||
		original.ServerName != original.HostName || len(original.ObservationDigest) != 64 ||
		!reflect.DeepEqual(original.Steps, managedNetworkSteps()) ||
		!reflect.DeepEqual(original.Config, map[string]string{
			"ipv4.address": "auto", "ipv4.dhcp": "true", "ipv4.nat": "false", "ipv6.address": "none",
		}) {
		return ManagedNetworkIsolationPlan{}, "", fmt.Errorf("the original reviewed Oikela network plan is required")
	}
	if _, err := hex.DecodeString(original.ObservationDigest); err != nil {
		return ManagedNetworkIsolationPlan{}, "", fmt.Errorf("the original network digest is invalid")
	}
	binding, err := managedNetworkPlanBinding(original)
	if err != nil {
		return ManagedNetworkIsolationPlan{}, "", err
	}
	record, err := creation.Load()
	if err != nil || record.Digest != binding || record.Phase != "done" || record.Allocation == "" {
		return ManagedNetworkIsolationPlan{}, "", fmt.Errorf("the completed Oikela bridge operation is required")
	}
	allocation, routing, err := verifiedIsolationRead(ctx, original, agent)
	if err != nil || allocation != record.Allocation {
		return ManagedNetworkIsolationPlan{}, "", fmt.Errorf("the approved bridge or allocation changed")
	}
	data, err := json.Marshal(struct{ Creation, Allocation, Policy string }{binding, allocation, "ipv4.routing=false"})
	if err != nil {
		return ManagedNetworkIsolationPlan{}, "", err
	}
	sum := sha256.Sum256(data)
	return ManagedNetworkIsolationPlan{Network: original, Allocation: allocation, Digest: hex.EncodeToString(sum[:]), Steps: managedIsolationSteps()}, routing, nil
}

// verifiedIsolationRead checks all bridge and upstream evidence, including
// routing policy, on one network state readback for each decision.
func verifiedIsolationRead(ctx context.Context, original ManagedNetworkPlan, agent ManagedNetworkIsolationAgent) (string, string, error) {
	observation, err := agent.Observe(ctx)
	if err != nil || !managedNetworkBaseMatches(observation, original) || !managedNetworkExists(observation, original.NetworkName) {
		return "", "", fmt.Errorf("bridge or upstream inventory changed")
	}
	state, err := agent.Readback(ctx, original)
	if err != nil {
		return "", "", fmt.Errorf("bridge readback failed: %w", err)
	}
	allocation, err := verifyManagedNetworkState(observation, original, state)
	if err != nil {
		return "", "", err
	}
	routing := state.Config["ipv4.routing"]
	if routing != "" && routing != "true" && routing != "false" {
		return "", "", fmt.Errorf("bridge routing policy is unknown")
	}
	return allocation, routing, nil
}

// ApplyManagedNetworkIsolation records intent before modifying only the
// original Oikela bridge. A lost response can be completed by readback.
func ApplyManagedNetworkIsolation(ctx context.Context, plan ManagedNetworkIsolationPlan, approval string, agent ManagedNetworkIsolationAgent, creation, isolation DurableOperationStore) error {
	if approval == "" || approval != plan.Digest || len(approval) != 64 || !reflect.DeepEqual(plan.Steps, managedIsolationSteps()) {
		return fmt.Errorf("exact reviewed network isolation approval is required")
	}
	if _, err := hex.DecodeString(plan.Digest); err != nil {
		return fmt.Errorf("network isolation digest is invalid")
	}
	// A missing creation journal must not be created as a side effect of
	// Lock. Apart from lacking proof, it could alias the isolation path after
	// the first lock creates the directory and deadlock on the second.
	if original, ok := creation.(*FileDurableOperationStore); ok {
		info, err := os.Lstat(original.Dir)
		if err != nil || !info.IsDir() {
			return fmt.Errorf("the existing network creation operation directory is required")
		}
	}
	if same, err := sameOperationDirectory(creation, isolation); err != nil {
		return err
	} else if same {
		return fmt.Errorf("network creation and isolation require distinct operation directories")
	}
	unlockCreation, err := creation.Lock()
	if err != nil {
		return err
	}
	defer unlockCreation()
	unlockIsolation, err := isolation.Lock()
	if err != nil {
		return err
	}
	defer unlockIsolation()
	refreshed, routing, err := reviewManagedNetworkIsolationLocked(ctx, plan.Network, agent, creation)
	if err != nil || !reflect.DeepEqual(refreshed, plan) {
		return fmt.Errorf("network isolation target changed; review again")
	}
	record, loadErr := isolation.Load()
	if loadErr != nil && !errors.Is(loadErr, os.ErrNotExist) {
		return loadErr
	}
	if loadErr == nil && (record.Digest != plan.Digest || (record.Phase != "applying" && record.Phase != "done")) {
		return fmt.Errorf("another or uncertain network isolation operation is recorded")
	}
	if loadErr == nil && ((record.Phase == "applying" && record.Allocation != "") ||
		(record.Phase == "done" && record.Allocation != plan.Allocation)) {
		return fmt.Errorf("network isolation record has an unexpected allocation")
	}
	if routing == "false" {
		if errors.Is(loadErr, os.ErrNotExist) {
			return fmt.Errorf("unjournaled isolation policy cannot be adopted")
		}
		if record.Phase == "done" {
			return nil
		}
		return isolation.Save(DurableOperationRecord{Digest: plan.Digest, Phase: "done", Allocation: plan.Allocation})
	}
	if record.Phase == "done" && loadErr == nil {
		return fmt.Errorf("completed isolation policy is missing")
	}
	if routing != "" && routing != "true" {
		return fmt.Errorf("bridge routing policy changed")
	}
	if errors.Is(loadErr, os.ErrNotExist) {
		if err := isolation.Save(DurableOperationRecord{Digest: plan.Digest, Phase: "applying"}); err != nil {
			return err
		}
	}
	if err := agent.DisableRouting(ctx, plan); err != nil {
		return fmt.Errorf("network isolation stopped; reconcile the same reviewed operation: %w", err)
	}
	refreshed, routing, err = reviewManagedNetworkIsolationLocked(ctx, plan.Network, agent, creation)
	if err != nil || !reflect.DeepEqual(refreshed, plan) {
		return fmt.Errorf("isolated bridge or upstream could not be verified")
	}
	if routing != "false" {
		return fmt.Errorf("bridge routing policy could not be verified")
	}
	return isolation.Save(DurableOperationRecord{Digest: plan.Digest, Phase: "done", Allocation: plan.Allocation})
}

func sameOperationDirectory(first, second DurableOperationStore) (bool, error) {
	a, okA := first.(*FileDurableOperationStore)
	b, okB := second.(*FileDurableOperationStore)
	if !okA || !okB {
		return false, nil
	}
	aPath, err := filepath.Abs(a.Dir)
	if err != nil {
		return false, err
	}
	bPath, err := filepath.Abs(b.Dir)
	if err != nil {
		return false, err
	}
	if filepath.Clean(aPath) == filepath.Clean(bPath) {
		return true, nil
	}
	aInfo, aErr := os.Stat(aPath)
	bInfo, bErr := os.Stat(bPath)
	if aErr == nil && bErr == nil {
		return os.SameFile(aInfo, bInfo), nil
	}
	if aErr != nil && !os.IsNotExist(aErr) {
		return false, aErr
	}
	if bErr != nil && !os.IsNotExist(bErr) {
		return false, bErr
	}
	return false, nil
}
