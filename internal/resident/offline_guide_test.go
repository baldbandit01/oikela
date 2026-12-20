package resident

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
)

func TestOfflineGuideAfterInterruption(t *testing.T) {
	for _, photos := range []bool{false, true} {
		name, want := "core", "Photos were excluded"
		if photos {
			name, want = "library", "Photos library were included"
		}
		t.Run(name, func(t *testing.T) {
			clean := t.TempDir()
			saved := filepath.Join(clean, "guide.txt")
			const secretDetail = "private fixture details"
			point := backup.Receipt{SnapshotID: strings.Repeat("a", 32), SHA256: strings.Repeat("b", 64)}
			if !t.Run("save", func(t *testing.T) {
				p, access := syntheticHome(t, photos)
				start := friday
				clock := func() time.Time { return start.Add(2 * time.Hour) }
				capture := func(_ context.Context, _ providerJob, _ homeBackupOperation, id, _, _ string, _ householdArchiveProfile) (backup.Receipt, error) {
					return point, p.recordWindow(id, captureWindow{start, start.Add(time.Hour)})
				}
				if err := p.scheduleBackup(access, true, clock, capture); err != nil {
					t.Fatal(err)
				}
				p.jobs.Wait()
				p = restartHome(t, p)
				// The installation changes after verification. Never infer older coverage
				// from the installed apps or an unsuccessful later attempt.
				if photos {
					p.state.HomePhotos = nil
				} else {
					p.state.HomePhotos = &homePhotosOperation{Status: "ready"}
				}
				if err := p.scheduleBackup(access, true, clock, func(context.Context, providerJob, homeBackupOperation, string, string, string, householdArchiveProfile) (backup.Receipt, error) {
					return backup.Receipt{SnapshotID: "unfinished"}, errors.New(secretDetail)
				}); err != nil {
					t.Fatal(err)
				}
				p.jobs.Wait()
				p = restartHome(t, p)
				page, _ := protectionViews(t, p, access)
				if !strings.Contains(page, "recovery-receipt?format=copy") || !strings.Contains(page, "recovery-receipt?format=guide") {
					t.Fatal("missing offline guide")
				}
				out := httptest.NewRecorder()
				p.serveRecoveryReceipt(out, httptest.NewRequest("GET", "/home/protection/recovery-receipt?format=guide", nil))
				if out.Code != 200 {
					t.Fatal(out.Code)
				}
				if err := os.WriteFile(saved, out.Body.Bytes(), 0600); err != nil {
					t.Fatal(err)
				}
			}) {
				return
			}
			// Only the saved text crosses this boundary. No provider state is left.
			data, err := os.ReadFile(saved)
			if err != nil {
				t.Fatal(err)
			}
			guide, raw, found := strings.Cut(string(data), "Recovery receipt (JSON)\n")
			var got backup.Receipt
			if !found || json.Unmarshal([]byte(raw), &got) != nil || got != point || strings.Contains(string(data), secretDetail) || strings.Contains(raw, "unfinished") {
				t.Fatal("wrong point or private data")
			}
			for _, part := range []string{want, "12:00:00 UTC", "13:00:00 UTC", "14:00:00 UTC", "later attempt was unfinished", "cannot reach the backup", "lack credentials", "condition is unknown", "Stop before reinstalling", "newer files separately", "review removals", "fresh backup"} {
				if !strings.Contains(guide, part) {
					t.Errorf("missing %q", part)
				}
			}
		})
	}
}

func TestOfflineGuideFirstReceiptAndDrive(t *testing.T) {
	p, _ := syntheticHome(t, true)
	p.state.HomeBackup.Mount = &backup.MountedDestination{Path: "/mnt/fixture"}
	p.state.HomeBackup.Fingerprint = "private-fixture"
	p.state.HomeBackup.Username = "private-fixture"
	out := httptest.NewRecorder()
	p.serveRecoveryReceipt(out, httptest.NewRequest("GET", "/home/protection/recovery-receipt?format=guide", nil))
	body := out.Body.String()
	if out.Code != 200 || !strings.Contains(body, "Photos were excluded") || !strings.Contains(body, "backup drive") || !strings.Contains(body, p.state.HomeBackup.ID) || strings.Contains(body, "private-fixture") || strings.Contains(body, "backup server address") {
		t.Fatal("initial receipt must describe the actual point and drive without service credentials")
	}
}

