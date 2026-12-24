package managedhome

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func completedIsolationFixture(t *testing.T) (ManagedNetworkIsolationPlan, *fakeIsolationAgent, *fakeMirrorStore, *fakeMirrorStore) {
	t.Helper()
	plan, agent, creation, isolation := isolationFixture(t)
	if err := ApplyManagedNetworkIsolation(context.Background(), plan, plan.Digest, agent, creation, isolation); err != nil {
		t.Fatal(err)
	}
	return plan, agent, creation, isolation
}

func TestCompletedNetworkStatusIsReadOnly(t *testing.T) {
	plan, agent, creation, isolation := completedIsolationFixture(t)
	updates, creates, creationSaves, isolationSaves := agent.updates, agent.creates, creation.saves, isolation.saves
	status, err := ObserveCompletedManagedNetworkIsolation(context.Background(), plan, agent, creation, isolation)
	if err != nil || !status.Completed || status.MachineID != plan.Network.MachineID ||
		status.HostName != plan.Network.HostName || status.NetworkName != plan.Network.NetworkName ||
		agent.updates != updates || agent.creates != creates || creation.saves != creationSaves || isolation.saves != isolationSaves {
		t.Fatalf("completed isolated network was not a read-only status: %+v, %v", status, err)
	}
}

func TestCompletedNetworkStatusRefusesUncertainRecordsOrState(t *testing.T) {
	for _, change := range []struct {
		name string
		edit func(*ManagedNetworkIsolationPlan, *fakeIsolationAgent, *fakeMirrorStore, *fakeMirrorStore)
	}{
		{"missing creation record", func(_ *ManagedNetworkIsolationPlan, _ *fakeIsolationAgent, c, _ *fakeMirrorStore) { c.exists = false }},
		{"incomplete creation", func(_ *ManagedNetworkIsolationPlan, _ *fakeIsolationAgent, c, _ *fakeMirrorStore) {
			c.record.Phase = "applying"
		}},
		{"changed creation", func(_ *ManagedNetworkIsolationPlan, _ *fakeIsolationAgent, c, _ *fakeMirrorStore) {
			c.record.Digest = "other"
		}},
		{"missing isolation record", func(_ *ManagedNetworkIsolationPlan, _ *fakeIsolationAgent, _, i *fakeMirrorStore) { i.exists = false }},
		{"incomplete isolation", func(_ *ManagedNetworkIsolationPlan, _ *fakeIsolationAgent, _, i *fakeMirrorStore) {
			i.record.Phase = "applying"
		}},
		{"other isolation allocation", func(_ *ManagedNetworkIsolationPlan, _ *fakeIsolationAgent, _, i *fakeMirrorStore) {
			i.record.Allocation = "other"
		}},
		{"routing reenabled", func(_ *ManagedNetworkIsolationPlan, a *fakeIsolationAgent, _, _ *fakeMirrorStore) {
			a.state.Config["ipv4.routing"] = "true"
		}},
		{"upstream changed", func(_ *ManagedNetworkIsolationPlan, a *fakeIsolationAgent, _, _ *fakeMirrorStore) {
			a.observation.Routes[0].Gateway = "198.51.100.42"
		}},
		{"workload attached", func(_ *ManagedNetworkIsolationPlan, a *fakeIsolationAgent, _, _ *fakeMirrorStore) {
			count := 1
			a.observation.InstanceCount = &count
		}},
		{"address renumbered", func(_ *ManagedNetworkIsolationPlan, a *fakeIsolationAgent, _, _ *fakeMirrorStore) {
			a.state.Config["ipv4.address"] = "10.231.25.1/24"
		}},
	} {
		t.Run(change.name, func(t *testing.T) {
			plan, agent, creation, isolation := completedIsolationFixture(t)
			change.edit(&plan, agent, creation, isolation)
			updates, creates, creationSaves, isolationSaves := agent.updates, agent.creates, creation.saves, isolation.saves
			status, err := ObserveCompletedManagedNetworkIsolation(context.Background(), plan, agent, creation, isolation)
			if err == nil || status.Completed || agent.updates != updates || agent.creates != creates ||
				creation.saves != creationSaves || isolation.saves != isolationSaves {
				t.Fatalf("uncertain network was accepted or had an effect: %+v, %v", status, err)
			}
		})
	}
}

func TestCompletedNetworkStatusNeedsExistingFileRecords(t *testing.T) {
	network, base, _ := managedNetworkApplyFixture(t)
	creation := &FileDurableOperationStore{Dir: filepath.Join(t.TempDir(), "creation")}
	if err := ApplyManagedNetworkPlan(context.Background(), network, network.ObservationDigest, base, creation); err != nil {
		t.Fatal(err)
	}
	agent := &fakeIsolationAgent{fakeManagedNetworkAgent: base}
	plan, err := ReviewManagedNetworkIsolation(context.Background(), network, agent, creation)
	if err != nil {
		t.Fatal(err)
	}
	isolation := &FileDurableOperationStore{Dir: filepath.Join(t.TempDir(), "isolation")}
	if err := ApplyManagedNetworkIsolation(context.Background(), plan, plan.Digest, agent, creation, isolation); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(isolation.Dir, "operation.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	status, err := observeCompletedNetworkWithVerifiedOwner(context.Background(), plan, agent,
		&FileDurableOperationStore{Dir: creation.Dir}, &FileDurableOperationStore{Dir: isolation.Dir})
	if err != nil || !status.Completed {
		t.Fatalf("completed file records were not read: %+v, %v", status, err)
	}
	missing := filepath.Join(t.TempDir(), "missing")
	if status, err := observeCompletedNetworkWithVerifiedOwner(context.Background(), plan, agent,
		&FileDurableOperationStore{Dir: creation.Dir}, &FileDurableOperationStore{Dir: missing}); err == nil || status.Completed {
		t.Fatalf("missing isolation record was accepted: %+v, %v", status, err)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("status created a missing journal")
	}
	if status, err := observeCompletedNetworkWithVerifiedOwner(context.Background(), plan, agent,
		&FileDurableOperationStore{Dir: creation.Dir}, &FileDurableOperationStore{Dir: creation.Dir}); err == nil || status.Completed {
		t.Fatalf("same journal path was accepted: %+v, %v", status, err)
	}
	if os.Geteuid() != 0 {
		if status, err := ObserveCompletedManagedNetworkIsolation(context.Background(), plan, agent, creation, isolation); err == nil || status.Completed {
			t.Fatalf("unprivileged file-backed status was accepted: %+v, %v", status, err)
		}
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(before) {
		t.Fatal("network status changed the private record")
	}
}
