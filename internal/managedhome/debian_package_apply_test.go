package managedhome

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

type fakePackageAgent struct {
	identity    DebianHostIdentity
	installed   map[string]string
	installs    int
	simulations int
	failInstall bool
	extra       string
}

func (a *fakePackageAgent) Identity(context.Context) (DebianHostIdentity, error) {
	return a.identity, nil
}
func (a *fakePackageAgent) Simulate(_ context.Context, specs []string) ([]byte, error) {
	a.simulations++
	if len(specs) == 1 && specs[0] == "incus" {
		specs = []string{"incus-base", "incus"}
	} else if len(specs) == 1 && specs[0] == "btrfs-progs" {
		specs = []string{"libreiserfscore0t64", "btrfs-progs"}
	} else if len(specs) == 3 && specs[0] == "incus" && specs[1] == "btrfs-progs" && specs[2] == "dnsmasq-base" {
		specs = []string{"incus-base", "incus", "libreiserfscore0t64", "btrfs-progs", "dnsmasq-base"}
	}
	var lines []string
	for _, spec := range specs {
		name, version, pinned := strings.Cut(spec, "=")
		if !pinned {
			version = "6.0.4-2+deb13u12"
		}
		if a.installed[name] != version {
			lines = append(lines, "Inst "+name+" ("+version+" Debian:13/stable [amd64])")
			lines = append(lines, "Conf "+name+" ("+version+" Debian:13/stable [amd64])")
		}
	}
	if a.extra != "" {
		lines = append(lines, a.extra)
	}
	return []byte(strings.Join(lines, "\n")), nil
}

func combinedPackageFixture(t *testing.T) (DebianPackagePlan, *fakePackageAgent, *fakePackageStore) {
	t.Helper()
	_, agent, _ := packageApplyFixture(t)
	requested, err := DebianRequiredPackages("compute-platform", agent.identity.Kernel)
	if err != nil {
		t.Fatal(err)
	}
	simulation, err := agent.Simulate(context.Background(), requested)
	if err != nil {
		t.Fatal(err)
	}
	identity := agent.identity
	combined, err := ReviewDebianPackageInstall("compute-platform", identity.MachineID, identity.OSID, identity.VersionID, identity.Architecture, identity.Kernel, simulation)
	if err != nil || len(combined.Install) != 5 {
		t.Fatalf("combined compute review failed: %v", err)
	}
	return combined, agent, &fakePackageStore{}
}

func TestCombinedFreshComputePackageStageAndRetry(t *testing.T) {
	plan, _, _ := packageApplyFixture(t)
	combined, agent, store := combinedPackageFixture(t)
	agent.failInstall = true
	if err := ApplyDebianPackagePlan(context.Background(), combined, combined.Digest, agent, store); err == nil || store.record.Phase != "applying" || agent.installs != 1 {
		t.Fatal("interrupted combined install lost durable intent")
	}
	agent.failInstall = false
	if err := ApplyDebianPackagePlan(context.Background(), combined, combined.Digest, agent, store); err != nil || store.record.Phase != "done" || agent.installs != 2 {
		t.Fatalf("combined install did not safely retry: %v", err)
	}
	if err := ApplyDebianPackagePlan(context.Background(), combined, combined.Digest, agent, store); err != nil || agent.installs != 2 {
		t.Fatalf("completed combined install had a second effect: %v", err)
	}
	for _, name := range combined.Requested {
		if _, ok := agent.installed[name]; !ok {
			t.Fatalf("required compute package %s was not installed", name)
		}
	}
	if err := ApplyDebianPackagePlan(context.Background(), plan, plan.Digest, agent, store); err == nil || agent.installs != 2 {
		t.Fatal("legacy compute plan reused the combined journal")
	}
}

func TestCombinedPackageStageRefusesAllocatedJournal(t *testing.T) {
	for _, phase := range []string{"applying", "done"} {
		t.Run(phase, func(t *testing.T) {
			plan, agent, store := combinedPackageFixture(t)
			if phase == "done" {
				if err := ApplyDebianPackagePlan(context.Background(), plan, plan.Digest, agent, store); err != nil {
					t.Fatal(err)
				}
			}
			store.record = DebianPackageRecord{Digest: plan.Digest, Phase: phase, Allocation: "unexpected"}
			store.exists = true
			beforeRecord, beforeInstalls, beforeSaves := store.record, agent.installs, store.saves
			if err := ApplyDebianPackagePlan(context.Background(), plan, plan.Digest, agent, store); err == nil ||
				agent.installs != beforeInstalls || store.saves != beforeSaves || store.record != beforeRecord {
				t.Fatal("inconsistent package record was accepted or changed")
			}
		})
	}
}
func (a *fakePackageAgent) Installed(_ context.Context, name string) (string, bool, error) {
	version, ok := a.installed[name]
	return version, ok, nil
}
func (a *fakePackageAgent) Install(_ context.Context, specs []string) error {
	a.installs++
	if a.failInstall {
		return errors.New("interrupted")
	}
	for _, spec := range specs {
		name, version, _ := strings.Cut(spec, "=")
		a.installed[name] = version
	}
	return nil
}

