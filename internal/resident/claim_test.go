package resident

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestControllerBrowserClaimAndRestart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "controller")
	c := openFixture(t, dir)
	handler := handlerWithProvider(c, &providerControl{}, "127.0.0.1:18794", "", "fixture", "../../brand/dist", nil)
	var session *http.Cookie
	send := func(method, path, origin string, form url.Values, password string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "http://127.0.0.1:18794"+path, strings.NewReader(form.Encode()))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if password != "" {
			req.SetBasicAuth("admin", password)
		}
		if session != nil {
			req.AddCookie(session)
		}
		result := httptest.NewRecorder()
		handler.ServeHTTP(result, req)
		return result
	}
	code, err := PrepareClaim(dir)
	if err != nil || len(code) != 32 {
		t.Fatalf("prepare claim: %v", err)
	}
	old := code
	code, err = PrepareClaim(dir)
	if err != nil || code == old {
		t.Fatalf("renew claim: %v", err)
	}
	if got := send("GET", "/proxmox", "", nil, ""); got.Code != 303 || got.Header().Get("Location") != "/claim" {
		t.Fatal("fresh controller should direct the administrator to claim")
	}
	page := send("GET", "/claim", "", nil, "")
	if page.Code != 200 || page.Header().Get("Referrer-Policy") != "same-origin" ||
		!strings.Contains(page.Body.String(), "/brand/logos/horizontal-dark.svg") || strings.Contains(page.Body.String(), "autofocus") {
		t.Fatal("claim page must preserve browser POST origin and include the Oikela logo")
	}
	for _, path := range []string{"/claim.css", "/brand/logos/horizontal-color.svg",
		"/brand/logos/horizontal-dark.svg", "/brand/fonts/outfit.woff2", "/brand/fonts/dm-sans.woff2"} {
		if got := send("GET", path, "", nil, ""); got.Code != 200 {
			t.Fatalf("claim page asset %s returned HTTP %d before sign-in", path, got.Code)
		}
	}
	form := url.Values{"code": {code}}
	const origin = "http://127.0.0.1:18794"
	for _, rejectedOrigin := range []string{"https://other.example", "null", ""} {
		if got := send("POST", "/claim", rejectedOrigin, form, ""); got.Code != 403 ||
			!strings.Contains(got.Body.String(), "This request could not be verified") ||
			!strings.Contains(got.Body.String(), `role="alert" tabindex="-1" autofocus`) ||
			strings.Contains(got.Body.String(), `aria-invalid="true"`) {
			t.Fatalf("claim did not safely reject origin %q", rejectedOrigin)
		}
	}
	if got := send("POST", "/claim", origin, url.Values{"code": {old}}, ""); got.Code != 403 ||
		!strings.Contains(got.Body.String(), `aria-describedby="claim-help claim-note claim-error" aria-invalid="true" autofocus`) {
		t.Fatal("old claim code must be denied with a focused correction field")
	}
	result := send("POST", "/claim", origin, url.Values{"code": {" " + code + " "}}, "")
	password := regexp.MustCompile(`<code>([a-f0-9]{64})</code>`).FindStringSubmatch(result.Body.String())
	if result.Code != 200 || len(password) != 2 || password[1] == code {
		t.Fatal("valid claim did not generate a separate recovery password")
	}
	cookies := result.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "oikela_session" || !cookies[0].HttpOnly {
		t.Fatal("claim must establish an authenticated setup session")
	}
	session = cookies[0]
	if got := send("GET", "/proxmox", "", nil, ""); got.Code != 200 {
		t.Fatalf("claim session could not continue to Connect: %d", got.Code)
	}
	session = nil
	if got := send("POST", "/claim", origin, form, ""); got.Code == 200 {
		t.Fatal("used claim code accepted again")
	}
	request := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:18794/claim", strings.NewReader(form.Encode()))
	request.Header.Set("Origin", origin)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	controllerError := httptest.NewRecorder()
	c.serveClaim(controllerError, request, "127.0.0.1:18794", nil)
	if controllerError.Code != http.StatusForbidden ||
		!strings.Contains(controllerError.Body.String(), "return to Setup on the computer") ||
		!strings.Contains(controllerError.Body.String(), `role="alert" tabindex="-1" autofocus`) ||
		strings.Contains(controllerError.Body.String(), `aria-invalid="true"`) {
		t.Fatal("used claim code must not be accepted or blamed for a controller state error")
	}
	if code, err := PrepareClaim(dir); code != "" || err != nil {
		t.Fatal("enrollment rotated an existing administrator")
	}
	if stored, err := os.ReadFile(filepath.Join(dir, "recovery.sha256")); err != nil || string(stored) != claimDigest(password[1]) {
		t.Fatal("only the recovery verifier should be stored")
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	c = openFixture(t, dir)
	defer c.Close()
	handler = handlerWithProvider(c, &providerControl{}, "127.0.0.1:18794", "", "fixture", "", nil)
	signIn := send("POST", "/auth/local", origin, url.Values{"csrf": {"fixture"}, "password": {password[1]}}, "")
	if cookies := signIn.Result().Cookies(); signIn.Code != 303 || len(cookies) != 1 {
		t.Fatal("could not sign in with the recovery password")
	} else {
		session = cookies[0]
	}
	if got := send("GET", "/proxmox", "", nil, ""); got.Code != 200 ||
		!strings.Contains(got.Body.String(), "Recommended: Automatic setup") {
		t.Fatal("the administrator could not continue Proxmox credential setup after restart")
	}
}

