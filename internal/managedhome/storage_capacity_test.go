package managedhome

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

type fakeCapacityAgent struct {
	*fakeMirrorAgent
	sources StorageCapacitySources
}

func (a *fakeCapacityAgent) ReadCapacity(context.Context, string) (StorageCapacitySources, error) {
	return a.sources, nil
}

func capacityFixture(t *testing.T) (StorageMirrorPlan, *fakeCapacityAgent, *fakeMirrorStore) {
	t.Helper()
	plan, mirror, store := mirrorApplyFixture(t)
	if err := ApplyStorageMirrorPlan(context.Background(), plan, plan.ObservationDigest, mirror, store); err != nil {
		t.Fatal(err)
	}
	gib := uint64(1024 * 1024 * 1024)
	agent := &fakeCapacityAgent{fakeMirrorAgent: mirror, sources: StorageCapacitySources{
		Pools:   []byte(fmt.Sprintf("oikela\t%d\t%d\t%d\n", 128*gib, gib, 127*gib)),
		Root:    []byte(fmt.Sprintf("oikela\t%d\t%d\t0\t0\t0\t0\n", gib, 120*gib)),
		Objects: []byte("oikela\tfilesystem\n"),
	}}
	return plan, agent, store
}

func TestEmptyStorageCapacityBindsCompletedMirror(t *testing.T) {
	plan, agent, store := capacityFixture(t)
	beforeSaves := store.saves
	view, err := ObserveEmptyStorageCapacity(context.Background(), plan, agent, store)
	if err != nil || view.PoolName != "oikela" || view.PoolSize == 0 || view.PoolFree == 0 ||
		view.RootUsed == 0 || view.RootAvailable == 0 || view.Assigned != 0 || view.Reserved != 0 ||
		view.ReservePolicyKnown || store.saves != beforeSaves {
		t.Fatalf("empty mirror capacity was not separated or read-only: %+v, %v", view, err)
	}
}

func TestEmptyStorageCapacityRefusesUnknownOwnershipOrObjects(t *testing.T) {
	for _, change := range []struct {
		name  string
		apply func(*fakeCapacityAgent, *fakeMirrorStore)
	}{
		{"mirror_marker", func(a *fakeCapacityAgent, _ *fakeMirrorStore) { a.state.OperationMarker = "other" }},
		{"mirror_health", func(a *fakeCapacityAgent, _ *fakeMirrorStore) { a.state.Health = "DEGRADED" }},
		{"member", func(a *fakeCapacityAgent, _ *fakeMirrorStore) { a.state.Members[0] = "other" }},
		{"host", func(a *fakeCapacityAgent, _ *fakeMirrorStore) { a.observation.Host.MachineID = "other" }},
		{"extra_pool", func(a *fakeCapacityAgent, _ *fakeMirrorStore) {
			a.observation.Pools = append(a.observation.Pools, "other")
		}},
		{"journal", func(_ *fakeCapacityAgent, s *fakeMirrorStore) { s.record.Phase = "applying" }},
		{"journal_allocation", func(_ *fakeCapacityAgent, s *fakeMirrorStore) { s.record.Allocation = "unexpected" }},
		{"child_dataset", func(a *fakeCapacityAgent, _ *fakeMirrorStore) {
			a.sources.Objects = []byte("oikela\tfilesystem\noikela/homes\tfilesystem\n")
		}},
		{"snapshot", func(a *fakeCapacityAgent, _ *fakeMirrorStore) {
			a.sources.Objects = []byte("oikela\tfilesystem\noikela@old\tsnapshot\n")
		}},
		{"root_limit", func(a *fakeCapacityAgent, _ *fakeMirrorStore) { a.sources.Root = []byte("oikela\t1\t2\t3\t0\t0\t0\n") }},
		{"root_reservation", func(a *fakeCapacityAgent, _ *fakeMirrorStore) { a.sources.Root = []byte("oikela\t1\t2\t0\t3\t0\t0\n") }},
		{"root_refquota", func(a *fakeCapacityAgent, _ *fakeMirrorStore) { a.sources.Root = []byte("oikela\t1\t2\t0\t0\t3\t0\n") }},
		{"root_refreservation", func(a *fakeCapacityAgent, _ *fakeMirrorStore) { a.sources.Root = []byte("oikela\t1\t2\t0\t0\t0\t3\n") }},
		{"missing_refquota", func(a *fakeCapacityAgent, _ *fakeMirrorStore) { a.sources.Root = []byte("oikela\t1\t2\t0\t0\t\t0\n") }},
		{"missing_refreservation", func(a *fakeCapacityAgent, _ *fakeMirrorStore) { a.sources.Root = []byte("oikela\t1\t2\t0\t0\t0\t\n") }},
		{"malformed_refquota", func(a *fakeCapacityAgent, _ *fakeMirrorStore) {
			a.sources.Root = []byte("oikela\t1\t2\t0\t0\tunknown\t0\n")
		}},
		{"malformed_refreservation", func(a *fakeCapacityAgent, _ *fakeMirrorStore) {
			a.sources.Root = []byte("oikela\t1\t2\t0\t0\t0\tunknown\n")
		}},
		{"bad_pool", func(a *fakeCapacityAgent, _ *fakeMirrorStore) { a.sources.Pools = []byte("oikela\t100\t90\t20\n") }},
		{"new_pool", func(a *fakeCapacityAgent, _ *fakeMirrorStore) {
			a.sources.Pools = append(a.sources.Pools, []byte("other\t100\t10\t90\n")...)
		}},
		{"missing_root", func(a *fakeCapacityAgent, _ *fakeMirrorStore) { a.sources.Root = nil }},
	} {
		t.Run(change.name, func(t *testing.T) {
			plan, agent, store := capacityFixture(t)
			change.apply(agent, store)
			beforeSaves := store.saves
			if _, err := ObserveEmptyStorageCapacity(context.Background(), plan, agent, store); err == nil || store.saves != beforeSaves {
				t.Fatal("unknown empty-mirror capacity was accepted or journal changed")
			}
		})
	}
}

