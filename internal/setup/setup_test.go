package setup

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
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type routeTransport struct {
	target *url.URL
	inner  http.RoundTripper
}

func (r routeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	u := *req.URL
	clone.URL = &u
	clone.Host = req.URL.Host
	clone.URL.Scheme = r.target.Scheme
	clone.URL.Host = r.target.Host
	return r.inner.RoundTrip(clone)
}
func fixture(t *testing.T, token string, handler http.HandlerFunc) (*Client, *bytes.Buffer) {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	output := new(bytes.Buffer)
	c := New(token, output)
	u, _ := url.Parse(server.URL)
	c.HTTP.Transport = routeTransport{u, server.Client().Transport}
	return c, output
}
func hash(data []byte) string { h := sha256.Sum256(data); return hex.EncodeToString(h[:]) }
func asset(data []byte) Asset {
	return Asset{Name: "kit", ID: 1, State: "uploaded", Size: int64(len(data)), Digest: "sha256:" + hash(data)}
}
func release(tag string, pre bool) Release {
	return Release{Tag: tag, Published: "today", Prerelease: pre}
}
func respond(w http.ResponseWriter, value any) { json.NewEncoder(w).Encode(value) }

func TestSelection(t *testing.T) {
	c, _ := fixture(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("anonymous request authenticated")
		}
		switch {
		case strings.Contains(r.URL.Path, "/git/ref/tags/"):
			respond(w, map[string]any{"object": map[string]string{"type": "commit", "sha": strings.Repeat("a", 40)}})
		case r.URL.Query().Get("page") == "1":
			batch := make([]Release, 100)
			for i := range batch {
				batch[i] = release("v0.4.0-alpha.9", true)
			}
			respond(w, batch)
		case r.URL.Query().Get("page") == "2":
			respond(w, []Release{release("v0.4.0-alpha.10", true), release("v0.4.0-alpha.011", true), release("v0.5.0-rc.1", true), {Tag: "v0.4.0-alpha.11", Draft: true, Prerelease: true, Published: "today"}})
		case strings.HasSuffix(r.URL.Path, "/latest"):
			respond(w, release("v0.4.0-alpha.10", true))
		case strings.HasSuffix(r.URL.Path, "/v0.3.0-rc.1"):
			respond(w, release("v0.3.0-rc.1", true))
		default:
			respond(w, release("v0.4.0-alpha.10", true))
		}
	})
	ctx := context.Background()
	for _, channel := range []string{"experimental", "prerelease"} {
		r, err := c.Resolve(ctx, channel)
		if err != nil || r.Tag != "v0.4.0-alpha.10" {
			t.Fatal(r, err)
		}
	}
	if _, err := c.Resolve(ctx, "stable"); err == nil {
		t.Fatal("stable accepted alpha")
	}
	if r, err := c.Resolve(ctx, "v0.3.0-rc.1"); err != nil || r.Tag != "v0.3.0-rc.1" {
		t.Fatal(r, err)
	}
	for _, channel := range []string{"v0.3.0-rc.01", "v1.2.3\n", "v1.2.3/../../", "v0.4.0-alpha.9"} {
		if _, err := c.Resolve(ctx, channel); err == nil {
			t.Fatal("accepted", channel)
		}
	}
}

func TestDownloadRetryRecoveryAndCredentials(t *testing.T) {
	payload := bytes.Repeat([]byte("kit"), 1000)
	requests := 0
	c, out := fixture(t, "workstation-secret", func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "api.github.com" {
			if r.Header.Get("Authorization") != "Bearer workstation-secret" {
				t.Error("missing API auth")
			}
			http.Redirect(w, r, "https://release-assets.githubusercontent.com/kit?signature=private", 302)
			return
		}
		if r.Header.Get("Authorization") != "" {
			t.Error("credential leaked to CDN")
		}
		requests++
		if requests == 1 {
			w.Write(payload[:10])
			return
		}
		w.Write(payload)
	})
	dir := t.TempDir()
	a := asset(payload)
	path, err := c.Download(context.Background(), dir, a)
	if err != nil {
		t.Fatal(err)
	}
	if requests != 2 || !verify(path, a) {
		t.Fatal("transfer not retried and verified")
	}
	if _, err = c.Download(context.Background(), dir, a); err != nil || requests != 2 {
		t.Fatal("saved artifact not reused", err)
	}
	if strings.Contains(out.String(), "secret") || strings.Contains(out.String(), "signature") {
		t.Fatal("credentials in progress")
	}
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), len(payload)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Download(context.Background(), dir, a); err != nil || requests != 3 {
		t.Fatal("corrupt saved file was not replaced", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatal("temporary download leaked")
	}
}

