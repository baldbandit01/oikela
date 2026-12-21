package resident

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
)

var friday = time.Date(2030, 1, 4, 12, 0, 0, 0, time.UTC)

func syntheticHome(t *testing.T, photos bool) (*providerControl, *identityAccess) {
	t.Helper()
	dir := t.TempDir()
	c := openFixture(t, filepath.Join(dir, "controller"))
	t.Cleanup(func() { c.Close() })
	if _, err := c.InitializeRecovery(); err != nil {
		t.Fatal(err)
	}
	p, err := openProvider(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.cancel)
	p.state.Job = &providerJob{}
	p.state.HomeBackup = &homeBackupOperation{Phase: "verified", ID: strings.Repeat("a", 24)}
	p.state.HomePreparation = &homePreparation{Plan: homePreparationPlan{CoreOnly: true}, Phase: "complete", Status: "complete", AccessVerifiedAt: friday, RecoveryVerifiedAt: friday, SetupRetiredAt: friday, BackupVerifiedAt: friday.Add(-24 * time.Hour), Receipt: backup.Receipt{SnapshotID: "initial", SHA256: strings.Repeat("a", 64)}}
	if photos {
		p.state.HomePhotos = &homePhotosOperation{Status: "ready"}
	}
	return p, newIdentityAccess(c)
}

func restartHome(t *testing.T, p *providerControl) *providerControl {
	t.Helper()
	p.cancel()
	next, err := openProvider(p.dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(next.cancel)
	return next
}

func protectionViews(t *testing.T, p *providerControl, access *identityAccess) (string, string) {
	t.Helper()
	page, out := httptest.NewRecorder(), httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/home/protection", nil)
	p.serveProtection(page, req, "localhost", "fixture", access)
	p.serveRecoveryReceipt(out, req)
	if page.Code != 200 || out.Code != 200 || !json.Valid(out.Body.Bytes()) {
		t.Fatal(page.Code, out.Code)
	}
	return page.Body.String(), out.Body.String()
}

func assertProtectionHeader(t *testing.T, page, status string) {
	t.Helper()
	header := strings.SplitN(page, "</header>", 2)[0]
	if !strings.Contains(header, status) || strings.Contains(header, " Setup</span>") || strings.Contains(header, "Progress saves automatically") {
		t.Fatalf("wrong household protection header: %s", header)
	}
	if status != "Protected &amp; ready" && strings.Contains(header, "Protected &amp; ready") {
		t.Fatal("reassuring badge shown before fresh protection")
	}
}

// The CLI double commits stdin before failing the first show. Exercise the
// real snapshot lookup, producer suppression, readback and digest calculation.
func TestDelayedReadback(t *testing.T) {
	for _, photos := range []bool{false, true} {
		t.Run(fmt.Sprint("photos=", photos), func(t *testing.T) {
			p, access := syntheticHome(t, photos)
			dir := t.TempDir()
			binary := filepath.Join(dir, "kopia")
			const script = `#!/bin/bash
set -eu
cd "$(dirname "$0")"
shift 5
case "$1 $2" in
 "snapshot list")
 id=${5#--tags=operation:}
 if test -f "$id"; then
 printf '[{"ID":"%s","Description":"Oikela household backup %s","Source":{"Path":"%s"},"RootEntry":{"obj":"%s"}}]' "$id" "$id" "$3" "$id"
 else echo '[]'; fi;;
 "snapshot create") cat >"${6#--tags=operation:}";;
 "show "*) if ! test -e failed; then touch failed; exit 1; fi; cat "${2%/*}";;
 *) exit 2;;
esac
`
			if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "repository.config"), nil, 0600); err != nil {
				t.Fatal(err)
			}
			client, err := backup.NewClient(binary, dir, backup.Binding{})
			if err != nil {
				t.Fatal(err)
			}
			now := friday
			old, addition := "settings v1", "settings v2"
			if photos {
				old, addition = "old original", "Saturday photo"
			}
			data := old
			run := func() {
				err := p.scheduleBackup(access, false, func() time.Time { return now }, func(ctx context.Context, j providerJob, d homeBackupOperation, id, series, v string, profile householdArchiveProfile) (backup.Receipt, error) {
					if (profile == coreWithPhotosArchive) != photos {
						t.Error("wrong profile")
					}
					return client.Capture(ctx, id, series, func(w io.Writer) error {
						if _, err := io.WriteString(w, data); err != nil {
							return err
						}
						return p.recordWindow(id, captureWindow{now, now})
					}, func(r io.Reader) error { _, err := io.ReadAll(r); return err })
				})
				if err != nil {
					t.Fatal(err)
				}
				p.jobs.Wait()
			}
			run()
			id := p.state.HomeProtection.CaptureID
			if id == "" || p.state.HomeProtection.Status != "interrupted" {
				t.Fatal("missing pending operation")
			}
			p = restartHome(t, p)
			data = old + "\n" + addition
			now = friday.Add(48 * time.Hour)
			run()
			a := *p.state.HomeProtection
			if a.Receipt.SnapshotID != id || !a.VerifiedAt.Equal(now) || a.NextAt.After(now) {
				t.Fatalf("delayed A: %+v", a)
			}
			page, export := protectionViews(t, p, access)
			for _, want := range []string{"4 Jan 2030", "6 Jan 2030", "overdue", "later changes"} {
				if !strings.Contains(page, want) {
					t.Error("screen missing", want)
				}
			}
			for _, want := range []string{"2030-01-04", "2030-01-06", "later changes", id} {
				if !strings.Contains(export, want) {
					t.Error("receipt missing", want)
				}
			}
			if !photos && strings.Contains(strings.ToLower(page+export), "photos") {
				t.Error("core-only mentions photos")
			}
			check := func(r backup.Receipt, want string) {
				got, err := os.ReadFile(filepath.Join(dir, r.SnapshotID))
				if err != nil || sha256.Sum256(got) != sha256.Sum256([]byte(want)) || r.SHA256 != fmt.Sprintf("%x", sha256.Sum256(got)) {
					t.Fatal("restored contents differ", err)
				}
			}
			check(a.Receipt, old)
			run()
			b := p.state.HomeProtection
			if b.Receipt.SnapshotID == id || !b.VerifiedAt.Equal(now) || !b.NextAt.Equal(now.Add(24*time.Hour)) {
				t.Fatalf("control B: %+v", b)
			}
			check(b.Receipt, data)
			check(a.Receipt, old)
		})
	}
}

