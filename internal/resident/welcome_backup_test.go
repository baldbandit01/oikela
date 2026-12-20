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
		if strings.Contains(html, "Backup current") == attention || strings.Contains(html, "private-snapshot") || strings.Contains(html, "private-digest") {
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
	welcome(true, "Open Photos to check setup progress")
	photos.Status, photos.Phase = "waiting", "owner"
	welcome(true, "Open Photos to check setup progress")
	photos.Status, photos.Phase = "ready", "complete"
	welcome(true, "Photos coverage is unconfirmed")
	photos.Receipt = latest
	welcome(false, "also includes Photos")
	point.Receipt = backup.Receipt{SnapshotID: "subsequent", SHA256: "updated"}
	photos.Updated = now.Add(-90 * time.Minute)
	welcome(true, "Photos coverage is unconfirmed")
	photos.Updated = now.Add(-3 * time.Hour)
	welcome(true, "Photos coverage is unconfirmed")
	point.VerifiedProfile = coreWithPhotosArchive
	welcome(false, "also includes Photos")
	p.fatal = context.Canceled
	welcome(true, "couldn’t save progress")
	p.fatal = nil
	point.VerifiedAt = now.Add(24 * time.Hour)
	welcome(true, "We can’t tell")
	point.Receipt.SHA256 = ""
	welcome(true, "receipt is incomplete")
	p.state.HomeProtection = nil
	welcome(true, "excludes Photos")
	op.Plan.CoreOnly = false
	welcome(false, "also includes Photos", `href="https://example.test"`)
}

func TestWelcomeAndGuideUseSameVerifiedScope(t *testing.T) {
	now := time.Now().UTC()
	p, access := syntheticHome(t, true)
	photos := p.state.HomePhotos
	photos.Phase = "complete"
	photos.Updated = now.Add(-3 * time.Hour)
	photos.Receipt = backup.Receipt{SnapshotID: "first-photos", SHA256: "original"}
	later := backup.Receipt{SnapshotID: "later", SHA256: "digest"}
	h := verifiedProtection(later, captureWindow{now.Add(-time.Hour), now}, now)
	p.state.HomeProtection = h
	for _, tc := range []struct {
		name       string
		receipt    backup.Receipt
		profile    householdArchiveProfile
		web, guide string
		attention  bool
	}{
		{"missing", later, "", "Photos coverage is unconfirmed", "Coverage unknown", true},
		{"core-only", later, coreOnlyArchive, "excludes Photos", "Photos were excluded", true},
		{"combined", later, coreWithPhotosArchive, "also includes Photos", "Photos library were included", false},
		{"initial Photos receipt", photos.Receipt, "", "also includes Photos", "Photos library were included", false},
		{"contradiction", photos.Receipt, coreOnlyArchive, "Photos coverage is unconfirmed", "Coverage unknown", true},
		{"changed digest", backup.Receipt{SnapshotID: "first-photos", SHA256: "different"}, "", "Photos coverage is unconfirmed", "Coverage unknown", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h.Receipt, h.VerifiedProfile = tc.receipt, tc.profile
			summary := p.view("", nil).welcomeBackup(now)
			w := httptest.NewRecorder()
			p.serveRecoveryReceipt(w, httptest.NewRequest("GET", "/home/protection/recovery-receipt?format=guide", nil))
			page, _ := protectionViews(t, p, access)
			if !strings.Contains(page, tc.web) || strings.Contains(page, "Backup current") == tc.attention {
				t.Errorf("protection page should report %q, attention %v", tc.web, tc.attention)
			}
			if summary.Attention != tc.attention || !strings.Contains(summary.Scope, tc.web) || w.Code != 200 || !strings.Contains(w.Body.String(), tc.guide) {
				t.Errorf("inconsistent coverage for %s: welcome %q, expected guide %q", tc.name, summary.Scope, tc.guide)
			}
		})
	}
}

