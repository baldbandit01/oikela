package resident

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExplicitSetupContinuation(t *testing.T) {
	c := openFixture(t, filepath.Join(t.TempDir(), "controller"))
	defer c.Close()
	if _, err := c.InitializeRecovery(); err != nil {
		t.Fatal(err)
	}
	access := newIdentityAccess(c)
	const host = "127.0.0.1:18794"
	const origin = "http://" + host
	h := handlerWithIdentity(c, nil, access, host, "", "fixture", "", nil)
	login := httptest.NewRecorder()
	if err := access.signIn(login, "local recovery"); err != nil {
		t.Fatal(err)
	}
	cookie := login.Result().Cookies()[0]
	initial := access.sessions[cookie.Value]
	near := initial
	near.lastActivity = time.Now().Add(-setupInactivityTimeout + 2*time.Minute)
	access.sessions[cookie.Value] = near
	send := func(method, from, csrf, action string, want int) setupSessionStatus {
		t.Helper()
		form := url.Values{"csrf": {csrf}, "action": {action}}
		req := httptest.NewRequest(method, origin+"/auth/session-status", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", from)
		req.Header.Set("Sec-Fetch-User", "?1")
		req.AddCookie(cookie)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" || len(w.Result().Cookies()) > 0 {
			t.Fatalf("unexpected session response %d", w.Code)
		}
		var status setupSessionStatus
		if want == 200 || want == 401 {
			if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil {
				t.Fatal(err)
			}
		}
		return status
	}
	for range 2 {
		if s := send("GET", origin, "fixture", "continue", 200); !s.CanContinue || s.RemainingSeconds > 120 {
			t.Fatal("wrong warning")
		}
	}
	send("POST", "https://foreign.test", "fixture", "continue", 403)
	send("POST", origin, "old", "continue", 403)
	send("POST", origin, "fixture", "", 403)
	send("POST", origin, strings.Repeat("x", 2048), "continue", 403)
	send("PUT", origin, "fixture", "continue", 405)
	if access.sessions[cookie.Value] != near {
		t.Fatal("poll or invalid submission extended the session")
	}
	click := func(want int) setupSessionStatus { return send("POST", origin, "fixture", "continue", want) }
	result := click(200)
	renewed := access.sessions[cookie.Value]
	if result.CanContinue || result.RemainingSeconds < 2698 || !renewed.lastActivity.After(near.lastActivity) || renewed.expires != initial.expires {
		t.Fatal("idle extension changed absolute expiry or failed to renew")
	}
	click(200)
	if access.sessions[cookie.Value] != renewed {
		t.Fatal("duplicate submission renewed outside warning period")
	}
	near.expires = time.Now().Add(7 * time.Minute)
	access.sessions[cookie.Value] = near
	if s := click(200); s.RemainingSeconds > 420 || s.RemainingSeconds < 418 || s.CanContinue {
		t.Fatal("renewal was not capped at absolute deadline")
	}
	near.expires = time.Now().Add(4 * time.Minute)
	access.sessions[cookie.Value] = near
	if s := click(200); s.CanContinue || access.sessions[cookie.Value] != near {
		t.Fatal("offered continuation at absolute limit")
	}
	expired := near
	expired.lastActivity = time.Now().Add(-setupInactivityTimeout)
	for _, s := range []loginSession{expired, {method: "local recovery", lastActivity: time.Now(), expires: time.Now().Add(-time.Second)}, {method: "OIDC", issuer: "https://other.test", subject: "unlinked", lastActivity: near.lastActivity, expires: initial.expires}} {
		access.sessions[cookie.Value] = s
		if got := click(401); got != (setupSessionStatus{}) {
			t.Fatal("expired or unlinked session restored")
		}
		if _, ok := access.sessions[cookie.Value]; ok {
			t.Fatal("inactive session retained")
		}
	}
	click(401)
}