type fakePackageStore struct {
	record DebianPackageRecord
	exists bool
	saves  int
}

func (s *fakePackageStore) Lock() (func(), error) { return func() {}, nil }
func (s *fakePackageStore) Load() (DebianPackageRecord, error) {
	if !s.exists {
		return DebianPackageRecord{}, os.ErrNotExist
	}
	return s.record, nil
}
func (s *fakePackageStore) Save(record DebianPackageRecord) error {
	s.record = record
	s.exists = true
	s.saves++
	return nil
}

func packageApplyFixture(t *testing.T) (DebianPackagePlan, *fakePackageAgent, *fakePackageStore) {
	t.Helper()
	const kernel = "6.12.122+deb13-amd64"
	a := &fakePackageAgent{identity: DebianHostIdentity{"machine-A", "debian", "13", "x86_64", kernel}, installed: map[string]string{}}
	simulation, err := a.Simulate(context.Background(), []string{"incus-base", "incus"})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := ReviewDebianPackageInstall("compute", a.identity.MachineID, a.identity.OSID, a.identity.VersionID, a.identity.Architecture, a.identity.Kernel, simulation)
	if err != nil {
		t.Fatal(err)
	}
	return plan, a, &fakePackageStore{}
}

func TestDebianPackageApplyAndLostResponse(t *testing.T) {
	plan, agent, store := packageApplyFixture(t)
	ctx := context.Background()
	if err := ApplyDebianPackagePlan(ctx, plan, plan.Digest, agent, store); err != nil {
		t.Fatal(err)
	}
	if store.record.Phase != "done" || store.saves != 2 || agent.installs != 1 {
		t.Fatal("operation was not durably completed")
	}
	if err := ApplyDebianPackagePlan(ctx, plan, plan.Digest, agent, store); err != nil {
		t.Fatal(err)
	}
	if agent.installs != 1 {
		t.Fatal("completed operation installed again")
	}
	delete(agent.installed, "incus")
	if err := ApplyDebianPackagePlan(ctx, plan, plan.Digest, agent, store); err == nil {
		t.Fatal("lost installed package was ignored")
	}
}

func TestSeparateComputeStoragePackageJournal(t *testing.T) {
	compute, agent, computeStore := packageApplyFixture(t)
	ctx := context.Background()
	if err := ApplyDebianPackagePlan(ctx, compute, compute.Digest, agent, computeStore); err != nil {
		t.Fatal(err)
	}
	originalRecord, originalSaves := computeStore.record, computeStore.saves
	simulation, err := agent.Simulate(ctx, []string{"btrfs-progs"})
	if err != nil {
		t.Fatal(err)
	}
	backend, err := ReviewDebianPackageInstall("compute-storage", agent.identity.MachineID, agent.identity.OSID, agent.identity.VersionID, agent.identity.Architecture, agent.identity.Kernel, simulation)
	if err != nil {
		t.Fatal(err)
	}
	backendStore := &fakePackageStore{}
	if err := ApplyDebianPackagePlan(ctx, backend, backend.Digest, agent, backendStore); err != nil {
		t.Fatal(err)
	}
	if agent.installs != 2 || backendStore.record.Phase != "done" || backendStore.saves != 2 ||
		computeStore.record != originalRecord || computeStore.saves != originalSaves {
		t.Fatal("backend package stage changed the original compute operation")
	}
	if err := ApplyDebianPackagePlan(ctx, backend, backend.Digest, agent, backendStore); err != nil {
		t.Fatal(err)
	}
	if err := ApplyDebianPackagePlan(ctx, compute, compute.Digest, agent, computeStore); err != nil {
		t.Fatal(err)
	}
	if agent.installs != 2 || backendStore.saves != 2 || computeStore.saves != originalSaves {
		t.Fatal("completed package stage replay installed or saved again")
	}
	if err := ApplyDebianPackagePlan(ctx, backend, backend.Digest, agent, computeStore); err == nil {
		t.Fatal("conflicting package operation reused the Incus journal")
	}
	if agent.installs != 2 || computeStore.record != originalRecord || computeStore.saves != originalSaves {
		t.Fatal("conflicting shared journal changed the original operation")
	}
}

