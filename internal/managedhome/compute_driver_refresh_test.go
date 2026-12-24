package managedhome

import (
	"context"
	"errors"
	"testing"
)

type fakeDriverRefreshAgent struct {
	observation           ComputePoolObservation
	restarts              int
	lostReply             bool
	failBefore            bool
	noDriverAfter         bool
	readyErr              error
	toolsErr              error
	failReadyAfterRestart bool
}

func (a *fakeDriverRefreshAgent) Observe(context.Context) (ComputePoolObservation, error) {
	return a.observation, nil
}

func (a *fakeDriverRefreshAgent) Ready(_ context.Context, _ ComputeDriverRefreshPlan, requireEmptyNetwork bool) error {
	if a.toolsErr != nil {
		return a.toolsErr
	}
	if requireEmptyNetwork {
		if a.failReadyAfterRestart && a.restarts > 0 {
			return errors.New("readback readiness unavailable")
		}
		return a.readyErr
	}
	return nil
}

func (a *fakeDriverRefreshAgent) Refresh(context.Context, ComputeDriverRefreshPlan) error {
	a.restarts++
	if a.failBefore {
		return errors.New("restart refused")
	}
	if !a.noDriverAfter {
		a.observation.Drivers = append(a.observation.Drivers, "btrfs")
	}
	if a.lostReply {
		return errors.New("response lost")
	}
	return nil
}

func driverRefreshFixture(t *testing.T) (ComputeDriverRefreshPlan, *fakeDriverRefreshAgent, *fakeMirrorStore) {
	t.Helper()
	host, _, _ := freshPairFixture()
	host.IncusPresent = true
	observation := ComputePoolObservation{Host: host, ServerName: host.Name, Drivers: []string{"dir"}}
	plan, err := ReviewComputeDriverRefresh(observation)
	if err != nil {
		t.Fatal(err)
	}
	return plan, &fakeDriverRefreshAgent{observation: observation}, &fakeMirrorStore{}
}

func TestDriverRefreshReviewRefusesOccupiedOrAmbiguousHost(t *testing.T) {
	for _, change := range []func(*ComputePoolObservation){
		func(o *ComputePoolObservation) { o.InstanceCount = 1 },
		func(o *ComputePoolObservation) { o.Pools = []string{"other"} },
		func(o *ComputePoolObservation) { o.Drivers = append(o.Drivers, "btrfs") },
		func(o *ComputePoolObservation) { o.Drivers = nil },
		func(o *ComputePoolObservation) { o.Host.OSID = "other" },
		func(o *ComputePoolObservation) { o.Host.Disks[0].HasSignatures = true },
	} {
		plan, _, _ := driverRefreshFixture(t)
		change(&plan.Before)
		if _, err := ReviewComputeDriverRefresh(plan.Before); err == nil {
			t.Fatal("unsafe driver refresh was reviewed")
		}
	}
}

func TestDriverRefreshApplyReplayAndChangedTarget(t *testing.T) {
	plan, agent, store := driverRefreshFixture(t)
	if err := ApplyComputeDriverRefresh(context.Background(), plan, "wrong", agent, store); err == nil || store.saves != 0 {
		t.Fatal("unapproved refresh recorded intent")
	}
	if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err != nil {
		t.Fatal(err)
	}
	if agent.restarts != 1 || store.record.Phase != "done" || store.saves != 3 {
		t.Fatal("driver refresh did not complete once with intent")
	}
	if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err != nil || agent.restarts != 1 || store.saves != 3 {
		t.Fatalf("completed replay changed the daemon or journal: %v", err)
	}
	agent.observation.Host.Disks = append([]FreshDisk(nil), agent.observation.Host.Disks...)
	agent.observation.Host.Disks[0], agent.observation.Host.Disks[1] = agent.observation.Host.Disks[1], agent.observation.Host.Disks[0]
	if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err != nil || agent.restarts != 1 {
		t.Fatalf("stable disk identity was lost after enumeration order changed: %v", err)
	}
	agent.observation.Pools = []string{"oikela"}
	agent.observation.InstanceCount = 1
	for i := range agent.observation.Host.Disks {
		if freshMountCount(agent.observation.Host.Disks[i], "/") == 0 {
			agent.observation.Host.Disks[i].FSType = "btrfs"
			agent.observation.Host.Disks[i].HasSignatures = true
		}
	}
	if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err != nil || agent.restarts != 1 || store.saves != 3 {
		t.Fatalf("completed read-only replay failed after downstream provisioning: %v", err)
	}
	agent.toolsErr = errors.New("tools removed")
	if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err == nil {
		t.Fatal("completed replay accepted missing Btrfs tools")
	}
	agent.toolsErr = nil
	agent.observation.Host.MachineID = "different"
	if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err == nil {
		t.Fatal("completed stage accepted a different host")
	}
	agent.observation.Host.MachineID = plan.Before.Host.MachineID
	agent.observation.Drivers = []string{"dir"}
	if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err == nil || agent.restarts != 1 {
		t.Fatal("completed refresh silently restarted after driver disappeared")
	}
}

