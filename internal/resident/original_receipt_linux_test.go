package resident

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
)

// #56. Only the first receipt, independent connection and recovery password
// cross from the source to recovery. All later IDs come from fresh inventory.
func TestOriginalReceiptRecoveryWindow(t *testing.T) {
	for _, photos := range []bool{false, true} {
		t.Run(fmt.Sprintf("photos=%t", photos), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
			defer cancel()
			binary, binding, _, _ := disposableRepository(t, ctx, t.TempDir())
			saved := filepath.Join(t.TempDir(), "receipt.json")
			const password = "fixture independent owner recovery"
			const settings = "controller/" + providerStateFile
			const photo = "guest/library/one.png"
			profile := coreOnlyArchive
			if photos {
				profile = coreWithPhotosArchive
			}
			capture := func(t *testing.T, client backup.Client, n int, verifier, state string, original []byte) backup.Receipt {
				t.Helper()
				id := fmt.Sprintf("%024x", n)
				series := ""
				if n > 1 {
					series = strings.Repeat("a", 24)
				}
				extra := map[string]string{settings: state}
				if len(original) > 0 {
					extra[photo] = string(original)
				}
				data := fixtureProfileArchive(t, id, verifier, "", string(profile)+"\n", false, extra)
				receipt, err := client.Capture(ctx, id, series, func(w io.Writer) error { _, err := w.Write(data); return err }, func(r io.Reader) error { return verifyHouseholdArchiveProfile(r, id, verifier, true, profile) })
				if err != nil {
					t.Fatal(err)
				}
				return receipt
			}
			if !t.Run("original", func(t *testing.T) {
				client, err := backup.NewClient(binary, t.TempDir(), binding)
				if err != nil {
					t.Fatal(err)
				}
				defer client.Close()
				verifier, err := prepareRecoveryVerifier(password)
				if err != nil {
					t.Fatal(err)
				}
				p, _ := syntheticHome(t, photos)
				started := time.Now().UTC()
				first := capture(t, client, 1, verifier, `{"name":"original"}`, nil)
				p.state.HomePreparation.Receipt = first
				p.state.HomePreparation.BackupVerifiedAt = time.Now().UTC()
				p.state.HomePreparation.Window = captureWindow{started, p.state.HomePreparation.BackupVerifiedAt}
				w := httptest.NewRecorder()
				p.serveRecoveryReceipt(w, httptest.NewRequest("GET", "/home/protection/recovery-receipt", nil))
				if w.Code != 200 || !json.Valid(w.Body.Bytes()) {
					t.Fatal("receipt unavailable")
				}
				for _, secret := range []string{password, verifier, binding.Password, binding.Fingerprint, binding.URL} {
					if strings.Contains(w.Body.String(), secret) {
						t.Fatal("private material in receipt")
					}
				}
				if err := os.WriteFile(saved, w.Body.Bytes(), 0600); err != nil {
					t.Fatal(err)
				}
				capture(t, client, 2, verifier, `{"name":"renamed"}`, nil)
				var picture bytes.Buffer
				if photos {
					if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
						t.Fatal(err)
					}
				}
				capture(t, client, 3, verifier, `{"name":"renamed","setting":"later"}`, picture.Bytes())
			}) {
				return
			}

			// The source subtest's temporary directories and client no longer exist.
			var first backup.Receipt
			raw, err := os.ReadFile(saved)
			if err != nil || json.Unmarshal(raw, &first) != nil {
				t.Fatal("saved receipt unreadable")
			}
			dir := t.TempDir()
			client, err := backup.NewClient(binary, dir, binding)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			if err := client.Connect(ctx); err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(ctx, binary, "--config-file="+filepath.Join(dir, "repository.config"), "--no-use-keyring", "--no-persist-credentials", "--disable-file-logging", "--no-progress", "snapshot", "list", "--json", "--show-identical")
			cmd.Dir = dir
			cmd.Env = []string{"HOME=" + dir, "KOPIA_PASSWORD=" + binding.Password, "XDG_CACHE_HOME=" + dir, "XDG_CONFIG_HOME=" + dir}
			data, err := cmd.Output()
			type listedPoint struct {
				ID        string
				StartTime time.Time
			}
			var listed []listedPoint
			if err != nil || json.Unmarshal(data, &listed) != nil || len(listed) != 3 {
				t.Fatalf("expected three listed points, got %d: %v", len(listed), err)
			}
			slices.SortFunc(listed, func(a, b listedPoint) int { return a.StartTime.Compare(b.StartTime) })
			if listed[0].ID != first.SnapshotID || listed[0].StartTime.IsZero() || !listed[1].StartTime.After(listed[0].StartTime) || !listed[2].StartTime.After(listed[1].StartTime) {
				t.Fatal("cannot order independent inventory")
			}
			// Inspect bounded synthetic bytes for measurement only. Never install
			// unverified contents or derive a trusted receipt from them.
			var later bytes.Buffer
			if err := client.Retrieve(ctx, listed[2].ID, &later); err != nil {
				t.Fatal(err)
			}
			reader := tar.NewReader(&later)
			var changed, added bool
			for {
				entry, err := reader.Next()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				switch entry.Name {
				case settings:
					value, err := io.ReadAll(io.LimitReader(reader, 128))
					changed = err == nil && string(value) == `{"name":"renamed","setting":"later"}`
				case photo:
					_, err := png.Decode(reader)
					added = err == nil
				}
			}
			if !changed || added != photos {
				t.Fatal("last listed archive lacked expected changes")
			}
			recoverPoint := func(point backup.Receipt, path string) error {
				return RecoverHouseholdArchive(ctx, binding, point, filepath.Join(dir, path), filepath.Dir(binary), 8<<20)
			}
			missing := first
			missing.SnapshotID = strings.Repeat("0", 32)
			if err := recoverPoint(missing, "missing"); err == nil || !strings.Contains(err.Error(), "unavailable") {
				t.Fatal("missing point silently substituted")
			}
			if _, err := os.Stat(filepath.Join(dir, "missing")); !os.IsNotExist(err) {
				t.Fatal("missing point published")
			}
			for _, item := range listed[1:] {
				mismatched := backup.Receipt{SnapshotID: item.ID, SHA256: first.SHA256}
				err := recoverPoint(mismatched, "unconfirmed")
				if err == nil || !strings.Contains(err.Error(), "independently held receipt") {
					t.Fatal("old receipt did not reject later data")
				}
				if _, err := os.Stat(filepath.Join(dir, "unconfirmed")); !os.IsNotExist(err) {
					t.Fatal("unconfirmed data published")
				}
			}
			if err := recoverPoint(first, "restored"); err != nil {
				t.Fatal(err)
			}
			read := func(name string) string {
				data, err := os.ReadFile(filepath.Join(dir, "restored", name))
				if err != nil {
					t.Fatal(err)
				}
				return string(data)
			}
			state, verifier := read(settings), read("controller/recovery.sha256")
			if state != `{"name":"original"}` || !matchesRecoveryPassword(verifier, password) {
				t.Fatal("original verified state unavailable")
			}
			if _, err := os.Stat(filepath.Join(dir, "restored", photo)); !os.IsNotExist(err) {
				t.Fatal("later photo appeared in initial point")
			}
			fresh := capture(t, client, 4, verifier, state, nil)
			if fresh.SnapshotID == first.SnapshotID {
				t.Fatal("fresh capture did not advance")
			}
			if err := recoverPoint(fresh, "fresh"); err != nil {
				t.Fatal(err)
			}
			t.Logf("three points listed, one independently verified before renewal, two later changes excluded; later photo excluded=%t", photos)
		})
	}
}