func TestInterruptedSelection(t *testing.T) {
	p, access := syntheticHome(t, true)
	a := householdProtection{Status: "verified", Receipt: backup.Receipt{SnapshotID: "A", SHA256: strings.Repeat("c", 64)}, VerifiedAt: friday, Window: captureWindow{friday, friday}, NextAt: friday.Add(24 * time.Hour)}
	p.state.HomeProtection = &a
	a.CaptureID = "B"
	a.Status = "running"
	if err := p.save(); err != nil {
		t.Fatal(err)
	}
	p = restartHome(t, p)
	page, _ := protectionViews(t, p, access)
	if !strings.Contains(page, "interrupted") || !strings.Contains(page, "Back up now") || !strings.Contains(page, "4 Jan 2030") {
		t.Error("missing recovery guidance")
	}
	lost := &backupAttempt{id: "B"}
	stale := func() {
		before := *p.state.HomeProtection
		running := p.running
		p.finishBackup(lost, backup.Receipt{SnapshotID: "B", SHA256: strings.Repeat("d", 64)}, nil, friday.Add(80*time.Hour))
		if *p.state.HomeProtection != before || p.running != running {
			t.Fatal("late completion changed protection")
		}
	}
	stale()
	p.state.HomeProtection.Status = "running"
	p.attempt = &backupAttempt{id: "B"}
	p.running = true
	stale()
	p.finishBackup(p.attempt, backup.Receipt{}, errInvalidHouseholdArchive, friday.Add(time.Hour))
	p.state.HomeProtection.CaptureID = "C"
	p.attempt = &backupAttempt{id: "C"}
	p.state.HomeProtection.Status = "running"
	p.running = true
	stale()
	if p.state.HomeProtection.Receipt != a.Receipt {
		t.Fatal("lost A")
	}
	p.finishBackup(p.attempt, backup.Receipt{SnapshotID: "C", SHA256: strings.Repeat("e", 64)}, nil, friday.Add(48*time.Hour))
	stale()
	p = restartHome(t, p)
	if p.state.HomeProtection.Receipt.SnapshotID != "C" {
		t.Fatal("lost C")
	}
}

func TestUnavailableRecoveryRecord(t *testing.T) {
	p, access := syntheticHome(t, false)
	if err := os.Remove(filepath.Join(access.controller.dir, "recovery.sha256")); err != nil {
		t.Fatal(err)
	}
	if err := p.startScheduledBackup(access, false); err == nil {
		t.Fatal("missing recovery record accepted")
	}
	p = restartHome(t, p)
	page, out := protectionViews(t, p, access)
	if !strings.Contains(page, "recovery record") || !strings.Contains(out, "initial") || !strings.Contains(out, "unknown") {
		t.Fatal("missing failure or fabricated coverage")
	}
}

