package managedhome

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func computePoolFixture(t *testing.T) (ComputePoolPlan, *fakeComputePoolAgent, *fakeMirrorStore) {
	t.Helper()
	host, _, disks := freshPairFixture()
	host.IncusPresent = true
	observation := ComputePoolObservation{Host: host, ServerName: host.Name, Drivers: []string{"btrfs", "dir"}}
	plan, err := ReviewComputePool(observation, disks.ComputeDisk)
	if err != nil {
		t.Fatal(err)
	}
	return plan, &fakeComputePoolAgent{observation: observation}, &fakeMirrorStore{}
}

type fakeComputePoolAgent struct {
	observation      ComputePoolObservation
	state            ComputePoolState
	creates          int
	failBeforeCreate bool
	failAfterCreate  bool
}

func (a *fakeComputePoolAgent) Observe(context.Context) (ComputePoolObservation, error) {
	return a.observation, nil
}
func (a *fakeComputePoolAgent) Create(_ context.Context, plan ComputePoolPlan) error {
	a.creates++
	if a.failBeforeCreate {
		return errors.New("no effect")
	}
	a.observation.Pools = []string{plan.PoolName}
	for i := range a.observation.Host.Disks {
		if a.observation.Host.Disks[i].StableID == plan.Disk {
			a.observation.Host.Disks[i].FSType = "btrfs"
		}
	}
	a.state = ComputePoolState{Name: plan.PoolName, Driver: "btrfs", Source: plan.Disk,
		Description: "oikela:" + plan.ObservationDigest, Status: "Created"}
	if a.failAfterCreate {
		return errors.New("lost response")
	}
	return nil
}
func (a *fakeComputePoolAgent) Readback(context.Context, string) (ComputePoolState, error) {
	return a.state, nil
}

func TestComputePoolReviewBindsBlankDiskAndImpact(t *testing.T) {
	plan, _, _ := computePoolFixture(t)
	if plan.RootDisk == plan.Disk || len(plan.ObservationDigest) != 64 ||
		plan.RootSizeBytes == 0 || plan.DiskSizeBytes == 0 ||
		!strings.Contains(strings.Join(plan.Steps, " "), "erases") {
		t.Fatal("review omitted disk identity, erase impact or system disk exclusion")
	}
	for _, test := range []struct {
		name   string
		change func(*ComputePoolObservation, *string)
	}{
		{"system disk selected", func(o *ComputePoolObservation, disk *string) { *disk = o.Host.Disks[1].StableID }},
		{"already used disk", func(o *ComputePoolObservation, _ *string) { o.Host.Disks[0].Children = []FreshDisk{{Type: "part"}} }},
		{"disk signature", func(o *ComputePoolObservation, _ *string) { o.Host.Disks[0].HasSignatures = true }},
		{"another pool", func(o *ComputePoolObservation, _ *string) { o.Pools = []string{"other"} }},
		{"workload exists", func(o *ComputePoolObservation, _ *string) { o.InstanceCount = 1 }},
		{"driver unavailable", func(o *ComputePoolObservation, _ *string) { o.Drivers = []string{"dir"} }},
		{"server mismatch", func(o *ComputePoolObservation, _ *string) { o.ServerName = "other" }},
		{"OS disk ambiguous", func(o *ComputePoolObservation, _ *string) { o.Host.Disks[1].StableID = "" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, agent, _ := computePoolFixture(t)
			disk := plan.Disk
			test.change(&agent.observation, &disk)
			if _, err := ReviewComputePool(agent.observation, disk); err == nil {
				t.Fatal("unsafe pool target was reviewed")
			}
		})
	}
}

func TestComputePoolApplyAndIdenticalReplay(t *testing.T) {
	plan, agent, store := computePoolFixture(t)
	if err := ApplyComputePoolPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err != nil {
		t.Fatal(err)
	}
	if agent.creates != 1 || store.record.Phase != "done" || store.saves != 2 {
		t.Fatal("creation did not finish once with durable intent")
	}
	if err := ApplyComputePoolPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err != nil {
		t.Fatal(err)
	}
	if agent.creates != 1 || store.saves != 2 {
		t.Fatal("identical replay created or saved again")
	}
	bad := plan
	bad.DiskSizeBytes++
	if err := ApplyComputePoolPlan(context.Background(), bad, bad.ObservationDigest, agent, store); err == nil {
		t.Fatal("changed plan reused the existing journal")
	}
}

func TestComputePoolInterruptedCreateAndUnsafeRetry(t *testing.T) {
	t.Run("created but response lost", func(t *testing.T) {
		plan, agent, store := computePoolFixture(t)
		agent.failAfterCreate = true
		if err := ApplyComputePoolPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil || store.record.Phase != "applying" {
			t.Fatal("lost response did not leave applying intent")
		}
		if err := ApplyComputePoolPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err != nil {
			t.Fatal(err)
		}
		if agent.creates != 1 || store.record.Phase != "done" {
			t.Fatal("retry did not verify the owned pool without recreating")
		}
	})
	t.Run("partial disk without pool", func(t *testing.T) {
		plan, agent, store := computePoolFixture(t)
		agent.failBeforeCreate = true
		if err := ApplyComputePoolPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil {
			t.Fatal("failed create was accepted")
		}
		agent.failBeforeCreate = false
		agent.observation.Host.Disks[0].HasSignatures = true
		if err := ApplyComputePoolPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil {
			t.Fatal("partial disk was reused")
		}
		if agent.creates != 1 || store.saves != 1 || store.record.Phase != "applying" {
			t.Fatal("unsafe retry changed the host or journal")
		}
	})
	t.Run("unowned existing pool", func(t *testing.T) {
		plan, agent, store := computePoolFixture(t)
		agent.observation.Pools = []string{plan.PoolName}
		if err := ApplyComputePoolPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil || agent.creates != 0 || store.saves != 0 {
			t.Fatal("unowned existing pool was adopted")
		}
	})
	t.Run("wrong marker", func(t *testing.T) {
		plan, agent, store := computePoolFixture(t)
		agent.failAfterCreate = true
		_ = ApplyComputePoolPlan(context.Background(), plan, plan.ObservationDigest, agent, store)
		agent.state.Description = "another operation"
		if err := ApplyComputePoolPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil || agent.creates != 1 || store.record.Phase != "applying" {
			t.Fatal("pool with wrong marker was adopted")
		}
	})
}
