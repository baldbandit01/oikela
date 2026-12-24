package managedhome

import (
	"context"
	"testing"
)

func TestEmptyPlatformCheckpointJoinsCompletedStagesWithoutEffects(t *testing.T) {
	f := newPreparedComputeFixture(t)
	network, networkAgent, creation, isolation := completedIsolationFixture(t)
	if f.pool.MachineID != network.Network.MachineID || f.pool.HostName != network.Network.HostName {
		t.Fatal("fixtures must represent one host")
	}
	installs, packageSaves := f.pkgAgent.installs, f.pkgStore.saves
	creates, poolSaves := f.compute.creates, f.poolStore.saves
	networkCreates, networkUpdates := networkAgent.creates, networkAgent.updates
	creationSaves, isolationSaves := creation.saves, isolation.saves
	observe := func() (EmptyPlatformCheckpoint, error) {
		return ObserveEmptyPlatformCheckpoint(context.Background(), f.packages, f.pool, network,
			f.pkgAgent, f.compute, networkAgent, f.pkgStore, f.poolStore, creation, isolation)
	}
	status, err := observe()
	if err != nil || !status.Completed || status.MachineID != f.pool.MachineID ||
		status.HostName != f.pool.HostName || status.PoolName != "oikela" || status.NetworkName != "oikela0" ||
		status.CPUThreads != 8 || status.MemoryBytes != 25769803776 {
		t.Fatalf("completed platform was not recognized: %+v, %v", status, err)
	}
	for _, change := range []struct {
		name string
		edit func()
	}{
		{"changed network identity", func() { network.Network.MachineID = "another" }},
		{"incomplete isolation", func() { isolation.record.Phase = "applying" }},
		{"routing reenabled", func() { networkAgent.state.Config["ipv4.routing"] = "true" }},
		{"unexpected instance", func() { f.compute.instances = []byte(`{"type":"sync","status_code":200,"metadata":[{}]}`) }},
		{"incomplete packages", func() { f.pkgStore.record.Phase = "applying" }},
	} {
		t.Run(change.name, func(t *testing.T) {
			// Restore the source fixtures before each distinct uncertainty.
			f = newPreparedComputeFixture(t)
			network, networkAgent, creation, isolation = completedIsolationFixture(t)
			change.edit()
			installBefore, packageBefore := f.pkgAgent.installs, f.pkgStore.saves
			poolBefore, poolRecordBefore := f.compute.creates, f.poolStore.saves
			bridgeBefore, routingBefore := networkAgent.creates, networkAgent.updates
			creationBefore, isolationBefore := creation.saves, isolation.saves
			if result, err := observe(); err == nil || result.Completed {
				t.Fatalf("uncertain platform advanced: %+v, %v", result, err)
			}
			if f.pkgAgent.installs != installBefore || f.pkgStore.saves != packageBefore ||
				f.compute.creates != poolBefore || f.poolStore.saves != poolRecordBefore ||
				networkAgent.creates != bridgeBefore || networkAgent.updates != routingBefore ||
				creation.saves != creationBefore || isolation.saves != isolationBefore {
				t.Fatal("uncertain status had an effect")
			}
		})
	}
	if f.pkgAgent.installs != installs || f.pkgStore.saves != packageSaves ||
		f.compute.creates != creates || f.poolStore.saves != poolSaves ||
		networkAgent.creates != networkCreates || networkAgent.updates != networkUpdates ||
		creation.saves != creationSaves || isolation.saves != isolationSaves {
		t.Fatal("read-only status had an effect")
	}
}
