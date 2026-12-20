package resident

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
)

// Retain the last durable record while forcing the atomic rename to fail.
// All paths belong to the disposable controller.
func obstructReceiptSave(t *testing.T, p *providerControl) func() {
	t.Helper()
	path := filepath.Join(p.dir, providerStateFile)
	if err := os.Rename(path, path+".prior"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".prior", path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReceiptSelectionRequiresDurableProgress(t *testing.T) {
	for _, stage := range []string{"start", "finish"} {
		t.Run(stage, func(t *testing.T) {
			p, access := syntheticHome(t, true)
			removed := friday
			prior := verifiedProtection(p.state.HomePreparation.Receipt, captureWindow{removed.Add(-48 * time.Hour), removed.Add(-47 * time.Hour)}, removed.Add(-46*time.Hour))
			p.state.HomeProtection = prior
			old := *prior
			if err := p.save(); err != nil {
				t.Fatal(err)
			}
			now := removed.Add(time.Hour)
			clock := func() time.Time { return now }
			overlap := captureWindow{removed.Add(-time.Second), removed.Add(time.Second)}
			candidate := backup.Receipt{SnapshotID: "overlap", SHA256: strings.Repeat("b", 64)}
			var resume func()
			var id string
			if stage == "start" {
				resume = obstructReceiptSave(t, p)
				unexpected := func(context.Context, providerJob, homeBackupOperation, string, string, string, householdArchiveProfile) (backup.Receipt, error) {
					t.Error("launched a worker without saving its operation")
					return backup.Receipt{}, context.Canceled
				}
				if err := p.scheduleBackup(access, true, clock, unexpected); err == nil {
					t.Fatal("failed state write accepted")
				}
			} else {
				ready := make(chan string, 1)
				release := make(chan struct{})
				err := p.scheduleBackup(access, true, clock, func(ctx context.Context, _ providerJob, _ homeBackupOperation, key, _, _ string, _ householdArchiveProfile) (backup.Receipt, error) {
					err := p.recordWindow(key, overlap)
					ready <- key
					select {
					case <-release:
					case <-ctx.Done():
						return backup.Receipt{}, ctx.Err()
					}
					return candidate, err
				})
				if err != nil {
					t.Fatal(err)
				}
				id = <-ready
				resume = obstructReceiptSave(t, p)
				close(release)
				p.jobs.Wait()
			}
			checkPrior := func() {
				t.Helper()
				h := p.state.HomeProtection
				if h.Status != "interrupted" || h.Receipt != old.Receipt || !h.VerifiedAt.Equal(old.VerifiedAt) || !h.Window.Start.Equal(old.Window.Start) || h.CaptureID != id || p.running || p.attempt != nil {
					t.Fatal("failed write changed the selected receipt or left a phantom worker")
				}
				screen, download := httptest.NewRecorder(), httptest.NewRecorder()
				req := httptest.NewRequest("GET", "/home/protection", nil)
				p.serveProtection(screen, req, "localhost", "fixture", access)
				p.serveRecoveryReceipt(download, req)
				if screen.Code != 503 || download.Code != 200 || !json.Valid(download.Body.Bytes()) {
					t.Fatal("failed write must warn while preserving receipt access")
				}
				page, raw := screen.Body.String(), download.Body.String()
				if !strings.Contains(page, "couldn’t save") || strings.Contains(page, "Protected &amp; ready") || strings.Contains(page, "Back up now") || !strings.Contains(raw, old.Receipt.SnapshotID) || strings.Contains(raw, candidate.SnapshotID) {
					t.Fatal("page or download did not preserve the last durable receipt")
				}
			}
			if p.fatal == nil {
				t.Fatal("controller continued after failed write")
			}
			checkPrior()
			resume()
			p = restartHome(t, p)
			h := p.state.HomeProtection
			if h.Receipt != old.Receipt || h.CaptureID != id {
				t.Fatal("restart lost previous receipt or operation")
			}
			if stage == "start" {
				return
			}
			if !h.Pending.Start.Equal(overlap.Start) || !h.Pending.End.Equal(overlap.End) {
				t.Fatal("restart lost the original capture interval")
			}
			// A delayed readback may reconcile the old snapshot after removal. The
			// receipt must still show that it straddled the change.
			for _, fresh := range []bool{false, true} {
				want := candidate
				bounds := overlap
				if fresh {
					want = backup.Receipt{SnapshotID: "later", SHA256: strings.Repeat("c", 64)}
					bounds = captureWindow{removed.Add(time.Minute), removed.Add(2 * time.Minute)}
				}
				err := p.scheduleBackup(access, true, clock, func(_ context.Context, _ providerJob, _ homeBackupOperation, key, _, _ string, profile householdArchiveProfile) (backup.Receipt, error) {
					if (key != id) != fresh || profile != coreWithPhotosArchive {
						t.Error("unexpected operation or profile")
					}
					if fresh {
						return want, p.recordWindow(key, bounds)
					}
					return want, nil
				})
				if err != nil {
					t.Fatal(err)
				}
				p.jobs.Wait()
				p = restartHome(t, p)
				_, raw := protectionViews(t, p, access)
				var out struct {
					backup.Receipt
					CaptureInterval captureWindow
					VerifiedAt      time.Time
				}
				if json.Unmarshal([]byte(raw), &out) != nil || out.Receipt != want || !out.VerifiedAt.Equal(now) || !out.CaptureInterval.Start.Equal(bounds.Start) || !out.CaptureInterval.End.Equal(bounds.End) || out.CaptureInterval.Start.After(removed) != fresh {
					t.Fatal("exported receipt confused verification with post-removal capture")
				}
			}
		})
	}
}

func TestFullDriveAndReceiptSaveFailure(t *testing.T) {
	p, access := syntheticHome(t, false)
	original := p.state.HomePreparation.Receipt
	ready := make(chan string, 1)
	release := make(chan struct{})
	err := p.scheduleBackup(access, true, func() time.Time { return friday }, func(ctx context.Context, _ providerJob, _ homeBackupOperation, id, _, _ string, _ householdArchiveProfile) (backup.Receipt, error) {
		ready <- id
		select {
		case <-release:
			return backup.Receipt{}, backup.ErrDestinationFull
		case <-ctx.Done():
			return backup.Receipt{}, ctx.Err()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	id := <-ready
	restore := obstructReceiptSave(t, p)
	close(release)
	p.jobs.Wait()
	req := httptest.NewRequest("GET", "/home/protection", nil)
	screen, download := httptest.NewRecorder(), httptest.NewRecorder()
	p.serveProtection(screen, req, "localhost", "fixture", access)
	p.serveRecoveryReceipt(download, req)
	page := screen.Body.String()
	if screen.Code != 503 || !strings.Contains(page, "couldn’t save") || strings.Contains(page, "Retry when ready") || strings.Contains(page, "Back up now") || strings.Contains(page, "Next scheduled attempt") || strings.Contains(page, backup.ErrDestinationFull.Error()) {
		t.Fatal("unsaved drive failure offered a retry or hid the state failure")
	}
	if download.Code != 200 || !json.Valid(download.Body.Bytes()) || !strings.Contains(download.Body.String(), original.SnapshotID) {
		t.Fatal("failed state save obscured prior recovery point")
	}
	restore()
	p = restartHome(t, p)
	if h := p.state.HomeProtection; h == nil || h.Receipt != original || h.CaptureID != id {
		t.Fatal("restart lost the durable receipt or pending attempt")
	}
	retried := ""
	if err := p.scheduleBackup(access, true, func() time.Time { return friday.Add(time.Hour) }, func(_ context.Context, _ providerJob, _ homeBackupOperation, key, _, _ string, _ householdArchiveProfile) (backup.Receipt, error) {
		retried = key
		return backup.Receipt{}, backup.ErrDestinationFull
	}); err != nil {
		t.Fatal(err)
	}
	p.jobs.Wait()
	page, _ = protectionViews(t, p, access)
	if retried != id || strings.Count(page, backup.ErrDestinationFull.Error()) != 1 || !strings.Contains(page, "Back up now") || p.state.HomeProtection.Receipt != original {
		t.Fatal("durable retry failed to restore drive-specific guidance")
	}
}
