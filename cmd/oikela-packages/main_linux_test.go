//go:build linux

package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackageStateDirSelection(t *testing.T) {
	if packageStateDir("compute", false, "") != "/var/lib/oikela/host-packages" ||
		packageStateDir("storage", false, "") != "/var/lib/oikela/host-packages" ||
		packageStateDir("compute-storage", false, "") != "/var/lib/oikela/compute-storage-packages" ||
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
