package managedhome

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

type fakeIsolationAgent struct {
	*fakeManagedNetworkAgent
	updates               int
	failBefore, failAfter bool
}

func (a *fakeIsolationAgent) DisableRouting(_ context.Context, _ ManagedNetworkIsolationPlan) error {
	a.updates++
	if a.failBefore {
		return errors.New("no effect")
	}
	a.state.Config["ipv4.routing"] = "false"
	for i := range a.observation.Networks {
		if a.observation.Networks[i].Name == "oikela0" {
			a.observation.Networks[i].Config["ipv4.routing"] = "false"
		}
	}
	if a.failAfter {
		return errors.New("lost response")
	}
	return nil
}

func isolationFixture(t *testing.T) (ManagedNetworkIsolationPlan, *fakeIsolationAgent, *fakeMirrorStore, *fakeMirrorStore) {
	t.Helper()
	network, original, creation := managedNetworkApplyFixture(t)
	if err := ApplyManagedNetworkPlan(context.Background(), network, network.ObservationDigest, original, creation); err != nil {
		t.Fatal(err)
	}
	agent := &fakeIsolationAgent{fakeManagedNetworkAgent: original}
	plan, err := ReviewManagedNetworkIsolation(context.Background(), network, agent, creation)
	if err != nil {
		t.Fatal(err)
	}
	return plan, agent, creation, &fakeMirrorStore{}
}

func TestManagedNetworkIsolationAndReplay(t *testing.T) {
	plan, agent, creation, isolation := isolationFixture(t)
	if err := ApplyManagedNetworkIsolation(context.Background(), plan, plan.Digest, agent, creation, isolation); err != nil {
		t.Fatal(err)
	}
	if agent.updates != 1 || isolation.record.Phase != "done" || isolation.record.Allocation != plan.Allocation || isolation.saves != 2 || creation.saves != 2 {
		t.Fatal("isolation did not preserve the creation journal and save verified policy")
	}
	if err := ApplyManagedNetworkIsolation(context.Background(), plan, plan.Digest, agent, creation, isolation); err != nil {
		t.Fatal(err)
	}
	if agent.updates != 1 || isolation.saves != 2 {
		t.Fatal("completed replay changed the policy")
	}
	agent.state.Config["ipv4.routing"] = "true"
	if err := ApplyManagedNetworkIsolation(context.Background(), plan, plan.Digest, agent, creation, isolation); err == nil || agent.updates != 1 || isolation.saves != 2 {
		t.Fatal("missing completed policy passed replay")
	}
}

func TestManagedNetworkIsolationRequiresOriginalAndExactApproval(t *testing.T) {
	plan, agent, creation, isolation := isolationFixture(t)
	if err := ApplyManagedNetworkIsolation(context.Background(), plan, "wrong", agent, creation, isolation); err == nil || isolation.saves != 0 {
		t.Fatal("wrong approval reached the journal")
	}
	creation.record.Digest = "different"
	if _, err := ReviewManagedNetworkIsolation(context.Background(), plan.Network, agent, creation); err == nil {
		t.Fatal("unbound bridge was adopted")
	}
	if err := ApplyManagedNetworkIsolation(context.Background(), plan, plan.Digest, agent, creation, isolation); err == nil || isolation.saves != 0 || agent.updates != 0 {
		t.Fatal("changed original record reached the policy")
	}
}

func TestManagedNetworkIsolationRefusesUnexpectedJournalAllocation(t *testing.T) {
	for _, phase := range []string{"applying", "done"} {
		t.Run(phase, func(t *testing.T) {
			plan, agent, creation, isolation := isolationFixture(t)
			allocation := "unexpected"
			if phase == "applying" {
				allocation = plan.Allocation
			}
			isolation.record = DurableOperationRecord{Digest: plan.Digest, Phase: phase, Allocation: allocation}
			isolation.exists = true
			if err := ApplyManagedNetworkIsolation(context.Background(), plan, plan.Digest, agent, creation, isolation); err == nil || agent.updates != 0 || isolation.saves != 0 {
				t.Fatal("unexpected journal allocation reached the effect")
			}
		})
	}
}

func TestManagedNetworkIsolationStopsBeforeWritingOnChangedHostOrWorkload(t *testing.T) {
	for _, change := range []struct {
		name   string
		modify func(*fakeIsolationAgent)
	}{
		{"upstream", func(a *fakeIsolationAgent) { a.observation.Routes[0].Gateway = "198.51.100.42" }},
		{"workload", func(a *fakeIsolationAgent) { count := 1; a.observation.InstanceCount = &count }},
		{"allocation", func(a *fakeIsolationAgent) { a.state.Config["ipv4.address"] = "10.231.25.1/24" }},
	} {
		t.Run(change.name, func(t *testing.T) {
			plan, agent, creation, isolation := isolationFixture(t)
			change.modify(agent)
			if err := ApplyManagedNetworkIsolation(context.Background(), plan, plan.Digest, agent, creation, isolation); err == nil || isolation.saves != 0 || agent.updates != 0 {
				t.Fatal("changed target reached the policy journal")
			}
		})
	}
}

func TestManagedNetworkIsolationLostResponseAndUnjournaledPolicy(t *testing.T) {
	plan, agent, creation, isolation := isolationFixture(t)
	agent.failAfter = true
	if err := ApplyManagedNetworkIsolation(context.Background(), plan, plan.Digest, agent, creation, isolation); err == nil || isolation.record.Phase != "applying" || agent.updates != 1 {
		t.Fatal("lost response was not retained")
	}
	agent.failAfter = false
	if err := ApplyManagedNetworkIsolation(context.Background(), plan, plan.Digest, agent, creation, isolation); err != nil || isolation.record.Phase != "done" || agent.updates != 1 {
		t.Fatal("verified lost response did not complete without repeating effect")
	}
	other, agent2, creation2, isolation2 := isolationFixture(t)
	agent2.state.Config["ipv4.routing"] = "false"
	if err := ApplyManagedNetworkIsolation(context.Background(), other, other.Digest, agent2, creation2, isolation2); err == nil || isolation2.saves != 0 {
		t.Fatal("unjournaled policy was adopted")
	}
}

func TestManagedNetworkIsolationFailedUpdateRetainsIntent(t *testing.T) {
	plan, agent, creation, isolation := isolationFixture(t)
	agent.failBefore = true
	if err := ApplyManagedNetworkIsolation(context.Background(), plan, plan.Digest, agent, creation, isolation); err == nil || isolation.record.Phase != "applying" {
		t.Fatal("failed update lost intent")
	}
	agent.failBefore = false
	if err := ApplyManagedNetworkIsolation(context.Background(), plan, plan.Digest, agent, creation, isolation); err != nil || agent.updates != 2 || isolation.record.Phase != "done" {
		t.Fatal("safe retry failed")
	}
}

func TestManagedNetworkIsolationReadsLockedFileJournal(t *testing.T) {
	network, agent, _ := managedNetworkApplyFixture(t)
	creation := &FileDurableOperationStore{Dir: filepath.Join(t.TempDir(), "private-journal")}
	if err := ApplyManagedNetworkPlan(context.Background(), network, network.ObservationDigest, agent, creation); err != nil {
		t.Fatal(err)
	}
	policy, err := ReviewManagedNetworkIsolation(context.Background(), network, &fakeIsolationAgent{fakeManagedNetworkAgent: agent}, creation)
	if err != nil || policy.Allocation == "" {
		t.Fatalf("completed private file journal could not be reviewed: %v", err)
	}
}
