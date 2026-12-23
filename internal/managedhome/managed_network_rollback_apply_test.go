package managedhome

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type fakeRollbackApplyAgent struct {
	*fakeRollbackAgent
	deletes                     int
	failBefore, failAfter       bool
	residualLink, residualRoute bool
}

func (a *fakeRollbackApplyAgent) Delete(ctx context.Context, plan ManagedNetworkRollbackPlan) error {
	if err := verifiedRollbackTarget(ctx, plan.Network, plan.Allocation, a); err != nil {
		return err
	}
	a.deletes++
	if a.failBefore {
		return errors.New("no effect")
	}
	var networks []ManagedIncusNetwork
	for _, network := range a.observation.Networks {
		if network.Name != plan.Network.NetworkName {
			networks = append(networks, network)
		}
	}
	a.observation.Networks = networks
	var links []ManagedHostLink
	for _, link := range a.observation.Links {
		if link.Name != plan.Network.NetworkName || a.residualLink {
			links = append(links, link)
		}
	}
	a.observation.Links = links
	var routes []ManagedHostRoute
	for _, route := range a.observation.Routes {
		if route.Device != plan.Network.NetworkName || a.residualRoute {
			routes = append(routes, route)
		}
	}
	a.observation.Routes = routes
	if a.failAfter {
		return errors.New("lost response")
	}
	return nil
}

func rollbackApplyFixture(t *testing.T) (ManagedNetworkRollbackPlan, *fakeRollbackApplyAgent, *fakeMirrorStore, *fakeMirrorStore, *fakeMirrorStore) {
	t.Helper()
	policy, agent, creation, isolation := rollbackFixture(t)
	plan, err := ReviewManagedNetworkRollback(context.Background(), policy.Network, agent, creation, isolation)
	if err != nil {
		t.Fatal(err)
	}
	return plan, &fakeRollbackApplyAgent{fakeRollbackAgent: agent}, creation, isolation, &fakeMirrorStore{}
}

func TestNetworkRollbackApplyAndReplay(t *testing.T) {
	plan, agent, creation, isolation, rollback := rollbackApplyFixture(t)
	if err := ApplyManagedNetworkRollback(context.Background(), plan, plan.Digest, agent, creation, isolation, rollback); err != nil {
		t.Fatal(err)
	}
	if agent.deletes != 1 || rollback.record.Phase != "done" || rollback.record.Allocation != plan.Allocation || rollback.saves != 2 || creation.saves != 2 || isolation.saves != 2 {
		t.Fatal("rollback did not save and verify exact removal while retaining origins")
	}
	if err := ApplyManagedNetworkRollback(context.Background(), plan, plan.Digest, agent, creation, isolation, rollback); err != nil {
		t.Fatal(err)
	}
	if agent.deletes != 1 || rollback.saves != 2 {
		t.Fatal("completed replay repeated deletion")
	}
}

func TestNetworkRollbackLostResponseAndSafeRetry(t *testing.T) {
	plan, agent, creation, isolation, rollback := rollbackApplyFixture(t)
	agent.failAfter = true
	if err := ApplyManagedNetworkRollback(context.Background(), plan, plan.Digest, agent, creation, isolation, rollback); err == nil || rollback.record.Phase != "applying" || agent.deletes != 1 {
		t.Fatal("lost delete response was not retained")
	}
	agent.failAfter = false
	if err := ApplyManagedNetworkRollback(context.Background(), plan, plan.Digest, agent, creation, isolation, rollback); err != nil || rollback.record.Phase != "done" || agent.deletes != 1 {
		t.Fatal("missing bridge was not reconciled without another delete")
	}
}

func TestNetworkRollbackFailedDeleteRetriesOnlySameUnusedTarget(t *testing.T) {
	plan, agent, creation, isolation, rollback := rollbackApplyFixture(t)
	agent.failBefore = true
	if err := ApplyManagedNetworkRollback(context.Background(), plan, plan.Digest, agent, creation, isolation, rollback); err == nil || rollback.record.Phase != "applying" {
		t.Fatal("failed delete lost intent")
	}
	agent.failBefore = false
	agent.leases = 1
	if err := ApplyManagedNetworkRollback(context.Background(), plan, plan.Digest, agent, creation, isolation, rollback); err == nil || agent.deletes != 1 {
		t.Fatal("active lease reached retry deletion")
	}
	agent.leases = 0
	if err := ApplyManagedNetworkRollback(context.Background(), plan, plan.Digest, agent, creation, isolation, rollback); err != nil || rollback.record.Phase != "done" || agent.deletes != 2 {
		t.Fatal("safe retry did not finish")
	}
}