func TestOfflineGuideOnWelcome(t *testing.T) {
	var page strings.Builder
	model := struct {
		Header                      homeHeader
		Backup                      welcomeBackup
		Home                        homeIntent
		HomeURL, PhotosURL, Warning string
		CoreOnly                    bool
	}{CoreOnly: true, Backup: welcomeBackup{Selection: "fixture"}}
	if err := setupCheckpoint.ExecuteTemplate(&page, "home-welcome", model); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(page.String(), "/home/protection/recovery-receipt?format=copy") || !strings.Contains(page.String(), "/home/protection/recovery-receipt?format=guide") || !strings.Contains(page.String(), "on another device") {
		t.Fatal("missing day-one instructions")
	}
}

func TestOfflineGuideAccessReview(t *testing.T) {
	for _, profile := range []householdArchiveProfile{coreOnlyArchive, coreWithPhotosArchive, legacyPhotosArchive, ""} {
		var out strings.Builder
		writeOfflineGuide(&out, profile, captureWindow{}, friday, false, providerState{}.recoveryChecklist())
		guide := strings.Join(strings.Fields(out.String()), " ")
		warning := strings.Index(guide, "someone you removed")
		if warning < 0 || warning >= strings.Index(guide, "For a technician") ||
			!strings.Contains(guide, "keep the restored home offline") ||
			!strings.Contains(guide, "who should still have access") {
			t.Errorf("profile %q lacks guidance before technician instructions", profile)
		}
		if strings.Contains(guide, "shared albums") != (profile == coreWithPhotosArchive || profile == legacyPhotosArchive) {
			t.Errorf("profile %q does not match saved album coverage", profile)
		}
	}
}

func TestRecoveryChecklistMatchesDestination(t *testing.T) {
	for _, kind := range []string{"drive", "service", "unknown", "missing"} {
		t.Run(kind, func(t *testing.T) {
			p, access := syntheticHome(t, false)
			d := p.state.HomeBackup
			d.Username, d.Fingerprint, d.Proof, d.Hostname = "private-account", "private-print", "private-proof", "private-device"
			switch kind {
			case "drive":
				d.Mount = &backup.MountedDestination{Path: "/mnt/backup"}
			case "service":
				d.Destination = "https://private-address.test"
			case "missing":
				p.state.HomeBackup = nil
			}
			summary := p.view("", nil).welcomeBackup(friday)
			var welcome strings.Builder
			model := struct {
				Header                      homeHeader
				Backup                      welcomeBackup
				Home                        homeIntent
				HomeURL, PhotosURL, Warning string
				CoreOnly                    bool
			}{CoreOnly: true, Backup: summary}
			if err := setupCheckpoint.ExecuteTemplate(&welcome, "home-welcome", model); err != nil {
				t.Fatal(err)
			}
			page, receipt := protectionViews(t, p, access)
			out := httptest.NewRecorder()
			p.serveRecoveryReceipt(out, httptest.NewRequest("GET", "/home/protection/recovery-receipt?format=guide", nil))
			guide, raw, found := strings.Cut(out.Body.String(), "Recovery receipt (JSON)\n")
			if !found || raw != receipt || strings.Contains(receipt, "private-") {
				t.Fatal("unexpected recovery receipt")
			}
			for name, body := range map[string]string{"welcome": welcome.String(), "protection": page, "guide": guide} {
				if strings.Contains(body, "private-") {
					t.Errorf("%s exposed backup details", name)
				}
				if !strings.Contains(body, "recovery password") || strings.Contains(body, "backup drive") != (kind != "service") ||
					strings.Contains(body, "certificate fingerprint") != (kind != "drive") ||
					strings.Contains(body, "confirm the backup destination") != (kind == "unknown" || kind == "missing") {
					t.Errorf("%s did not explain what to save for %s", name, kind)
				}
			}
		})
	}
}