func TestProtectionSeparatesPendingAndSelectedCopy(t *testing.T) {
	p, access := syntheticHome(t, true)
	p.state.HomePhotos.Phase = "complete"
	now := time.Now().UTC()
	op := p.state.HomePreparation
	op.Window = captureWindow{now.Add(-time.Hour), now}
	op.BackupVerifiedAt = now
	h := &householdProtection{Status: "running", Pending: captureWindow{Start: now}}
	p.state.HomeProtection = h
	for _, status := range []string{"running", "interrupted"} {
		h.Status = status
		page, data := protectionViews(t, p, access)
		if !strings.Contains(page, "excludes Photos") || !strings.Contains(data, op.Receipt.SnapshotID) ||
			strings.Contains(page, "Backup current") || strings.Contains(page, "1 Jan 0001") {
			t.Errorf("%s did not describe prior receipt", status)
		}
	}
	h.Status = "verified"
	h.VerifiedAt = now
	h.Window = op.Window
	h.VerifiedProfile = coreWithPhotosArchive
	h.Receipt = backup.Receipt{SnapshotID: "later", SHA256: "digest"}
	h.VerifiedAt = now.Add(time.Hour)
	h.NextAt = now.Add(2 * time.Hour)
	future, _ := protectionViews(t, p, access)
	if !strings.Contains(future, "dated in the future") || strings.Contains(future, "Backup current") || strings.Contains(future, "Next scheduled attempt") {
		t.Error("future verification presented as current")
	}
	h.VerifiedAt = now
	h.Receipt = backup.Receipt{}
	page := httptest.NewRecorder()
	p.serveProtection(page, httptest.NewRequest("GET", "/home/protection", nil), "localhost", "fixture", access)
	body := page.Body.String()
	if !strings.Contains(body, "receipt is incomplete") || strings.Contains(body, "Backup current") ||
		strings.Contains(body, "Download recovery receipt") || strings.Contains(body, "Most recent verified backup") {
		t.Error("missing receipt offered protection or a broken download")
	}
}

func TestProtectionHeaderAcrossHomePages(t *testing.T) {
	p, a, link := completedPhotosFixture(t, "example.test", household.Clients{Owner: "123", ControllerID: "client"})
	handler := handlerWithIdentity(a.controller, p, a, p.listenerHost, "", "csrf", "", nil)
	session := httptest.NewRecorder()
	if err := a.signInAs(session, "OIDC", link); err != nil {
		t.Fatal(err)
	}
	op := p.state.HomePreparation
	op.Window = captureWindow{op.BackupVerifiedAt.Add(-time.Hour), op.BackupVerifiedAt}
	for _, tc := range []struct {
		state string
		ready bool
	}{{"fresh", true}, {"expired", false}, {"interrupted", false}, {"running", false}, {"unknown", false}, {"save failed", false}} {
		t.Run(tc.state, func(t *testing.T) {
			h := verifiedProtection(op.Receipt, op.Window, op.BackupVerifiedAt)
			p.state.HomeProtection = h
			switch tc.state {
			case "expired":
				h.Window.Start = h.VerifiedAt.Add(-48 * time.Hour)
			case "interrupted", "running":
				h.Status = tc.state
			case "unknown":
				h.Receipt.SnapshotID = "unconfirmed"
			case "save failed":
				p.fatal = context.Canceled
			}
			for _, path := range []string{"/setup/welcome", "/home/photos", "/home/remote", "/home/protection"} {
				req := httptest.NewRequest("GET", "http://"+p.listenerHost+path, nil)
				req.AddCookie(session.Result().Cookies()[0])
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, req)
				body := w.Body.String()
				if strings.Contains(body, "Protected &amp; ready") || strings.Contains(body, "Backup current") != tc.ready || !strings.Contains(body, "Private fixture") ||
					(!tc.ready && !strings.Contains(body, "Check protection")) {
					t.Errorf("%s inconsistent protection status (HTTP %d)", path, w.Code)
				}
			}
		})
	}
}
