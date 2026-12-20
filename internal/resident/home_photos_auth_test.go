package resident

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
	"oikela/internal/household"
)

func completedPhotosFixture(t *testing.T, domain string, clients household.Clients) (*providerControl, *identityAccess, identityLink) {
	t.Helper()
	c := openFixture(t, filepath.Join(t.TempDir(), "state"))
	t.Cleanup(func() { c.Close() })
	if _, err := c.InitializeRecovery(); err != nil {
		t.Fatal(err)
	}
	link := identityLink{Issuer: "https://auth." + domain, Subject: clients.Owner, ClientID: clients.ControllerID}
	for file, v := range map[string]any{
		oidcSettingsFile:      link,
		householdIdentityFile: householdIdentity{Domain: domain, Clients: clients, ProvisioningRetired: true, Address: "127.0.0.1"},
	} {
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := atomicWrite(filepath.Join(c.dir, file), data); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	op := &homePreparation{Plan: homePreparationPlan{CoreOnly: true, Home: homeIntent{Domain: domain, Name: "Private fixture"}},
		Status: "complete", Phase: "complete", Receipt: backup.Receipt{SnapshotID: "snapshot", SHA256: "digest"},
		BackupVerifiedAt: now, AccessVerifiedAt: now, RecoveryVerifiedAt: now, SetupRetiredAt: now}
	p := &providerControl{dir: c.dir, listenerHost: "127.0.0.1:18794", state: providerState{HomePreparation: op}}
	return p, newIdentityAccess(c), link
}

func TestPhotosAfterControllerRestart(t *testing.T) {
	p, a, link := completedPhotosFixture(t, "example.test", household.Clients{Owner: "123", ControllerID: "client"})
	origin := "http://" + p.listenerHost
	handler := handlerWithIdentity(a.controller, p, a, p.listenerHost, "", "csrf", "", nil)
	session := httptest.NewRecorder()
	if err := a.signInAs(session, "OIDC", link); err != nil {
		t.Fatal(err)
	}
	review := photosReview(p.state.HomePreparation)
	timedOut := false
	send := func(owner bool, action, from, csrf, digest string) *httptest.ResponseRecorder {
		t.Helper()
		method := "GET"
		if action != "" {
			method = "POST"
		}
		form := url.Values{"action": {action}, "csrf": {csrf}, "review": {digest}, "password": {"never-echo-this"}}
		r := httptest.NewRequest(method, origin+"/home/photos", strings.NewReader(form.Encode()))
		if owner {
			r.AddCookie(session.Result().Cookies()[0])
			if timedOut {
				ctx, cancel := context.WithDeadline(r.Context(), time.Unix(1, 0))
				defer cancel()
				r = r.WithContext(ctx)
			}
		}
		r.Header.Set("Origin", from)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if strings.Contains(w.Body.String(), "never-echo-this") || strings.Contains(w.Body.String(), "auth.example.test") || strings.Contains(w.Header().Get("Location"), "://") || !strings.Contains(w.Header().Get("Content-Security-Policy"), "form-action 'self';") {
			t.Fatal("unsafe Photos response")
		}
		body := w.Body.String()
		if strings.Contains(body, "data-photos=") && (!strings.Contains(body, `<a hidden data-check-photos href="/home/photos">Check Photos progress</a>`) ||
			strings.Contains(body, "Installation hasn’t started yet")) {
			t.Fatal("Photos must offer a read-only status check when submission is uncertain")
		}
		return w
	}
	for _, tc := range []struct {
		owner                      bool
		action, from, csrf, digest string
		code                       int
		want                       string
	}{
		{false, "", "", "", "", 200, "Sign in to review Photos"},
		{false, "install", origin, "csrf", review, 403, "session ended"},
		{false, "protect", origin, "csrf", review, 403, "session ended"},
		{false, "signin", origin, "csrf", "", 400, "couldn’t confirm"},
		{true, "", "", "", "", 200, "Authorize Photos installation"},
		{true, "install", "https://example.test", "csrf", review, 403, "Invalid Photos"},
		{true, "install", origin, "old", review, 403, "page expired"},
		{true, "install", origin, "csrf", "old", 403, "home changed"},
		{true, "install", origin, "csrf", review, 400, "didn’t start"},
	} {
		w := send(tc.owner, tc.action, tc.from, tc.csrf, tc.digest)
		if tc.code == 403 && tc.owner && tc.from == origin {
			if !strings.Contains(w.Body.String(), `href="/home/photos">Review Photos again`) || strings.Contains(w.Body.String(), "data-photos=") {
				t.Fatal("stale approval must offer a fresh read-only review")
			}
			fresh := send(true, "", "", "", "")
			if fresh.Code != 200 || !strings.Contains(fresh.Body.String(), "Authorize Photos installation") {
				t.Fatal("missing new review")
			}
		}
		if w.Code != tc.code || !strings.Contains(w.Body.String(), tc.want) || p.state.HomePhotos != nil {
			t.Fatalf("%q wanted %d %q, got %d", tc.action, tc.code, tc.want, w.Code)
		}
	}
	timedOut = true
	if w := send(true, "install", origin, "csrf", review); w.Code != 400 || !strings.Contains(w.Body.String(), "Authorization ended") || p.state.HomePhotos != nil {
		t.Fatal("expired authorization must stop before installation")
	}
	timedOut = false
	// A stale request must never present a fresh approval form or trigger a
	// timed refresh of the rejected POST. A fresh GET reads the actual job.
	for _, action := range []string{"install", "protect"} {
		w := send(false, action, origin, "csrf", review)
		if w.Code != 403 || !strings.Contains(w.Body.String(), "Sign in to review Photos") || strings.Contains(w.Body.String(), review) || strings.Contains(w.Body.String(), "Private fixture") {
			t.Fatal("expired session must offer sign-in without exposing the review")
		}
	}
	for _, tc := range []struct{ status, phase, want string }{
		{"running", "install", "Check progress"}, {"interrupted", "install", "Resume Photos setup"},
		{"waiting", "owner", "Verify and protect Photos"}, {"running", "backup", "Check progress"}, {"ready", "complete", "Open Photos"},
	} {
		p.state.HomePhotos = &homePhotosOperation{Status: tc.status, Phase: tc.phase, Review: review, Detail: "private-progress"}
		before, err := json.Marshal(p.state)
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []struct{ action, csrf, review string }{
			{"install", "old", review}, {"protect", "csrf", "old"}, {"install", "csrf", "old"},
		} {
			w := send(true, bad.action, origin, bad.csrf, bad.review)
			body := w.Body.String()
			if w.Code != 403 || !strings.Contains(body, `role="alert"`) || !strings.Contains(body, `href="/home/photos">Review Photos again</a>`) || !strings.Contains(body, "This request didn’t start any work") || strings.Contains(body, `data-photos=`) || strings.Contains(body, `http-equiv="refresh"`) || strings.Contains(body, "private-progress") {
				t.Fatalf("unsafe stale review for %s during %s", bad.action, tc.status)
			}
		}
		after, err := json.Marshal(p.state)
		if err != nil || string(before) != string(after) || p.running {
			t.Fatal("stale request changed saved work")
		}
		if w := send(true, "", "", "", ""); !strings.Contains(w.Body.String(), tc.want) {
			t.Fatal(tc)
		}
		if w := send(false, "", "", "", ""); strings.Contains(w.Body.String(), "Private fixture") || strings.Contains(w.Body.String(), "private-progress") || strings.Contains(w.Body.String(), review) {
			t.Fatal("private state before sign-in")
		}
		if tc.status == "running" || tc.status == "ready" {
			if w := send(true, "protect", origin, "csrf", review); w.Code != 303 || w.Header().Get("Location") != "/home/photos" || p.state.HomePhotos.Status != tc.status {
				t.Fatal("duplicate protection request changed progress")
			}
		}
		if tc.status != "interrupted" {
			if w := send(true, "install", origin, "csrf", review); w.Code != 303 || w.Header().Get("Location") != "/home/photos" {
				t.Fatal("duplicate installation")
			}
		}
	}
	if !p.state.HomePreparation.complete() {
		t.Fatal("core setup regressed")
	}
}

func TestRefreshWaitsForPhotos(t *testing.T) {
	dir := t.TempDir()
	for _, status := range []string{"running", "waiting", "interrupted", "ready"} {
		data, err := json.Marshal(providerState{HomePhotos: &homePhotosOperation{Status: status}})
		if err != nil {
			t.Fatal(err)
		}
		if err := atomicWrite(filepath.Join(dir, providerStateFile), data); err != nil {
			t.Fatal(err)
		}
		if (CheckRefreshIdle(dir) != nil) != (status == "running") {
			t.Fatal(status)
		}
	}
}
