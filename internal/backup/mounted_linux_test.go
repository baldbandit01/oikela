//go:build linux

package backup

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestMountedDiscoveryExcludesRootAndUnapprovedMounts(t *testing.T) {
	const inventory = `1 0 8:1 / / rw - ext4 /dev/vda1 rw
2 1 8:1 / /mnt/system-copy rw - ext4 /dev/vda1 rw
3 1 8:2 / /mnt/household\040backup rw - ext4 /dev/vdb1 rw
4 1 8:3 / /media/read-only ro - ext4 /dev/vdc1 rw
5 1 8:4 /private /mnt/bind rw - ext4 /dev/vdd1 rw
6 1 0:65 / /mnt/network rw - nfs4 nas:/export rw
7 1 0:66 / /mnt/temporary rw - tmpfs tmpfs rw
8 1 8:5 / /boot rw - ext4 /dev/vde1 rw
`
	entries, err := readMountedEntries(strings.NewReader(inventory))
	if err != nil {
		t.Fatal(err)
	}
	available := availableMountedEntries(entries)
	if len(available) != 2 || available[0].Path != "/mnt/household backup" || available[1].Filesystem != "nfs4" {
		t.Fatalf("unexpected discovery: %+v", available)
	}
}

func TestMountedBackupLifecycle(t *testing.T) {
	mountPath := os.Getenv("OIKELA_MOUNT_FIXTURE")
	binary := os.Getenv("OIKELA_KOPIA_FIXTURE")
	if mountPath == "" || binary == "" {
		t.Skip("requires a disposable isolated mount and verified Kopia binary")
	}
	if !strings.HasPrefix(mountPath, "/mnt/oikela-mounted-rehearsal.") || !digestMatches(binary, binaryDigest) {
		t.Fatal("unexpected mounted backup fixture")
	}
	destinations, err := DiscoverMountedDestinations()
	if err != nil {
		t.Fatal(err)
	}
	var mount MountedDestination
	for _, candidate := range destinations {
		if candidate.Path == mountPath {
			mount = candidate
			break
		}
	}
	if mount.Filesystem != "ext4" || !strings.HasPrefix(mount.Source, "/dev/loop") {
		t.Fatal("the reviewed test mount is absent")
	}
	const repositoryID = "abcdef0123456789abcdef01"
	const receiptID = "fedcba0123456789abcdef01"
	binding, err := NewMountedBinding(mount, repositoryID, "fixture-backup-password-is-independent")
	if err != nil {
		t.Fatal(err)
	}
	if err := PrepareMountedRepository(binding); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	client, err := NewClient(binary, work, binding)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := client.InitializeMounted(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := client.VerifyDestination(ctx, repositoryID, "mounted-file-verification"); err != nil {
		t.Fatal(err)
	}
	payload := []byte("independent household backup fixture")
	receipt, err := client.Capture(ctx, receiptID, "", func(w io.Writer) error {
		_, err := w.Write(payload)
		return err
	}, func(r io.Reader) error {
		restored, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		if !bytes.Equal(restored, payload) {
			t.Error("restored capture differed")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	recovery, err := NewClient(binary, t.TempDir(), binding)
	if err != nil {
		t.Fatal(err)
	}
	var restored bytes.Buffer
	if err := recovery.Retrieve(ctx, receipt.SnapshotID, &restored); err != nil {
		t.Fatal(err)
	}
	if err := recovery.Close(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(restored.Bytes(), payload) {
		t.Fatal("independent retrieval did not match")
	}
	if err := unix.Unmount(mountPath, 0); err != nil {
		t.Fatal(err)
	}
	if fallback, err := NewClient(binary, t.TempDir(), binding); err == nil {
		fallback.Close()
		t.Fatal("accepted the absent backup mount")
	}
	if _, err := os.Stat(filepath.Join(mountPath, "oikela-backup-"+repositoryID)); !os.IsNotExist(err) {
		t.Fatal("backup repository appeared on the system disk")
	}
}

func TestMountedSetupCapacityAndRetry(t *testing.T) {
	dir := t.TempDir()
	mount, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer mount.Close()
	fd := int(mount.Fd())
	if _, err := mountStats(fd); err != nil {
		t.Fatal(err)
	}
	if _, err := mountStats(-1); err == nil {
		t.Fatal("unavailable storage returned capacity")
	}
	const name = "oikela-backup-test"
	available := unix.Statfs_t{Bsize: 4096, Blocks: 100, Bfree: 50, Bavail: 25, Files: 100, Ffree: 10}
	for test, change := range map[string]func(*unix.Statfs_t){
		"reserved blocks only":                    func(s *unix.Statfs_t) { s.Bavail = 0 },
		"no available entries":                    func(s *unix.Statfs_t) { s.Ffree = 0 },
		"no room for marker":                      func(s *unix.Statfs_t) { s.Ffree = 1 },
		"missing block size":                      func(s *unix.Statfs_t) { s.Bsize = 0 },
		"impossible free space":                   func(s *unix.Statfs_t) { s.Bfree = s.Blocks + 1 },
		"negative available reported as unsigned": func(s *unix.Statfs_t) { s.Bavail = ^uint64(0) },
		"unknown size":                            func(s *unix.Statfs_t) { s.Blocks = 0 },
	} {
		t.Run(test, func(t *testing.T) {
			stats := available
			change(&stats)
			if created, err := createBackupDirectory(fd, name, stats); created || err == nil || !strings.Contains(err.Error(), "try again") {
				t.Fatalf("unexpected result %v %v", created, err)
			}
			if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
				t.Fatal("capacity denial left a folder behind")
			}
		})
	}
	available.Files, available.Ffree = 0, 0 // File counts unavailable on some mounts.
	if created, err := createBackupDirectory(fd, name, available); !created || err != nil {
		t.Fatalf("retry failed %v", err)
	}
	if created, err := createBackupDirectory(fd, name, available); created || err != nil {
		t.Fatal("existing folder treated as newly owned")
	}
}

func TestMountedSetupRefusesUnavailableDestination(t *testing.T) {
	path := t.TempDir()
	absent := MountedDestination{Path: path, Device: "8:3", Filesystem: "ext4", Source: "/dev/fixture", Root: "/"}
	if err := CheckMountedSpace(absent); err == nil {
		t.Fatal("checked capacity on underlying directory")
	}
	if err := PrepareMountedRepository(Binding{Mount: &absent, RepositoryID: "0123456789abcdef01234567"}); err == nil {
		t.Fatal("created a repository outside a reviewed mount")
	}
	if entries, err := os.ReadDir(path); err != nil || len(entries) != 0 {
		t.Fatal("changed the underlying directory")
	}
}

// Run genuine Kopia commands against a private temporary directory. Only the
// full filesystem report is synthetic. No loop device or actual disk filling.
func TestFullDriveReconcilesCommittedCapture(t *testing.T) {
	binary := os.Getenv("OIKELA_TEST_KOPIA")
	if binary == "" {
		t.Skip("requires the pinned Kopia fixture")
	}
	if !digestMatches(binary, binaryDigest) {
		t.Fatal("unexpected Kopia fixture")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	c, err := NewClient(binary, t.TempDir(), Binding{Password: "synthetic-local-repository"})
	if err != nil {
		t.Fatal(err)
	}
	c.repository, err = os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.InitializeMounted(ctx); err != nil {
		t.Fatal(err)
	}
	const id = "0123456789abcdef01234567"
	const series = "fedcba9876543210fedcba98"
	const archive = "household fixture"
	produced, verified, checks := 0, 0, 0
	produce := func(w io.Writer) error { produced++; _, err := io.WriteString(w, archive); return err }
	verify := func(r io.Reader) error {
		verified++
		b, err := io.ReadAll(r)
		if err == nil && string(b) != archive {
			t.Error("unexpected household data")
		}
		return err
	}
	full := func(f *os.File) error {
		checks++
		if f != c.repository {
			t.Error("checked a different filesystem")
		}
		return checkWriteCapacity(unix.Statfs_t{Bsize: 4096, Blocks: 100, Bfree: 5, Bavail: 0})
	}
	if receipt, err := c.capture(ctx, id, series, produce, verify, full); err != ErrDestinationFull || receipt != (Receipt{}) || checks != 1 || produced != 0 || verified != 0 {
		t.Fatalf("full drive did not stop new capture: %v", err)
	}
	first, err := c.Capture(ctx, id, series, produce, verify)
	if err != nil || first.SnapshotID == "" || produced != 1 || verified != 1 {
		t.Fatalf("retry: %v", err)
	}
	again, err := c.capture(ctx, id, series, produce, verify, full)
	if err != nil || again != first || checks != 1 || produced != 1 || verified != 2 {
		t.Fatalf("reconciliation: %v", err)
	}
}
