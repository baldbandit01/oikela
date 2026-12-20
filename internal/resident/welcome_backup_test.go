package resident

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
	"oikela/internal/household"
)

func TestWelcomeCaptureAge(t *testing.T) {
	now := friday
	for _, tc := range []struct {
		age  time.Duration
		want string
		due  bool
	}{
		{0, "less than a minute ago", false},
		{time.Minute, "1 minute ago", false},
		{59 * time.Minute, "59 minutes ago", false},
		{time.Hour, "1 hour ago", false},
		{24*time.Hour - time.Second, "23 hours ago", false},
		{24 * time.Hour, "1 day ago", true},
		{48 * time.Hour, "2 days ago", true},
	} {
		start := now.Add(-tc.age)
		v := providerView{State: providerState{HomePreparation: &homePreparation{
			Receipt: backup.Receipt{SnapshotID: "prior", SHA256: "digest"}, BackupVerifiedAt: now,
			Window: captureWindow{Start: start, End: start},
		}}}
		got := v.welcomeBackup(now)
		if got.Age != tc.want || got.Attention != tc.due || strings.Contains(got.Notice, "is due") != tc.due {
			t.Errorf("%s: %+v", tc.want, got)
		}
	}
}

func TestWelcomeReceiptAndCoverage(t *testing.T) {
	p, a, link := completedPhotosFixture(t, "example.test", household.Clients{Owner: "123", ControllerID: "client"})
	h := handlerWithIdentity(a.controller, p, a, p.listenerHost, "", "csrf", "", nil)
	owner := httptest.NewRecorder()
	if err := a.signInAs(owner, "OIDC", link); err != nil {
		t.Fatal(err)
	}
	get := func(path string) string {
		t.Helper()
		r := httptest.NewRequest("GET", "http://"+p.listenerHost+path, nil)
		r.AddCookie(owner.Result().Cookies()[0])
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s returned %d", path, w.Code)
		}
		return w.Body.String()
	}
	welcome := func(attention bool, want ...string) {
		t.Helper()
		html := get("/setup/welcome")
		for _, word := range append(want, "Setup complete", `href="/home/protection"`, "Your latest verified backup") {
			if !strings.Contains(html, word) {
				t.Fatalf("missing %q", word)
			}
		}
		if strings.Contains(html, "Protected &amp; ready") == attention || strings.Contains(html, "private-snapshot") || strings.Contains(html, "private-digest") {
			t.Fatal("misleading protection status or private receipt details")
		}
	}
	now := time.Now().UTC()
	op := p.state.HomePreparation
	welcome(true, "We can’t tell", "fresh backup is due", "Photos is optional", "bookmark", "same connection", `href="/home"`)
	op.Window = captureWindow{Start: now.Add(-2 * time.Hour), End: now.Add(-time.Hour)}
	op.BackupVerifiedAt = now
	welcome(false, "2 hours ago", "Later changes are excluded")
	latest := backup.Receipt{SnapshotID: "private-snapshot", SHA256: "private-digest"}
	window := captureWindow{Start: now.Add(-50 * time.Hour), End: now.Add(-49 * time.Hour)}
	point := verifiedProtection(latest, window, now)
	p.state.HomeProtection = point
	p.state.HomeCertificateIssue = "Check the address"
	welcome(true, "Check the address", "2 days ago", "fresh backup is due")
	if !strings.Contains(get("/home/protection/recovery-receipt"), latest.SnapshotID) {
		t.Fatal("receipt selection diverged")
	}
	p.state.HomeCertificateIssue = ""
	point.Status = "running"
	point.Pending = op.Window
	welcome(true, "A backup is running", "2 days ago")
	point.Status = "interrupted"
	welcome(true, "Backup interrupted", "2 days ago")
	point.Status = "verified"
	point.Window = op.Window
	photos := &homePhotosOperation{Status: "running", Phase: "install"}
	p.state.HomePhotos = photos
	welcome(true, "Photos isn’t covered yet")
	photos.Status, photos.Phase = "waiting", "owner"
	welcome(true, "Photos isn’t covered yet")
	photos.Status, photos.Phase = "ready", "complete"
	welcome(true, "Photos coverage is unconfirmed")
	photos.Receipt = latest
	welcome(false, "also includes Photos")
	point.Receipt = backup.Receipt{SnapshotID: "subsequent", SHA256: "updated"}
	photos.Updated = now.Add(-90 * time.Minute)
	welcome(true, "Photos coverage is unconfirmed")
	photos.Updated = now.Add(-3 * time.Hour)
	welcome(false, "also includes Photos")
	p.fatal = context.Canceled
	welcome(true, "couldn’t save progress")
	p.fatal = nil
	point.VerifiedAt = now.Add(24 * time.Hour)
	welcome(true, "We can’t tell")
	point.Receipt.SHA256 = ""
	welcome(true, "receipt is incomplete")
	p.state.HomeProtection = nil
	welcome(true, "Photos coverage is unconfirmed")
	op.Plan.CoreOnly = false
	welcome(false, "also includes Photos", `href="https://example.test"`)
}
