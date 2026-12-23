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
	return reviewManagedNetworkIsolationLocked(ctx, original, agent, creation)
}

func reviewManagedNetworkIsolationLocked(ctx context.Context, original ManagedNetworkPlan, agent ManagedNetworkIsolationAgent, creation DurableOperationStore) (ManagedNetworkIsolationPlan, error) {
	if original.NetworkName != "oikela0" || original.HostName == "" || original.MachineID == "" ||
		original.ServerName != original.HostName || len(original.ObservationDigest) != 64 ||
		!reflect.DeepEqual(original.Steps, managedNetworkSteps()) ||
		!reflect.DeepEqual(original.Config, map[string]string{
			"ipv4.address": "auto", "ipv4.dhcp": "true", "ipv4.nat": "false", "ipv6.address": "none",
		}) {
		return ManagedNetworkIsolationPlan{}, fmt.Errorf("the original reviewed Oikela network plan is required")
	}
	if _, err := hex.DecodeString(original.ObservationDigest); err != nil {
		return ManagedNetworkIsolationPlan{}, fmt.Errorf("the original network digest is invalid")
	}
	binding, err := managedNetworkPlanBinding(original)
	if err != nil {
		return ManagedNetworkIsolationPlan{}, err
	}
	record, err := creation.Load()
	if err != nil || record.Digest != binding || record.Phase != "done" || record.Allocation == "" {
		return ManagedNetworkIsolationPlan{}, fmt.Errorf("the completed Oikela bridge operation is required")
	}
	observation, err := agent.Observe(ctx)
	if err != nil || !managedNetworkBaseMatches(observation, original) || !managedNetworkExists(observation, original.NetworkName) {
		return ManagedNetworkIsolationPlan{}, fmt.Errorf("bridge or upstream inventory changed")
	}
	allocation, err := verifyManagedNetwork(ctx, observation, original, agent)
	if err != nil || allocation != record.Allocation {
		return ManagedNetworkIsolationPlan{}, fmt.Errorf("the approved bridge allocation changed")
	}
	state, err := agent.Readback(ctx, original)
	if err != nil || (state.Config["ipv4.routing"] != "" && state.Config["ipv4.routing"] != "true" && state.Config["ipv4.routing"] != "false") {
		return ManagedNetworkIsolationPlan{}, fmt.Errorf("bridge routing policy is unknown")
	}
	data, err := json.Marshal(struct{ Creation, Allocation, Policy string }{binding, allocation, "ipv4.routing=false"})
	if err != nil {
		return ManagedNetworkIsolationPlan{}, err
	}
	sum := sha256.Sum256(data)
	return ManagedNetworkIsolationPlan{Network: original, Allocation: allocation, Digest: hex.EncodeToString(sum[:]), Steps: managedIsolationSteps()}, nil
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
	refreshed, err := reviewManagedNetworkIsolationLocked(ctx, plan.Network, agent, creation)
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
	state, err := agent.Readback(ctx, plan.Network)
	if err != nil {
		return err
	}
	if state.Config["ipv4.routing"] == "false" {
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
	if state.Config["ipv4.routing"] != "" && state.Config["ipv4.routing"] != "true" {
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
	refreshed, err = reviewManagedNetworkIsolationLocked(ctx, plan.Network, agent, creation)
	if err != nil || !reflect.DeepEqual(refreshed, plan) {
		return fmt.Errorf("isolated bridge or upstream could not be verified")
	}
	state, err = agent.Readback(ctx, plan.Network)
	if err != nil || state.Config["ipv4.routing"] != "false" {
		return fmt.Errorf("bridge routing policy could not be verified")
	}
	return isolation.Save(DurableOperationRecord{Digest: plan.Digest, Phase: "done", Allocation: plan.Allocation})
}