func TestDebianPackageApplyInterruptedRetry(t *testing.T) {
	plan, agent, store := packageApplyFixture(t)
	agent.failInstall = true
	if err := ApplyDebianPackagePlan(context.Background(), plan, plan.Digest, agent, store); err == nil {
		t.Fatal("installation failure was ignored")
	}
	if store.record.Phase != "applying" {
		t.Fatal("retry checkpoint missing")
	}
	agent.failInstall = false
	if err := ApplyDebianPackagePlan(context.Background(), plan, plan.Digest, agent, store); err != nil {
		t.Fatal(err)
	}
	if store.record.Phase != "done" || agent.installs != 2 {
		t.Fatal("retry did not finish")
	}
}

func TestDebianPackageApplyPartiallyCompletedRetry(t *testing.T) {
	plan, agent, store := packageApplyFixture(t)
	store.exists = true
	store.record = DebianPackageRecord{Digest: plan.Digest, Phase: "applying"}
	agent.installed["incus-base"] = "6.0.4-2+deb13u12"
	agent.extra = "Conf incus-base (6.0.4-2+deb13u12 Debian:13/stable [amd64])"
	if err := ApplyDebianPackagePlan(context.Background(), plan, plan.Digest, agent, store); err != nil {
		t.Fatal(err)
	}
	if store.record.Phase != "done" || agent.installs != 1 {
		t.Fatal("partially completed package operation did not finish")
	}
}

func TestDebianPackageApplyRejectsUnreviewedConfigurationOnRetry(t *testing.T) {
	for _, extra := range []string{
		"Conf surprise (1.0 Debian:13/stable [amd64])",
		"Conf incus (9.9 Debian:13/stable [amd64])",
	} {
		t.Run(extra, func(t *testing.T) {
			plan, agent, store := packageApplyFixture(t)
			store.exists = true
			store.record = DebianPackageRecord{Digest: plan.Digest, Phase: "applying"}
			agent.extra = extra
			if err := ApplyDebianPackagePlan(context.Background(), plan, plan.Digest, agent, store); err == nil {
				t.Fatal("unreviewed configuration was accepted on retry")
			}
			if agent.installs != 0 || store.record.Phase != "applying" || store.saves != 0 {
				t.Fatal("rejected retry changed the package operation")
			}
		})
	}
}

func TestDebianPackageApplyRejectsWrongSoleConfigurationOnPartialRetry(t *testing.T) {
	plan, agent, store := packageApplyFixture(t)
	store.exists = true
	store.record = DebianPackageRecord{Digest: plan.Digest, Phase: "applying"}
	agent.installed["incus-base"] = "6.0.4-2+deb13u12"
	// incus-base is already installed, so this is its only Conf action in the
	// remaining transaction. Refusal must come from the version comparison.
	agent.extra = "Conf incus-base (9.9 Debian:13/stable [amd64])"
	if err := ApplyDebianPackagePlan(context.Background(), plan, plan.Digest, agent, store); err == nil {
		t.Fatal("wrong configuration version was accepted on a partial retry")
	}
	if agent.installs != 0 || store.record.Phase != "applying" || store.saves != 0 {
		t.Fatal("rejected partial retry changed the package operation")
	}
}

func TestDebianPackageApplyRejectsChangedApprovalAndTransaction(t *testing.T) {
	for _, change := range []string{"approval", "identity", "extra", "removal", "record"} {
		t.Run(change, func(t *testing.T) {
			plan, agent, store := packageApplyFixture(t)
			approval := plan.Digest
			switch change {
			case "approval":
				approval = "incorrect"
			case "identity":
				agent.identity.MachineID = "another-machine"
			case "extra":
				agent.extra = "Inst surprise (1.0 Debian:13/stable [amd64])"
			case "removal":
				agent.extra = "Remv old-package [1.0]"
			case "record":
				store.exists = true
				store.record = DebianPackageRecord{Digest: "other", Phase: "applying"}
			}
			if err := ApplyDebianPackagePlan(context.Background(), plan, approval, agent, store); err == nil {
				t.Fatal("changed operation was accepted")
			}
			if agent.installs != 0 {
				t.Fatal("changed operation installed packages")
			}
		})
	}
}
