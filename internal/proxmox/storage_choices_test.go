package proxmox

import (
	"testing"
)

func TestRecommendStorageByPurpose(t *testing.T) {
	stores := []NodeStorage{
		{ID: "disk-small", Active: true, Enabled: true, Content: "images", Available: 8 << 30},
		{ID: "disk-roomy", Active: true, Enabled: true, Content: "images", Available: 20 << 30},
		{ID: "offline", Active: false, Enabled: true, Content: "images,iso", Available: 200 << 30},
		{ID: "iso-local", Active: true, Enabled: true, Content: "iso", Available: 10 << 30},
		{ID: "imports", Active: true, Enabled: true, Type: "dir", Content: "import,vztmpl", Available: 5 << 30},
		{ID: "mixed", Active: true, Enabled: true, Type: "dir", Content: "import,iso", Available: 12 << 30},
	}
	got := RecommendStorage(stores)
	if len(got.Disks) != 2 || got.Disks[0].ID != "disk-roomy" || len(got.Images) != 1 || got.Images[0].ID != "imports" ||
		len(got.ISOs) != 2 || got.ISOs[0].ID != "mixed" {
		t.Fatalf("incorrect purpose recommendations: %+v", got)
	}
	target := EnrollmentTarget{VMID: 101, Node: "node", Zone: "zone", Bridge: "bridge", DiskStorage: "disk-roomy", ImageStorage: "imports", ISOStorage: "iso-local"}
	for _, grant := range append(target.AuditGrants(), target.ManagementGrants()...) {
		if grant.Path == "/storage/iso-local" {
			t.Fatal("ISO preference created an enrollment grant")
		}
	}
}
