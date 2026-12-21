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

func recoveryFixtureDigest(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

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
	for _, tc := range []struct {
		name    string
		space   unix.Statfs_t
		problem string
	}{
		{"exact", unix.Statfs_t{Frsize: 4096, Bavail: 3, Files: 100, Ffree: 6}, ""},
		{"blocks", unix.Statfs_t{Frsize: 4096, Bavail: 2, Bfree: 10}, "free space"},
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
	// The extracted files fit three target blocks only when the temporary
	// archive occupies a different drive. These are modeled budgets, not a
	// promise about filesystem metadata or application startup.
	separate := unix.Statfs_t{Bsize: 4096, Bavail: 3}
	shared := separate
	archiveBlocks := uint64((buf.Len() + 4095) / 4096)
	if archiveBlocks >= shared.Bavail {
		t.Fatal("fixture archive unexpectedly consumes the whole target")
	}
	shared.Bavail -= archiveBlocks
	if err := checkRecoverySpace(bytes.NewReader(buf.Bytes()), shared); err == nil || !strings.Contains(err.Error(), "free space") {
		t.Fatalf("shared-drive estimate: %v", err)
	}
	if err := checkRecoverySpace(bytes.NewReader(buf.Bytes()), separate); err != nil {
		t.Fatalf("separate-drive estimate: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := checkRecoverySpace(recoveryReader{bytes.NewReader(buf.Bytes()), ctx}, unix.Statfs_t{Bsize: 4096, Bavail: 3}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled inspection: %v", err)
	}
}

func TestRecoveryReceiptRecheckedBeforePublication(t *testing.T) {
	verifier, err := prepareRecoveryVerifier("synthetic fixture recovery phrase")
	if err != nil {
		t.Fatal(err)
	}
	const file = "guest/library/large.jpg"
	data := fixtureProfileArchive(t, "0102030405060708090a0b0c", verifier, "", string(coreWithPhotosArchive)+"\n", false,
		map[string]string{file: strings.Repeat("x", 8192)})
	digest := recoveryFixtureDigest(data)
	corrupt := bytes.Clone(data)
	last := bytes.LastIndex(corrupt, []byte(strings.Repeat("x", 1024)))
	if last < 0 {
		t.Fatal("missing payload")
	}
	corrupt[last] ^= 1
	root := t.TempDir()
	target := filepath.Join(root, "restored")
	if err := publishRecovery(t.Context(), bytes.NewReader(corrupt), t.TempDir(), target, digest); err == nil || !strings.Contains(err.Error(), "temporary archive changed") {
		t.Fatalf("corrupt temporary data: %v", err)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatal("corrupt point published")
	}
	// A damaged trailing block after the logical tar end must still be
	// compared with the independent receipt, even if tar readers ignore it.
	padding := append(bytes.Clone(data), make([]byte, 512)...)
	padding[len(padding)-1] = 1
	if err := publishRecovery(t.Context(), bytes.NewReader(padding), t.TempDir(), target, digest); err == nil || !strings.Contains(err.Error(), "temporary archive changed") {
		t.Fatalf("corrupt trailing padding: %v", err)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatal("padding corruption published")
	}
	if err := publishRecovery(t.Context(), bytes.NewReader(data), t.TempDir(), target, digest); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(target, file))
	if err != nil || string(got) != strings.Repeat("x", 8192) {
		t.Fatal("verified recovery lost fixture file")
	}
}
