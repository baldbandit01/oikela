//go:build linux

package main

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http/httptest"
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
			plan := legacyControllerPlan()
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

func legacyControllerPlan() proxmox.WorkloadPlan {
	return proxmox.WorkloadPlan{Origin: "https://provider.example.test:8006", Node: "fixture", Kind: "qemu", Controller: true,
		ImageURL:      "https://cdimage.debian.org/images/cloud/trixie/20261123-2671/debian-13-genericcloud-amd64-20261123-2671.qcow2",
		ImageChecksum: strings.Repeat("a", 128), ImageStorage: "images", Storage: "disks", VMID: 9913, Name: "lake-fixture", Zone: "zone", Bridge: "private", Address: "192.168.50.21/24", Gateway: "192.168.50.1", Operator: "oikela", Boot: true}

}

func TestPublicCAInEnrollmentRecord(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	if _, _, err := prepareFreshController(t.Context(), legacyControllerPlan(), "images", []byte("invalid")); err == nil {
		t.Fatal("accepted an invalid certificate file")
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatal("invalid certificate created enrollment state")
	}
	server := httptest.NewTLSServer(nil)
	defer server.Close()
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	mixed := append([]byte("fixture note\n"), cert...)
	dir, record, err := prepareFreshController(t.Context(), legacyControllerPlan(), "images", mixed)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "enrollment.json"))
	var saved freshEnrollment
	if err != nil || json.Unmarshal(data, &saved) != nil || string(saved.ProviderCA) != string(cert) || string(record.ProviderCA) != string(cert) {
		t.Fatal("installer retained unrelated certificate file contents")
	}
	record.ProviderCA = []byte("invalid")
	if err := saveFreshRecord(dir, record); err != nil {
		t.Fatal(err)
	}
	if _, _, err := connectFreshController(t.Context(), dir, nil, io.Discard, "", 0, nil); err == nil || !strings.Contains(err.Error(), "valid certificate") {
		t.Fatal("resume did not stop at invalid trust material")
	}
}