func TestDriverRefreshLostReplyAndUnsafeRetry(t *testing.T) {
	t.Run("host reboot before restart", func(t *testing.T) {
		plan, agent, store := driverRefreshFixture(t)
		agent.readyErr = errors.New("network inventory unavailable")
		if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err == nil || store.saves != 0 || agent.restarts != 0 {
			t.Fatal("unready host recorded intent or restarted")
		}
		agent.readyErr = nil
		agent.observation.Host.Disks = append([]FreshDisk(nil), agent.observation.Host.Disks...)
		agent.observation.Host.Disks[0], agent.observation.Host.Disks[1] = agent.observation.Host.Disks[1], agent.observation.Host.Disks[0]
		if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err != nil || agent.restarts != 1 || store.record.Phase != "done" {
			t.Fatalf("stable target did not safely retry after enumeration change: %v", err)
		}
	})
	t.Run("effect happened", func(t *testing.T) {
		plan, agent, store := driverRefreshFixture(t)
		agent.lostReply = true
		if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err == nil || store.record.Phase != "restart-requested" {
			t.Fatal("lost reply did not retain intent")
		}
		if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err != nil || agent.restarts != 1 || store.record.Phase != "done" {
			t.Fatalf("retry did not reconcile driver readback: %v", err)
		}
	})
	t.Run("incomplete stage needs empty host", func(t *testing.T) {
		plan, agent, store := driverRefreshFixture(t)
		agent.lostReply = true
		if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err == nil {
			t.Fatal("lost reply was accepted")
		}
		agent.observation.Pools = []string{"unexpected"}
		if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err == nil || agent.restarts != 1 || store.record.Phase != "restart-requested" {
			t.Fatal("incomplete operation accepted a newly occupied host")
		}
	})
	t.Run("target changed", func(t *testing.T) {
		plan, agent, store := driverRefreshFixture(t)
		agent.failBefore = true
		if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err == nil || store.record.Phase != "restart-requested" {
			t.Fatal("refused restart did not retain intent")
		}
		agent.observation.InstanceCount = 1
		if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err == nil || agent.restarts != 1 {
			t.Fatal("unsafe retry restarted an occupied daemon")
		}
	})
}

func TestDriverRefreshDoesNotRepeatUncertainRestart(t *testing.T) {
	for _, lostReply := range []bool{false, true} {
		plan, agent, store := driverRefreshFixture(t)
		agent.noDriverAfter = true
		agent.lostReply = lostReply
		if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err == nil ||
			store.record.Phase != "restart-requested" || agent.restarts != 1 {
			t.Fatal("uncertain restart did not retain a distinct durable phase")
		}
		if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err == nil ||
			store.record.Phase != "restart-requested" || agent.restarts != 1 {
			t.Fatal("retry repeated an uncertain service restart")
		}
	}
}

func TestDriverRefreshRefusedNetworkCannotBecomeDoneAfterReboot(t *testing.T) {
	for _, reason := range []string{"managed bridge exists", "network inventory unavailable"} {
		plan, agent, store := driverRefreshFixture(t)
		agent.readyErr = errors.New(reason)
		if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err == nil ||
			store.saves != 0 || agent.restarts != 0 {
			t.Fatal("unsafe network baseline recorded intent or restarted")
		}
		// A later unrelated reboot may expose the driver. It cannot be
		// attributed to a refresh that was refused before intent.
		agent.observation.Drivers = append(agent.observation.Drivers, "btrfs")
		if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err == nil ||
			store.saves != 0 || agent.restarts != 0 {
			t.Fatal("unrelated driver appearance completed a refused refresh")
		}
	}
	plan, agent, store := driverRefreshFixture(t)
	agent.lostReply = true
	if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err == nil {
		t.Fatal("lost restart reply was accepted")
	}
	agent.readyErr = errors.New("managed bridge appeared")
	if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err == nil ||
		store.record.Phase != "restart-requested" || agent.restarts != 1 {
		t.Fatal("unsafe network state completed an uncertain restart")
	}
	agent.readyErr = nil
	agent.toolsErr = errors.New("Btrfs tools unavailable")
	if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err == nil ||
		store.record.Phase != "restart-requested" || agent.restarts != 1 {
		t.Fatal("missing tools completed an uncertain restart")
	}
}