func TestEmptyStorageCapacityRequiresExistingPrivateJournal(t *testing.T) {
	plan, agent, _ := capacityFixture(t)
	dir := filepath.Join(t.TempDir(), "missing")
	if _, err := ObserveEmptyStorageCapacity(context.Background(), plan, agent, &FileDurableOperationStore{Dir: dir}); err == nil {
		t.Fatal("missing mirror journal was accepted")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("read-only capacity created a journal directory")
	}
}

func TestEmptyStorageCapacityReadsPrivateFileJournal(t *testing.T) {
	plan, mirror, _ := mirrorApplyFixture(t)
	store := &FileDurableOperationStore{Dir: filepath.Join(t.TempDir(), "private-mirror")}
	if err := ApplyStorageMirrorPlan(context.Background(), plan, plan.ObservationDigest, mirror, store); err != nil {
		t.Fatal(err)
	}
	agent := &fakeCapacityAgent{fakeMirrorAgent: mirror, sources: StorageCapacitySources{
		Pools: []byte("oikela\t100\t10\t90\n"), Root: []byte("oikela\t10\t80\t0\t0\t0\t0\n"), Objects: []byte("oikela\tfilesystem\n"),
	}}
	if _, err := ObserveEmptyStorageCapacity(context.Background(), plan, agent, store); err != nil {
		t.Fatal(err)
	}
}

type changingCapacityAgent struct {
	*fakeCapacityAgent
	change func(*StorageMirrorState)
}

func (a changingCapacityAgent) ReadCapacity(ctx context.Context, pool string) (StorageCapacitySources, error) {
	a.change(&a.state)
	return a.fakeCapacityAgent.ReadCapacity(ctx, pool)
}

func TestEmptyStorageCapacityRejectsDriftDuringRead(t *testing.T) {
	for name, change := range map[string]func(*StorageMirrorState){
		"health": func(s *StorageMirrorState) { s.Health = "DEGRADED" },
		"marker": func(s *StorageMirrorState) { s.OperationMarker = "other" },
		"member": func(s *StorageMirrorState) { s.Members[0] = "other" },
	} {
		t.Run(name, func(t *testing.T) {
			plan, agent, store := capacityFixture(t)
			original, saves := agent.state, store.saves
			view, err := ObserveEmptyStorageCapacity(t.Context(), plan, changingCapacityAgent{agent, change}, store)
			if err == nil || view != (EmptyStorageCapacity{}) {
				t.Fatal("returned capacity after mirror changed during read")
			}
			agent.state = original
			if _, err := ObserveEmptyStorageCapacity(t.Context(), plan, agent, store); err != nil {
				t.Fatalf("retry after restoring mirror: %v", err)
			}
			if store.saves != saves {
				t.Fatal("capacity observation changed the journal")
			}
		})
	}
}
