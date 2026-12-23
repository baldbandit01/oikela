package managedhome

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeRollbackAgent struct {
	*fakeIsolationAgent
	leases   int
	leaseErr bool
}

func (a *fakeRollbackAgent) ActiveLeases(context.Context, string) (int, error) {
	if a.leaseErr {
		return 0, os.ErrNotExist
	}
	return a.leases, nil
}

func rollbackFixture(t *testing.T) (ManagedNetworkIsolationPlan, *fakeRollbackAgent, *fakeMirrorStore, *fakeMirrorStore) {
	t.Helper()
	plan, isolationAgent, creation, isolation := isolationFixture(t)
	if err := ApplyManagedNetworkIsolation(context.Background(), plan, plan.Digest, isolationAgent, creation, isolation); err != nil {
		t.Fatal(err)
	}
	uses := []string{}
	isolationAgent.state.Project = "default"
	isolationAgent.state.UsedBy = &uses
	return plan, &fakeRollbackAgent{fakeIsolationAgent: isolationAgent}, creation, isolation
}

func TestNetworkRollbackReviewBindsUnusedIsolatedBridge(t *testing.T) {
	policy, agent, creation, isolation := rollbackFixture(t)
	agent.readbacks = 0
	plan, err := ReviewManagedNetworkRollback(context.Background(), policy.Network, agent, creation, isolation)
	if err != nil || plan.Allocation != policy.Allocation || plan.IsolationDigest != policy.Digest || len(plan.Steps) == 0 || agent.readbacks != 2 {
		t.Fatalf("expected bounded rollback plan: %v", err)
	}
	agent.leases = 1
	if _, err := ReviewManagedNetworkRollback(context.Background(), policy.Network, agent, creation, isolation); err == nil {
		t.Fatal("active DHCP use was accepted")
	}
	agent.leases = 0
	agent.leaseErr = true
	if _, err := ReviewManagedNetworkRollback(context.Background(), policy.Network, agent, creation, isolation); err == nil {
		t.Fatal("missing DHCP evidence was accepted")
	}
}

func TestNetworkRollbackReviewRejectsAmbiguousUseAndRecords(t *testing.T) {
	for _, change := range []struct {
		name  string
		apply func(*fakeRollbackAgent, *fakeMirrorStore, *fakeMirrorStore)
	}{
		{"used_by", func(a *fakeRollbackAgent, _, _ *fakeMirrorStore) {
			uses := []string{"/1.0/instances/home"}
			a.state.UsedBy = &uses
		}},
		{"missing_usage", func(a *fakeRollbackAgent, _, _ *fakeMirrorStore) { a.state.UsedBy = nil }},
		{"project", func(a *fakeRollbackAgent, _, _ *fakeMirrorStore) { a.state.Project = "other" }},
		{"workload", func(a *fakeRollbackAgent, _, _ *fakeMirrorStore) { count := 1; a.observation.InstanceCount = &count }},
		{"route", func(a *fakeRollbackAgent, _, _ *fakeMirrorStore) { a.state.Config["ipv4.routing"] = "true" }},
		{"creation", func(_ *fakeRollbackAgent, c, _ *fakeMirrorStore) { c.record.Digest = "other" }},
		{"isolation", func(_ *fakeRollbackAgent, _, i *fakeMirrorStore) { i.record.Phase = "applying" }},
	} {
		t.Run(change.name, func(t *testing.T) {
			policy, agent, creation, isolation := rollbackFixture(t)
			change.apply(agent, creation, isolation)
			if _, err := ReviewManagedNetworkRollback(context.Background(), policy.Network, agent, creation, isolation); err == nil {
				t.Fatal("ambiguous rollback target was accepted")
			}
		})
	}
}

func TestNetworkRollbackReviewRejectsDriftOnFinalIncusResponse(t *testing.T) {
	for _, change := range []struct {
		name  string
		apply func(*fakeIsolationAgent)
	}{
		{"ownership", func(a *fakeIsolationAgent) { a.state.Description = "unowned" }},
		{"allocation", func(a *fakeIsolationAgent) { a.state.Config["ipv4.address"] = "10.231.25.1/24" }},
		{"routing", func(a *fakeIsolationAgent) { a.state.Config["ipv4.routing"] = "true" }},
	} {
		t.Run(change.name, func(t *testing.T) {
			policy, agent, creation, isolation := rollbackFixture(t)
			agent.readbacks = 0
			agent.onRead = func(n int, a *fakeIsolationAgent) {
				if n == 2 {
					change.apply(a)
				}
			}
			if _, err := ReviewManagedNetworkRollback(context.Background(), policy.Network, agent, creation, isolation); err == nil {
				t.Fatal("drift on final bridge response was accepted")
			}
		})
	}
}

func TestNetworkRollbackReviewDoesNotCreateMissingRecordDirectory(t *testing.T) {
	policy, agent, _, _ := rollbackFixture(t)
	root := t.TempDir()
	creation := &FileDurableOperationStore{Dir: filepath.Join(root, "missing")}
	isolation := &FileDurableOperationStore{Dir: filepath.Join(root, "also-missing")}
	if _, err := ReviewManagedNetworkRollback(context.Background(), policy.Network, agent, creation, isolation); err == nil {
		t.Fatal("missing operation records were accepted")
	}
	if _, err := os.Stat(creation.Dir); !os.IsNotExist(err) {
		t.Fatal("review created missing record directory")
	}
}

func TestNetworkRollbackReviewReadsExistingPrivateFileRecords(t *testing.T) {
	network, original, _ := managedNetworkApplyFixture(t)
	root := t.TempDir()
	creation := &FileDurableOperationStore{Dir: filepath.Join(root, "creation")}
	isolation := &FileDurableOperationStore{Dir: filepath.Join(root, "isolation")}
	if err := ApplyManagedNetworkPlan(context.Background(), network, network.ObservationDigest, original, creation); err != nil {
		t.Fatal(err)
	}
	agent := &fakeIsolationAgent{fakeManagedNetworkAgent: original}
	policy, err := ReviewManagedNetworkIsolation(context.Background(), network, agent, creation)
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyManagedNetworkIsolation(context.Background(), policy, policy.Digest, agent, creation, isolation); err != nil {
		t.Fatal(err)
	}
	uses := []string{}
	agent.state.Project, agent.state.UsedBy = "default", &uses
	if _, err := ReviewManagedNetworkRollback(context.Background(), network, &fakeRollbackAgent{fakeIsolationAgent: agent}, creation, isolation); err != nil {
		t.Fatalf("completed private records failed review: %v", err)
	}
}

func TestCountActiveManagedLeases(t *testing.T) {
	now := time.Unix(1000, 0)
	data := "900 aa:bb:cc:dd:ee:01 10.1.1.2 old *\n1100 aa:bb:cc:dd:ee:02 10.1.1.3 new *\n0 aa:bb:cc:dd:ee:03 10.1.1.4 forever *\n"
	count, err := countActiveManagedLeases([]byte(data), now)
	if err != nil || count != 2 {
		t.Fatalf("lease count = %d, %v", count, err)
	}
	for _, bad := range []string{"broken", "abc aa 10.1.1.2 x *", "900 bad 10.1.1.2 old *", "900 aa:bb:cc:dd:ee:01 invalid old *", strings.Repeat("x ", 6)} {
		if _, err := countActiveManagedLeases([]byte(bad), now); err == nil {
			t.Fatal("malformed lease accepted")
		}
	}
}
