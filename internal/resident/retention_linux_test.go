package resident

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
)

// #61. Characterize routine deletion authority only inside a repository
// created for this test. An offline comparison uses the same physical disk.
func TestDisposableRetentionBoundary(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	lab := t.TempDir()
	binary, binding, start, stop := disposableRepository(t, ctx, lab)
	const password = "synthetic recovery for retention fixture"
	const photo = "guest/library/sample"
	verifier, err := prepareRecoveryVerifier(password)
	if err != nil {
		t.Fatal(err)
	}
	writer, err := backup.NewClient(binary, t.TempDir(), binding)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	var receipts []backup.Receipt
	versions := []string{"original", "edited"}
	for i, value := range versions {
		id := fmt.Sprintf("%024x", i+1)
		archive := retentionArchive(t, id, verifier, photo, value)
		point, err := writer.Capture(ctx, id, strings.Repeat("a", 24), func(w io.Writer) error { _, err := w.Write(archive); return err }, func(r io.Reader) error {
			return verifyHouseholdArchiveProfile(r, id, verifier, true, coreWithPhotosArchive)
		})
		if err != nil {
			t.Fatal(err)
		}
		receipts = append(receipts, point)
	}
	if receipts[0].SnapshotID == receipts[1].SnapshotID {
		t.Fatal("expected two points")
	}
	verify := func(i int, available bool) {
		t.Helper()
		dest := filepath.Join(t.TempDir(), "home")
		err := RecoverHouseholdArchive(ctx, binding, receipts[i], dest, filepath.Dir(binary), 8<<20)
		if !available {
			if err == nil || err.Error() != "the selected snapshot is unavailable to this recovery account" {
				t.Fatal("missing receipt failed for an unexpected reason")
			}
			if _, err := os.Stat(dest); !os.IsNotExist(err) {
				t.Fatal("missing receipt published a directory")
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dest, photo))
		if err != nil || string(data) != versions[i] {
			t.Fatal("wrong version restored")
		}
		secret, err := os.ReadFile(filepath.Join(dest, "controller/recovery.sha256"))
		if err != nil || !matchesRecoveryPassword(string(secret), password) {
			t.Fatal("incorrect recovery verifier")
		}
	}
	stop()
	repo := filepath.Join(lab, "repository")
	objects := filepath.Join(repo, "objects")
	offline := filepath.Join(lab, "offline")
	if err := os.CopyFS(offline, os.DirFS(objects)); err != nil {
		t.Fatal(err)
	}
	stop = start()
	verify(0, true)
	verify(1, true)

	// Use the ordinary server binding with its own fresh client config.
	// No admin config or path to the offline comparison goes to the CLI.
	dir := t.TempDir()
	client, err := backup.NewClient(binary, dir, binding)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err := client.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	deletePoint := func(point backup.Receipt) error {
		cmd := exec.CommandContext(ctx, binary, "--config-file="+filepath.Join(dir, "repository.config"), "--no-use-keyring", "--no-persist-credentials", "--disable-file-logging", "--no-progress", "snapshot", "delete", "--delete", point.SnapshotID)
		cmd.Dir = dir
		cmd.Env = []string{"HOME=" + dir, "KOPIA_PASSWORD=" + binding.Password, "XDG_CACHE_HOME=" + dir, "XDG_CONFIG_HOME=" + dir}
		return cmd.Run()
	}
	for i, point := range receipts {
		if err := deletePoint(point); err != nil {
			t.Fatalf("routine deletion behavior changed at point %d, reassess the fixture: %v", i+1, err)
		}
		verify(i, false)
		if i == 0 {
			verify(1, true)
		}
	}
	stop()
	stop = start()
	verify(0, false)
	verify(1, false)
	stop()
	// Preserve the post-deletion repository separately. Restart with the
	// offline object tree and a cold cache to test exact receipt recovery.
	for _, name := range []string{"objects", "cache"} {
		if err := os.Rename(filepath.Join(repo, name), filepath.Join(lab, "after-"+name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Rename(offline, objects); err != nil {
		t.Fatal(err)
	}
	stop = start()
	defer stop()
	verify(0, true)
	verify(1, true)
}

// Build only the synthetic entries required for a recoverable Photos point.
// Keep this fixture independent of the older recovery-branch test helper.
func retentionArchive(t *testing.T, id, verifier, photo, value string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	w := tar.NewWriter(&buffer)
	if err := w.WriteHeader(&tar.Header{Name: "guest/library", Mode: 0700, Typeflag: tar.TypeDir}); err != nil {
		t.Fatal(err)
	}
	entries := map[string]string{
		"guest/archive-profile":                  string(coreWithPhotosArchive) + "\n",
		"guest/identity.dump":                    "PGDMP" + strings.Repeat("x", 1024),
		"guest/photos.dump":                      "PGDMP" + strings.Repeat("x", 1024),
		"guest/guest-capture":                    id + "\n",
		"controller/recovery.sha256":             verifier,
		"capture-complete":                       id + "\n",
		"controller/" + providerStateFile:        "fixture",
		"controller/" + providerSecretsFile:      "fixture",
		"controller/" + oidcSettingsFile:         "fixture",
		"controller/" + householdCertificateFile: "fixture",
		"controller/" + householdIdentityFile:    "fixture",
		"controller/" + dnsCredentialsFile:       "fixture",
		photo:                                    value,
	}
	for _, name := range []string{"identity/compose.yaml", "identity/.env", "identity/routes.yaml", "identity/ca.pem", "identity/tls.pem", "identity/tls.key", "login-client.pat", "oikela-home-portal/config.json", "oikela-home-portal/oikela", "oikela-home-portal/operation", "oikela-home-portal.service", "compose.yaml", "compose.access.yaml", "photos-config.json", ".env", ".photos-admin.json", "oauth-ca.pem"} {
		entries["guest/"+name] = "fixture"
	}
	for name, content := range entries {
		if err := writeCaptureEntry(w, name, []byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
