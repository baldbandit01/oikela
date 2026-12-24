package managedhome

import (
	"context"
	"testing"
)

type preparedComputeFixture struct {
	packages  DebianPackagePlan
	pool      ComputePoolPlan
	pkgAgent  *fakePackageAgent
	compute   *fakeComputeCapacityAgent
	pkgStore  *fakePackageStore
	poolStore *fakeMirrorStore
}

func newPreparedComputeFixture(t *testing.T) preparedComputeFixture {
	t.Helper()
	pool, compute, poolStore := computeCapacityFixture(t)
	_, agent, _ := combinedPackageFixture(t)
	agent.identity.MachineID = pool.MachineID
	requested, err := DebianRequiredPackages("compute-platform", agent.identity.Kernel)
	if err != nil {
		t.Fatal(err)
	}
	simulation, err := agent.Simulate(context.Background(), requested)
	if err != nil {
		t.Fatal(err)
	}
	identity := agent.identity
	packages, err := ReviewDebianPackageInstall("compute-platform", identity.MachineID, identity.OSID,
		identity.VersionID, identity.Architecture, identity.Kernel, simulation)
	if err != nil {
		t.Fatal(err)
	}
	store := &fakePackageStore{}
	if err := ApplyDebianPackagePlan(context.Background(), packages, packages.Digest, agent, store); err != nil {
		t.Fatal(err)
	}
	return preparedComputeFixture{packages, pool, agent, compute, store, poolStore}
}

func (f preparedComputeFixture) observe(packageAgent DebianPackageAgent) (PreparedComputeCheckpoint, error) {
	return ObservePreparedComputeCheckpoint(context.Background(), f.packages, f.pool,
		packageAgent, f.compute, f.pkgStore, f.poolStore)
}

func TestPreparedComputeCheckpointJoinsCompletedStagesWithoutEffects(t *testing.T) {
	f := newPreparedComputeFixture(t)
	installs, simulations, packageSaves := f.pkgAgent.installs, f.pkgAgent.simulations, f.pkgStore.saves
	creates, poolSaves := f.compute.creates, f.poolStore.saves
	status, err := f.observe(f.pkgAgent)
	if err != nil || !status.Completed || status.MachineID != f.pool.MachineID || status.HostName != f.pool.HostName ||
		status.PoolName != "oikela" || status.CPUThreads != 8 || status.MemoryBytes != 25769803776 ||
		f.pkgAgent.installs != installs || f.pkgAgent.simulations != simulations || f.pkgStore.saves != packageSaves ||
		f.compute.creates != creates || f.poolStore.saves != poolSaves {
		t.Fatalf("prepared compute checkpoint was not a read-only joined result: %+v, %v", status, err)
	}
}

func TestPreparedComputeCheckpointRefusesUncertainStage(t *testing.T) {
	for _, change := range []struct {
		name string
		edit func(*preparedComputeFixture)
	}{
		{"other package role", func(f *preparedComputeFixture) { f.packages.Role = "compute" }},
		{"other selected host", func(f *preparedComputeFixture) { f.packages.MachineID = "other" }},
		{"incomplete packages", func(f *preparedComputeFixture) { f.pkgStore.record.Phase = "applying" }},
		{"changed package version", func(f *preparedComputeFixture) { f.pkgAgent.installed[f.packages.Requested[0]] = "other" }},
		{"incomplete pool", func(f *preparedComputeFixture) { f.poolStore.record.Phase = "applying" }},
		{"changed pool host", func(f *preparedComputeFixture) { f.compute.observation.Host.MachineID = "other" }},
		{"unexpected instance", func(f *preparedComputeFixture) {
			f.compute.instances = []byte(`{"type":"sync","status_code":200,"metadata":[{}]}`)
		}},
		{"missing physical capacity", func(f *preparedComputeFixture) {
			f.compute.resources = []byte(`{"type":"sync","status_code":200,"metadata":{}}`)
		}},
	} {
		t.Run(change.name, func(t *testing.T) {
			f := newPreparedComputeFixture(t)
			change.edit(&f)
			installs, simulations, packageSaves := f.pkgAgent.installs, f.pkgAgent.simulations, f.pkgStore.saves
			creates, poolSaves := f.compute.creates, f.poolStore.saves
			status, err := f.observe(f.pkgAgent)
			if err == nil || status.Completed || f.pkgAgent.installs != installs || f.pkgAgent.simulations != simulations ||
				f.pkgStore.saves != packageSaves || f.compute.creates != creates || f.poolStore.saves != poolSaves {
				t.Fatalf("uncertain stage advanced or had effects: %+v, %v", status, err)
			}
		})
	}
}

type driftingInstalledAgent struct {
	*fakePackageAgent
	reads, after int
}

func (a *driftingInstalledAgent) Installed(ctx context.Context, name string) (string, bool, error) {
	a.reads++
	if a.reads > a.after {
		return "changed", true, nil
	}
	return a.fakePackageAgent.Installed(ctx, name)
}

func TestPreparedComputeCheckpointRefusesPackageDriftDuringReadback(t *testing.T) {
	f := newPreparedComputeFixture(t)
	agent := &driftingInstalledAgent{fakePackageAgent: f.pkgAgent, after: len(f.packages.Install)}
	status, err := f.observe(agent)
	if err == nil || status.Completed || agent.reads <= agent.after {
		t.Fatalf("changing packages were reported ready: %+v, %v", status, err)
	}
}

func TestPreparedComputeCheckpointRejectsIndividuallyValidWrongPair(t *testing.T) {
	for _, role := range []string{"compute", "compute-platform"} {
		t.Run(role, func(t *testing.T) {
			f := newPreparedComputeFixture(t)
			agent := &fakePackageAgent{identity: f.pkgAgent.identity, installed: map[string]string{}}
			if role == "compute-platform" {
				agent.identity.MachineID = "another-compute-machine"
			}
			requested, err := DebianRequiredPackages(role, agent.identity.Kernel)
			if err != nil {
				t.Fatal(err)
			}
			simulation, err := agent.Simulate(context.Background(), requested)
			if err != nil {
				t.Fatal(err)
			}
			identity := agent.identity
			plan, err := ReviewDebianPackageInstall(role, identity.MachineID, identity.OSID,
				identity.VersionID, identity.Architecture, identity.Kernel, simulation)
			if err != nil {
				t.Fatal(err)
			}
			store := &fakePackageStore{}
			if err := ApplyDebianPackagePlan(context.Background(), plan, plan.Digest, agent, store); err != nil {
				t.Fatal(err)
			}
			if status, err := ObserveCompletedDebianPackageStage(context.Background(), plan, agent, store); err != nil || !status.Completed {
				t.Fatalf("independent package stage must be valid: %+v, %v", status, err)
			}
			if capacity, err := ObserveEmptyComputeCapacity(context.Background(), f.pool, f.compute, f.poolStore); err != nil || capacity.CPUThreads == 0 {
				t.Fatalf("independent pool stage must be valid: %+v, %v", capacity, err)
			}
			f.packages, f.pkgAgent, f.pkgStore = plan, agent, store
			installs, simulations, packageSaves := agent.installs, agent.simulations, store.saves
			creates, poolSaves := f.compute.creates, f.poolStore.saves
			status, err := f.observe(agent)
			if err == nil || status.Completed || agent.installs != installs || agent.simulations != simulations ||
				store.saves != packageSaves || f.compute.creates != creates || f.poolStore.saves != poolSaves {
				t.Fatalf("individually valid wrong pair advanced or had effects: %+v, %v", status, err)
			}
		})
	}
}
