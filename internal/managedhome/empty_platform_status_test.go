package managedhome

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestEmptyPlatformCheckpointJoinsCompletedStagesWithoutEffects(t *testing.T) {
	f := newPreparedComputeFixture(t)
	network, networkAgent, creation, isolation := completedIsolationFixture(t)
	if f.pool.MachineID != network.Network.MachineID || f.pool.HostName != network.Network.HostName {
		t.Fatal("fixtures must represent one host")
	}
	installs, simulations, packageSaves := f.pkgAgent.installs, f.pkgAgent.simulations, f.pkgStore.saves
	creates, poolSaves := f.compute.creates, f.poolStore.saves
	networkCreates, networkUpdates := networkAgent.creates, networkAgent.updates
	creationSaves, isolationSaves := creation.saves, isolation.saves
	status, err := ObserveEmptyPlatformCheckpoint(context.Background(), f.packages, f.pool, network,
		f.pkgAgent, f.compute, networkAgent, f.pkgStore, f.poolStore, creation, isolation)
	if err != nil || !status.Completed || status.MachineID != f.pool.MachineID ||
		status.HostName != f.pool.HostName || status.PoolName != "oikela" || status.NetworkName != "oikela0" ||
		status.CPUThreads != 8 || status.MemoryBytes != 25769803776 {
		t.Fatalf("completed platform was not recognized: %+v, %v", status, err)
	}
	if f.pkgAgent.installs != installs || f.pkgAgent.simulations != simulations || f.pkgStore.saves != packageSaves ||
		f.compute.creates != creates || f.poolStore.saves != poolSaves ||
		networkAgent.creates != networkCreates || networkAgent.updates != networkUpdates ||
		creation.saves != creationSaves || isolation.saves != isolationSaves {
		t.Fatal("read-only status had an effect")
	}
	for _, change := range []struct {
		name string
		edit func(*preparedComputeFixture, *ManagedNetworkIsolationPlan, *fakeIsolationAgent, *fakeMirrorStore, *fakeMirrorStore)
	}{
		{"changed network identity", func(_ *preparedComputeFixture, network *ManagedNetworkIsolationPlan, _ *fakeIsolationAgent, _, _ *fakeMirrorStore) {
			network.Network.MachineID = "another"
		}},
		{"incomplete isolation", func(_ *preparedComputeFixture, _ *ManagedNetworkIsolationPlan, _ *fakeIsolationAgent, _, isolation *fakeMirrorStore) {
			isolation.record.Phase = "applying"
		}},
		{"routing reenabled", func(_ *preparedComputeFixture, _ *ManagedNetworkIsolationPlan, networkAgent *fakeIsolationAgent, _, _ *fakeMirrorStore) {
			networkAgent.state.Config["ipv4.routing"] = "true"
		}},
		{"unexpected instance", func(f *preparedComputeFixture, _ *ManagedNetworkIsolationPlan, _ *fakeIsolationAgent, _, _ *fakeMirrorStore) {
			f.compute.instances = []byte(`{"type":"sync","status_code":200,"metadata":[{}]}`)
		}},
		{"incomplete packages", func(f *preparedComputeFixture, _ *ManagedNetworkIsolationPlan, _ *fakeIsolationAgent, _, _ *fakeMirrorStore) {
			f.pkgStore.record.Phase = "applying"
		}},
	} {
		t.Run(change.name, func(t *testing.T) {
			sub := newPreparedComputeFixture(t)
			subNet, subNetAgent, subCreation, subIsolation := completedIsolationFixture(t)
			change.edit(&sub, &subNet, subNetAgent, subCreation, subIsolation)
			installBefore, simBefore, packageBefore := sub.pkgAgent.installs, sub.pkgAgent.simulations, sub.pkgStore.saves
			poolBefore, poolRecordBefore := sub.compute.creates, sub.poolStore.saves
			bridgeBefore, routingBefore := subNetAgent.creates, subNetAgent.updates
			creationBefore, isolationBefore := subCreation.saves, subIsolation.saves
			result, err := ObserveEmptyPlatformCheckpoint(context.Background(), sub.packages, sub.pool, subNet,
				sub.pkgAgent, sub.compute, subNetAgent, sub.pkgStore, sub.poolStore, subCreation, subIsolation)
			if err == nil || result.Completed {
				t.Fatalf("uncertain platform advanced: %+v, %v", result, err)
			}
			if sub.pkgAgent.installs != installBefore || sub.pkgAgent.simulations != simBefore || sub.pkgStore.saves != packageBefore ||
				sub.compute.creates != poolBefore || sub.poolStore.saves != poolRecordBefore ||
				subNetAgent.creates != bridgeBefore || subNetAgent.updates != routingBefore ||
				subCreation.saves != creationBefore || subIsolation.saves != isolationBefore {
				t.Fatal("uncertain status had an effect")
			}
		})
	}
}

