package household

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Simulate the pinned issuer in memory. The real portal verifies discovery,
// state, PKCE, the signed owner ID token and the durable access marker.
func TestPortalBeforeIssuer(t *testing.T) {
	const issuer = "https://auth.example.test"
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	enc := base64.RawURLEncoding.EncodeToString
	ready := false
	exchanges := 0
	var nonce, challenge string
	client := &http.Client{Transport: registryTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" || r.URL.Host != "auth.example.test" {
			t.Fatal("unexpected issuer")
		}
		status := 200
		var body string
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			if !ready {
				status = 503
				body = "private issuer error"
			} else {
				body = `{"issuer":"` + issuer + `","authorization_endpoint":"` + issuer + `/authorize","token_endpoint":"` + issuer + `/token","jwks_uri":"` + issuer + `/keys"}`
			}
		case "/keys":
			body = fmt.Sprintf(`{"keys":[{"kty":"RSA","kid":"fixture","alg":"RS256","n":"%s","e":"%s"}]}`, enc(key.N.Bytes()), enc(big.NewInt(int64(key.E)).Bytes()))
		case "/token":
			exchanges++
			verifier := r.FormValue("code_verifier")
			sum := sha256.Sum256([]byte(verifier))
			if !ready || verifier == "" || enc(sum[:]) != challenge || r.FormValue("code") != "synthetic" || r.FormValue("client_id") != "portal" {
				t.Fatal("unexpected token request")
			}
			claims, err := json.Marshal(map[string]any{"iss": issuer, "aud": "portal", "sub": "123", "nonce": nonce, "exp": time.Now().Add(time.Minute).Unix()})
			if err != nil {
				t.Fatal(err)
			}
			unsigned := enc([]byte(`{"alg":"RS256","kid":"fixture"}`)) + "." + enc(claims)
			digest := sha256.Sum256([]byte(unsigned))
			signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
			if err != nil {
				t.Fatal(err)
			}
			body = `{"access_token":"fixture","token_type":"Bearer","id_token":"` + unsigned + "." + enc(signature) + `"}`
		default:
			t.Fatal("unexpected issuer request")
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	p := &portal{config: PortalConfig{Domain: "example.test", Owner: "Fixture owner", Subject: "123", ClientID: "portal", ClientSecret: "fixture", CoreOnly: true}, proofDir: t.TempDir(), client: client, flows: map[string]portalFlow{}, sessions: map[string]time.Time{}}
	marker := filepath.Join(p.proofDir, "owner-verified")
	visit := func(path string, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("GET", "https://example.test"+path, nil)
		r.Header.Set("X-Forwarded-Proto", "https")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		p.ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "private issuer error") {
			t.Fatalf("unexpected portal response %d, wanted %d", w.Code, status)
		}
		return w
	}
	start := time.Now()
	visit("/_health", nil, 204)
	visit("/", nil, 200)
	t.Log("portal reachable after", time.Since(start))
	waiting := func(w *httptest.ResponseRecorder) {
		t.Helper()
		body := w.Body.String()
		if w.Result().Header.Get("Content-Type") != "text/html; charset=utf-8" || !strings.Contains(body, "try signing in again") || !strings.Contains(body, `role="alert"`) || !strings.Contains(body, `href="/sign-in"`) || strings.Contains(body, "Fixture owner") || len(p.sessions) != 0 || len(p.flows) != 0 || exchanges != 0 {
			t.Fatal("missing actionable waiting state or premature access")
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatal("premature owner evidence")
		}
	}
	waiting(visit("/sign-in", nil, 503))
	begin := func() (string, *http.Cookie) {
		ready = true
		w := visit("/sign-in", nil, 303)
		u, err := url.Parse(w.Header().Get("Location"))
		if err != nil || u.Scheme+"://"+u.Host+u.Path != issuer+"/authorize" {
			t.Fatal("wrong authorization endpoint")
		}
		q := u.Query()
		nonce, challenge = q.Get("nonce"), q.Get("code_challenge")
		if nonce == "" || challenge == "" || q.Get("code_challenge_method") != "S256" || len(w.Result().Cookies()) != 1 {
			t.Fatal("incomplete flow")
		}
		return "/auth/callback?code=synthetic&state=" + url.QueryEscape(q.Get("state")), w.Result().Cookies()[0]
	}
	path, cookie := begin()
	ready = false
	waiting(visit(path, cookie, 403))
	ready = true
	visit(path, cookie, 403)
	if exchanges != 0 || len(p.sessions) != 0 {
		t.Fatal("replayed stale callback")
	}
	path, cookie = begin()
	w := visit(path, cookie, 303)
	var session *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == "__Host-oikela-home" {
			session = c
		}
	}
	data, err := os.ReadFile(marker)
	if err != nil || string(data) != "123\n" || session == nil || exchanges != 1 || len(p.sessions) != 1 || !strings.Contains(visit("/", session, 200).Body.String(), "Welcome, Fixture owner") {
		t.Fatal("fresh owner access not confirmed")
	}
	t.Log("owner signed in after", time.Since(start))
}
