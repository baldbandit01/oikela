package managedhome

import (
	"context"
	"testing"
)

type fakeComputeCapacityAgent struct {
	*fakeComputePoolAgent
	server, resources, instances []byte
}

func (a *fakeComputeCapacityAgent) ReadCompute(context.Context) ([]byte, []byte, []byte, error) {
	return a.server, a.resources, a.instances, nil
}

func computeCapacityFixture(t *testing.T) (ComputePoolPlan, *fakeComputeCapacityAgent, *fakeMirrorStore) {
	t.Helper()
	plan, pool, store := computePoolFixture(t)
	if err := ApplyComputePoolPlan(context.Background(), plan, plan.ObservationDigest, pool, store); err != nil {
		t.Fatal(err)
	}
	return plan, &fakeComputeCapacityAgent{fakeComputePoolAgent: pool,
		server:    []byte(`{"type":"sync","status_code":200,"metadata":{"environment":{"server":"incus","server_name":"` + plan.ServerName + `"}}}`),
		resources: []byte(`{"type":"sync","status_code":200,"metadata":{"cpu":{"total":8},"memory":{"total":25769803776}}}`),
		instances: []byte(`{"type":"sync","status_code":200,"metadata":[]}`)}, store
}

func TestEmptyComputeCapacityRequiresOwnedCompletedPool(t *testing.T) {
	plan, agent, store := computeCapacityFixture(t)
	saves := store.saves
	view, err := ObserveEmptyComputeCapacity(context.Background(), plan, agent, store)
	if err != nil || view.CPUThreads != 8 || view.MemoryBytes != 25769803776 || view.DeclaredCPU != 0 ||
		view.DeclaredMemory != 0 || view.ReservePolicyKnown || store.saves != saves {
		t.Fatalf("empty compute observation failed: %+v, %v", view, err)
	}
	for _, change := range []struct {
		name string
		edit func(*fakeComputeCapacityAgent, *fakeMirrorStore)
	}{
		{"journal", func(_ *fakeComputeCapacityAgent, s *fakeMirrorStore) { s.record.Phase = "applying" }},
		{"identity", func(a *fakeComputeCapacityAgent, _ *fakeMirrorStore) { a.observation.Host.MachineID = "other" }},
		{"other pool", func(a *fakeComputeCapacityAgent, _ *fakeMirrorStore) {
			a.observation.Pools = append(a.observation.Pools, "other")
		}},
		{"pool marker", func(a *fakeComputeCapacityAgent, _ *fakeMirrorStore) { a.state.Description = "other" }},
		{"instance", func(a *fakeComputeCapacityAgent, _ *fakeMirrorStore) {
			a.instances = []byte(`{"type":"sync","status_code":200,"metadata":[{}]}`)
		}},
		{"remote instance", func(a *fakeComputeCapacityAgent, _ *fakeMirrorStore) {
			a.instances = []byte(`{"type":"sync","status_code":200,"metadata":[{"project":"default","name":"other","location":"other-host","type":"container","expanded_config":{"limits.cpu":"1","limits.memory":"1GiB"}}]}`)
		}},
		{"stopped local instance", func(a *fakeComputeCapacityAgent, _ *fakeMirrorStore) {
			a.instances = []byte(`{"type":"sync","status_code":200,"metadata":[{"project":"default","name":"stopped","location":"` + plan.ServerName + `","type":"container","status":"Stopped","expanded_config":{"limits.cpu":"1","limits.memory":"1GiB"}}]}`)
		}},
		{"resources", func(a *fakeComputeCapacityAgent, _ *fakeMirrorStore) {
			a.resources = []byte(`{"type":"sync","status_code":200,"metadata":{}}`)
		}},
	} {
		t.Run(change.name, func(t *testing.T) {
			_, a, s := computeCapacityFixture(t)
			change.edit(a, s)
			before := s.saves
			if _, err := ObserveEmptyComputeCapacity(context.Background(), plan, a, s); err == nil || s.saves != before {
				t.Fatal("uncertain compute capacity accepted or wrote to journal")
			}
		})
	}
}
