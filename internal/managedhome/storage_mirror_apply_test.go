package managedhome

import (
	"context"
	"encoding/json"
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
}

func (a *fakeMirrorAgent) Observe(context.Context) (StorageMirrorObservation, error) {
	return a.observation, nil
}
func (a *fakeMirrorAgent) Create(_ context.Context, plan StorageMirrorPlan, _ *StorageMirrorObservation) error {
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

func TestStorageMirrorApplyStopsAfterNoEffectThenUnrelatedPartitioning(t *testing.T) {
	plan, agent, store := mirrorApplyFixture(t)
	agent.failBeforeCreate = true
	if err := ApplyStorageMirrorPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil {
		t.Fatal("failed creation was accepted")
	}
	agent.failBeforeCreate = false
	for index := range agent.observation.Host.Disks {
		if agent.observation.Host.Disks[index].StableID == plan.Disks[0] {
			agent.observation.Host.Disks[index].Children = []FreshDisk{{Type: "part"}}
		}
	}
	if err := ApplyStorageMirrorPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil {
		t.Fatal("unrelated partial layout was reused")
	}
	if agent.creates != 1 || store.saves != 1 || store.record.Phase != "applying" {
		t.Fatal("refusal changed the durable operation or attempted another creation")
	}
}
func (a *fakeMirrorAgent) Readback(context.Context, string) (StorageMirrorState, error) {
	return a.state, nil
}
func TestStorageMirrorApplyRefusesAnyPartialState(t *testing.T) {
	for _, test := range []struct {
		name    string
		journal bool
		size    uint64
	}{
		{"no durable intent", false, 0},
		{"recorded intent and partial layout", true, 0},
		{"recorded intent and resized disk", true, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, agent, store := mirrorApplyFixture(t)
			for index := range agent.observation.Host.Disks {
				if agent.observation.Host.Disks[index].StableID == plan.Disks[0] || agent.observation.Host.Disks[index].StableID == plan.Disks[1] {
					agent.observation.Host.Disks[index].Children = []FreshDisk{{Type: "part"}}
					if test.size != 0 {
						agent.observation.Host.Disks[index].SizeBytes += test.size
					}
				}
			}
			if test.journal {
				binding, err := storageMirrorPlanBinding(plan)
				if err != nil {
					t.Fatal(err)
				}
				store.exists = true
				store.record = DurableOperationRecord{Digest: binding, Phase: "applying"}
			}
			if err := ApplyStorageMirrorPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil {
				t.Fatal("partial state was resumed")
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

func cloneMirrorObservation(t *testing.T, source StorageMirrorObservation) StorageMirrorObservation {
	t.Helper()
	data, err := json.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	var copy StorageMirrorObservation
	if err := json.Unmarshal(data, &copy); err != nil {
		t.Fatal(err)
	}
	return copy
}

func TestStorageMirrorApplyBoundMemoryDriftRetry(t *testing.T) {
	plan, agent, store := mirrorApplyFixture(t)
	original := cloneMirrorObservation(t, agent.observation)
	binding, err := storageMirrorPlanBinding(plan)
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyStorageMirrorPlanWithEvidence(context.Background(), plan, plan.ObservationDigest, &original, agent, store); err == nil {
		t.Fatal("saved observation bypassed the required applying journal")
	}
	if agent.creates != 0 || store.saves != 0 {
		t.Fatal("unjournaled refusal changed host or journal")
	}
	store.exists = true
	store.record = DurableOperationRecord{Digest: binding, Phase: "applying"}
	altered := cloneMirrorObservation(t, original)
	altered.Host.MemoryBytes++
	if err := ApplyStorageMirrorPlanWithEvidence(context.Background(), plan, plan.ObservationDigest, &altered, agent, store); err == nil {
		t.Fatal("mismatched saved observation bypassed validation on a blank match")
	}
	if agent.creates != 0 || store.saves != 0 {
		t.Fatal("mismatched evidence changed host or journal")
	}
	agent.observation.Host.MemoryBytes += 4096
	if err := ApplyStorageMirrorPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil {
		t.Fatal("volatile-memory retry proceeded without original observation")
	}
	if agent.creates != 0 || store.saves != 0 {
		t.Fatal("refusal changed host or journal")
	}
	if err := ApplyStorageMirrorPlanWithEvidence(context.Background(), plan, plan.ObservationDigest, &original, agent, store); err != nil {
		t.Fatal(err)
	}
	if agent.creates != 1 || store.record.Phase != "done" {
		t.Fatal("verified blank retry did not finish")
	}
	if err := ApplyStorageMirrorPlanWithEvidence(context.Background(), plan, plan.ObservationDigest, &original, agent, store); err != nil {
		t.Fatal("verified done replay failed:", err)
	}
	if agent.creates != 1 || store.saves != 1 {
		t.Fatal("done replay created or saved another operation")
	}
}

func TestStorageMirrorNativePrecreatePredicate(t *testing.T) {
	plan, agent, _ := mirrorApplyFixture(t)
	original := cloneMirrorObservation(t, agent.observation)
	current := cloneMirrorObservation(t, original)
	current.Host.MemoryBytes += 4096
	if !mirrorCreationTargetsMatch(current, plan, &original) || mirrorCreationTargetsMatch(current, plan, nil) {
		t.Fatal("native precreate predicate mishandled bound memory drift")
	}
	current.Host.Disks[2].SizeBytes++
	if mirrorCreationTargetsMatch(current, plan, &original) {
		t.Fatal("native precreate predicate accepted resized disk")
	}
	current = cloneMirrorObservation(t, original)
	current.Host.Disks[2].Children = []FreshDisk{{Type: "part"}}
	if mirrorCreationTargetsMatch(current, plan, &original) {
		t.Fatal("native precreate predicate accepted partitioned disk")
	}
}

func TestStorageMirrorMemoryDriftEvidenceRefusesChangedTargets(t *testing.T) {
	for _, change := range []struct {
		name   string
		mutate func(*StorageMirrorObservation)
	}{
		{"resized selected disk", func(o *StorageMirrorObservation) { o.Host.Disks[2].SizeBytes++ }},
		{"new partition", func(o *StorageMirrorObservation) { o.Host.Disks[2].Children = []FreshDisk{{Type: "part"}} }},
		{"changed system disk", func(o *StorageMirrorObservation) { o.Host.Disks[1].StableID = "/dev/disk/by-id/other-system" }},
		{"changed approved observation", func(o *StorageMirrorObservation) { o.Host.MemoryBytes++ }},
	} {
		t.Run(change.name, func(t *testing.T) {
			plan, agent, store := mirrorApplyFixture(t)
			original := cloneMirrorObservation(t, agent.observation)
			binding, err := storageMirrorPlanBinding(plan)
			if err != nil {
				t.Fatal(err)
			}
			store.exists = true
			store.record = DurableOperationRecord{Digest: binding, Phase: "applying"}
			agent.observation.Host.MemoryBytes += 4096
			if change.name == "changed approved observation" {
				change.mutate(&original)
			} else {
				change.mutate(&agent.observation)
			}
			if err := ApplyStorageMirrorPlanWithEvidence(context.Background(), plan, plan.ObservationDigest, &original, agent, store); err == nil {
				t.Fatal("changed target reused approval")
			}
			if agent.creates != 0 || store.saves != 0 || store.record.Phase != "applying" {
				t.Fatal("refusal changed host or journal")
			}
		})
	}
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
			s.record = DurableOperationRecord{Digest: "other", Phase: "applying"}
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
			store.record = DurableOperationRecord{Digest: binding, Phase: "applying"}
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
