package resident

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
)

type mediaManifest map[string][sha256.Size]byte

// The source stays immutable during each pass. Hash it separately before
// measurement. Do not infer coverage from what the snapshot claims to hold.
func diskManifest(t *testing.T, dir string) mediaManifest {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	m := mediaManifest{}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			t.Fatal("unexpected entry type")
		}
		f, err := os.Open(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		if closeErr := f.Close(); err != nil || closeErr != nil {
			t.Fatal("manifest read failed")
		}
		m[e.Name()] = [sha256.Size]byte(h.Sum(nil))
	}
	return m
}

func checkTarManifest(r io.Reader, expected mediaManifest) error {
	remaining := maps.Clone(expected)
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		name, ok := strings.CutPrefix(hdr.Name, "guest/library/")
		want, found := remaining[name]
		if !ok || !found || hdr.Typeflag != tar.TypeReg {
			return fmt.Errorf("unexpected archive entry")
		}
		h := sha256.New()
		if _, err := io.Copy(h, tr); err != nil {
			return err
		}
		if want != [sha256.Size]byte(h.Sum(nil)) {
			return fmt.Errorf("file differs from source")
		}
		delete(remaining, name)
	}
	if len(remaining) != 0 {
		return fmt.Errorf("missing archive entries")
	}
	return nil
}

// A research-only directory snapshot. No change to Oikela's archive reader,
// receipt format, cache policy or backup verification.
func measureFileSnapshot(t *testing.T, ctx context.Context, binary string, binding backup.Binding, root, writer, library, label string, counts *wireCount, expected, prior mediaManifest) {
	t.Helper()
	run := func(dir string, args ...string) []byte {
		t.Helper()
		c, err := backup.NewClient(binary, dir, binding)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if err := c.Connect(ctx); err != nil {
			t.Fatal(err)
		}
		flags := []string{"--config-file=" + filepath.Join(dir, "repository.config"), "--no-use-keyring", "--no-persist-credentials", "--disable-file-logging", "--no-progress"}
		cmd := exec.CommandContext(ctx, binary, append(flags, args...)...)
		cmd.Dir = dir
		cmd.Env = []string{"HOME=" + dir, "KOPIA_PASSWORD=" + binding.Password, "XDG_CACHE_HOME=" + dir, "XDG_CONFIG_HOME=" + dir}
		data, err := cmd.Output()
		if err != nil {
			t.Fatalf("snapshot %s failed: %v", args[1], err)
		}
		return data
	}
	args := []string{"snapshot", "create", library, "--json", "--no-send-snapshot-report", "--fail-fast", "--force-disable-actions"}
	if label != "same-time-default" {
		args = append(args, "--force-hash=100")
	}
	before := repositoryObjectBytes(t, root)
	up, down := counts.up.Load(), counts.down.Load()
	start := time.Now()
	data := run(writer, args...)
	var point struct {
		RootEntry struct {
			Object string `json:"obj"`
		}
	}
	if json.Unmarshal(data, &point) != nil || point.RootEntry.Object == "" {
		t.Fatal("missing snapshot root")
	}
	capture := time.Since(start)
	growth := repositoryObjectBytes(t, root) - before
	sent, received := counts.up.Load()-up, counts.down.Load()-down
	up, down = counts.up.Load(), counts.down.Load()
	dest := filepath.Join(t.TempDir(), "restored")
	start = time.Now()
	run(t.TempDir(), "snapshot", "restore", point.RootEntry.Object, dest, "--no-overwrite-files", "--no-overwrite-symlinks", "--no-overwrite-directories", "--no-ignore-permission-errors")
	recovery := time.Since(start)
	got := diskManifest(t, dest)
	matches := maps.Equal(got, expected)
	t.Logf("files=%d matched=%t sent=%d received=%d growth=%d capture=%s fresh_sent=%d fresh_received=%d recovery=%s", len(got), matches, sent, received, growth, capture, counts.up.Load()-up, counts.down.Load()-down, recovery)
	if !matches {
		if label == "same-time-default" && maps.Equal(got, prior) {
			t.Log("rejected default snapshot matching the previous contents")
			return
		}
		t.Fatal("recovered files differ from source")
	}
}

func TestCaptureComparisonManifest(t *testing.T) {
	expected := mediaManifest{"item": sha256.Sum256([]byte("new"))}
	for _, tc := range []struct {
		name    string
		entries [][2]string
		valid   bool
	}{
		{"matching", [][2]string{{"item", "new"}}, true},
		{"stale", [][2]string{{"item", "old"}}, false},
		{"missing", nil, false},
		{"duplicate", [][2]string{{"item", "new"}, {"item", "new"}}, false},
		{"extra", [][2]string{{"item", "new"}, {"other", "new"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var b bytes.Buffer
			w := tar.NewWriter(&b)
			for _, entry := range tc.entries {
				if err := writeCaptureEntry(w, "guest/library/"+entry[0], []byte(entry[1])); err != nil {
					t.Fatal(err)
				}
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			if (checkTarManifest(&b, expected) == nil) != tc.valid {
				t.Fatal("incorrect file verification result")
			}
		})
	}
}
