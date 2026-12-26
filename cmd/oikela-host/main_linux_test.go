//go:build linux

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oikela/internal/managedhome"
)

func TestMirrorApplyRejectsExplicitEmptyObservationBeforeEffects(t *testing.T) {
	state := filepath.Join(t.TempDir(), "operation")
	err := run(context.Background(), []string{
		"mirror-apply", "--plan-file", filepath.Join(t.TempDir(), "missing-plan"),
		"--approve", "reviewed", "--approved-observation=", "--state-dir", state,
	})
	if err == nil || !strings.Contains(err.Error(), "cannot be empty") {
		t.Fatalf("empty evidence was not rejected before plan read: %v", err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("empty evidence created an operation journal")
	}
}

func TestComputePoolApplyRejectsEmptyStateDirectoryBeforeEffects(t *testing.T) {
	err := run(context.Background(), []string{
		"compute-pool-apply", "--plan-file", filepath.Join(t.TempDir(), "missing-plan"),
		"--approve", "reviewed", "--state-dir=",
	})
	if err == nil || !strings.Contains(err.Error(), "nonempty state directory") {
		t.Fatalf("empty state directory was not rejected before plan read: %v", err)
	}
}

func TestNetworkApplyRejectsEmptyStateDirectoryBeforeEffects(t *testing.T) {
	err := run(context.Background(), []string{
		"network-apply", "--plan-file", filepath.Join(t.TempDir(), "missing-plan"),
		"--approve", "reviewed", "--state-dir=",
	})
	if err == nil || !strings.Contains(err.Error(), "nonempty state directory") {
		t.Fatalf("empty state directory was not rejected before plan read: %v", err)
	}
}

func TestNetworkApplyRejectsUnprivilegedCallerBeforeJournal(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires an unprivileged caller")
	}
	state := filepath.Join(t.TempDir(), "operation")
	err := run(context.Background(), []string{
		"network-apply", "--plan-file", filepath.Join(t.TempDir(), "missing-plan"),
		"--approve", "reviewed", "--state-dir", state,
	})
	if err == nil || !strings.Contains(err.Error(), "scoped administrator") {
		t.Fatalf("unprivileged caller was not stopped before plan read: %v", err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("unprivileged caller created an operation journal")
	}
}

func TestComputePreparationStatusRejectsMissingEvidenceBeforeEffects(t *testing.T) {
	state := filepath.Join(t.TempDir(), "operation")
	err := run(context.Background(), []string{
		"compute-preparation-status", "--package-plan", filepath.Join(t.TempDir(), "missing-plan"),
		"--pool-plan", filepath.Join(t.TempDir(), "missing-pool"), "--package-state-dir=", "--pool-state-dir", state,
	})
	if err == nil || !strings.Contains(err.Error(), "nonempty operation directories") {
		t.Fatalf("empty package operation directory was not rejected: %v", err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("status created a pool journal")
	}
}

func TestComputePreparationStatusRejectsUnprivilegedCaller(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires an unprivileged caller")
	}
	state := filepath.Join(t.TempDir(), "operation")
	err := run(context.Background(), []string{
		"compute-preparation-status", "--package-plan", filepath.Join(t.TempDir(), "missing-plan"),
		"--pool-plan", filepath.Join(t.TempDir(), "missing-pool"), "--pool-state-dir", state,
	})
	if err == nil || !strings.Contains(err.Error(), "scoped administrator") {
		t.Fatalf("unprivileged status was not stopped before plan read: %v", err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("unprivileged status created a pool journal")
	}
}

func TestEmptyPlatformStatusRejectsMissingEvidenceBeforeEffects(t *testing.T) {
	state := filepath.Join(t.TempDir(), "operation")
	err := run(context.Background(), []string{
		"empty-platform-status", "--package-plan", filepath.Join(t.TempDir(), "missing-package"),
		"--pool-plan", filepath.Join(t.TempDir(), "missing-pool"),
		"--isolation-plan", filepath.Join(t.TempDir(), "missing-isolation"),
		"--isolation-state-dir=", "--network-state-dir", state,
	})
	if err == nil || !strings.Contains(err.Error(), "four nonempty operation directories") {
		t.Fatalf("empty directory was not rejected before plan read: %v", err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("status created a network journal")
	}
}

func TestEmptyPlatformStatusRejectsUnprivilegedCaller(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires an unprivileged caller")
	}
	state := filepath.Join(t.TempDir(), "operation")
	err := run(context.Background(), []string{
		"empty-platform-status", "--package-plan", filepath.Join(t.TempDir(), "missing-package"),
		"--pool-plan", filepath.Join(t.TempDir(), "missing-pool"),
		"--isolation-plan", filepath.Join(t.TempDir(), "missing-isolation"),
		"--network-state-dir", state,
	})
	if err == nil || !strings.Contains(err.Error(), "scoped administrator") {
		t.Fatalf("unprivileged status reached private evidence: %v", err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("unprivileged status created a network journal")
	}
}

func TestReadStrictPlanRejectsWrongPlanTypeAndTrailingData(t *testing.T) {
	dir := t.TempDir()
	wrong := filepath.Join(dir, "network-plan.json")
	if err := os.WriteFile(wrong, []byte(`{"HostName":"compute","MachineID":"m1","NetworkName":"oikela0"}`), 0600); err != nil {
		t.Fatal(err)
	}
	var isolation managedhome.ManagedNetworkIsolationPlan
	if err := readStrictPlan(wrong, &isolation); err == nil {
		t.Fatal("strict plan decode accepted a ManagedNetworkPlan instead of ManagedNetworkIsolationPlan")
	}
	trailing := filepath.Join(dir, "trailing.json")
	if err := os.WriteFile(trailing, []byte(`{"Allocation":"10.0.0.1/24","Digest":"abc"}{"extra":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := readStrictPlan(trailing, &isolation); err == nil {
		t.Fatal("strict plan decode accepted trailing JSON data")
	}
	valid := filepath.Join(dir, "valid.json")
	if err := os.WriteFile(valid, []byte(`{"Allocation":"10.0.0.1/24","Digest":"abc"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := readStrictPlan(valid, &isolation); err != nil || isolation.Allocation != "10.0.0.1/24" || isolation.Digest != "abc" {
		t.Fatalf("valid isolation plan was rejected: %+v, %v", isolation, err)
	}
}

func TestNetworkIsolationStatusRejectsMissingDirectorySelection(t *testing.T) {
	state := filepath.Join(t.TempDir(), "operation")
	err := run(context.Background(), []string{
		"network-isolation-status", "--plan-file", filepath.Join(t.TempDir(), "missing-plan"),
		"--network-state-dir=", "--isolation-state-dir", state,
	})
	if err == nil || !strings.Contains(err.Error(), "nonempty operation directories") {
		t.Fatalf("empty creation directory was not rejected before plan read: %v", err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("status created an isolation journal")
	}
}

func TestNetworkIsolationStatusRejectsUnprivilegedCaller(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires an unprivileged caller")
	}
	state := filepath.Join(t.TempDir(), "operation")
	err := run(context.Background(), []string{
		"network-isolation-status", "--plan-file", filepath.Join(t.TempDir(), "missing-plan"),
		"--isolation-state-dir", state,
	})
	if err == nil || !strings.Contains(err.Error(), "scoped administrator") {
		t.Fatalf("unprivileged network status reached the plan: %v", err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("unprivileged status created an isolation journal")
	}
}
