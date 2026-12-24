package managedhome

import (
	"context"
	"testing"
)

func TestCompletedPackageStageIsReadOnlyAndBoundToPlan(t *testing.T) {
	plan, agent, store := combinedPackageFixture(t)
	if err := ApplyDebianPackagePlan(context.Background(), plan, plan.Digest, agent, store); err != nil {
		t.Fatal(err)
	}
	beforeInstalls, beforeSimulations, beforeSaves := agent.installs, agent.simulations, store.saves
	status, err := ObserveCompletedDebianPackageStage(context.Background(), plan, agent, store)
	if err != nil || !status.Completed || status.Role != plan.Role || status.MachineID != plan.MachineID ||
		status.PackageCount != len(plan.Install) || agent.installs != beforeInstalls ||
		agent.simulations != beforeSimulations || store.saves != beforeSaves {
		t.Fatalf("completed package stage was not a read-only verified result: %+v, %v", status, err)
	}
	for _, change := range []struct {
		name string
		edit func(*DebianPackagePlan, *fakePackageAgent, *fakePackageStore)
	}{
		{"other host", func(_ *DebianPackagePlan, a *fakePackageAgent, _ *fakePackageStore) { a.identity.MachineID = "other" }},
		{"changed plan", func(p *DebianPackagePlan, _ *fakePackageAgent, _ *fakePackageStore) { p.Install[0].Version = "other" }},
		{"missing journal", func(_ *DebianPackagePlan, _ *fakePackageAgent, s *fakePackageStore) { s.exists = false }},
		{"applying", func(_ *DebianPackagePlan, _ *fakePackageAgent, s *fakePackageStore) { s.record.Phase = "applying" }},
		{"other digest", func(_ *DebianPackagePlan, _ *fakePackageAgent, s *fakePackageStore) { s.record.Digest = "other" }},
		{"allocation", func(_ *DebianPackagePlan, _ *fakePackageAgent, s *fakePackageStore) {
			s.record.Allocation = "unexpected"
		}},
		{"missing package", func(p *DebianPackagePlan, a *fakePackageAgent, _ *fakePackageStore) {
			delete(a.installed, p.Requested[0])
		}},
		{"wrong installed version", func(p *DebianPackagePlan, a *fakePackageAgent, _ *fakePackageStore) {
			a.installed[p.Requested[0]] = "wrong-version"
		}},
	} {
		t.Run(change.name, func(t *testing.T) {
			p, a, s := combinedPackageFixture(t)
			if err := ApplyDebianPackagePlan(context.Background(), p, p.Digest, a, s); err != nil {
				t.Fatal(err)
			}
			change.edit(&p, a, s)
			beforeInstalls, beforeSimulations, beforeSaves := a.installs, a.simulations, s.saves
			if result, err := ObserveCompletedDebianPackageStage(context.Background(), p, a, s); err == nil ||
				result.Completed || a.installs != beforeInstalls || a.simulations != beforeSimulations || s.saves != beforeSaves {
				t.Fatalf("uncertain package status was accepted or caused an effect: %+v, %v", result, err)
			}
		})
	}
}
