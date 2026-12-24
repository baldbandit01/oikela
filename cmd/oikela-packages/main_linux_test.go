//go:build linux

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackageStateDirSelection(t *testing.T) {
	if packageStateDir("compute", false, "") != "/var/lib/oikela/host-packages" ||
		packageStateDir("compute-platform", false, "") != "/var/lib/oikela/compute-platform-packages" ||
		packageStateDir("storage", false, "") != "/var/lib/oikela/host-packages" ||
		packageStateDir("compute-storage", false, "") != "/var/lib/oikela/compute-storage-packages" ||
		packageStateDir("compute-network", false, "") != "/var/lib/oikela/compute-network-packages" ||
		packageStateDir("compute-storage", true, "/private/custom") != "/private/custom" {
		t.Fatal("package operation directory selection changed")
	}
}

func TestPackageApplyRejectsExplicitEmptyStateDirBeforeEffects(t *testing.T) {
	err := run(context.Background(), []string{
		"apply", "--plan-file", filepath.Join(t.TempDir(), "missing-plan"),
		"--approve", "reviewed", "--state-dir=",
	})
	if err == nil || !strings.Contains(err.Error(), "cannot be empty") {
		t.Fatalf("empty operation directory was not rejected before plan read: %v", err)
	}
}

func TestPackageStatusRejectsExplicitEmptyStateDir(t *testing.T) {
	err := run(context.Background(), []string{
		"status", "--plan-file", filepath.Join(t.TempDir(), "missing-plan"), "--state-dir=",
	})
	if err == nil || !strings.Contains(err.Error(), "cannot be empty") {
		t.Fatalf("empty status directory was not rejected before plan read: %v", err)
	}
}

func TestPackageApplyRejectsUnprivilegedCallerBeforeJournal(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires an unprivileged caller")
	}
	state := filepath.Join(t.TempDir(), "operation")
	err := run(context.Background(), []string{
		"apply", "--plan-file", filepath.Join(t.TempDir(), "missing-plan"),
		"--approve", "reviewed", "--state-dir", state,
	})
	if err == nil || !strings.Contains(err.Error(), "scoped administrator") {
		t.Fatalf("unprivileged package apply was not stopped: %v", err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("unprivileged package apply wrote an operation journal")
	}
}

func TestPackageStatusRejectsUnprivilegedCallerBeforeJournal(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires an unprivileged caller")
	}
	state := filepath.Join(t.TempDir(), "operation")
	err := run(context.Background(), []string{
		"status", "--plan-file", filepath.Join(t.TempDir(), "missing-plan"), "--state-dir", state,
	})
	if err == nil || !strings.Contains(err.Error(), "scoped administrator") {
		t.Fatalf("unprivileged package status was not stopped: %v", err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("unprivileged package status wrote an operation journal")
	}
}
