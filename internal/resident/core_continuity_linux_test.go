package resident

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
)

// Test-only producer. The scheduler still requests a combined point after
// Photos activation. Use a distinct operation and no combined series here.
func captureIndependentCore(t *testing.T, ctx context.Context, db fixturePG, client backup.Client, access *identityAccess) backup.Receipt {
	t.Helper()
	verifier, err := access.controller.recoveryVerifier()
	if err != nil {
		t.Fatal(err)
	}
	const id = "0102030405060708090a0b0c"
	dump := db("pg_dump", "-d", "identity", "-Fc", "--no-owner", "--no-privileges")
	archive := fixtureProfileArchive(t, id, verifier, "", string(coreOnlyArchive)+"\n", false, map[string]string{"guest/identity.dump": string(dump)})
	receipt, err := client.Capture(ctx, id, "", func(w io.Writer) error { _, err := w.Write(archive); return err }, func(r io.Reader) error {
		return verifyHouseholdArchiveProfile(r, id, verifier, true, coreOnlyArchive)
	})
	if err != nil {
		t.Fatal(err)
	}
	// No second producer on retry. Never advertise a Photos restore point.
	again, err := client.Capture(ctx, id, "", func(io.Writer) error { return os.ErrExist }, func(r io.Reader) error {
		return verifyHouseholdArchiveProfile(r, id, verifier, true, coreOnlyArchive)
	})
	if err != nil || again != receipt {
		t.Fatalf("core retry: %v", err)
	}
	return receipt
}

func checkIndependentCore(t *testing.T, ctx context.Context, pg, binary string, binding backup.Binding, receipt backup.Receipt, checkpoint int) {
	t.Helper()
	root := t.TempDir()
	recovered := filepath.Join(root, "core")
	if err := RecoverHouseholdArchive(ctx, binding, receipt, recovered, filepath.Dir(binary), 8<<20); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{"guest/library", "guest/photos.dump", "guest/photos-config.json"} {
		if _, err := os.Lstat(filepath.Join(recovered, entry)); !os.IsNotExist(err) {
			t.Fatal("unexpected app state in core point")
		}
	}
	verifier, err := os.ReadFile(filepath.Join(recovered, "controller/recovery.sha256"))
	if err != nil || !matchesRecoveryPassword(string(verifier), fixturePassphrase) {
		t.Fatal("independent core recovery unavailable")
	}
	query, stop := recoveryPostgres(t, ctx, pg, filepath.Join(root, "postgres"))
	defer stop()
	query("createdb", "identity")
	query("pg_restore", "--exit-on-error", "-d", "identity", filepath.Join(recovered, "guest/identity.dump"))
	row := query("psql", "-d", "identity", "-Atc", "SELECT row_to_json(m) FROM membership m")
	var member accessSnapshot
	if err := json.Unmarshal(row, &member); err != nil || member.Active || member.Revision != checkpoint {
		t.Fatal("newer revocation missing from core point")
	}
	if got := strings.TrimSpace(string(query("psql", "-d", "identity", "-Atc", "SELECT count(*) FROM invitation"))); got != "0" {
		t.Fatal("spent invitation returned")
	}
	app := servePhotoFixture(t, filepath.Join(recovered, "guest/library"))
	app.state.Store(&member)
	app.request(t, "/login", "owner", 204)
	app.request(t, "/manage", "owner", 204)
	app.request(t, "/login", "member-proof", 403)
	app.request(t, "/manage", "member-session", 403)
	t.Log("isolated core replay retained the later removal and spent invitation without Photos")
}

// Measure the existing scheduler boundary without waiting a day or changing
// the worker timeout. No duplicate combined writer may take over the retry.
func TestCombinedCaptureAcrossDueTime(t *testing.T) {
	p, access := syntheticHome(t, true)
	started := make(chan householdArchiveProfile, 1)
	release := make(chan struct{})
	defer p.jobs.Wait()
	defer close(release)
	op := p.state.HomePreparation
	old := verifiedProtection(op.Receipt, captureWindow{friday, friday}, friday)
	p.state.HomeProtection = old
	now := friday.Add(householdBackupInterval)
	capture := func(ctx context.Context, _ providerJob, _ homeBackupOperation, _, _, _ string, profile householdArchiveProfile) (backup.Receipt, error) {
		started <- profile
		select {
		case <-release:
			return backup.Receipt{}, os.ErrDeadlineExceeded
		case <-ctx.Done():
			return backup.Receipt{}, ctx.Err()
		}
	}
	if err := p.scheduleBackup(access, false, func() time.Time { return now }, capture); err != nil {
		t.Fatal(err)
	}
	select {
	case profile := <-started:
		if profile != coreWithPhotosArchive {
			t.Fatal("expected combined capture")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("due operation did not start")
	}
	pending := p.view("", nil).State.HomeProtection.CaptureID
	if pending == "" {
		t.Fatal("no pending operation")
	}
	later := now.Add(householdBackupInterval)
	err := p.scheduleBackup(access, false, func() time.Time { return later }, capture)
	if err == nil || !strings.Contains(err.Error(), "busy") {
		t.Fatal("expected existing scheduler to report busy during a stalled capture")
	}
	h := p.view("", nil).State.HomeProtection
	if h.Receipt != op.Receipt || h.CaptureID != pending || !h.VerifiedAt.Equal(friday) {
		t.Fatal("stalled request displaced prior receipt or retry")
	}
}
