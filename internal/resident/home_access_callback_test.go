package resident

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"oikela/internal/backup"
	"oikela/internal/household"
)

// Exercise the completed household route and its actual managed OIDC callback.
// The synthetic issuer is available only on loopback for the duration of this
// test; the controller still validates its recorded CA and owner subject.
func TestCompletedHomeAccessReturnsAfterFailedOIDCCallback(t *testing.T) {
	listener := loopbackTestListener(t)
	defer listener.Close()
	const domain, issuer, host = "example.test", "https://auth.example.test", "127.0.0.1:18794"
	cert, err := household.NewCertificate(domain, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := tls.X509KeyPair([]byte(cert.Leaf), []byte(cert.LeafKey))
	if err != nil {
		t.Fatal(err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	exponent := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.PublicKey.E)).Bytes())
	type pendingLogin struct{ challenge, nonce, subject string }
	var mu sync.Mutex
	subject := "owner-id"
	pending := map[string]pendingLogin{}
	issuerServer := &httptest.Server{Listener: listener, TLS: &tls.Config{Certificates: []tls.Certificate{leaf}, MinVersion: tls.VersionTLS12},
		Config: &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/.well-known/openid-configuration":
				_ = json.NewEncoder(w).Encode(map[string]any{"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
			case "/keys":
				_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]string{"kty": "RSA", "kid": "test", "n": base64.RawURLEncoding.EncodeToString(key.PublicKey.N.Bytes()), "e": exponent}}})
			case "/authorize":
				query := r.URL.Query()
				callback, parseErr := url.Parse(query.Get("redirect_uri"))
				if parseErr != nil || query.Get("code_challenge_method") != "S256" || query.Get("state") == "" {
					http.Error(w, "invalid authorization", http.StatusBadRequest)
					return
				}
				code, secretErr := secret()
				if secretErr != nil {
					http.Error(w, "no code", http.StatusInternalServerError)
					return
				}
				mu.Lock()
				pending[code] = pendingLogin{query.Get("code_challenge"), query.Get("nonce"), subject}
				mu.Unlock()
				callback.RawQuery = url.Values{"code": {code}, "state": {query.Get("state")}}.Encode()
				http.Redirect(w, r, callback.String(), http.StatusSeeOther)
			case "/token":
				if r.ParseForm() != nil {
					http.Error(w, "invalid form", http.StatusBadRequest)
					return
				}
				mu.Lock()
				login, ok := pending[r.Form.Get("code")]
				delete(pending, r.Form.Get("code"))
				mu.Unlock()
				verifier := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
				if !ok || r.Form.Get("client_id") != "controller-client" || base64.RawURLEncoding.EncodeToString(verifier[:]) != login.challenge {
					http.Error(w, "invalid exchange", http.StatusForbidden)
					return
				}
				now := time.Now()
				id := signFixtureJWT(t, key, map[string]any{"iss": issuer, "sub": login.subject, "aud": "controller-client", "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(), "nonce": login.nonce})
				_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "synthetic", "token_type": "Bearer", "id_token": id})
			default:
				http.NotFound(w, r)
			}
		})}}
	issuerServer.StartTLS()
	defer issuerServer.Close()
	roots, err := cert.Trust(domain)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: "auth." + domain, MinVersion: tls.VersionTLS12},
			DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
				if address != "auth."+domain+":443" {
					return nil, fmt.Errorf("unexpected issuer address")
				}
				return (&net.Dialer{}).DialContext(ctx, network, listener.Addr().String())
			}}}

	dir := filepath.Join(t.TempDir(), "controller")
	controller := openFixture(t, dir)
	defer controller.Close()
	if _, err := controller.InitializeRecovery(); err != nil {
		t.Fatal(err)
	}
	link := identityLink{Issuer: issuer, ClientID: "controller-client", Subject: "owner-id"}
	identity := householdIdentity{Domain: domain, Address: "127.0.0.1", Clients: household.Clients{Owner: link.Subject, ControllerID: link.ClientID}}
	for name, value := range map[string]any{oidcSettingsFile: link, householdIdentityFile: identity, householdCertificateFile: cert} {
		data, marshalErr := json.Marshal(value)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		if writeErr := atomicWrite(filepath.Join(dir, name), data); writeErr != nil {
			t.Fatal(writeErr)
		}
	}
	now := time.Now()
	op := &homePreparation{Plan: homePreparationPlan{Home: homeIntent{Name: "Fixture home", Domain: domain}, CoreOnly: true}, Status: "complete", Phase: "complete", BackupVerifiedAt: now, AccessVerifiedAt: now, RecoveryVerifiedAt: now, SetupRetiredAt: now, Receipt: backup.Receipt{SnapshotID: "snapshot", SHA256: strings.Repeat("a", 64)}}
	provider := &providerControl{dir: dir, state: providerState{HomePreparation: op}}
	access := newIdentityAccess(controller)
	access.managedClientFactory = func(gotCert household.Certificate, address string) (*http.Client, error) {
		if gotCert.Domain != domain || gotCert.CA != cert.CA || address != "127.0.0.1" {
			return nil, fmt.Errorf("unexpected recorded household trust")
		}
		return client, nil
	}
	handler := handlerWithIdentity(controller, provider, access, host, "", "fixture-csrf", "", nil)
	visit := func(path string, cookies ...*http.Cookie) *http.Response {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "http://"+host+path, nil)
		for _, cookie := range cookies {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w.Result()
	}
	stateCookie := func(response *http.Response) *http.Cookie {
		t.Helper()
		for _, cookie := range response.Cookies() {
			if cookie.Name == "oikela_oidc" && cookie.MaxAge > 0 {
				return cookie
			}
		}
		t.Fatal("OIDC state cookie missing")
		return nil
	}
	login := func(authURL string, state *http.Cookie) *http.Response {
		t.Helper()
		authorize, requestErr := client.Get(authURL)
		if requestErr != nil {
			t.Fatal(requestErr)
		}
		defer authorize.Body.Close()
		if authorize.StatusCode != http.StatusSeeOther {
			t.Fatalf("issuer authorization: %d", authorize.StatusCode)
		}
		callback, parseErr := url.Parse(authorize.Header.Get("Location"))
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		return visit(callback.RequestURI(), state)
	}
	for _, failure := range []string{"cancel", "other-account"} {
		t.Run(failure, func(t *testing.T) {
			mu.Lock()
			subject = "owner-id"
			mu.Unlock()
			expiredID := failure + "-expired"
			access.sessions[expiredID] = loginSession{method: "OIDC", issuer: issuer, subject: link.Subject, expires: now.Add(time.Hour), lastActivity: now.Add(-setupInactivityTimeout - time.Minute)}
			entry := visit("/home/access", &http.Cookie{Name: "oikela_session", Value: expiredID})
			entry.Body.Close()
			if entry.StatusCode != http.StatusSeeOther || entry.Header.Get("Location") != "/auth/oidc?return_to=%2Fhome%2Faccess" {
				t.Fatal("expired access did not keep its destination")
			}
			start := visit(entry.Header.Get("Location"))
			state := stateCookie(start)
			authURL := start.Header.Get("Location")
			start.Body.Close()
			if start.StatusCode != http.StatusSeeOther {
				t.Fatal("owner sign-in did not start")
			}
			var failed *http.Response
			if failure == "cancel" {
				auth, parseErr := url.Parse(authURL)
				if parseErr != nil {
					t.Fatal(parseErr)
				}
				failed = visit("/auth/callback?state="+url.QueryEscape(auth.Query().Get("state"))+"&error=access_denied", state)
			} else {
				mu.Lock()
				subject = "another-person"
				mu.Unlock()
				failed = login(authURL, state)
			}
			failedBody := new(strings.Builder)
			_, _ = io.Copy(failedBody, failed.Body)
			failed.Body.Close()
			if failed.StatusCode != http.StatusForbidden || !strings.Contains(failedBody.String(), `href="/auth/oidc?return_to=%2Fhome%2Faccess&amp;fresh=1"`) {
				t.Fatal("failed callback lost owner retry")
			}
			mu.Lock()
			subject = "owner-id"
			mu.Unlock()
			retry := visit("/auth/oidc?return_to=%2Fhome%2Faccess&fresh=1")
			retryState := stateCookie(retry)
			retryURL, parseErr := url.Parse(retry.Header.Get("Location"))
			retry.Body.Close()
			if parseErr != nil || retryURL.Query().Get("prompt") != "login" {
				t.Fatal("retry did not ask for fresh owner sign-in")
			}
			complete := login(retryURL.String(), retryState)
			if complete.StatusCode != http.StatusSeeOther || complete.Header.Get("Location") != "/home/access" {
				t.Fatalf("owner retry returned %d to %q", complete.StatusCode, complete.Header.Get("Location"))
			}
			var ownerSession *http.Cookie
			for _, cookie := range complete.Cookies() {
				if cookie.Name == "oikela_session" {
					ownerSession = cookie
				}
			}
			complete.Body.Close()
			if ownerSession == nil {
				t.Fatal("owner session missing")
			}
			overview := visit("/home/access", ownerSession)
			body := new(strings.Builder)
			_, _ = io.Copy(body, overview.Body)
			overview.Body.Close()
			if overview.StatusCode != http.StatusOK || !strings.Contains(body.String(), "Manage access to Fixture home") {
				t.Fatal("owner retry did not reach the intended household overview")
			}
		})
	}
	// The same owner sign-in without a saved destination still follows the
	// ordinary completed-home journey to Welcome.
	start := visit("/auth/oidc")
	state := stateCookie(start)
	authURL := start.Header.Get("Location")
	start.Body.Close()
	ordinary := login(authURL, state)
	var ordinarySession *http.Cookie
	for _, cookie := range ordinary.Cookies() {
		if cookie.Name == "oikela_session" {
			ordinarySession = cookie
		}
	}
	ordinary.Body.Close()
	if ordinary.StatusCode != http.StatusSeeOther || ordinary.Header.Get("Location") != "/setup/welcome" {
		t.Fatal("ordinary owner sign-in no longer returns to Welcome")
	}
	if ordinarySession == nil {
		t.Fatal("ordinary owner session missing")
	}
	welcome := visit("/setup/welcome", ordinarySession)
	defer welcome.Body.Close()
	if welcome.StatusCode != http.StatusOK {
		t.Fatal("ordinary owner could not open Welcome")
	}
}
