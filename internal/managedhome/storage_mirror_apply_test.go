package managedhome

import (
	"context"
	"errors"
	"os"
	"testing"
)

type fakeMirrorAgent struct {
	observation      StorageMirrorObservation
	state            StorageMirrorState
	creates          int
	failAfterCreate  bool
	failBeforeCreate bool
	partialReady     bool
}

func (a *fakeMirrorAgent) Observe(context.Context) (StorageMirrorObservation, error) {
	return a.observation, nil
}
func (a *fakeMirrorAgent) Create(_ context.Context, plan StorageMirrorPlan) error {
	a.creates++
	if a.failBeforeCreate {
		return errors.New("creation stopped before effect")
	}
	a.observation.Pools = []string{plan.PoolName}
	a.state = StorageMirrorState{PoolName: plan.PoolName, Health: "ONLINE", OperationMarker: storageMirrorPoolMarker(plan), Members: plan.Disks}
	if a.failAfterCreate {
		return errors.New("lost response after creation")
	}
	return nil
}

func TestStorageMirrorApplyRetriesAfterNoEffect(t *testing.T) {
	plan, agent, store := mirrorApplyFixture(t)
	agent.failBeforeCreate = true
	if err := ApplyStorageMirrorPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil {
		t.Fatal("failed creation was accepted")
	}
	if store.record.Phase != "applying" || len(agent.observation.Pools) != 0 {
		t.Fatal("failure did not preserve a safe retry")
	}
	agent.failBeforeCreate = false
	if err := ApplyStorageMirrorPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err != nil {
		t.Fatal(err)
	}
	if store.record.Phase != "done" || agent.creates != 2 {
		t.Fatal("retry did not finish")
	}
}
func (a *fakeMirrorAgent) Readback(context.Context, string) (StorageMirrorState, error) {
	return a.state, nil
}
func (a *fakeMirrorAgent) PartialReady(context.Context, StorageMirrorPlan, StorageMirrorObservation) (bool, error) {
	return a.partialReady, nil
}
func (a *fakeMirrorAgent) ResumePartial(ctx context.Context, plan StorageMirrorPlan) error {
	return a.Create(ctx, plan)
}

func TestStorageMirrorApplyResumesOwnedPartialPartitioning(t *testing.T) {
	plan, agent, store := mirrorApplyFixture(t)
	binding, err := storageMirrorPlanBinding(plan)
	if err != nil {
		t.Fatal(err)
	}
	store.exists = true
	store.record = DurableOperationRecord{Digest: binding, Phase: "applying"}
	for index := range agent.observation.Host.Disks {
		if agent.observation.Host.Disks[index].StableID == plan.Disks[0] || agent.observation.Host.Disks[index].StableID == plan.Disks[1] {
			agent.observation.Host.Disks[index].Children = []FreshDisk{{Type: "part"}}
		}
	}
	agent.partialReady = true
	if err := ApplyStorageMirrorPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err != nil {
		t.Fatal(err)
	}
	if agent.creates != 1 || store.record.Phase != "done" {
		t.Fatal("owned partial mirror was not resumed")
	}
}

func TestStorageMirrorApplyRefusesUnownedOrUnverifiedPartialState(t *testing.T) {
	for _, test := range []struct {
		name            string
		owned, verified bool
	}{
		{"no durable intent", false, true},
		{"unverified partition layout", true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, agent, store := mirrorApplyFixture(t)
			for index := range agent.observation.Host.Disks {
				if agent.observation.Host.Disks[index].StableID == plan.Disks[0] || agent.observation.Host.Disks[index].StableID == plan.Disks[1] {
					agent.observation.Host.Disks[index].Children = []FreshDisk{{Type: "part"}}
				}
			}
			agent.partialReady = test.verified
			if test.owned {
				binding, err := storageMirrorPlanBinding(plan)
				if err != nil {
					t.Fatal(err)
				}
				store.exists = true
				store.record = DurableOperationRecord{Digest: binding, Phase: "applying"}
			}
			if err := ApplyStorageMirrorPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil {
				t.Fatal("unowned or unverified partial state was resumed")
			}
			if agent.creates != 0 || store.saves != 0 {
				t.Fatal("refused partial state changed the operation")
			}
		})
	}
}

type fakeMirrorStore struct {
	record DurableOperationRecord
	exists bool
	saves  int
}

func (s *fakeMirrorStore) Lock() (func(), error) { return func() {}, nil }
func (s *fakeMirrorStore) Load() (DurableOperationRecord, error) {
	if !s.exists {
		return DurableOperationRecord{}, os.ErrNotExist
	}
	return s.record, nil
}
func (s *fakeMirrorStore) Save(record DurableOperationRecord) error {
	s.record = record
	s.exists = true
	s.saves++
	return nil
}

func mirrorApplyFixture(t *testing.T) (StorageMirrorPlan, *fakeMirrorAgent, *fakeMirrorStore) {
	t.Helper()
	observation, selected := storageMirrorFixture()
	plan, err := ReviewStorageMirror(observation, selected)
	if err != nil {
		t.Fatal(err)
	}
	return plan, &fakeMirrorAgent{observation: observation}, &fakeMirrorStore{}
}

func TestStorageMirrorApplyAndReplay(t *testing.T) {
	plan, agent, store := mirrorApplyFixture(t)
	if len(storageMirrorPoolMarker(plan)) != 31 {
		t.Fatal("pool marker exceeds the OpenZFS comment limit")
	}
	if err := ApplyStorageMirrorPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err != nil {
		t.Fatal(err)
	}
	if agent.creates != 1 || store.record.Phase != "done" || store.saves != 2 {
		t.Fatal("mirror was not durably verified")
	}
	if err := ApplyStorageMirrorPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err != nil {
		t.Fatal(err)
	}
	if agent.creates != 1 || store.saves != 2 {
		t.Fatal("completed mirror was created again")
	}
}

