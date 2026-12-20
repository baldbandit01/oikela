package resident

import (
	"strings"
	"testing"

	"oikela/internal/backup"
	"oikela/internal/proxmox"
)

func TestReviewedBackupDestination(t *testing.T) {
	drive := backup.MountedDestination{Path: "/mnt/copy", Source: "/dev/fixture", Device: "8:2", Filesystem: "ext4", Root: "/"}
	key := mountKey(drive)
	if got, err := reviewedDestination([]backup.MountedDestination{drive}, key); err != nil || got != drive {
		t.Fatal("matching drive unavailable")
	}
	for _, field := range []string{"Path", "Source", "Device", "Filesystem", "Root"} {
		other := drive
		switch field {
		case "Path":
			other.Path = "/mnt/new"
		case "Source":
			other.Source = "/dev/new"
		case "Device":
			other.Device = "8:3"
		case "Filesystem":
			other.Filesystem = "xfs"
		case "Root":
			other.Root = "/other"
		}
		if _, err := reviewedDestination([]backup.MountedDestination{other}, key); err == nil {
			t.Errorf("ignored changed %s", field)
		}
	}
	for _, inventory := range [][]backup.MountedDestination{nil, {drive, drive}} {
		if _, err := reviewedDestination(inventory, key); err == nil || len(mountChoices(inventory)) != 0 {
			t.Fatal("missing or ambiguous drive accepted")
		}
	}
	if _, err := reviewedDestination([]backup.MountedDestination{drive}, drive.Path); err == nil {
		t.Fatal("path alone authorized a new repository")
	}
}

func TestHomeStorageGuidance(t *testing.T) {
	m := homeStoragePage{Home: &homeIntent{Access: "private"}, Storage: proxmox.NodeStorage{ID: "disks", Available: 32 << 30}, CSRF: "test-token"}
	render := func() string {
		t.Helper()
		var out strings.Builder
		if err := setupCheckpoint.ExecuteTemplate(&out, "home-storage", m); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	check := func(body string, want, absent []string) {
		t.Helper()
		for _, s := range want {
			if !strings.Contains(body, s) {
				t.Errorf("missing %q", s)
			}
		}
		for _, s := range absent {
			if strings.Contains(body, s) {
				t.Errorf("unexpected %q", s)
			}
		}
	}
	check(render(), []string{"can’t see a usable backup drive", "Check for drives again", "Protection is incomplete", "Advanced · Connect"}, []string{"<details open>", "verify-mounted-backup", "Review your home"})
	m.DiscoveryFailed = true
	check(render(), []string{"couldn’t check for connected drives"}, []string{"can’t see a usable backup drive"})
	m.DiscoveryFailed = false
	drive := backup.MountedDestination{Path: "/mnt/copy", Source: "private-source", Filesystem: "ext4"}
	share := backup.MountedDestination{Path: "/srv/share", Source: "private-endpoint", Filesystem: "nfs4"}
	m.Mounts = mountChoices([]backup.MountedDestination{drive, share})
	body := render()
	checkPasswordControl(t, body, "drive-password", "backup drive password")
	checkPasswordControl(t, body, "drive-repeat", "backup drive password confirmation")
	checkPasswordControl(t, body, "service-password", "backup service password")
	check(body, []string{"Attached storage · /mnt/copy", "Network storage · /srv/share", "shares a physical drive", mountKey(drive), "won’t format"}, []string{"private-source", "private-endpoint", " checked", "Review your home"})
	forms := strings.Split(body, "</form>")
	if len(forms) != 3 {
		t.Fatalf("expected two separate destination forms, got %d", len(forms)-1)
	}
	for _, form := range forms[:2] {
		check(form, []string{`name="csrf" value="test-token"`, `name="primary_storage" value="disks"`}, nil)
	}
	check(forms[0], []string{"verify-mounted-backup"}, []string{"backup_url", "backup_password"})
	check(forms[1], []string{"verify-backup"}, []string{"mount_password", "backup_mount"})
	m.Action = "verify-backup"
	m.Backup = &homeBackupOperation{Phase: "connecting", Destination: "https://backup.example", Proof: "secret-proof", Fingerprint: "private-fingerprint"}
	m.Error = "Could not connect"
	check(render(), []string{"<details open>", "Could not connect", "https://backup.example"}, []string{"secret-proof", "private-fingerprint", "Review your home"})
	m.Error = ""
	m.Action = ""
	m.Backup.Phase = "verifying"
	check(render(), []string{"Resume protection check", "https://backup.example"}, []string{"verify-mounted-backup", "verify-backup", "Review your home"})
	m.Backup.Phase = "verified"
	check(render(), []string{"Backup destination verified", "first household backup still needs", "Review your home"}, []string{"retry-backup", "verify-mounted-backup", "secret-proof"})
	m.Storage = proxmox.NodeStorage{}
	check(render(), []string{"couldn’t confirm enough space"}, []string{"Review your home", "verify-backup", "verify-mounted-backup"})
}
