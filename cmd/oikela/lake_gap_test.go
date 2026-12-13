//go:build linux

package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oikela/internal/proxmox"
)

// Negative reproducer for the legacy candidate, not a passing Lake Test.
// No provider operations run: the actual resume entry point cannot reconstruct
// its plan or connection authority after losing its only client files.
func TestLakeTestLegacyEnrollmentLosesItsOnlyJournalAndConnectionKey(t *testing.T) {
	for _, phase := range []string{"approved", "uploading", "waiting-create", "capturing-host-key", "verifying-guest"} {
		t.Run(phase, func(t *testing.T) {
			workstation := t.TempDir()
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(workstation, "config"))
			plan := proxmox.WorkloadPlan{Origin: "https://provider.example.test:8006", Node: "fixture", Kind: "qemu", Controller: true,
				ImageURL:      "https://cdimage.debian.org/images/cloud/trixie/20261123-2671/debian-13-genericcloud-amd64-20261123-2671.qcow2",
				ImageChecksum: strings.Repeat("a", 128), ImageStorage: "images", Storage: "disks", VMID: 9913, Name: "lake-fixture", Zone: "zone", Bridge: "private", Address: "192.168.50.21/24", Gateway: "192.168.50.1", Operator: "oikela", Boot: true}
			dir, record, err := prepareFreshController(context.Background(), plan, "images", nil)
			if err != nil {
				t.Fatal(err)
			}
			record.Phase = phase
			if err := saveFreshRecord(dir, record); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"enrollment.json", "controller-key", "controller-key.pub"} {
				if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
					t.Fatal("installer did not create its client-owned material:", err)
				}
			}
			if err := os.RemoveAll(workstation); err != nil {
				t.Fatal(err)
			}
			if _, _, err := connectFreshController(context.Background(), dir, nil, io.Discard, "", 0, nil); err == nil {
				t.Fatal("expected the legacy workstation-loss gap to reproduce")
			}
			t.Log("Current candidate fails The Lake Test at this client checkpoint; server-owned enrollment recovery is required.")
		})
	}
}