func TestStorageMirrorApplyRecoversCreatedPoolAfterLostResponse(t *testing.T) {
	plan, agent, store := mirrorApplyFixture(t)
	agent.failAfterCreate = true
	if err := ApplyStorageMirrorPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil {
		t.Fatal("lost response was ignored")
	}
	if store.record.Phase != "applying" || agent.creates != 1 {
		t.Fatal("creation intent was not saved")
	}
	agent.failAfterCreate = false
	if err := ApplyStorageMirrorPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err != nil {
		t.Fatal(err)
	}
	if store.record.Phase != "done" || agent.creates != 1 {
		t.Fatal("retry created a duplicate pool")
	}
}

func TestStorageMirrorApplyRefusesChangedOrUnownedState(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*StorageMirrorPlan, *fakeMirrorAgent, *fakeMirrorStore, *string)
	}{
		{"approval", func(_ *StorageMirrorPlan, _ *fakeMirrorAgent, _ *fakeMirrorStore, a *string) { *a = "wrong" }},
		{"impact statement", func(p *StorageMirrorPlan, _ *fakeMirrorAgent, _ *fakeMirrorStore, _ *string) {
			p.Steps[1] = "No disks are changed."
		}},
		{"stale capacity", func(_ *StorageMirrorPlan, a *fakeMirrorAgent, _ *fakeMirrorStore, _ *string) {
			a.observation.Host.Disks[2].SizeBytes++
		}},
		{"root disk changed", func(_ *StorageMirrorPlan, a *fakeMirrorAgent, _ *fakeMirrorStore, _ *string) {
			a.observation.Host.Disks[1].StableID = "/dev/disk/by-id/changed-root"
		}},
		{"second disk changed", func(_ *StorageMirrorPlan, a *fakeMirrorAgent, _ *fakeMirrorStore, _ *string) {
			a.observation.Host.Disks[2].StableID = "/dev/disk/by-id/changed-data"
		}},
		{"unowned pool", func(_ *StorageMirrorPlan, a *fakeMirrorAgent, _ *fakeMirrorStore, _ *string) {
			a.observation.Pools = []string{"unowned"}
		}},
		{"existing pool without journal", func(p *StorageMirrorPlan, a *fakeMirrorAgent, _ *fakeMirrorStore, _ *string) {
			a.observation.Pools = []string{p.PoolName}
		}},
		{"other operation", func(_ *StorageMirrorPlan, _ *fakeMirrorAgent, s *fakeMirrorStore, _ *string) {
			s.exists = true
			s.record = DurableOperationRecord{"other", "applying"}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, agent, store := mirrorApplyFixture(t)
			approval := plan.ObservationDigest
			test.change(&plan, agent, store, &approval)
			if err := ApplyStorageMirrorPlan(context.Background(), plan, approval, agent, store); err == nil {
				t.Fatal("unsafe mirror operation was accepted")
			}
			if agent.creates != 0 || store.saves != 0 {
				t.Fatal("rejected operation changed the host or journal")
			}
		})
	}
}

func TestStorageMirrorApplyRefusesWrongOwnedPoolOnRetry(t *testing.T) {
	for _, change := range []string{"marker", "members", "health", "extra pool"} {
		t.Run(change, func(t *testing.T) {
			plan, agent, store := mirrorApplyFixture(t)
			store.exists = true
			binding, err := storageMirrorPlanBinding(plan)
			if err != nil {
				t.Fatal(err)
			}
			store.record = DurableOperationRecord{binding, "applying"}
			agent.observation.Pools = []string{plan.PoolName}
			agent.state = StorageMirrorState{PoolName: plan.PoolName, Health: "ONLINE", OperationMarker: storageMirrorPoolMarker(plan), Members: plan.Disks}
			switch change {
			case "marker":
				agent.state.OperationMarker = "other"
			case "members":
				agent.state.Members[1] = "/dev/disk/by-id/other"
			case "health":
				agent.state.Health = "DEGRADED"
			case "extra pool":
				agent.observation.Pools = append(agent.observation.Pools, "other")
			}
			if err := ApplyStorageMirrorPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil {
				t.Fatal("wrong pool was accepted")
			}
			if agent.creates != 0 || store.saves != 0 || store.record.Phase != "applying" {
				t.Fatal("wrong pool changed the operation")
			}
		})
	}
}

func TestStorageMirrorApplyRefusesChangedRootOnOwnedPoolReplay(t *testing.T) {
	for _, phase := range []string{"applying", "done"} {
		t.Run(phase, func(t *testing.T) {
			plan, agent, store := mirrorApplyFixture(t)
			originalBinding, err := storageMirrorPlanBinding(plan)
			if err != nil {
				t.Fatal(err)
			}
			store.exists = true
			store.record = DurableOperationRecord{Digest: originalBinding, Phase: phase}
			agent.observation.Pools = []string{plan.PoolName}
			agent.state = StorageMirrorState{PoolName: plan.PoolName, Health: "ONLINE", OperationMarker: storageMirrorPoolMarker(plan), Members: plan.Disks}
			changedRoot := "/dev/disk/by-id/replaced-system"
			agent.observation.Host.Disks[1].StableID = changedRoot
			plan.RootDisk = changedRoot
			if err := ApplyStorageMirrorPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil {
				t.Fatal("changed root identity reused original approval")
			}
			if agent.creates != 0 || store.saves != 0 || store.record.Phase != phase || store.record.Digest != originalBinding {
				t.Fatal("rejected replay changed the pool or original journal")
			}
		})
	}
}
