package resident

import (
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestCoreOwnerUsesOnlySetupOrigin(t *testing.T) {
	c := openFixture(t, filepath.Join(t.TempDir(), "state"))
	defer c.Close()
	if _, err := c.InitializeRecovery(); err != nil {
		t.Fatal(err)
	}
	const host = "127.0.0.1:18794"
	const origin = "http://" + host
	access := newIdentityAccess(c)
	session := httptest.NewRecorder()
	if err := access.signIn(session, "local recovery"); err != nil {
		t.Fatal(err)
	}
	op := &homePreparation{Plan: homePreparationPlan{CoreOnly: true, Home: homeIntent{Domain: "example.test", Name: "Home"}}, Phase: "owner-activation", Status: "waiting"}
	p := &providerControl{dir: c.dir, listenerHost: host, state: providerState{HomePreparation: op}}
	h := handlerWithIdentity(c, p, access, host, "", "fixture", "", nil)
	for _, tc := range []struct {
		method, path, origin, csrf string
		status                     int
	}{
		{"GET", "/setup/prepare", origin, "fixture", 200}, {"GET", "/setup/owner", origin, "fixture", 200},
		{"POST", "/setup/owner", "https://other.test", "fixture", 403}, {"POST", "/setup/owner", origin, "bad", 403}, {"POST", "/setup/owner", origin, "fixture", 400},
	} {
		form := url.Values{"csrf": {tc.csrf}, "action": {"confirm-owner"}, "password": {"not-reflected-1!"}, "confirm": {"different"}}
		req := httptest.NewRequest(tc.method, origin+tc.path, strings.NewReader(form.Encode()))
		req.AddCookie(session.Result().Cookies()[0])
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatal(tc.path, w.Code)
		}
		body := w.Body.String()
		if tc.status == 200 && (!strings.Contains(body, "Choose your owner password") || !strings.Contains(body, "Save password and continue")) {
			t.Fatal("missing integrated form")
		}
		if tc.status == 200 {
			if prompt, field := strings.Index(body, "separate recovery password"), strings.Index(body, `id="owner-password"`); prompt < 0 || field <= prompt {
				t.Fatal("owner must learn about recovery before choosing a password")
			}
			for _, part := range []string{"Why two passwords?", "temporary setup password", "backup service", "password-visibility.js", `aria-controls="owner-password"`, `aria-controls="owner-repeat"`} {
				if !strings.Contains(body, part) {
					t.Fatalf("missing owner guidance or control %q", part)
				}
			}
		}
		for _, s := range []string{"not-reflected", "auth.example.test", "One-time activation", "Activate your owner", "http-equiv=\"refresh\""} {
			if strings.Contains(body+w.Header().Get("Content-Security-Policy"), s) {
				t.Fatal("unexpected response content", s)
			}
		}
	}
}
