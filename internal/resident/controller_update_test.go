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

type releaseTransport func(*http.Request) (*http.Response, error)

func (f releaseTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGitHubLatestBindsManifestAndArchive(t *testing.T) {
	hash := strings.Repeat("a", 64)
	manifest := fmt.Sprintf(`{"version":"0.2.20","archive_sha256":"%s","notes":"Fixture release"}`, hash)
	latest := fmt.Sprintf(`{"tag_name":"v0.2.20","draft":false,"prerelease":false,"assets":[
        {"name":"controller-release.json","state":"uploaded","digest":"sha256:%x"},
        {"name":"oikela-0.2.20-linux-amd64.tar.gz","state":"uploaded","digest":"sha256:%s"}]}`, sha256.Sum256([]byte(manifest)), hash)
	cdn := "https://release-assets.githubusercontent.com/asset?signature=private"
	for _, tc := range []struct{ name, api, body, location string }{
		{"valid", latest, manifest, cdn},
		{"draft", strings.Replace(latest, "false", "true", 1), manifest, cdn},
		{"preview", strings.Replace(latest, "v0.2.20", "v0.2.20-rc.1", 1), manifest, cdn},
		{"bad digest", strings.Replace(latest, hash, strings.Repeat("b", 64), 1), manifest, cdn},
		{"wrong tag", strings.Replace(latest, "v0.2.20", "v0.2.21", 1), manifest, cdn},
		{"tampered", latest, manifest + " ", cdn},
		{"truncated", latest, manifest[:20], cdn},
		{"oversize", latest, manifest + strings.Repeat(" ", 81<<10), cdn},
		{"user", latest, manifest, strings.Replace(cdn, "//", "//user@", 1)},
		{"downgrade", latest, manifest, strings.Replace(cdn, "https", "http", 1)},
		{"untrusted", latest, manifest, "https://other.test/file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Referer") != "" {
					t.Error("leaked header")
				}
				switch r.URL.Path {
				case "/repos/baldbandit01/oikela/releases/latest":
					fmt.Fprint(w, tc.api)
				case "/baldbandit01/oikela/releases/download/v0.2.20/controller-release.json":
					http.Redirect(w, r, tc.location, 302)
				case "/asset":
					fmt.Fprint(w, tc.body)
				default:
					t.Errorf("unexpected URL %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			client := server.Client()
			tls := client.Transport
			client.Transport = releaseTransport(func(r *http.Request) (*http.Response, error) {
				req := r.Clone(r.Context())
				req.URL.Host = server.Listener.Addr().String()
				return tls.RoundTrip(req)
			})
			release, err := fetchControllerRelease(context.Background(), client, latestURL)
			if tc.name == "valid" {
				if err != nil || release.Version != "0.2.20" {
					t.Fatalf("valid release: %v", err)
				}
			} else if err == nil || strings.Contains(err.Error(), "private") {
				t.Fatalf("unsafe result: %v", err)
			}
		})
	}
}

func TestControllerReleaseRequiresConfiguredHTTPS(t *testing.T) {
	for _, endpoint := range []string{"", "http://example.test", "https://example.test?secret=fixture", "https://user@example.test/"} {
		if _, err := fetchControllerRelease(context.Background(), http.DefaultClient, endpoint); err == nil {
			t.Fatalf("accepted %q", endpoint)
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

func TestPrereleaseHealthIsSeparateFromStableUpdates(t *testing.T) {
	if !packagedVersion.MatchString("0.4.0-alpha.10") || stableVersion.MatchString("0.4.0-alpha.10") ||
		newerRelease("0.3.0", "0.4.0-alpha.10") || !packagedVersion.MatchString("0.3.0-rc.1") || stableVersion.MatchString("0.3.0-rc.1") ||
		newerRelease("0.3.0-rc.1", "0.3.0") {
		t.Fatal("prereleases must be identifiable but excluded from stable updates")
	}
	for _, invalid := range []string{"development", "0.3.0-rc.01", "0.3.0-rc.1\n", "0.3.0+local"} {
		if packagedVersion.MatchString(invalid) {
			t.Fatalf("invalid package version %q", invalid)
		}
	}
}
