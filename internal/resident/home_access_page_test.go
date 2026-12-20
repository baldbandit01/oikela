package resident

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/household"
)

func TestCoreManageAccessJourney(t *testing.T) {
	p, a, link := completedPhotosFixture(t, "example.test", household.Clients{Owner: "123", ControllerID: "client"})
	op := p.state.HomePreparation
	op.Plan.Home.Owner = "Fixture owner"
	origin := "http://" + p.listenerHost
	h := handlerWithIdentity(a.controller, p, a, p.listenerHost, "", "csrf", "", nil)
	login := func(method string) *http.Cookie {
		w := httptest.NewRecorder()
		if err := a.signInAs(w, method, link); err != nil {
			t.Fatal(err)
		}
		return w.Result().Cookies()[0]
	}
	request := func(cookie *http.Cookie, path, from, action, csrf string, status int, want ...string) {
		t.Helper()
		method := "GET"
		if action != "" {
			method = "POST"
		}
		form := url.Values{"action": {action}, "csrf": {csrf}, "password": {"never-echo-this"}, "review": {"forged"}}
		r := httptest.NewRequest(method, origin+path, strings.NewReader(form.Encode()))
		r.Header.Set("Origin", from)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		body := w.Body.String()
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(body, "never-echo-this") || strings.Contains(body, "auth.example.test") {
			t.Fatalf("%s unexpected response %d", path, w.Code)
		}
		if status == 303 && w.Header().Get("Location") != strings.Split(path, "?")[0] {
			t.Fatal("wrong return path")
		}
		for _, needle := range want {
			if !strings.Contains(body, needle) {
				t.Fatalf("%s missing %s", path, needle)
			}
		}
		if path == "/setup/welcome" && strings.Contains(body, "setup-session.js") {
			t.Fatal("completed home shows setup timeout guidance")
		}
		if path == "/home/access" && strings.Contains(body, "Proxmox") {
			t.Fatal("provider shown")
		}
		if (cookie == nil || status >= 400 || strings.Contains(body, "Use your everyday owner password")) && (strings.Contains(body, "Private fixture") || strings.Contains(body, "Fixture owner")) {
			t.Fatal("owner information disclosed")
		}
	}
	owner := login("OIDC")
	get := func(path string, want ...string) { t.Helper(); request(owner, path, "", "", "", 200, want...) }
	for _, path := range []string{"/setup/welcome", "/home", "/home/access", "/home", "/setup/welcome"} {
		get(path, "Private fixture")
	}
	get("/setup/welcome", `href="/home/access"`)
	get("/home", `href="/home/access"`)
	get("/home/access", "Fixture owner", "Recovery password", `href="/home"`, `href="/auth/password"`, `href="/auth/settings"`)
	get("/auth/password", `href="/home/access">Cancel`)
	get("/auth/settings", "Back to Manage access", "Proxmox settings")
	a.mu.Lock()
	s := a.sessions[owner.Value]
	s.lastActivity = time.Now().Add(-time.Hour)
	a.sessions[owner.Value] = s
	a.mu.Unlock()
	for _, path := range []string{"/home/access", "/home", "/setup/welcome"} {
		get(path, `action="`+path+`"`, "Use your everyday owner password")
		request(nil, path, origin, "signin", "csrf", 200, "couldn’t sign you in")
		request(nil, path, "https://other.test", "signin", "csrf", 403)
		request(nil, path, origin, "signin", "stale", 403)
		request(nil, path, origin, "install", "csrf", 403)
	}
	owner = login("OIDC")
	for _, path := range []string{"/home/access", "/home", "/setup/welcome"} {
		request(owner, path+"?next=https://other.test", origin, "signin", "csrf", 303)
		get(path, "Private fixture")
	}
	if p.state.HomePhotos != nil {
		t.Fatal("sign-in started an installation")
	}
	local := login("local recovery")
	request(local, "/home/access", "", "", "", 403)
	request(local, "/auth/settings", "", "", "", 200, "Continue to Proxmox")
	// A previously authenticated principal cannot retain access after the
	// linked controller identity changes.
	other := link
	other.Subject = "different"
	data, err := json.Marshal(other)
	if err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite(filepath.Join(p.dir, oidcSettingsFile), data); err != nil {
		t.Fatal(err)
	}
	request(owner, "/home/access", "", "", "", 403)
	otherSession := httptest.NewRecorder()
	if err := a.signInAs(otherSession, "OIDC", other); err != nil {
		t.Fatal(err)
	}
	request(otherSession.Result().Cookies()[0], "/home/access", "", "", "", 403)
	data, err = json.Marshal(link)
	if err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite(filepath.Join(p.dir, oidcSettingsFile), data); err != nil {
		t.Fatal(err)
	}
	owner = login("OIDC")
	op.RecoveryVerifiedAt = time.Time{}
	request(owner, "/home/access", "", "", "", 404)
	get("/auth/settings", "Continue to Proxmox")
	op.Plan.CoreOnly = false
	request(owner, "/home/access", "", "", "", 404)
	get("/auth/settings", "Continue to Proxmox")
}
