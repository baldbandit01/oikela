package resident

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
)

// The guest-side TLS and rollback probes are exercised separately in
// test_photos_certificate.py. Feed both exit results through the controller
// and recover the exact preceding core point after a controller restart.
func TestPhotosCertificateFailureKeepsCore(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	binary, binding, _, _ := disposableRepository(t, ctx, t.TempDir())
	client, err := backup.NewClient(binary, t.TempDir(), binding)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	const id = "123456789012345678901234"
	const password = "synthetic prior recovery"
	verifier, err := prepareRecoveryVerifier(password)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC()
	data := fixtureProfileArchive(t, id, verifier, "", string(coreOnlyArchive)+"\n", false, nil)
	receipt, err := client.Capture(ctx, id, "", func(w io.Writer) error { _, err := w.Write(data); return err }, func(r io.Reader) error { return verifyHouseholdArchiveProfile(r, id, verifier, true, coreOnlyArchive) })
	if err != nil {
		t.Fatal(err)
	}
	checked := time.Now().UTC()
	for _, tc := range []struct{ code, want string }{{"1", "resume Photos setup"}, {"75", "use recovery on your setup computer"}} {
		t.Run(tc.code, func(t *testing.T) {
			p, a := syntheticHome(t, false)
			op := p.state.HomePreparation
			op.Receipt, op.BackupVerifiedAt, op.Window = receipt, checked, captureWindow{Start: start, End: checked}
			p.state.HomeProtection = verifiedProtection(receipt, op.Window, checked)
			fault := exec.CommandContext(ctx, "sh", "-c", "exit "+tc.code).Run()
			detail := photosCertificateError(fmt.Errorf("fixture: %w", fault)).Error()
			p.state.HomePhotos = &homePhotosOperation{Status: "interrupted", Phase: "install", Review: photosReview(op), Detail: detail}
			if err := p.save(); err != nil {
				t.Fatal(err)
			}
			reopened := restartHome(t, p)
			h := reopened.state.HomeProtection
			if h == nil || h.Receipt != receipt || !h.VerifiedAt.Equal(checked) || !reopened.state.HomePreparation.complete() || reopened.state.HomePreparation.Receipt != receipt || !reopened.state.HomePreparation.Plan.CoreOnly {
				t.Fatal("prior core point changed")
			}
			if reopened.state.HomePhotos == nil || !strings.Contains(reopened.state.HomePhotos.Detail, tc.want) {
				t.Fatal("lost actionable Photos failure")
			}
			page, export := protectionViews(t, reopened, a)
			if !strings.Contains(page, "Protected") || !strings.Contains(export, receipt.SnapshotID) || strings.Contains(page, receipt.SnapshotID) {
				t.Fatal("prior core protection is no longer available")
			}
			dest := filepath.Join(t.TempDir(), "restored")
			if err := RecoverHouseholdArchive(ctx, binding, h.Receipt, dest, filepath.Dir(binary), 8<<20); err != nil {
				t.Fatal(err)
			}
			saved, err := os.ReadFile(filepath.Join(dest, "controller/recovery.sha256"))
			if err != nil || !matchesRecoveryPassword(string(saved), password) {
				t.Fatal("prior recovery password no longer works")
			}
			if _, err := os.Stat(filepath.Join(dest, "guest/library")); !os.IsNotExist(err) {
				t.Fatal("unexpected Photos coverage")
			}
		})
	}
}
