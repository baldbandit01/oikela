package resident

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func loopbackTestListener(t *testing.T) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
		t.Skip("sandbox blocks loopback integration")
	}
	if err != nil {
		t.Fatal(err)
	}
	return listener
}

func signFixtureJWT(t *testing.T, key *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Error(err)
		return ""
	}
	signable := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","kid":"test"}`)) + "." + base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(signable))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Error(err)
		return ""
	}
	return signable + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestBrowserOIDCAndIndependentRecoveryOverLoopback(t *testing.T) {
	identityListener := loopbackTestListener(t)
	exp := base64.RawURLEncoding.EncodeToString(big.NewInt(65537).Bytes())
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	type authorization struct{ challenge, nonce, subject string }
	var mu sync.Mutex
	subject := "owner"
	var provider *httptest.Server
	pending := map[string]authorization{}
	provider = &httptest.Server{Listener: identityListener, Config: &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		now := time.Now()
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer": provider.URL, "authorization_endpoint": provider.URL + "/authorize",
				"token_endpoint": provider.URL + "/token", "jwks_uri": provider.URL + "/keys",
				"id_token_signing_alg_values_supported": []string{"RS256"},
			})
		case "/keys":
			n := base64.RawURLEncoding.EncodeToString(key.N.Bytes())
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]string{"kty": "RSA", "kid": "test", "n": n, "e": exp}}})
		case "/authorize":
			q := r.URL.Query()
			callback, err := url.Parse(q.Get("redirect_uri"))
			if err != nil || q.Get("scope") != "openid" || q.Get("code_challenge_method") != "S256" {
				http.Error(w, "invalid authorization", 400)
				return
			}
			code, _ := secret()
			mu.Lock()
			pending[code] = authorization{q.Get("code_challenge"), q.Get("nonce"), subject}
			mu.Unlock()
			callback.RawQuery = url.Values{"code": {code}, "state": {q.Get("state")}}.Encode()
			http.Redirect(w, r, callback.String(), http.StatusSeeOther)
		case "/token":
			if err := r.ParseForm(); err != nil {
				http.Error(w, "invalid token form", 400)
				return
			}
			code := r.Form.Get("code")
			mu.Lock()
			flow, exists := pending[code]
			delete(pending, code)
			mu.Unlock()
			client, password, _ := r.BasicAuth()
			verifier := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
			if !exists || client != "example" || password != "fixture-client-secret" ||
				base64.RawURLEncoding.EncodeToString(verifier[:]) != flow.challenge {
				http.Error(w, "incorrect token exchange", 403)
				return
			}
			id := signFixtureJWT(t, key, map[string]any{"iss": provider.URL, "sub": flow.subject, "aud": "example",
				"iat": now.Unix(), "exp": now.Add(time.Minute).Unix(), "nonce": flow.nonce})
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "test", "token_type": "Bearer", "id_token": id})
		default:
			http.NotFound(w, r)
		}
	})}}
	provider.StartTLS()
	defer provider.Close()

	appListener := loopbackTestListener(t)
	dir := filepath.Join(t.TempDir(), "controller")
	controller := openFixture(t, dir)
	defer func() { controller.Close() }()
	claim, err := PrepareClaim(dir)
	if err != nil {
		t.Fatal(err)
	}
	access := newIdentityAccess(controller)
	access.client = provider.Client()
	host := appListener.Addr().String()
	app := &httptest.Server{Listener: appListener, Config: &http.Server{
		Handler: handlerWithIdentity(controller, &providerControl{}, access, host, "", "test-csrf", "", nil),
	}}
	app.Start()
	defer func() { app.Close() }()
	newBrowser := func() *http.Client {
		jar, _ := cookiejar.New(nil)
		return &http.Client{Jar: jar, Transport: provider.Client().Transport,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	send := func(browser *http.Client, method, address string, fields url.Values, recovery string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, address, strings.NewReader(fields.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", app.URL)
		if recovery != "" {
			req.SetBasicAuth("admin", recovery)
		}
		response, err := browser.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}

	browser := newBrowser()
	response := send(browser, "POST", app.URL+"/claim", url.Values{"code": {claim}}, "")
	body, readErr := io.ReadAll(response.Body)
	response.Body.Close()
	credential := regexp.MustCompile(`<code>([a-f0-9]{64})</code>`).FindSubmatch(body)
	if readErr != nil || response.StatusCode != 200 || len(credential) != 2 {
		t.Fatal("controller claim did not display a one-time recovery credential")
	}
	recovery := string(credential[1])
	response = send(browser, "GET", app.URL+"/auth/local", nil, "")
	body, readErr = io.ReadAll(response.Body)
	response.Body.Close()
	if readErr != nil || response.StatusCode != 200 || response.Header.Get("WWW-Authenticate") != "" ||
		!strings.Contains(string(body), `name="password"`) {
		t.Fatal("local recovery must offer a form instead of a browser authentication prompt")
	}
	response = send(browser, "POST", app.URL+"/auth/local", url.Values{"csrf": {"test-csrf"}, "password": {recovery}}, "")
	response.Body.Close()
	if response.StatusCode != 303 {
		t.Fatal("local recovery sign-in failed")
	}

	complete := func(browser *http.Client, start *http.Response, expected int) {
		t.Helper()
		defer start.Body.Close()
		if start.StatusCode != 303 {
			t.Fatalf("sign-in did not start: HTTP %d", start.StatusCode)
		}
		auth := send(browser, "GET", start.Header.Get("Location"), nil, "")
		defer auth.Body.Close()
		callback := send(browser, "GET", auth.Header.Get("Location"), nil, "")
		defer callback.Body.Close()
		if callback.StatusCode != expected {
			t.Fatalf("callback returned %d, wanted %d", callback.StatusCode, expected)
		}
		if expected == 303 {
			next := send(browser, "GET", app.URL+callback.Header.Get("Location"), nil, "")
			next.Body.Close()
			if next.StatusCode != 200 {
				t.Fatal("could not enter the authenticated Proxmox screen")
			}
		}
	}
	linkForm := url.Values{"csrf": {"test-csrf"}, "issuer": {provider.URL}, "client_id": {"example"}, "client_secret": {"fixture-client-secret"}}
	// A new local sign-in must start its own link, even on the same device.
	abandoned := send(browser, "POST", app.URL+"/auth/settings", linkForm, "")
	logout := send(browser, "POST", app.URL+"/auth/logout", url.Values{"csrf": {"test-csrf"}}, "")
	logout.Body.Close()
	if logout.StatusCode != http.StatusSeeOther {
		t.Fatal("could not end the linking session")
	}
	resumed := send(browser, "POST", app.URL+"/auth/local", url.Values{"csrf": {"test-csrf"}, "password": {recovery}}, "")
	resumed.Body.Close()
	if resumed.StatusCode != http.StatusSeeOther {
		t.Fatal("could not resume local administration")
	}
	complete(browser, abandoned, http.StatusForbidden)
	if link, err := access.record(); err != nil || link.Subject != "" {
		t.Fatal("abandoned linking changed the recorded identity")
	}
	complete(browser, send(browser, "POST", app.URL+"/auth/settings", linkForm, ""), 303)
	browser = newBrowser()
	complete(browser, send(browser, "GET", app.URL+"/auth/oidc", nil, ""), 303)
	// A callback in flight and an existing session must both lose authority
	// when the controller changes its recorded administrator.
	pendingBrowser := newBrowser()
	pendingLogin := send(pendingBrowser, "GET", app.URL+"/auth/oidc", nil, "")
	settings := filepath.Join(dir, oidcSettingsFile)
	original, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	link, err := access.record()
	if err != nil || link.Subject != "owner" {
		t.Fatal("missing original link")
	}
	link.Subject = "replacement"
	replacement, err := json.Marshal(link)
	if err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite(settings, replacement); err != nil {
		t.Fatal(err)
	}
	status := func(want int) {
		t.Helper()
		res := send(browser, "GET", app.URL+"/auth/session-status", nil, "")
		res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("session status %d, want %d", res.StatusCode, want)
		}
	}
	status(http.StatusUnauthorized)
	complete(pendingBrowser, pendingLogin, http.StatusForbidden)
	if err := atomicWrite(settings, original); err != nil {
		t.Fatal(err)
	}
	status(http.StatusUnauthorized)
	previousDevice := newBrowser()
	complete(previousDevice, send(previousDevice, "GET", app.URL+"/auth/oidc", nil, ""), http.StatusSeeOther)
	mu.Lock()
	subject = "household-only"
	mu.Unlock()
	browser = newBrowser()
	complete(browser, send(browser, "GET", app.URL+"/auth/oidc", nil, ""), 403)
	// A wrong-account callback for a saved access destination must offer a
	// fresh owner retry without echoing an arbitrary redirect target.
	accessBrowser := newBrowser()
	start := send(accessBrowser, "GET", app.URL+"/auth/oidc?return_to=%2Fhome%2Faccess", nil, "")
	authorize := send(accessBrowser, "GET", start.Header.Get("Location"), nil, "")
	callback := send(accessBrowser, "GET", authorize.Header.Get("Location"), nil, "")
	wrongBody, wrongErr := io.ReadAll(callback.Body)
	start.Body.Close()
	authorize.Body.Close()
	callback.Body.Close()
	if wrongErr != nil || callback.StatusCode != http.StatusForbidden ||
		!strings.Contains(string(wrongBody), `href="/auth/oidc?return_to=%2Fhome%2Faccess&amp;fresh=1"`) ||
		!strings.Contains(string(wrongBody), `href="/auth/local"`) ||
		!strings.Contains(string(wrongBody), `href="/setup/welcome"`) {
		t.Fatal("wrong-account callback lost the fixed access retry")
	}
	retry := send(accessBrowser, "GET", app.URL+"/auth/oidc?return_to=%2Fhome%2Faccess&fresh=1", nil, "")
	retryURL, err := url.Parse(retry.Header.Get("Location"))
	retry.Body.Close()
	if err != nil || retryURL.Query().Get("prompt") != "login" {
		t.Fatal("owner retry did not ask the provider for a fresh sign-in")
	}
	// Cancellation retains the same destination in the server-side pending
	// flow, without submitting a code or changing the recorded owner.
	start = send(accessBrowser, "GET", app.URL+"/auth/oidc?return_to=%2Fhome%2Faccess", nil, "")
	state, err := url.Parse(start.Header.Get("Location"))
	start.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	callback = send(accessBrowser, "GET", app.URL+"/auth/callback?state="+url.QueryEscape(state.Query().Get("state"))+"&error=access_denied", nil, "")
	cancelBody, cancelErr := io.ReadAll(callback.Body)
	callback.Body.Close()
	if cancelErr != nil || callback.StatusCode != http.StatusForbidden ||
		!strings.Contains(string(cancelBody), `href="/auth/oidc?return_to=%2Fhome%2Faccess&amp;fresh=1"`) ||
		!strings.Contains(string(cancelBody), `href="/setup/welcome"`) {
		t.Fatal("cancelled callback lost the fixed access retry")
	}
	provider.Close()
	browser = newBrowser()
	response = send(browser, "GET", app.URL+"/auth/local", nil, "")
	body, readErr = io.ReadAll(response.Body)
	response.Body.Close()
	if readErr != nil || response.StatusCode != 200 || response.Header.Get("WWW-Authenticate") != "" ||
		!strings.Contains(string(body), `name="password"`) {
		t.Fatal("local recovery must offer a form instead of a browser authentication prompt")
	}
	response = send(browser, "POST", app.URL+"/auth/local", url.Values{"csrf": {"test-csrf"}, "password": {recovery}}, "")
	response.Body.Close()
	if response.StatusCode != 303 {
		t.Fatal("local recovery did not work during identity provider outage")
	}
	// Rotate independently while the issuer stays offline. An existing
	// administrator device must lose access before the process restarts.
	check := func(client *http.Client, path string, form url.Values, want int) {
		t.Helper()
		method := http.MethodGet
		if form != nil {
			method = http.MethodPost
		}
		res := send(client, method, app.URL+path, form, "")
		res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("%s returned HTTP %d, want %d", path, res.StatusCode, want)
		}
	}
	const fresh = "fixture independent recovery 41"
	checkManagement := func(client *http.Client) {
		t.Helper()
		res := send(client, http.MethodGet, app.URL+"/proxmox", nil, "")
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != http.StatusOK ||
			!strings.Contains(string(body), `<h1 class="setup-title">Proxmox</h1>`) {
			t.Fatalf("authenticated Proxmox management page unavailable: status %d, read: %v", res.StatusCode, err)
		}
	}
	check(previousDevice, "/auth/session-status", nil, http.StatusOK)
	checkManagement(previousDevice)
	check(browser, "/auth/password", url.Values{"csrf": {"test-csrf"}, "current": {recovery},
		"password": {fresh}, "confirm": {fresh}}, http.StatusSeeOther)
	check(previousDevice, "/auth/session-status", nil, http.StatusUnauthorized)
	status(http.StatusUnauthorized)

	app.Close()
	if err := controller.Close(); err != nil {
		t.Fatal(err)
	}
	controller = openFixture(t, dir)
	listener := loopbackTestListener(t)
	app = &httptest.Server{Listener: listener, Config: &http.Server{
		Handler: handlerWithIdentity(controller, &providerControl{}, newIdentityAccess(controller),
			listener.Addr().String(), "", "restart-csrf", "", nil),
	}}
	app.Start()
	check(previousDevice, "/auth/session-status", nil, http.StatusUnauthorized)
	clean := newBrowser()
	check(clean, "/auth/local", url.Values{"csrf": {"restart-csrf"}, "password": {recovery}}, http.StatusUnauthorized)
	check(clean, "/auth/local", url.Values{"csrf": {"restart-csrf"}, "password": {fresh}}, http.StatusSeeOther)
	check(clean, "/auth/session-status", nil, http.StatusOK)
	checkManagement(clean)

	audit, err := os.ReadFile(filepath.Join(dir, "administrator-access.jsonl"))
	if err != nil || !strings.Contains(string(audit), `"method":"OIDC"`) || !strings.Contains(string(audit), `"method":"local recovery"`) ||
		strings.Contains(string(audit), "household-only") || strings.Contains(string(audit), recovery) || strings.Contains(string(audit), fresh) {
		t.Fatalf("missing or unsafe administrator audit record: %v", err)
	}
}