func TestSetupSessionIdleAndAbsoluteExpiration(t *testing.T) {
	c := openFixture(t, filepath.Join(t.TempDir(), "controller"))
	defer c.Close()
	access := newIdentityAccess(c)
	w := httptest.NewRecorder()
	if err := access.signIn(w, "local recovery"); err != nil {
		t.Fatal(err)
	}
	cookie := w.Result().Cookies()[0]
	request := func(path string, user bool) *http.Request {
		r := httptest.NewRequest("GET", "http://127.0.0.1:18794"+path, nil)
		r.AddCookie(cookie)
		if user {
			r.Header.Set("Sec-Fetch-User", "?1")
		}
		return r
	}
	s := access.sessions[cookie.Value]
	s.lastActivity = s.lastActivity.Add(-setupInactivityTimeout / 2)
	access.sessions[cookie.Value] = s
	if got := access.session(request("/proxmox/events", false)); got == "" {
		t.Fatal("active session rejected")
	}
	if !access.sessions[cookie.Value].lastActivity.Equal(s.lastActivity) {
		t.Fatal("background polling extended the session")
	}
	if got := access.session(request("/setup", true)); got == "" ||
		!access.sessions[cookie.Value].lastActivity.After(s.lastActivity) {
		t.Fatal("explicit user navigation did not renew activity")
	}
	s.lastActivity = s.lastActivity.Add(-setupInactivityTimeout)
	access.sessions[cookie.Value] = s
	if got := access.session(request("/setup", true)); got != "" {
		t.Fatal("expired idle session was restored without authentication")
	}
	s.lastActivity = time.Now()
	s.expires = time.Now().Add(-time.Second)
	access.sessions[cookie.Value] = s
	if got := access.session(request("/setup", true)); got != "" {
		t.Fatal("absolute lifetime was extended by user activity")
	}
}

func TestInterruptedOwnerCallbackOffersContinuation(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "controller")
	c := openFixture(t, dir)
	defer c.Close()
	if _, err := c.InitializeRecovery(); err != nil {
		t.Fatal(err)
	}
	provider := &providerControl{dir: dir, state: providerState{
		HomePreparation: &homePreparation{Status: "waiting", Phase: "owner-activation"},
	}}
	handler := handlerWithProvider(c, provider, "127.0.0.1:18794", "", "fixture", "", nil)
	req := httptest.NewRequest("GET", "http://127.0.0.1:18794/auth/callback?state=expired", nil)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusForbidden || !strings.Contains(res.Body.String(), "Continue account setup") ||
		!strings.Contains(res.Body.String(), "If you already chose your permanent password, keep it") {
		t.Fatalf("interrupted owner activation lacks a recovery path: %d", res.Code)
	}
}

func TestSessionStatusReportsDeadlineWithoutRenewal(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "controller")
	c := openFixture(t, dir)
	defer c.Close()
	if _, err := c.InitializeRecovery(); err != nil {
		t.Fatal(err)
	}
	access := newIdentityAccess(c)
	login := httptest.NewRecorder()
	if err := access.signIn(login, "local recovery"); err != nil {
		t.Fatal(err)
	}
	cookie := login.Result().Cookies()[0]
	s := access.sessions[cookie.Value]
	s.lastActivity = time.Now().Add(-setupInactivityTimeout + 2*time.Minute)
	access.sessions[cookie.Value] = s
	handler := handlerWithIdentity(c, nil, access, "127.0.0.1:18794", "", "fixture", "", nil)
	req := httptest.NewRequest("GET", "http://127.0.0.1:18794/auth/session-status", nil)
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "RemainingSeconds") || !access.sessions[cookie.Value].lastActivity.Equal(s.lastActivity) {
		t.Fatal("status did not report the deadline or incorrectly renewed activity")
	}
	s.lastActivity = time.Now().Add(-setupInactivityTimeout)
	access.sessions[cookie.Value] = s
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), `"RemainingSeconds":0`) {
		t.Fatal("expired session status did not report reauthentication")
	}
}