func TestIntegrityAndRedirectDenial(t *testing.T) {
	for _, redirect := range []string{"https://evil.example/secret?signature=private", "http://release-assets.githubusercontent.com/kit", "https://user:password@api.github.com/kit", "https://api.github.com:8443/kit"} {
		t.Run(redirect, func(t *testing.T) {
			c, _ := fixture(t, "secret", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, redirect, 302) })
			_, err := c.Download(context.Background(), t.TempDir(), asset([]byte("kit")))
			if err == nil || strings.Contains(err.Error(), "signature") || strings.Contains(err.Error(), "password") {
				t.Fatal("unsafe redirect error", err)
			}
		})
	}
	c, _ := fixture(t, "", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("bad")) })
	dir := t.TempDir()
	if _, err := c.Download(context.Background(), dir, asset([]byte("kit"))); err == nil {
		t.Fatal("damaged kit accepted")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatal("damaged kit retained")
	}
	for _, a := range []Asset{{Name: "kit"}, asset([]byte("kit"))} {
		r := release("v1.0.0", false)
		r.Assets = []Asset{a, a}
		if _, err := r.Asset("kit"); err == nil {
			t.Fatal("ambiguous assets accepted")
		}
	}
}

func TestUnavailableStableNeverFallsBack(t *testing.T) {
	requests := 0
	c, _ := fixture(t, "", func(w http.ResponseWriter, r *http.Request) { requests++; w.WriteHeader(404) })
	if _, err := c.Resolve(context.Background(), "stable"); err == nil || requests != 1 {
		t.Fatal("missing stable fell back")
	}
}

func makeKit(t *testing.T, windows bool, change func(map[string][]byte)) string {
	t.Helper()
	files := map[string][]byte{"oikela-linux-amd64": []byte("linux"), "RELEASE": []byte("version=1.2.3\nbinary_revision=" + strings.Repeat("a", 40) + "\nplatform=linux/amd64\n")}
	if windows {
		files["oikela-enroll.exe"] = []byte("windows")
		files["RELEASE"] = []byte("version=1.2.3\nbinary_revision=" + strings.Repeat("a", 40) + "\nplatform=windows/amd64\n")
	}
	manifest := ""
	for name, data := range files {
		manifest += hash(data) + "  " + name + "\n"
	}
	files["SHA256SUMS"] = []byte(manifest)
	if change != nil {
		change(files)
	}
	var buf bytes.Buffer
	if windows {
		z := zip.NewWriter(&buf)
		for name, data := range files {
			w, _ := z.Create(name)
			w.Write(data)
		}
		z.Close()
	} else {
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		for name, data := range files {
			tw.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: int64(len(data)), Typeflag: tar.TypeReg})
			tw.Write(data)
		}
		tw.Close()
		gz.Close()
	}
	path := filepath.Join(t.TempDir(), "kit")
	os.WriteFile(path, buf.Bytes(), 0600)
	return path
}

func TestExtractionBoundaries(t *testing.T) {
	for _, windows := range []bool{false, true} {
		t.Run(fmt.Sprint(windows), func(t *testing.T) {
			archive := makeKit(t, windows, nil)
			dir := t.TempDir()
			if err := Extract(archive, dir, "v1.2.3", strings.Repeat("a", 40), windows); err != nil {
				t.Fatal(err)
			}
			for _, change := range []func(map[string][]byte){
				func(m map[string][]byte) { m["../escape"] = []byte("bad") },
				func(m map[string][]byte) { m[".. /escape"] = []byte("bad") },
				func(m map[string][]byte) { m["C:/escape"] = []byte("bad") },
				func(m map[string][]byte) { m["oikela-linux-amd64"] = []byte("tampered") },
				func(m map[string][]byte) { m["extra"] = []byte("unverified") },
				func(m map[string][]byte) { m["SHA256SUMS"] = []byte(hash([]byte("x")) + "  ../outside\n") },
			} {
				if err := Extract(makeKit(t, windows, change), t.TempDir(), "v1.2.3", strings.Repeat("a", 40), windows); err == nil {
					t.Fatal("unsafe kit accepted")
				}
			}
			if err := Extract(archive, t.TempDir(), "v1.2.3", strings.Repeat("b", 40), windows); err == nil {
				t.Fatal("wrong commit accepted")
			}
			if err := Extract(archive, t.TempDir(), "v1.2.4", strings.Repeat("a", 40), windows); err == nil {
				t.Fatal("wrong version accepted")
			}
		})
	}
}

func TestNoTokenInRecord(t *testing.T) {
	dir := t.TempDir()
	if err := Record(dir, Release{Tag: "v1.2.3", Revision: "a\nforged"}, asset([]byte("kit"))); err == nil {
		t.Fatal("forged record")
	}
}
