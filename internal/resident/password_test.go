package resident

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdministratorNavigationSignOutAndPasswordChange(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "controller")
	c := openFixture(t, dir)
	old, err := c.InitializeRecovery()
	if err != nil {
		t.Fatal(err)
	}
	const origin = "http://127.0.0.1:18794"
	const next = "test recovery passphrase 27"
	handler := handlerWithProvider(c, &providerControl{}, "127.0.0.1:18794", "", "csrf-fixture", "", nil)
	send := func(method, path, requestOrigin string, fields url.Values, cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, origin+path, strings.NewReader(fields.Encode()))
		req.Header.Set("Origin", requestOrigin)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	login := func(password string) *http.Cookie {
		t.Helper()
		res := send("POST", "/auth/local", origin, url.Values{"csrf": {"csrf-fixture"}, "password": {password}}, nil)
		if cookies := res.Result().Cookies(); res.Code == 303 && len(cookies) == 1 {
			return cookies[0]
		}
		t.Fatalf("login returned %d", res.Code)
		return nil
	}
	first, other := login(old), login(old)
	for _, path := range []string{"/", "/proxmox", "/auth/settings", "/auth/password"} {
		res := send("GET", path, "", nil, first)
		for _, text := range []string{">Home<", ">Activity<", ">Proxmox<", ">Account<", ">Sign out<"} {
			if res.Code != 200 || !strings.Contains(res.Body.String(), text) {
				t.Fatalf("%s missing shared navigation %s", path, text)
			}
		}
	}
	logout := url.Values{"csrf": {"csrf-fixture"}}
	if res := send("POST", "/auth/logout", origin, logout, first); res.Code != 303 ||
		send("GET", "/", "", nil, first).Code != 401 || send("GET", "/", "", nil, other).Code != 200 {
		t.Fatal("sign-out should revoke only the current session")
	}
	change := url.Values{"csrf": {"csrf-fixture"}, "current": {old}, "password": {next}, "confirm": {next}}
	if got := send("POST", "/auth/password", "https://other.example", change, other); got.Code != 403 {
		t.Fatal("password change accepted cross-origin")
	}
	change.Set("current", "fixture-secret")
	if got := send("POST", "/auth/password", origin, change, other); got.Code != 400 ||
		strings.Contains(got.Body.String(), "fixture-secret") {
		t.Fatal("password change accepted or echoed the wrong current password")
	}
	change.Set("current", old)
	another := login(old)
	if got := send("POST", "/auth/password", origin, change, other); got.Code != 303 ||
		got.Header().Get("Location") != "/auth/local?changed=1" {
		t.Fatalf("password change returned HTTP %d", got.Code)
	}
	for _, cookie := range []*http.Cookie{other, another} {
		if got := send("GET", "/", "", nil, cookie); got.Code != 401 {
			t.Fatal("password change did not revoke active sessions")
		}
	}
	if got := send("POST", "/auth/local", origin, url.Values{"csrf": {"csrf-fixture"}, "password": {old}}, nil); got.Code != 401 {
		t.Fatal("replaced password still works")
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	c = openFixture(t, dir)
	defer c.Close()
	handler = handlerWithProvider(c, &providerControl{}, "127.0.0.1:18794", "", "csrf-fixture", "", nil)
	verifier, err := c.recoveryVerifier()
	if err != nil || !strings.HasPrefix(verifier, passwordScheme) || strings.Contains(verifier, next) {
		t.Fatal("rotated password verifier did not persist securely")
	}
	login(next)
}
