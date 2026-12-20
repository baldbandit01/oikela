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

func TestExpiredAccessSettings(t *testing.T) {
	p, a, link := completedPhotosFixture(t, "example.test", household.Clients{Owner: "123", ControllerID: "client"})
	origin := "http://" + p.listenerHost
	h := handlerWithIdentity(a.controller, p, a, p.listenerHost, "", "csrf", "", nil)
	session := httptest.NewRecorder()
	if err := a.signInAs(session, "OIDC", link); err != nil {
		t.Fatal(err)
	}
	send := func(path string, form url.Values, signed bool) *httptest.ResponseRecorder {
		t.Helper()
		method := "GET"
		if form != nil {
			method = "POST"
		}
		r := httptest.NewRequest(method, origin+path+"?next=https://other.test", strings.NewReader(form.Encode()))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if signed {
			r.AddCookie(session.Result().Cookies()[0])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		for _, forbidden := range []string{"fixture-secret", "Private fixture", "other.test", "/auth/oidc", "Continue to Proxmox"} {
			if strings.Contains(w.Body.String(), forbidden) {
				t.Error("unexpected content on owner return", forbidden)
			}
		}
		return w
	}
	for _, section := range []string{"password", "settings"} {
		t.Run(section, func(t *testing.T) {
			path := "/auth/" + section
			check := func(w *httptest.ResponseRecorder, code int) {
				t.Helper()
				if w.Code != code || !strings.Contains(w.Body.String(), `action="/home/access"`) ||
					!strings.Contains(w.Body.String(), `name="section" value="`+section+`"`) {
					t.Fatal("lost requested section", w.Code)
				}
			}
			check(send(path, nil, false), 200)
			form := url.Values{"csrf": {"csrf"}, "action": {"signin"}, "password": {"fixture-secret"}, "section": {section}}
			check(send("/home/access", form, false), 200)
			w := send("/home/access", form, true)
			if w.Code != 303 || w.Header().Get("Location") != path {
				t.Fatal("wrong owner return")
			}
			if section == "password" {
				expired := send(path, url.Values{"password": {"fixture-secret"}, "current": {"fixture-secret"}}, false)
				check(expired, 401)
				if !strings.Contains(expired.Body.String(), "password was not changed") {
					t.Fatal("missing confirmation of unchanged password")
				}
			}
		})
	}
	form := url.Values{"csrf": {"csrf"}, "action": {"signin"}, "section": {"https://other.test"}}
	if w := send("/home/access", form, true); w.Code != 403 || w.Header().Get("Location") != "" {
		t.Fatal("unexpected return destination")
	}
}

func TestOwnerRecoveryPasswordReturn(t *testing.T) {
	p, a, link := completedPhotosFixture(t, "example.test", household.Clients{Owner: "123", ControllerID: "client"})
	const old = "synthetic old password"
	const next = "synthetic new password"
	encoded, err := prepareRecoveryVerifier(old)
	if err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite(filepath.Join(a.controller.dir, "recovery.sha256"), []byte(encoded)); err != nil {
		t.Fatal(err)
	}
	h := handlerWithIdentity(a.controller, p, a, p.listenerHost, "", "csrf", "", nil)
	login := func() *http.Cookie {
		w := httptest.NewRecorder()
		if err := a.signInAs(w, "OIDC", link); err != nil {
			t.Fatal(err)
		}
		return w.Result().Cookies()[0]
	}
	owner, other := login(), login()
	origin := "http://" + p.listenerHost
	visit := func(path, confirmation string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("GET", origin+path, nil)
		if confirmation != "" {
			form := url.Values{"current": {old}, "password": {next}, "confirm": {confirmation}, "csrf": {"csrf"}}
			r = httptest.NewRequest("POST", origin+path, strings.NewReader(form.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.Header.Set("Origin", origin)
		}
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		for _, bad := range []string{"Proxmox", "Administrator access", old, next} {
			if strings.Contains(w.Body.String(), bad) {
				t.Fatal("unexpected setup, admin or credential content")
			}
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("cacheable response")
		}
		return w
	}
	if page := visit("/auth/password", "", owner); page.Code != 200 || !strings.Contains(page.Body.String(), "everyday owner password") {
		t.Fatal("missing owner explanation")
	}
	if bad := visit("/auth/password", old, owner); bad.Code != 400 || bad.Header().Get("Location") != "" || bad.Header().Get("Set-Cookie") != "" {
		t.Fatal("failed change left the form or issued a cookie")
	}
	w := visit("/auth/password?next=/proxmox", next, owner)
	if w.Code != 303 || w.Header().Get("Location") != "/home/access" {
		t.Fatalf("wrong password return (%d)", w.Code)
	}
	var notice *http.Cookie
	cleared := false
	for _, c := range w.Result().Cookies() {
		switch c.Name {
		case "oikela_session":
			cleared = c.MaxAge < 0
		case "oikela_recovery_notice":
			notice = c
		}
	}
	if !cleared || notice == nil || !notice.HttpOnly || notice.Path != "/home/access" || notice.MaxAge != 60 {
		t.Fatal("missing sign-out or scoped notice")
	}
	saved, err := a.controller.recoveryVerifier()
	if err != nil || matchesRecoveryPassword(saved, old) || !matchesRecoveryPassword(saved, next) {
		t.Fatal("unexpected recovery credential")
	}
	check := func(success bool, cookies ...*http.Cookie) {
		t.Helper()
		got := visit("/home/access?changed=1", "", cookies...)
		body := got.Body.String()
		if got.Code != 200 || !strings.Contains(body, "Sign in to manage access") || strings.Contains(body, "Private fixture") || strings.Contains(body, "Your recovery password changed.") != success {
			t.Fatalf("unexpected signed-out page (%d)", got.Code)
		}
	}
	check(false, other, &http.Cookie{Name: notice.Name, Value: "invalid"})
	check(true, notice)
	check(false, owner, notice)
	check(false)
	a.setRecoveryNotice(httptest.NewRecorder())
	a.mu.Lock()
	expired := a.recoveryNotice.token
	a.recoveryNotice.expires = time.Now().Add(-time.Minute)
	a.mu.Unlock()
	check(false, &http.Cookie{Name: notice.Name, Value: expired})
}