func TestNetworkRollbackRefusesUnjournaledMissingBridgeAndBadEvidence(t *testing.T) {
	plan, agent, creation, isolation, rollback := rollbackApplyFixture(t)
	if err := ApplyManagedNetworkRollback(context.Background(), plan, "wrong", agent, creation, isolation, rollback); err == nil || rollback.saves != 0 || agent.deletes != 0 {
		t.Fatal("wrong approval reached rollback")
	}
	if err := agent.Delete(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
	if err := ApplyManagedNetworkRollback(context.Background(), plan, plan.Digest, agent, creation, isolation, rollback); err == nil || rollback.saves != 0 {
		t.Fatal("unjournaled removal was adopted")
	}
	plan, agent, creation, isolation, rollback = rollbackApplyFixture(t)
	creation.record.Digest = "changed"
	if err := ApplyManagedNetworkRollback(context.Background(), plan, plan.Digest, agent, creation, isolation, rollback); err == nil || rollback.saves != 0 || agent.deletes != 0 {
		t.Fatal("changed origin reached rollback")
	}
	plan, agent, creation, isolation, rollback = rollbackApplyFixture(t)
	isolation.record.Phase = "applying"
	if err := ApplyManagedNetworkRollback(context.Background(), plan, plan.Digest, agent, creation, isolation, rollback); err == nil || rollback.saves != 0 || agent.deletes != 0 {
		t.Fatal("uncertain isolation reached rollback")
	}
}

func TestNetworkRollbackApplyFileJournalsAndPathAliases(t *testing.T) {
	network, original, _ := managedNetworkApplyFixture(t)
	root := t.TempDir()
	creation := &FileDurableOperationStore{Dir: filepath.Join(root, "creation")}
	isolation := &FileDurableOperationStore{Dir: filepath.Join(root, "isolation")}
	rollback := &FileDurableOperationStore{Dir: filepath.Join(root, "rollback")}
	if err := ApplyManagedNetworkPlan(context.Background(), network, network.ObservationDigest, original, creation); err != nil {
		t.Fatal(err)
	}
	policyAgent := &fakeIsolationAgent{fakeManagedNetworkAgent: original}
	policy, err := ReviewManagedNetworkIsolation(context.Background(), network, policyAgent, creation)
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyManagedNetworkIsolation(context.Background(), policy, policy.Digest, policyAgent, creation, isolation); err != nil {
		t.Fatal(err)
	}
	uses := []string{}
	policyAgent.state.Project, policyAgent.state.UsedBy = "default", &uses
	agent := &fakeRollbackApplyAgent{fakeRollbackAgent: &fakeRollbackAgent{fakeIsolationAgent: policyAgent}}
	plan, err := ReviewManagedNetworkRollback(context.Background(), network, agent, creation, isolation)
	if err != nil {
		t.Fatal(err)
	}
	originalRecord := filepath.Join(isolation.Dir, "operation.json")
	heldRecord := filepath.Join(isolation.Dir, "operation.held")
	if err := os.Rename(originalRecord, heldRecord); err != nil {
		t.Fatal(err)
	}
	if err := ApplyManagedNetworkRollback(context.Background(), plan, plan.Digest, agent, creation, isolation, rollback); err == nil {
		t.Fatal("missing origin record was accepted")
	}
	if _, err := os.Stat(rollback.Dir); !os.IsNotExist(err) {
		t.Fatal("invalid origin created rollback journal directory")
	}
	if err := os.Rename(heldRecord, originalRecord); err != nil {
		t.Fatal(err)
	}
	alias := &FileDurableOperationStore{Dir: filepath.Join(root, "creation", ".")}
	if err := ApplyManagedNetworkRollback(context.Background(), plan, plan.Digest, agent, creation, isolation, alias); err == nil {
		t.Fatal("journal alias was accepted")
	}
	if err := ApplyManagedNetworkRollback(context.Background(), plan, plan.Digest, agent, creation, isolation, rollback); err != nil {
		t.Fatal(err)
	}
	if err := ApplyManagedNetworkRollback(context.Background(), plan, plan.Digest, agent, creation, isolation, rollback); err != nil || agent.deletes != 1 {
		t.Fatal("file-journal replay failed")
	}
	if _, err := os.Stat(filepath.Join(rollback.Dir, "operation.json")); err != nil {
		t.Fatal(err)
	}
}

func TestNetworkRollbackRefusesResidualHostStateOnEveryCompletionPath(t *testing.T) {
	for _, residue := range []string{"link", "route"} {
		for _, path := range []string{"after_delete", "lost_response", "done_replay"} {
			t.Run(residue+"/"+path, func(t *testing.T) {
				plan, agent, creation, isolation, rollback := rollbackApplyFixture(t)
				if path == "done_replay" {
					var savedLink ManagedHostLink
					var savedRoute ManagedHostRoute
					for _, link := range agent.observation.Links {
						if link.Name == plan.Network.NetworkName {
							savedLink = link
						}
					}
					for _, route := range agent.observation.Routes {
						if route.Device == plan.Network.NetworkName {
							savedRoute = route
						}
					}
					if err := ApplyManagedNetworkRollback(context.Background(), plan, plan.Digest, agent, creation, isolation, rollback); err != nil {
						t.Fatal(err)
					}
					if residue == "link" {
						agent.observation.Links = append(agent.observation.Links, savedLink)
					} else {
						agent.observation.Routes = append(agent.observation.Routes, savedRoute)
					}
					if err := ApplyManagedNetworkRollback(context.Background(), plan, plan.Digest, agent, creation, isolation, rollback); err == nil || rollback.record.Phase != "done" || agent.deletes != 1 {
						t.Fatal("completed replay accepted residual host state")
					}
					return
				}
				agent.residualLink = residue == "link"
				agent.residualRoute = residue == "route"
				agent.failAfter = path == "lost_response"
				if err := ApplyManagedNetworkRollback(context.Background(), plan, plan.Digest, agent, creation, isolation, rollback); err == nil || rollback.record.Phase != "applying" || agent.deletes != 1 {
					t.Fatal("partial removal was marked done")
				}
				if path == "lost_response" {
					agent.failAfter = false
					if err := ApplyManagedNetworkRollback(context.Background(), plan, plan.Digest, agent, creation, isolation, rollback); err == nil || rollback.record.Phase != "applying" || agent.deletes != 1 {
						t.Fatal("lost-response retry accepted residual host state")
					}
				}
			})
		}
	}
}
