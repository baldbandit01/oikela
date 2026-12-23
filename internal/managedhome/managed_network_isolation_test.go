package managedhome

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

type fakeIsolationAgent struct {
	*fakeManagedNetworkAgent
	updates               int
	failBefore, failAfter bool
	readbacks             int
	onRead                func(int, *fakeIsolationAgent)
}

func (a *fakeIsolationAgent) Readback(ctx context.Context, plan ManagedNetworkPlan) (ManagedNetworkState, error) {
	a.readbacks++
	if a.onRead != nil {
		a.onRead(a.readbacks, a)
	}
	return a.fakeManagedNetworkAgent.Readback(ctx, plan)
}

func (a *fakeIsolationAgent) DisableRouting(ctx context.Context, plan ManagedNetworkIsolationPlan) error {
	allocation, routing, err := verifiedIsolationRead(ctx, plan.Network, a)
	if err != nil || allocation != plan.Allocation || (routing != "" && routing != "true") {
		return errors.New("native target changed before update")
	}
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

func TestManagedNetworkIsolationRejectsJournalPathAliasBeforeLock(t *testing.T) {
	network, agent, _ := managedNetworkApplyFixture(t)
	creation := &FileDurableOperationStore{Dir: filepath.Join(t.TempDir(), "private-journal")}
	if err := ApplyManagedNetworkPlan(context.Background(), network, network.ObservationDigest, agent, creation); err != nil {
		t.Fatal(err)
	}
	policy, err := ReviewManagedNetworkIsolation(context.Background(), network, &fakeIsolationAgent{fakeManagedNetworkAgent: agent}, creation)
	if err != nil {
		t.Fatal(err)
	}
	alias := &FileDurableOperationStore{Dir: creation.Dir + "/"}
	unlockBefore, err := creation.Lock()
	if err != nil {
		t.Fatal(err)
	}
	before, err := creation.Load()
	unlockBefore()
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyManagedNetworkIsolation(context.Background(), policy, policy.Digest, &fakeIsolationAgent{fakeManagedNetworkAgent: agent}, creation, alias); err == nil {
		t.Fatal("equivalent journal path was not refused")
	}
	unlock, err := creation.Lock()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	record, err := creation.Load()
	if err != nil || !reflect.DeepEqual(record, before) {
		t.Fatal("original record changed after alias refusal")
	}
}

func TestManagedNetworkIsolationMissingAliasedJournalReturnsPromptly(t *testing.T) {
	plan, agent, _, _ := isolationFixture(t)
	root := t.TempDir()
	real := filepath.Join(root, "real")
	if err := os.Mkdir(real, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(real, alias); err != nil {
		t.Fatal(err)
	}
	creationDir := filepath.Join(real, "missing")
	isolationDir := filepath.Join(alias, "missing")
	done := make(chan error, 1)
	go func() {
		done <- ApplyManagedNetworkIsolation(context.Background(), plan, plan.Digest, agent,
			&FileDurableOperationStore{Dir: creationDir}, &FileDurableOperationStore{Dir: isolationDir})
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("missing creation evidence was accepted")
		}
	case <-time.After(time.Second):
		t.Fatal("aliased missing journals waited on a second lock")
	}
	if _, err := os.Lstat(creationDir); !os.IsNotExist(err) || agent.updates != 0 {
		t.Fatal("missing creation directory was created or policy updated")
	}
}

func TestManagedNetworkIsolationDistinctFileJournalsComplete(t *testing.T) {
	network, original, _ := managedNetworkApplyFixture(t)
	root := t.TempDir()
	creation := &FileDurableOperationStore{Dir: filepath.Join(root, "creation")}
	isolation := &FileDurableOperationStore{Dir: filepath.Join(root, "isolation")}
	if err := ApplyManagedNetworkPlan(context.Background(), network, network.ObservationDigest, original, creation); err != nil {
		t.Fatal(err)
	}
	agent := &fakeIsolationAgent{fakeManagedNetworkAgent: original}
	plan, err := ReviewManagedNetworkIsolation(context.Background(), network, agent, creation)
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyManagedNetworkIsolation(context.Background(), plan, plan.Digest, agent, creation, isolation); err != nil {
		t.Fatal(err)
	}
	if agent.updates != 1 {
		t.Fatal("distinct journal did not complete the policy")
	}
}

func TestManagedNetworkIsolationRejectsLastReadDrift(t *testing.T) {
	for _, stage := range []string{"before native update", "after native update", "completed replay"} {
		t.Run(stage, func(t *testing.T) {
			plan, agent, creation, isolation := isolationFixture(t)
			if stage == "completed replay" {
				if err := ApplyManagedNetworkIsolation(context.Background(), plan, plan.Digest, agent, creation, isolation); err != nil {
					t.Fatal(err)
				}
			}
			agent.readbacks = 0
			agent.onRead = func(n int, a *fakeIsolationAgent) {
				if (stage == "before native update" && n == 2) || (stage == "after native update" && n == 3) || (stage == "completed replay" && n == 1) {
					owned := false
					a.state.Managed = &owned
				}
			}
			beforeSaves, beforeUpdates := isolation.saves, agent.updates
			if err := ApplyManagedNetworkIsolation(context.Background(), plan, plan.Digest, agent, creation, isolation); err == nil {
				t.Fatal("last-read ownership drift reported success")
			}
			if stage == "before native update" && (agent.updates != beforeUpdates || isolation.record.Phase != "applying") {
				t.Fatal("pre-effect drift reached update")
			}
			if stage == "after native update" && (agent.updates != beforeUpdates+1 || isolation.record.Phase != "applying") {
				t.Fatal("post-effect drift falsely completed")
			}
			if stage == "completed replay" && (agent.updates != beforeUpdates || isolation.saves != beforeSaves) {
				t.Fatal("replay drift changed policy")
			}
		})
	}
}