func TestEmptyPlatformCheckpointRejectsIndependentlyValidDifferentHost(t *testing.T) {
	f := newPreparedComputeFixture(t)
	observation := managedNetworkFixture()
	observation.Host.MachineID = "another-compute-machine"
	observation.Host.Name = "other-compute"
	observation.ServerName = "other-compute"
	networkPlan, err := ReviewManagedNetwork(observation)
	if err != nil {
		t.Fatal(err)
	}
	baseAgent := &fakeManagedNetworkAgent{observation: observation}
	creation := &fakeMirrorStore{}
	if err := ApplyManagedNetworkPlan(context.Background(), networkPlan, networkPlan.ObservationDigest, baseAgent, creation); err != nil {
		t.Fatal(err)
	}
	networkAgent := &fakeIsolationAgent{fakeManagedNetworkAgent: baseAgent}
	isolationPlan, err := ReviewManagedNetworkIsolation(context.Background(), networkPlan, networkAgent, creation)
	if err != nil {
		t.Fatal(err)
	}
	isolation := &fakeMirrorStore{}
	if err := ApplyManagedNetworkIsolation(context.Background(), isolationPlan, isolationPlan.Digest, networkAgent, creation, isolation); err != nil {
		t.Fatal(err)
	}
	if compute, err := ObservePreparedComputeCheckpoint(context.Background(), f.packages, f.pool,
		f.pkgAgent, f.compute, f.pkgStore, f.poolStore); err != nil || !compute.Completed {
		t.Fatalf("independent compute checkpoint must be valid: %+v, %v", compute, err)
	}
	if netStatus, err := ObserveCompletedManagedNetworkIsolation(context.Background(), isolationPlan,
		networkAgent, creation, isolation); err != nil || !netStatus.Completed {
		t.Fatalf("independent network isolation checkpoint must be valid: %+v, %v", netStatus, err)
	}
	installs, simulations, packageSaves := f.pkgAgent.installs, f.pkgAgent.simulations, f.pkgStore.saves
	creates, poolSaves := f.compute.creates, f.poolStore.saves
	networkCreates, networkUpdates := networkAgent.creates, networkAgent.updates
	creationSaves, isolationSaves := creation.saves, isolation.saves
	status, err := ObserveEmptyPlatformCheckpoint(context.Background(), f.packages, f.pool, isolationPlan,
		f.pkgAgent, f.compute, networkAgent, f.pkgStore, f.poolStore, creation, isolation)
	if err == nil || status.Completed {
		t.Fatalf("independently valid plans for different hosts advanced: %+v, %v", status, err)
	}
	if f.pkgAgent.installs != installs || f.pkgAgent.simulations != simulations || f.pkgStore.saves != packageSaves ||
		f.compute.creates != creates || f.poolStore.saves != poolSaves ||
		networkAgent.creates != networkCreates || networkAgent.updates != networkUpdates ||
		creation.saves != creationSaves || isolation.saves != isolationSaves {
		t.Fatal("mismatched-host rejection had an effect")
	}
}

func TestEmptyPlatformCheckpointRejectsUnprivilegedFileStoresWithoutEffects(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires an unprivileged caller")
	}
	f := newPreparedComputeFixture(t)
	network, networkAgent, _, _ := completedIsolationFixture(t)
	root := t.TempDir()
	dirs := []string{
		filepath.Join(root, "packages"),
		filepath.Join(root, "pool"),
		filepath.Join(root, "network"),
		filepath.Join(root, "isolation"),
	}
	installs, simulations := f.pkgAgent.installs, f.pkgAgent.simulations
	creates := f.compute.creates
	networkCreates, networkUpdates := networkAgent.creates, networkAgent.updates
	status, err := ObserveEmptyPlatformCheckpoint(context.Background(), f.packages, f.pool, network,
		f.pkgAgent, f.compute, networkAgent,
		&FileDurableOperationStore{Dir: dirs[0]},
		&FileDurableOperationStore{Dir: dirs[1]},
		&FileDurableOperationStore{Dir: dirs[2]},
		&FileDurableOperationStore{Dir: dirs[3]})
	if err == nil || status.Completed {
		t.Fatalf("unprivileged file-backed checkpoint advanced: %+v, %v", status, err)
	}
	for _, dir := range dirs {
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("unprivileged status created %s", dir)
		}
	}
	if f.pkgAgent.installs != installs || f.pkgAgent.simulations != simulations ||
		f.compute.creates != creates || networkAgent.creates != networkCreates || networkAgent.updates != networkUpdates {
		t.Fatal("unprivileged status had an effect")
	}
}

type platformNetworkProbe struct {
	*fakeIsolationAgent
	duringRead func()
}

func (a platformNetworkProbe) Observe(ctx context.Context) (ManagedNetworkObservation, error) {
	a.duringRead()
	return a.fakeIsolationAgent.Observe(ctx)
}

func TestEmptyPlatformCheckpointRejectsComputeDriftDuringNetworkRead(t *testing.T) {
	for name, change := range map[string]func(*fakeComputeCapacityAgent){
		"instance appeared": func(a *fakeComputeCapacityAgent) {
			a.instances = []byte(`{"type":"sync","status_code":200,"metadata":[{}]}`)
		},
		"capacity changed": func(a *fakeComputeCapacityAgent) {
			a.resources = []byte(`{"type":"sync","status_code":200,"metadata":{"cpu":{"total":4},"memory":{"total":25769803776}}}`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newPreparedComputeFixture(t)
			network, agent, creation, isolation := completedIsolationFixture(t)
			saves := func() int { return f.pkgStore.saves + f.poolStore.saves + creation.saves + isolation.saves }
			before := saves()
			observe := func(a ManagedNetworkIsolationAgent) (EmptyPlatformCheckpoint, error) {
				return ObserveEmptyPlatformCheckpoint(t.Context(), f.packages, f.pool, network,
					f.pkgAgent, f.compute, a, f.pkgStore, f.poolStore, creation, isolation)
			}
			original := *f.compute
			status, err := observe(platformNetworkProbe{agent, func() { change(f.compute) }})
			if err == nil || status != (EmptyPlatformCheckpoint{}) {
				t.Fatal("accepted stale compute checkpoint")
			}
			*f.compute = original
			if retry, err := observe(agent); err != nil || !retry.Completed || saves() != before {
				t.Fatalf("retry failed or journals changed: %+v, %v", retry, err)
			}
		})
	}
}
