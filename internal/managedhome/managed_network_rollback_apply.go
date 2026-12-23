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

// ApplyManagedNetworkRollback records exact intent before removing only the
// original owned bridge. An uncertain delete is resolved by host readback on
// the same operation; creation and isolation records remain intact.
func ApplyManagedNetworkRollback(ctx context.Context, plan ManagedNetworkRollbackPlan, approval string, agent ManagedNetworkRollbackApplyAgent, creation, isolation, rollback DurableOperationStore) error {
	if approval == "" || approval != plan.Digest || len(approval) != 64 || !reflect.DeepEqual(plan.Steps, rollbackSteps()) {
		return fmt.Errorf("exact reviewed network rollback approval is required")
	}
	if _, err := hex.DecodeString(plan.Digest); err != nil {
		return fmt.Errorf("network rollback digest is invalid")
	}
	if err := requireRollbackOrigins(creation, isolation); err != nil {
		return err
	}
	for _, origin := range []DurableOperationStore{creation, isolation} {
		if same, err := sameOperationDirectory(origin, rollback); err != nil || same {
			return fmt.Errorf("network rollback requires a separate operation directory")
		}
	}
	unlockCreation, err := lockNetworkReviewStore(creation)
	if err != nil {
		return err
	}
	defer unlockCreation()
	unlockIsolation, err := lockNetworkReviewStore(isolation)
	if err != nil {
		return err
	}
	defer unlockIsolation()
	if err := validateRollbackRecords(plan, creation, isolation); err != nil {
		return err
	}
	unlockRollback, err := rollback.Lock()
	if err != nil {
		return err
	}
	defer unlockRollback()
	record, loadErr := rollback.Load()
	if loadErr != nil && !errors.Is(loadErr, os.ErrNotExist) {
		return loadErr
	}
	if loadErr == nil && (record.Digest != plan.Digest || record.Allocation != plan.Allocation ||
		(record.Phase != "applying" && record.Phase != "done")) {
		return fmt.Errorf("another or uncertain network rollback operation is recorded")
	}
	observation, err := agent.Observe(ctx)
	if err != nil || !managedNetworkBaseMatches(observation, plan.Network) {
		return fmt.Errorf("compute host or upstream changed during network rollback")
	}
	if !managedNetworkExists(observation, plan.Network.NetworkName) {
		if !verifiedRollbackAbsence(observation, plan.Network) {
			return fmt.Errorf("removed bridge has a residual host link or route")
		}
		if loadErr != nil {
			return fmt.Errorf("an unjournaled missing bridge cannot be adopted")
		}
		if record.Phase == "done" {
			return nil
		}
		return rollback.Save(DurableOperationRecord{Digest: plan.Digest, Phase: "done", Allocation: plan.Allocation})
	}
	if loadErr == nil && record.Phase == "done" {
		return fmt.Errorf("completed rollback conflicts with a present bridge")
	}
	refreshed, err := reviewManagedNetworkRollbackLocked(ctx, plan.Network, agent, creation, isolation)
	if err != nil || !reflect.DeepEqual(refreshed, plan) {
		return fmt.Errorf("network rollback target changed; review again")
	}
	if errors.Is(loadErr, os.ErrNotExist) {
		if err := rollback.Save(DurableOperationRecord{Digest: plan.Digest, Phase: "applying", Allocation: plan.Allocation}); err != nil {
			return err
		}
	}
	if err := agent.Delete(ctx, plan); err != nil {
		return fmt.Errorf("network removal stopped; reconcile the same reviewed operation: %w", err)
	}
	observation, err = agent.Observe(ctx)
	if err != nil || !verifiedRollbackAbsence(observation, plan.Network) {
		return fmt.Errorf("removed bridge or unchanged upstream could not be verified")
	}
	return rollback.Save(DurableOperationRecord{Digest: plan.Digest, Phase: "done", Allocation: plan.Allocation})
}

func verifiedRollbackAbsence(observation ManagedNetworkObservation, original ManagedNetworkPlan) bool {
	if !managedNetworkBaseMatches(observation, original) || managedNetworkExists(observation, original.NetworkName) {
		return false
	}
	for _, link := range observation.Links {
		if link.Name == original.NetworkName {
			return false
		}
	}
	for _, route := range observation.Routes {
		if route.Device == original.NetworkName {
			return false
		}
	}
	return true
}

func validateRollbackRecords(plan ManagedNetworkRollbackPlan, creation, isolation DurableOperationStore) error {
	if plan.Network.NetworkName != "oikela0" || plan.Network.HostName == "" || plan.Network.MachineID == "" ||
		plan.Network.ServerName != plan.Network.HostName || plan.Allocation == "" ||
		!reflect.DeepEqual(plan.Steps, rollbackSteps()) {
		return fmt.Errorf("a reviewed Oikela rollback plan is required")
	}
	binding, err := managedNetworkPlanBinding(plan.Network)
	if err != nil {
		return err
	}
	created, err := creation.Load()
	if err != nil || created.Digest != binding || created.Phase != "done" || created.Allocation != plan.Allocation {
		return fmt.Errorf("completed original bridge operation is required")
	}
	policyData, err := json.Marshal(struct{ Creation, Allocation, Policy string }{binding, plan.Allocation, "ipv4.routing=false"})
	if err != nil {
		return err
	}
	policySum := sha256.Sum256(policyData)
	if plan.IsolationDigest != hex.EncodeToString(policySum[:]) {
		return fmt.Errorf("completed isolation binding changed")
	}
	isolated, err := isolation.Load()
	if err != nil || isolated.Digest != plan.IsolationDigest || isolated.Phase != "done" || isolated.Allocation != plan.Allocation {
		return fmt.Errorf("completed isolation operation is required")
	}
	material, err := json.Marshal(struct{ Creation, Isolation, Allocation string }{binding, plan.IsolationDigest, plan.Allocation})
	if err != nil {
		return err
	}
	sum := sha256.Sum256(material)
	if plan.Digest != hex.EncodeToString(sum[:]) {
		return fmt.Errorf("reviewed rollback plan binding changed")
	}
	return nil
}
