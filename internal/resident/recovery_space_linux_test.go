package resident

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestPrivateRecoveryArchive(t *testing.T) {
	root := t.TempDir()
	private := filepath.Join(root, "private")
	if err := os.Mkdir(private, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "alias")
	if err := os.Symlink(private, link); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"relative", link, filepath.Join(root, "missing")} {
		if f, err := privateRecoveryArchive(bad); err == nil {
			f.Close()
			t.Fatal("accepted unsuitable location")
		}
	}
	f, err := privateRecoveryArchive(private)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString("synthetic"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(f.Name()); !os.IsNotExist(err) {
		t.Fatal("archive is still reachable by name")
	}
	info, err := f.Stat()
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("unsafe archive permissions")
	}
	if err := os.Chmod(private, 0755); err != nil {
		t.Fatal(err)
	}
	if f, err := privateRecoveryArchive(private); err == nil {
		f.Close()
		t.Fatal("accepted shared scratch directory")
	}
}

func TestRecoverySpaceBoundaries(t *testing.T) {
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, entry := range []struct {
		name string
		size int
	}{{"guest/library/first", 1}, {"guest/library/second", 4097}, {"guest/empty", 0}} {
		if err := writeCaptureEntry(w, entry.name, make([]byte, entry.size)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.WriteHeader(&tar.Header{Name: "guest/library/", Typeflag: tar.TypeDir}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	// Three data blocks. Three files, two parent directories (including
	// one declared after its children), and one publication directory.
	for _, tc := range []struct {
		name    string
		space   unix.Statfs_t
		problem string
	}{
		{"exact", unix.Statfs_t{Frsize: 4096, Bavail: 3, Files: 100, Ffree: 6}, ""},
		{"blocks", unix.Statfs_t{Frsize: 4096, Bsize: 8192, Bavail: 2, Bfree: 10}, "free space"},
		{"entries", unix.Statfs_t{Bsize: 4096, Bavail: 3, Files: 100, Ffree: 5}, "file entries"},
		{"dynamic inodes", unix.Statfs_t{Bsize: 4096, Bavail: 3}, ""},
		{"no block size", unix.Statfs_t{}, "block size"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := checkRecoverySpace(bytes.NewReader(buf.Bytes()), tc.space)
			if tc.problem == "" && err != nil || tc.problem != "" && (err == nil || !strings.Contains(err.Error(), tc.problem)) {
				t.Fatalf("unexpected estimate: %v", err)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := checkRecoverySpace(recoveryReader{bytes.NewReader(buf.Bytes()), ctx}, unix.Statfs_t{Bsize: 4096, Bavail: 3}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled inspection: %v", err)
	}
}

func TestRecoverySeparateArchiveBudget(t *testing.T) {
	load := libraryLoad{files: 100, people: 8, editEvery: 11, padding: 30000}
	files, expected := load.build(t, 1)
	verifier, err := prepareRecoveryVerifier("independent recovery fixture")
	if err != nil {
		t.Fatal(err)
	}
	data := fixtureProfileArchive(t, "0102030405060708090a0b0c", verifier, "", string(coreWithPhotosArchive)+"\n", false, files)
	// Model a 4 MiB target with and without the archive's own allocation.
	const block = 4096
	budget := unix.Statfs_t{Bsize: block, Bavail: 1024, Files: 2048, Ffree: 1024}
	shared := budget
	archiveBlocks := uint64((len(data) + block - 1) / block)
	if archiveBlocks > budget.Bavail {
		t.Fatal("unexpected fixture size")
	}
	shared.Bavail -= archiveBlocks
	if err := checkRecoverySpace(bytes.NewReader(data), shared); err == nil || !strings.Contains(err.Error(), "free space") {
		t.Fatalf("shared storage: %v", err)
	}
	if err := checkRecoverySpace(bytes.NewReader(data), budget); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "restored")
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	corrupt := bytes.Clone(data)
	// Damage the last large JPEG without changing a tar header or size.
	last := bytes.LastIndex(corrupt, []byte(strings.Repeat("x", 8192)))
	if last < len(data)/2 {
		t.Fatal("missing late payload")
	}
	corrupt[last] ^= 1
	if err := publishRecovery(t.Context(), bytes.NewReader(corrupt), t.TempDir(), target, digest); err == nil || !strings.Contains(err.Error(), "temporary archive changed") {
		t.Fatalf("corrupt temporary data: %v", err)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatal("corrupt point published")
	}
	if err := publishRecovery(t.Context(), bytes.NewReader(data), t.TempDir(), target, digest); err != nil {
		t.Fatal(err)
	}
	if err := expected.check(filepath.Join(target, "guest/library")); err != nil {
		t.Fatal(err)
	}
	t.Logf("modeled target=%d bytes archive=%d bytes verified files=%d", budget.Bavail*block, len(data), len(expected))
}
