package resident

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func interruptedRecoveryFixture(t *testing.T, id, verifier, path, payload string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	archive := tar.NewWriter(&buffer)
	if err := archive.WriteHeader(&tar.Header{Name: "guest/library", Mode: 0700, Typeflag: tar.TypeDir}); err != nil {
		t.Fatal(err)
	}
	entries := map[string]string{
		"guest/archive-profile": string(coreWithPhotosArchive) + "\n",
		"guest/photos.dump":     "PGDMP" + strings.Repeat("x", 1024),
		"guest/identity.dump":   "PGDMP" + strings.Repeat("x", 1024),
		"guest/guest-capture":   id + "\n", "capture-complete": id + "\n",
		"controller/recovery.sha256": verifier,
		path:                         payload,
	}
	for _, name := range []string{"guest/compose.yaml", "guest/compose.access.yaml", "guest/photos-config.json", "guest/.env", "guest/.photos-admin.json", "guest/oauth-ca.pem", "guest/identity/compose.yaml", "guest/identity/.env", "guest/identity/routes.yaml", "guest/identity/ca.pem", "guest/identity/tls.pem", "guest/identity/tls.key", "guest/login-client.pat", "guest/oikela-home-portal/config.json", "guest/oikela-home-portal/oikela", "guest/oikela-home-portal/operation", "guest/oikela-home-portal.service", "controller/" + providerStateFile, "controller/" + providerSecretsFile, "controller/" + oidcSettingsFile, "controller/" + householdCertificateFile, "controller/" + householdIdentityFile, "controller/" + dnsCredentialsFile} {
		entries[name] = "fixture"
	}
	for name, value := range entries {
		if err := writeCaptureEntry(archive, name, []byte(value)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

// Interrupt a file copy, a verification header read or the final tar block.
type interruptedArchive struct {
	*bytes.Reader
	pass, interruptPass int
	lastBlock           bool
	interrupt           func()
}

func (r *interruptedArchive) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekStart && offset == 0 {
		r.pass++
	}
	return r.Reader.Seek(offset, whence)
}

func (r *interruptedArchive) Read(b []byte) (int, error) {
	n, err := r.Reader.Read(b)
	trigger := n >= 4096
	if r.pass == 2 {
		trigger = n == 512
	}
	if r.lastBlock {
		trigger = r.Len() == 0
	}
	if r.pass == r.interruptPass && r.interrupt != nil && trigger {
		r.interrupt()
		r.interrupt = nil
	}
	return n, err
}

func TestReplacementInterruptedPublication(t *testing.T) {
	verifier, err := prepareRecoveryVerifier("independent synthetic recovery password")
	if err != nil {
		t.Fatal(err)
	}
	const path = "guest/library/large.jpg"
	payload := strings.Repeat("x", 256<<10)
	data := interruptedRecoveryFixture(t, "abcdef0123456789abcdef01", verifier, path, payload)
	for _, tc := range []struct {
		name string
		pass int
		last bool
	}{
		{"extraction", 1, false}, {"verification", 2, false}, {"before publication", 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dest := filepath.Join(root, "review")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			src := &interruptedArchive{Reader: bytes.NewReader(data), interruptPass: tc.pass, lastBlock: tc.last, interrupt: cancel}
			err := publishRecovery(ctx, src, t.TempDir(), dest, recoveryFixtureDigest(data))
			if src.interrupt != nil {
				t.Fatal("interruption point not exercised")
			}
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected cancellation, got %v", err)
			}
			if !tc.last && src.Len() == 0 {
				t.Fatal("consumed remaining data after interruption")
			}
			if _, err := os.Lstat(dest); !os.IsNotExist(err) {
				t.Fatal("published interrupted output")
			}
			if err := publishRecovery(t.Context(), bytes.NewReader(data), t.TempDir(), dest, recoveryFixtureDigest(data)); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(dest, path))
			if err != nil || string(got) != payload {
				t.Fatal("retry lost original")
			}
			if err := publishRecovery(t.Context(), bytes.NewReader(data), t.TempDir(), dest, recoveryFixtureDigest(data)); !errors.Is(err, os.ErrExist) {
				t.Fatalf("repeat publication: %v", err)
			}
		})
	}
}

var _ io.ReadSeeker = (*interruptedArchive)(nil)
