package resident

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
)

func TestPhotosProgressRequiresDurableState(t *testing.T) {
	dir := t.TempDir()
	prior := &homePhotosOperation{Status: "running", Phase: "backup", CaptureID: "previous-capture"}
	receipt := backup.Receipt{SnapshotID: "previous"}
	protection := verifiedProtection(receipt, captureWindow{}, time.Now())
	p := &providerControl{dir: dir, state: providerState{HomePhotos: prior, HomeProtection: protection}}
	if err := p.save(); err != nil {
		t.Fatal(err)
	}
	previous, err := os.ReadFile(filepath.Join(dir, providerStateFile))
	if err != nil {
		t.Fatal(err)
	}
	restore := obstructReceiptSave(t, p)
	next := *prior
	next.Status, next.Phase, next.Receipt = "ready", "complete", backup.Receipt{SnapshotID: "uncommitted"}
	if err := p.recordPhotos(next, verifiedProtection(next.Receipt, captureWindow{}, time.Now())); err == nil {
		t.Fatal("unwritten Photos completion was accepted")
	}
	if p.fatal == nil || p.state.HomePhotos != prior || p.state.HomeProtection != protection ||
		p.state.HomePhotos.Receipt.SnapshotID != "" || p.state.HomeProtection.Receipt.SnapshotID != receipt.SnapshotID {
		t.Fatal("failed write published unverified Photos state")
	}
	restore()
	current, err := os.ReadFile(filepath.Join(dir, providerStateFile))
	if err != nil || string(current) != string(previous) {
		t.Fatal("last durable Photos state changed")
	}
}

func TestPhotosMarkerFailureRemainsRetryable(t *testing.T) {
	p, _ := syntheticHome(t, false)
	p.state.Job = &providerJob{Status: "ready"}
	receipt := backup.Receipt{SnapshotID: "verified-photos", SHA256: strings.Repeat("d", 64)}
	p.state.HomePhotos = &homePhotosOperation{Status: "waiting", Phase: "publish", Receipt: receipt}
	p.state.HomeProtection = verifiedProtection(receipt, captureWindow{}, time.Now())
	if err := p.save(); err != nil {
		t.Fatal(err)
	}
	p.syntheticHomeRun.pinPhotos = func(context.Context) error { return errors.New("publication unavailable") }
	p.publishProtectedPhotos(context.Background(), *p.state.Job)
	if p.state.HomePhotos.Status != "interrupted" || p.state.HomePhotos.Phase != "publish" ||
		p.state.HomeProtection.Receipt != receipt || !photosBackupsInclude(p.state.HomePhotos, p.state.HomeProtection) {
		t.Fatal("failed marker lost verified protection or retry stage")
	}
	p = restartHome(t, p)
	if p.state.HomePhotos.Phase != "publish" || p.state.HomePhotos.Status != "interrupted" {
		t.Fatal("restart lost publication retry")
	}
	p.syntheticHomeRun.pinPhotos = func(context.Context) error { return nil }
	p.publishProtectedPhotos(context.Background(), *p.state.Job)
	if p.state.HomePhotos.Status != "ready" || !photosBackupsInclude(p.state.HomePhotos, p.state.HomeProtection) {
		t.Fatal("publication retry did not finish Photos")
	}
}

func TestPhotosFinalSaveFailureKeepsInclusiveBackupAndRetry(t *testing.T) {
	p, access := syntheticHome(t, false)
	p.state.Job = &providerJob{Status: "ready"}
	newReceipt := backup.Receipt{SnapshotID: "photos-verified", SHA256: strings.Repeat("b", 64)}
	p.state.HomePhotos = &homePhotosOperation{Status: "waiting", Phase: "publish", CaptureID: "photos-capture", Receipt: newReceipt}
	p.state.HomeProtection = verifiedProtection(newReceipt, captureWindow{}, time.Now())
	if err := p.save(); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(p.dir, "photos-ready-synthetic")
	var restore func()
	p.syntheticHomeRun.pinPhotos = func(context.Context) error {
		if err := os.WriteFile(marker, []byte("published"), 0600); err != nil {
			return err
		}
		restore = obstructReceiptSave(t, p)
		return nil
	}
	p.publishProtectedPhotos(context.Background(), *p.state.Job)
	if p.fatal == nil || p.state.HomePhotos.Phase != "publish" || p.state.HomePhotos.Status == "ready" ||
		p.state.HomeProtection.Receipt != newReceipt {
		t.Fatal("failed final save published unwritten readiness or lost the receipt")
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("portal marker was not published before the failed final save", err)
	}
	restore()
	p = restartHome(t, p)
	if p.state.HomePhotos.Phase != "publish" || p.state.HomePhotos.Receipt != newReceipt ||
		p.state.HomeProtection.Receipt != newReceipt || !photosBackupsInclude(p.state.HomePhotos, p.state.HomeProtection) {
		t.Fatal("restart lost the verified Photos capture while the portal was visible")
	}
	profiles := make(chan householdArchiveProfile, 1)
	if err := p.scheduleBackup(access, true, time.Now, func(_ context.Context, _ providerJob, _ homeBackupOperation, _, _, _ string, profile householdArchiveProfile) (backup.Receipt, error) {
		profiles <- profile
		return backup.Receipt{SnapshotID: "scheduled-photos", SHA256: strings.Repeat("c", 64)}, nil
	}); err != nil {
		t.Fatal(err)
	}
	p.jobs.Wait()
	if profile := <-profiles; profile != coreWithPhotosArchive || !photosBackupsInclude(p.state.HomePhotos, p.state.HomeProtection) {
		t.Fatal("the next or later backup omitted visible Photos")
	}
	p.syntheticHomeRun.pinPhotos = func(context.Context) error { return os.WriteFile(marker, []byte("published"), 0600) }
	p.publishProtectedPhotos(context.Background(), *p.state.Job)
	if p.fatal != nil || p.state.HomePhotos.Status != "ready" || p.state.HomePhotos.Phase != "complete" ||
		p.state.HomeProtection.Receipt.SnapshotID != "scheduled-photos" || len(profiles) != 0 {
		t.Fatal("idempotent publication retry failed or started another capture")
	}
}
