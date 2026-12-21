package resident

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCoreArchiveExcludesPhotosFiles(t *testing.T) {
	verifier, err := prepareRecoveryVerifier("synthetic fixture recovery phrase")
	if err != nil {
		t.Fatal(err)
	}
	const id = "abcdef0123456789abcdef01"
	for _, path := range []string{"guest/.env", "guest/.photos-admin.json", "guest/oauth-ca.pem", "guest/photos-config.json", "guest/photos.dump", "guest/compose.yaml", "guest/compose.access.yaml", "guest/library/original.jpg", "guest/.photos-admin.json/nested"} {
		t.Run(path, func(t *testing.T) {
			data := fixtureProfileArchive(t, id, verifier, "", string(coreOnlyArchive)+"\n", false, map[string]string{path: "unexpected Photos data"})
			if err := verifyHouseholdArchiveProfile(bytes.NewReader(data), id, verifier, true, coreOnlyArchive); !errors.Is(err, errInvalidHouseholdArchive) {
				t.Error("accepted Photos material during core verification")
			}
			dest := filepath.Join(t.TempDir(), "output")
			if err := publishRecovery(t.Context(), bytes.NewReader(data), t.TempDir(), dest, recoveryFixtureDigest(data)); !errors.Is(err, errInvalidHouseholdArchive) {
				t.Errorf("recovery did not reject the mixed archive: %v", err)
			}
			if _, err := os.Lstat(dest); !os.IsNotExist(err) {
				t.Fatal("published a mixed archive")
			}
		})
	}
	for _, profile := range []householdArchiveProfile{coreOnlyArchive, coreWithPhotosArchive} {
		data := fixtureProfileArchive(t, id, verifier, "", string(profile)+"\n", false, nil)
		dest := filepath.Join(t.TempDir(), "output")
		if err := publishRecovery(t.Context(), bytes.NewReader(data), t.TempDir(), dest, recoveryFixtureDigest(data)); err != nil {
			t.Fatalf("%s: %v", profile, err)
		}
		if _, err := os.Stat(filepath.Join(dest, "guest", "identity", ".env")); err != nil {
			t.Fatal("missing core identity settings")
		}
	}
}

func TestCoreStreamStopsBeforePhotosEntry(t *testing.T) {
	const id = "abcdef0123456789abcdef01"
	const marker = "private fixture content"
	for _, path := range []string{".env", ".photos-admin.json", "oauth-ca.pem", "library/one.jpg", "identity/.env"} {
		t.Run(path, func(t *testing.T) {
			var raw bytes.Buffer
			src := tar.NewWriter(&raw)
			if err := writeCaptureEntry(src, path, []byte(marker)); err != nil {
				t.Fatal(err)
			}
			if err := writeCaptureEntry(src, "guest-capture", []byte(id+"\n")); err != nil {
				t.Fatal(err)
			}
			if err := src.Close(); err != nil {
				t.Fatal(err)
			}
			for _, profile := range []householdArchiveProfile{coreOnlyArchive, coreWithPhotosArchive, legacyPhotosArchive} {
				var out bytes.Buffer
				dst := tar.NewWriter(&out)
				err := appendGuestCapture(dst, bytes.NewReader(raw.Bytes()), id, profile)
				if profile == coreOnlyArchive && path != "identity/.env" {
					if !errors.Is(err, errInvalidHouseholdArchive) || out.Len() != 0 {
						t.Fatal("unexpected Photos entry reached the core backup stream")
					}
					continue
				}
				if err != nil || dst.Close() != nil || !strings.Contains(out.String(), marker) {
					t.Fatalf("allowed entry missing for %s", profile)
				}
			}
		})
	}
}

func TestCoreStreamStopsAfterValidPrefix(t *testing.T) {
	const id = "abcdef0123456789abcdef01"
	var raw, out bytes.Buffer
	src := tar.NewWriter(&raw)
	if err := writeCaptureEntry(src, "identity/.env", []byte("valid core entry")); err != nil {
		t.Fatal(err)
	}
	if err := src.WriteHeader(&tar.Header{Name: "library", Typeflag: tar.TypeDir, Mode: 0700}); err != nil {
		t.Fatal(err)
	}
	if err := src.Close(); err != nil {
		t.Fatal(err)
	}
	dst := tar.NewWriter(&out)
	if err := appendGuestCapture(dst, bytes.NewReader(raw.Bytes()), id, coreOnlyArchive); !errors.Is(err, errInvalidHouseholdArchive) {
		t.Fatalf("reserved directory did not stop stream: %v", err)
	}
	if err := dst.Close(); err != nil {
		t.Fatal(err)
	}
	reader := tar.NewReader(bytes.NewReader(out.Bytes()))
	entry, err := reader.Next()
	if err != nil || entry.Name != "guest/identity/.env" {
		t.Fatalf("valid prefix missing: %v", err)
	}
	if _, err := reader.Next(); err != io.EOF {
		t.Fatalf("unexpected entry after valid prefix: %v", err)
	}
}