func TestStalledBackupPreservesReceipt(t *testing.T) {
	p, access := syntheticHome(t, false)
	started, release := make(chan struct{}), make(chan struct{})
	defer func() { close(release); p.jobs.Wait() }()
	err := p.scheduleBackup(access, false, func() time.Time { return friday }, func(ctx context.Context, _ providerJob, _ homeBackupOperation, _, _, _ string, _ householdArchiveProfile) (backup.Receipt, error) {
		close(started)
		<-release
		return backup.Receipt{}, context.DeadlineExceeded
	})
	if err != nil {
		t.Fatal(err)
	}
	<-started
	if p.startScheduledBackup(access, true) == nil {
		t.Fatal("started competing capture")
	}
	page, out := protectionViews(t, p, access)
	if !strings.Contains(page, "overdue") || !strings.Contains(out, "initial") || strings.Contains(page, "Back up now") {
		t.Fatal("stalled operation obscured prior receipt or allowed overlap")
	}
}

func TestFullDrivePreservesReceiptAcrossRestart(t *testing.T) {
	p, access := syntheticHome(t, false)
	p.state.HomePreparation.Plan.Home.Name = "Fixture home"
	if err := p.save(); err != nil {
		t.Fatal(err)
	}
	now := friday
	run := func(result backup.Receipt, failure error) string {
		t.Helper()
		var attempt string
		err := p.scheduleBackup(access, true, func() time.Time { return now }, func(ctx context.Context, _ providerJob, _ homeBackupOperation, id, _, _ string, _ householdArchiveProfile) (backup.Receipt, error) {
			attempt = id
			if failure == nil {
				if err := p.recordWindow(id, captureWindow{now, now}); err != nil {
					return backup.Receipt{}, err
				}
			}
			return result, failure
		})
		if err != nil {
			t.Fatal(err)
		}
		p.jobs.Wait()
		return attempt
	}
	id := run(backup.Receipt{}, backup.ErrDestinationFull)
	p = restartHome(t, p)
	h := p.state.HomeProtection
	if id == "" || h.Status != "interrupted" || h.CaptureID != id || !h.NextAt.Equal(now.Add(householdBackupRetry)) || h.Receipt != p.state.HomePreparation.Receipt {
		t.Fatal("lost the original receipt or pending retry")
	}
	page, receipt := protectionViews(t, p, access)
	if strings.Count(page, backup.ErrDestinationFull.Error()) != 1 || !strings.Contains(receipt, "initial") || !strings.Contains(page, "Back up now") {
		t.Fatal("missing drive warning, recovery receipt or retry")
	}
	assertProtectionHeader(t, page, "Protection needs attention")
	now = now.Add(householdBackupRetry)
	next := backup.Receipt{SnapshotID: "replacement", SHA256: strings.Repeat("d", 64)}
	if run(next, nil) != id || p.state.HomeProtection.Receipt != next {
		t.Fatal("retry lost its identity or failed to advance receipt")
	}
	page, _ = protectionViews(t, p, access)
	if strings.Contains(page, backup.ErrDestinationFull.Error()) {
		t.Fatal("stale warning after success")
	}
	assertProtectionHeader(t, page, "Protected &amp; ready")
}

func TestProtectionHeaderOverdue(t *testing.T) {
	p, access := syntheticHome(t, false)
	p.state.HomePreparation.Plan.Home.Name = "Fixture home"
	old := time.Now().UTC().Add(-48 * time.Hour)
	h := verifiedProtection(p.state.HomePreparation.Receipt, captureWindow{old, old.Add(time.Minute)}, old.Add(2*time.Minute))
	p.state.HomeProtection = h
	page, receipt := protectionViews(t, p, access)
	if !strings.Contains(page, "A fresh backup is due") || !strings.Contains(receipt, "initial") || !strings.Contains(page, "Back up now") {
		t.Fatal("overdue protection hid its warning, previous receipt or retry")
	}
	assertProtectionHeader(t, page, "Protection needs attention")
	current := time.Now().UTC()
	h = verifiedProtection(p.state.HomePreparation.Receipt, captureWindow{current, current}, current)
	h.Status = "running"
	p.state.HomeProtection = h
	page, _ = protectionViews(t, p, access)
	assertProtectionHeader(t, page, "Checking protection")
}
