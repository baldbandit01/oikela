package resident

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestOnlyNewerStableControllerReleasesAreOffered(t *testing.T) {
	for _, version := range []string{"0.2.18", "0.2.17", "0.2.19-rc.1", "development", "../../escape"} {
		if newerRelease("0.2.18", version) {
			t.Fatalf("accepted %q", version)
		}
	}
	if !newerRelease("0.2.9", "0.2.18") {
		t.Fatal("versions must be compared numerically")
	}
}

func TestControllerReleaseRequiresConfiguredHTTPS(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"version":"0.2.20","archive_sha256":"%s","notes":"Fixture release"}`, strings.Repeat("a", 64))
	})
	server := httptest.NewTLSServer(handler)
	defer server.Close()
	release, err := fetchControllerRelease(context.Background(), server.Client(), server.URL)
	if err != nil || release.Version != "0.2.20" {
		t.Fatalf("configured TLS channel failed: %v / %v", release, err)
	}
	for _, endpoint := range []string{"", strings.Replace(server.URL, "https://", "http://", 1), server.URL + "?secret=fixture"} {
		if _, err := fetchControllerRelease(context.Background(), server.Client(), endpoint); err == nil {
			t.Fatalf("unexpected success for endpoint %q", endpoint)
		}
	}
}

func TestUpdateExtractsOnlyVerifiedExecutable(t *testing.T) {
	var archive bytes.Buffer
	compressed := gzip.NewWriter(&archive)
	files := tar.NewWriter(compressed)
	for _, h := range []tar.Header{
		{Name: "../escape", Typeflag: tar.TypeReg, Size: 3},
		{Name: "oikela-linux-amd64", Typeflag: tar.TypeReg, Size: 3},
	} {
		if err := files.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if _, err := files.Write([]byte("bin")); err != nil {
			t.Fatal(err)
		}
	}
	if err := files.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(archive.Bytes())
	dir := t.TempDir()
	scratch := filepath.Join(dir, "work")
	if err := os.Mkdir(scratch, 0700); err != nil {
		t.Fatal(err)
	}
	binary, err := extractUpdateBinary(bytes.NewReader(archive.Bytes()), hex.EncodeToString(digest[:]), scratch)
	if data, readErr := os.ReadFile(binary); err != nil || readErr != nil || string(data) != "bin" {
		t.Fatalf("missing verified executable: %v / %v", err, readErr)
	}
	if _, err := os.Stat(filepath.Join(dir, "escape")); !os.IsNotExist(err) {
		t.Fatal("updated outside the intended directory")
	}
	if _, err := extractUpdateBinary(bytes.NewReader(archive.Bytes()), "incorrect", t.TempDir()); err == nil {
		t.Fatal("extracted an archive with an incorrect checksum")
	}
}

func TestFailedUpdateRestoresPreviousController(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			dir := t.TempDir()
			active, candidate := filepath.Join(dir, "oikela"), filepath.Join(dir, "candidate")
			for path, content := range map[string]string{active: "previous", candidate: "candidate"} {
				if err := os.WriteFile(path, []byte(content), 0700); err != nil {
					t.Fatal(err)
				}
			}
			var seen []string
			err := swapControllerBinary(active, candidate, func(version string) error {
				seen = append(seen, version)
				if version == "0.2.19" && fail {
					return fmt.Errorf("service did not start")
				}
				return nil
			}, "0.2.18", "0.2.19")
			got, readErr := os.ReadFile(active)
			want, checks := "candidate", []string{"0.2.19"}
			if fail {
				want, checks = "previous", []string{"0.2.19", "0.2.18"}
			}
			if (err != nil) != fail || readErr != nil || string(got) != want || !slices.Equal(seen, checks) {
				t.Fatalf("wrong update/rollback result: %q %v %v %v", got, seen, err, readErr)
			}
		})
	}
}

func TestControllerUpdateNoticeShowsReviewedVersionAndNotes(t *testing.T) {
	dir := t.TempDir()
	provider := &providerControl{dir: dir, version: "0.2.18"}
	release := controllerRelease{Version: "0.2.19", SHA256: strings.Repeat("a", 64), Notes: "Review update changes first."}
	if err := writeUpdateJSON(dir, releaseCheckFile, releaseCheck{At: time.Now(), Release: release}); err != nil {
		t.Fatal(err)
	}
	if got := provider.availableUpdate(); got != "0.2.19" {
		t.Fatalf("wrong update notification: %q", got)
	}
	response := httptest.NewRecorder()
	provider.updates(response, httptest.NewRequest("GET", "http://localhost/auth/updates", nil), "localhost", "fixture", true)
	if response.Code != 200 || !strings.Contains(response.Body.String(), release.Notes) ||
		strings.Contains(response.Body.String(), "Install version") {
		t.Fatal("update review must show the notes and restrict installation to the enrolled service")
	}
}
