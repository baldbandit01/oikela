package resident

import (
	"os"
	"path/filepath"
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
