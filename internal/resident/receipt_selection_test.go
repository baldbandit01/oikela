package resident

import (
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
	"oikela/internal/household"
)

func TestReceiptLinksDuringPhotosCapture(t *testing.T) {
	p, a, link := completedPhotosFixture(t, "example.test", household.Clients{Owner: "123", ControllerID: "client"})
	p.ctx, p.cancel = context.WithCancel(t.Context())
	defer func() { p.cancel(); p.jobs.Wait() }()
	p.state.Job = &providerJob{}
	p.state.HomeBackup = &homeBackupOperation{Phase: "verified", ID: strings.Repeat("a", 24)}
	p.state.HomePhotos = &homePhotosOperation{Status: "ready", Phase: "complete"}
	old := time.Now().UTC().Add(-49 * time.Hour)
	op := p.state.HomePreparation
	op.Receipt.SnapshotID = "private-old-point"
	op.Window = captureWindow{old, old.Add(time.Minute)}
	op.BackupVerifiedAt = old.Add(2 * time.Minute)
	h := handlerWithIdentity(a.controller, p, a, p.listenerHost, "", "csrf", "", nil)
	owner := httptest.NewRecorder()
	if err := a.signInAs(owner, "OIDC", link); err != nil {
		t.Fatal(err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("GET", "http://"+p.listenerHost+path, nil)
		r.AddCookie(owner.Result().Cookies()[0])
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	ready := make(chan struct{})
	release := make(chan struct{})
	err := p.scheduleBackup(a, false, time.Now, func(ctx context.Context, _ providerJob, _ homeBackupOperation, id, _, _ string, profile householdArchiveProfile) (backup.Receipt, error) {
		if profile != coreWithPhotosArchive {
			t.Error("expected combined capture")
		}
		now := time.Now().UTC()
		err := p.recordWindow(id, captureWindow{now, now})
		close(ready)
		select {
		case <-release:
		case <-ctx.Done():
			return backup.Receipt{}, ctx.Err()
		}
		return backup.Receipt{SnapshotID: "private-new-point", SHA256: "private-new-digest"}, err
	})
	if err != nil {
		t.Fatal(err)
	}
	<-ready
	links := func(path string, n int) []string {
		t.Helper()
		w := get(path)
		raw := w.Body.String()
		matches := regexp.MustCompile(`href="(/home/protection/recovery-receipt[^"]*)"`).FindAllStringSubmatch(raw, -1)
		if w.Code != 200 || len(matches) != n || strings.Contains(raw, "private-") {
			t.Fatalf("receipt links unavailable or disclosed private values on %s", path)
		}
		var paths []string
		for _, m := range matches {
			paths = append(paths, html.UnescapeString(m[1]))
		}
		return paths
	}
	page := get("/home/protection").Body.String()
	for _, want := range []string{"2 days ago", "excludes Photos", "recent changes to Photos, sign-in and home settings may be missing", "check back later"} {
		if !strings.Contains(page, want) {
			t.Errorf("missing progress detail %q", want)
		}
	}
	previous := append(links("/setup/welcome", 2), links("/home/protection", 3)...)
	for _, path := range previous {
		if w := get(path); w.Code != 200 || !strings.Contains(w.Body.String(), "private-old-point") {
			t.Fatal("previous point unavailable during capture")
		}
	}
	close(release)
	p.jobs.Wait()
	for _, path := range previous {
		w := get(path)
		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/home/protection?receipt=changed" || w.Header().Get("Content-Disposition") != "" || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "private-") {
			t.Errorf("an outdated link silently switched backups (HTTP %d)", w.Code)
		}
	}
	fresh := get("/home/protection?receipt=changed")
	if fresh.Code != 200 || !strings.Contains(fresh.Body.String(), "Review the date") || !strings.Contains(fresh.Body.String(), "also includes Photos") {
		t.Error("missing explanation and updated coverage")
	}
	for _, path := range links("/home/protection", 3) {
		if w := get(path); w.Code != 200 || !strings.Contains(w.Body.String(), "private-new-point") {
			t.Error("newly reviewed receipt unavailable")
		}
	}
}

func TestReceiptLinksAfterRestart(t *testing.T) {
	p, a := syntheticHome(t, false)
	if err := p.save(); err != nil {
		t.Fatal(err)
	}
	h := p.state.selectedProtection()
	key := p.state.receiptSelection(h)
	if key == "" {
		t.Fatal("no selection for the verified record")
	}
	p = restartHome(t, p)
	const route = "/home/protection/recovery-receipt?format=guide&point="
	download := func(query string) int {
		w := httptest.NewRecorder()
		p.serveRecoveryReceipt(w, httptest.NewRequest("GET", route+query, nil))
		return w.Code
	}
	if download(key) != http.StatusOK {
		t.Fatal("restart invalidated an unchanged receipt")
	}
	for _, query := range []string{"", key + "&point=" + key, key + ";other", "invalid"} {
		if download(query) != http.StatusSeeOther {
			t.Fatal("ambiguous or invalid selection allowed")
		}
	}
	p.state.HomeProtection = verifiedProtection(h.Receipt, h.Window, h.VerifiedAt)
	p.state.HomeProtection.Status = "interrupted"
	p.state.HomeProtection.Pending = captureWindow{Start: friday}
	if download(key) != http.StatusOK {
		t.Fatal("interrupted work hid the previous receipt")
	}
	p.state.HomeProtection.VerifiedProfile = coreWithPhotosArchive
	if download(key) != http.StatusSeeOther {
		t.Fatal("changed coverage accepted with the same receipt")
	}
	p.state.HomeProtection.VerifiedProfile = ""
	p.state.HomeBackup.Mount = &backup.MountedDestination{Path: "/fixture-drive"}
	if download(key) != http.StatusSeeOther {
		t.Fatal("changed drive accepted with the same receipt")
	}
	p.state.HomeProtection.Receipt.SHA256 = ""
	page := httptest.NewRecorder()
	p.serveProtection(page, httptest.NewRequest("GET", "/home/protection", nil), "localhost", "fixture", a)
	if strings.Contains(page.Body.String(), "recovery-receipt") || !strings.Contains(page.Body.String(), "receipt is incomplete") {
		t.Fatal("incomplete receipt still offered")
	}
}
