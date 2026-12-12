package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"oikela/internal/setup"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func digest(b []byte) string                                          { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func TestSetupWithNoDevelopmentTools(t *testing.T) {
	if runtime.GOOS == "linux" && os.Geteuid() == 0 {
		t.Skip("workstation program requires an ordinary user")
	}
	t.Setenv("PATH", t.TempDir())
	t.Setenv("GH_TOKEN", "test-secret")
	// Use the platform's real private-folder protection, including Windows ACLs.
	kit := filepath.Join(t.TempDir(), "kit with spaces")
	if err := os.Mkdir(kit, 0700); err != nil {
		t.Fatal(err)
	}
	if err := setup.ProtectFolder(kit); err != nil {
		t.Fatal(err)
	}
	platform := "linux/amd64"
	suffix := "linux-amd64.tar.gz"
	if runtime.GOOS == "windows" {
		platform = "windows/amd64"
		suffix = "windows-amd64.zip"
	}
	binary := []byte("fixture")
	if runtime.GOOS == "linux" {
		binary = []byte("#!/bin/sh\ntest -z \"$GH_TOKEN$GITHUB_TOKEN$GH_ENTERPRISE_TOKEN$GITHUB_ENTERPRISE_TOKEN\" || exit 42\ntest \"$1\" = enroll && test \"$2\" = --binary && test \"$4\" = --resume && test \"$5\" = 'saved enrollment'\n")
	}
	files := map[string][]byte{"oikela-linux-amd64": binary, "RELEASE": []byte("version=0.4.0-alpha.2\nbinary_revision=" + strings.Repeat("a", 40) + "\nplatform=" + platform + "\n")}
	if runtime.GOOS == "windows" {
		files["oikela-enroll.exe"] = []byte("fixture")
	}
	manifest := ""
	for name, data := range files {
		manifest += digest(data) + "  " + name + "\n"
	}
	files["SHA256SUMS"] = []byte(manifest)
	var archive bytes.Buffer
	if runtime.GOOS == "windows" {
		z := zip.NewWriter(&archive)
		for name, data := range files {
			f, _ := z.Create(name)
			f.Write(data)
		}
		z.Close()
	} else {
		gz := gzip.NewWriter(&archive)
		tr := tar.NewWriter(gz)
		for name, data := range files {
			tr.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: int64(len(data))})
			tr.Write(data)
		}
		tr.Close()
		gz.Close()
	}
	a := setup.Asset{Name: "oikela-0.4.0-alpha.2-" + suffix, ID: 1, Size: int64(archive.Len()), State: "uploaded", Digest: "sha256:" + digest(archive.Bytes())}
	release := setup.Release{Tag: "v0.4.0-alpha.2", Prerelease: true, Published: "today", Revision: strings.Repeat("a", 40), Assets: []setup.Asset{a}}
	original := newClient
	t.Cleanup(func() { newClient = original })
	accesses := 0
	newClient = func(token string, out io.Writer) *setup.Client {
		if token != "test-secret" {
			t.Error("missing workstation token")
		}
		c := setup.New(token, out)
		c.HTTP.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
			accesses++
			var data []byte
			switch {
			case strings.Contains(r.URL.Path, "/git/ref/tags/"):
				data = []byte(`{"object":{"type":"commit","sha":"` + strings.Repeat("a", 40) + `"}}`)
			case strings.HasSuffix(r.URL.Path, "/releases/tags/v0.4.0-alpha.2"):
				data, _ = json.Marshal(release)
			case strings.HasSuffix(r.URL.Path, "/assets/1"):
				data = archive.Bytes()
			default:
				return nil, fmt.Errorf("unexpected request")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data)), Header: make(http.Header), Request: r}, nil
		})
		return c
	}
	var output bytes.Buffer
	args := []string{"-channel", "v0.4.0-alpha.2", "-verify-only", "-kit", kit}
	if err := run(context.Background(), args, strings.NewReader(""), &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Verification complete") || strings.Contains(output.String(), "test-secret") {
		t.Fatal(output.String())
	}
	if accesses != 3 {
		t.Fatal("unexpected requests", accesses)
	}
	if err := run(context.Background(), args, strings.NewReader(""), &output); err != nil {
		t.Fatal(err)
	}
	if accesses != 5 {
		t.Fatal("verified cache not reused")
	}
	if _, err := os.Stat(filepath.Join(kit, "VERIFIED.txt")); err != nil {
		t.Fatal(err)
	}
	if err := prerequisite(); err == nil {
		t.Fatal("missing OpenSSH not detected")
	}
	if runtime.GOOS == "linux" {
		tools := t.TempDir()
		for _, name := range []string{"ssh", "ssh-keygen"} {
			if err := os.WriteFile(filepath.Join(tools, name), []byte("#!/bin/sh\nexit 99\n"), 0700); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", tools)
		t.Setenv("GITHUB_TOKEN", "also-secret")
		t.Setenv("GH_ENTERPRISE_TOKEN", "also-secret")
		t.Setenv("GITHUB_ENTERPRISE_TOKEN", "also-secret")
		args = []string{"-channel", "v0.4.0-alpha.2", "-kit", kit, "--", "--resume", "saved enrollment"}
		if err := run(context.Background(), args, strings.NewReader(""), &output); err != nil {
			t.Fatal("verified delegation or credential isolation failed", err)
		}
	}

}

func TestAnonymousOverridesEnvironmentAndPrivateConflict(t *testing.T) {
	t.Setenv("GH_TOKEN", "secret")
	original := newClient
	t.Cleanup(func() { newClient = original })
	newClient = func(token string, out io.Writer) *setup.Client {
		if token != "" {
			t.Error("anonymous access used token")
		}
		c := setup.New(token, out)
		c.HTTP.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header), Request: r}, nil
		})
		return c
	}
	err := run(context.Background(), []string{"-public", "-verify-only"}, strings.NewReader(""), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "release unavailable") {
		t.Fatal(err)
	}
	err = run(context.Background(), []string{"-public", "-private", "-verify-only"}, strings.NewReader(""), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "either private or public") {
		t.Fatal(err)
	}
}
