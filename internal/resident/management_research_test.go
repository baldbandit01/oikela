//go:build oikela_management_research

package resident

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"oikela/internal/backup"
	"oikela/internal/household"
)

// Each device has its own cookie jar and exact synthetic DNS/routing map.
// Ordinary TLS chain and hostname verification remain enabled throughout.
func researchDevice(t *testing.T, roots *x509.CertPool, routes map[string]string) *http.Client {
	t.Helper()
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			target, ok := routes[address]
			if !ok {
				return nil, &net.DNSError{Err: "no synthetic device route", Name: address, IsNotFound: true}
			}
			return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, target)
		}}
	t.Cleanup(transport.CloseIdleConnections)
	jar, _ := cookiejar.New(nil)
	return &http.Client{Transport: transport, Jar: jar, Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func researchSend(t *testing.T, client *http.Client, method, address, origin string, form url.Values) (*http.Response, string) {
	t.Helper()
	r, err := http.NewRequest(method, address, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	response, err := client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	return response, string(body)
}

func researchJSON(t *testing.T, dir, name string, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite(filepath.Join(dir, name), data); err != nil {
		t.Fatal(err)
	}
}

func TestManagementResearchLifecycle(t *testing.T) {
	const domain = "home.example.test"
	const origin = "https://manage." + domain
	const issuer = "https://auth." + domain
	const csrf = "installer-csrf"
	identityCert, err := household.NewCertificate(domain, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	managementCert, err := household.NewCertificate("manage."+domain, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(identityCert.CA + managementCert.CA)) {
		t.Fatal("fixture trust roots unavailable")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	type authorization struct{ challenge, nonce, subject, callback, client string }
	var mu sync.Mutex
	subject := "owner"
	pending := map[string]authorization{}
	callbacks := map[string]bool{}
	ownerGrant := ""
	managementRegistered := false
	identityPair, err := tls.X509KeyPair([]byte(identityCert.Leaf), []byte(identityCert.LeafKey))
	if err != nil {
		t.Fatal(err)
	}
	provider := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{"issuer": issuer, "authorization_endpoint": issuer + "/authorize",
				"token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
		case "/keys":
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]string{"kty": "RSA", "kid": "test",
				"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(65537).Bytes())}}})
		case "/authorize":
			q := r.URL.Query()
			mu.Lock()
			defer mu.Unlock()
			if !callbacks[q.Get("client_id")+" "+q.Get("redirect_uri")] || q.Get("scope") != "openid" || q.Get("code_challenge_method") != "S256" {
				http.Error(w, "unregistered application or callback", http.StatusForbidden)
				return
			}
			code, _ := secret()
			pending[code] = authorization{q.Get("code_challenge"), q.Get("nonce"), subject, q.Get("redirect_uri"), q.Get("client_id")}
			http.Redirect(w, r, q.Get("redirect_uri")+"?"+url.Values{"code": {code}, "state": {q.Get("state")}}.Encode(), http.StatusSeeOther)
		case "/token":
			if r.ParseForm() != nil {
				http.Error(w, "invalid form", http.StatusBadRequest)
				return
			}
			mu.Lock()
			flow, ok := pending[r.Form.Get("code")]
			delete(pending, r.Form.Get("code"))
			mu.Unlock()
			client, password, basic := r.BasicAuth()
			if !basic {
				client, password = r.Form.Get("client_id"), r.Form.Get("client_secret")
			}
			expectedSecret := "fixture-secret"
			if client == "management-client" {
				expectedSecret = "management-secret"
			}
			digest := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
			if !ok || client != flow.client || password != expectedSecret || flow.callback != r.Form.Get("redirect_uri") ||
				base64.RawURLEncoding.EncodeToString(digest[:]) != flow.challenge {
				http.Error(w, "invalid token exchange", http.StatusForbidden)
				return
			}
			id := signFixtureJWT(t, key, map[string]any{"iss": issuer, "sub": flow.subject, "aud": client,
				"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(), "nonce": flow.nonce,
				"email": "owner@example.test", "groups": []string{"household"}})
			grant, _ := secret()
			mu.Lock()
			if flow.subject == "owner" {
				ownerGrant = grant
			}
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": grant, "token_type": "Bearer", "id_token": id})
		case "/management/v1/projects/_search", "/management/v1/projects/42/apps/_search", "/management/v1/projects/42/apps/oidc":
			mu.Lock()
			defer mu.Unlock()
			if ownerGrant == "" || r.Header.Get("Authorization") != "Bearer "+ownerGrant {
				http.Error(w, "owner authority required", http.StatusForbidden)
				return
			}
			if r.URL.Path == "/management/v1/projects/_search" {
				_ = json.NewEncoder(w).Encode(map[string]any{"result": []any{map[string]string{"id": "42", "name": "Oikela household abcdef01", "state": "PROJECT_STATE_ACTIVE"}}})
				return
			}
			if strings.HasSuffix(r.URL.Path, "/_search") {
				apps := []any{}
				if managementRegistered {
					apps = append(apps, map[string]any{"id": "99", "name": "Oikela Management", "state": "APP_STATE_ACTIVE", "oidcConfig": map[string]any{"clientId": "management-client", "appType": "OIDC_APP_TYPE_WEB", "authMethodType": "OIDC_AUTH_METHOD_TYPE_POST", "redirectUris": []string{origin + "/auth/callback"}}})
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"result": apps})
				return
			}
			var body struct {
				Name, AppType, AuthMethodType string
				RedirectUris                  []string
				DevMode                       bool
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.Name != "Oikela Management" || body.AppType != "OIDC_APP_TYPE_WEB" || body.AuthMethodType != "OIDC_AUTH_METHOD_TYPE_POST" || body.DevMode || len(body.RedirectUris) != 1 || body.RedirectUris[0] != origin+"/auth/callback" {
				http.Error(w, "incorrect management client", http.StatusForbidden)
				return
			}
			managementRegistered = true
			callbacks["management-client "+origin+"/auth/callback"] = true
			_ = json.NewEncoder(w).Encode(map[string]string{"appId": "99", "clientId": "management-client", "clientSecret": "management-secret"})
		default:
			http.NotFound(w, r)
		}
	}))
	provider.TLS = &tls.Config{Certificates: []tls.Certificate{identityPair}}
	provider.StartTLS()
	defer provider.Close()
	identityAddress := provider.Listener.Addr().String()

	dir := filepath.Join(t.TempDir(), "controller")
	c := openFixture(t, dir)
	defer func() { _ = c.Close() }()
	claim, err := PrepareClaim(dir)
	if err != nil {
		t.Fatal(err)
	}
	installerListener := loopbackTestListener(t)
	installerHost := installerListener.Addr().String()
	installerOrigin := "http://" + installerHost
	mu.Lock()
	callbacks["owner-client "+installerOrigin+"/auth/callback"] = true
	mu.Unlock()
	installerAccess := newIdentityAccess(c)
	installerAccess.client = researchDevice(t, roots, map[string]string{"auth." + domain + ":443": identityAddress})
	installer := &httptest.Server{Listener: installerListener, Config: &http.Server{
		Handler: handlerWithIdentity(c, nil, installerAccess, installerHost, "", csrf, "", nil),
	}}
	installer.Start()
	defer installer.Close()
	installerBrowser := researchDevice(t, roots, map[string]string{installerHost: installerHost, "auth." + domain + ":443": identityAddress})
	r, body := researchSend(t, installerBrowser, "POST", installerOrigin+"/claim", installerOrigin, url.Values{"code": {claim}})
	credential := regexp.MustCompile(`<code>([a-f0-9]{64})</code>`).FindStringSubmatch(body)
	if r.StatusCode != http.StatusOK || len(credential) != 2 {
		t.Fatal("fixture onboarding claim failed")
	}
	recovery := credential[1]
	r, _ = researchSend(t, installerBrowser, "POST", installerOrigin+"/auth/local", installerOrigin, url.Values{"csrf": {csrf}, "password": {recovery}})
	if r.StatusCode != http.StatusSeeOther {
		t.Fatal("fixture local setup sign-in failed")
	}
	var callbackDestination string
	complete := func(client *http.Client, start *http.Response, expected int) string {
		t.Helper()
		if start.StatusCode != http.StatusSeeOther {
			t.Fatalf("OIDC did not start: %d", start.StatusCode)
		}
		auth, _ := researchSend(t, client, "GET", start.Header.Get("Location"), "", nil)
		if auth.StatusCode != http.StatusSeeOther {
			t.Fatalf("fixture authorization failed: %d", auth.StatusCode)
		}
		callback := auth.Header.Get("Location")
		response, _ := researchSend(t, client, "GET", callback, "", nil)
		callbackDestination = response.Header.Get("Location")
		if response.StatusCode != expected {
			t.Fatalf("callback returned %d, expected %d", response.StatusCode, expected)
		}
		if expected == http.StatusSeeOther && strings.HasPrefix(callback, origin) {
			found := false
			for _, cookie := range response.Cookies() {
				if cookie.Name == "__Host-oikela_session" {
					found = true
					if !cookie.Secure || !cookie.HttpOnly || cookie.Domain != "" || cookie.Path != "/" {
						t.Fatal("unsafe management session cookie")
					}
				}
			}
			if !found {
				t.Fatal("management callback did not issue a separate host-only session")
			}
		}
		return callback
	}
	r, _ = researchSend(t, installerBrowser, "POST", installerOrigin+"/auth/settings", installerOrigin,
		url.Values{"csrf": {csrf}, "issuer": {issuer}, "client_id": {"owner-client"}, "client_secret": {"fixture-secret"}})
	complete(installerBrowser, r, http.StatusSeeOther)
	t.Log("Claimed controller and linked the owner through local setup plus verified OIDC; no email association.")

	// Infrastructure preparation/first restore are seeded synthetic records.
	// This experiment tests the management boundary, not real provisioning.
	p, err := openProvider(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { p.cancel(); p.jobs.Wait() }()
	now := time.Now().UTC()
	last := backup.Receipt{SnapshotID: "synthetic-first-restore", SHA256: strings.Repeat("a", 64)}
	p.state.HomePreparation = &homePreparation{Plan: homePreparationPlan{Home: homeIntent{Name: "Synthetic Home", Owner: "Alex", Domain: domain}, CoreOnly: true},
		Status: "complete", Phase: "complete", Receipt: last, AccessVerifiedAt: now, RecoveryVerifiedAt: now, SetupRetiredAt: now, BackupVerifiedAt: now}
	p.state.HomeBackup = &homeBackupOperation{Phase: "verified", ID: strings.Repeat("b", 24)}
	p.state.Job = &providerJob{}
	window := captureWindow{Start: now.Add(-26 * time.Hour), End: now.Add(-25 * time.Hour)}
	p.state.HomeProtection = verifiedProtection(last, window, now)
	if err := p.save(); err != nil {
		t.Fatal(err)
	}
	config := managementResearchConfig{Origin: origin, Leaf: managementCert.Leaf, Key: managementCert.LeafKey, CA: managementCert.CA, BindAddress: "192.168.50.21:443"}
	leafBlock, _ := pem.Decode([]byte(managementCert.Leaf))
	caBlock, _ := pem.Decode([]byte(managementCert.CA))
	keyBlock, _ := pem.Decode([]byte(managementCert.CAKey))
	leaf, err := x509.ParseCertificate(leafBlock.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	ca, err := x509.ParseCertificate(caBlock.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	caKey, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	leaf.NotBefore, leaf.NotAfter = time.Now().Add(-2*time.Hour), time.Now().Add(-time.Hour)
	der, err := x509.CreateCertificate(rand.Reader, leaf, ca, leaf.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	expired := managementCert
	expired.Leaf = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	researchJSON(t, dir, managementResearchFile, config)
	for _, change := range []func(*managementResearchConfig){
		func(c *managementResearchConfig) { c.Origin = "http://manage." + domain },
		func(c *managementResearchConfig) { c.Origin = "https://manage.other.example.test" },
		func(c *managementResearchConfig) {
			c.Leaf, c.Key, c.CA = identityCert.Leaf, identityCert.LeafKey, identityCert.CA
		},
		func(c *managementResearchConfig) { c.Key = identityCert.LeafKey },
		func(c *managementResearchConfig) { c.CA = "" },
		func(c *managementResearchConfig) { c.Leaf, c.Key, c.CA = expired.Leaf, expired.LeafKey, expired.CA },
	} {
		invalid := config
		change(&invalid)
		researchJSON(t, dir, managementResearchFile, invalid)
		if _, err := newManagementResearch(c, p); err == nil {
			t.Fatal("invalid management origin, certificate, key or trust accepted")
		}
	}
	researchJSON(t, dir, managementResearchFile, config)
	if err := os.Chmod(filepath.Join(dir, managementResearchFile), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := newManagementResearch(c, p); err == nil {
		t.Fatal("unprotected management configuration accepted")
	}
	if err := os.Chmod(filepath.Join(dir, managementResearchFile), 0600); err != nil {
		t.Fatal(err)
	}
	link, err := installerAccess.record()
	if err != nil {
		t.Fatal(err)
	}
	unlinked := link
	unlinked.Subject = ""
	researchJSON(t, dir, oidcSettingsFile, unlinked)
	if _, err := newManagementResearch(c, p); err == nil {
		t.Fatal("unlinked household identity bootstrapped administration")
	}
	researchJSON(t, dir, oidcSettingsFile, link)
	p.state.HomePreparation.Status = "waiting"
	if _, err := newManagementResearch(c, p); err != nil {
		t.Fatal("private HTTPS setup must remain resumable before onboarding completion:", err)
	}
	p.state.HomePreparation.Status = "complete"
	registry := household.Registry{Client: researchDevice(t, roots, map[string]string{"auth." + domain + ":443": identityAddress}), Issuer: issuer, Token: "household-only-grant"}
	const operation = "abcdef0123456789abcdef01"
	if _, err := registry.RegisterManagementResearch(context.Background(), operation, domain, "42", origin, household.ManagementClientResearch{}); err == nil {
		t.Fatal("household-only authority registered a management client")
	}
	mu.Lock()
	registry.Token = ownerGrant
	mu.Unlock()
	registered, err := registry.RegisterManagementResearch(context.Background(), operation, domain, "42", origin, household.ManagementClientResearch{})
	if err != nil {
		t.Fatal(err)
	}
	repeated, err := registry.RegisterManagementResearch(context.Background(), operation, domain, "42", origin, registered)
	if err != nil || repeated != registered {
		t.Fatal("management registration was not safely repeatable", err)
	}
	config.ManagementID, config.ManagementSecret = registered.ID, registered.Secret
	researchJSON(t, dir, managementResearchFile, config)
	if unchanged, err := installerAccess.record(); err != nil || unchanged != link {
		t.Fatal("management callback migration changed the original administrator account")
	}
	t.Log("Registered a separate confidential HTTPS OIDC client with owner authority; native callbacks and administrator identity were preserved.")
	startManagement := func(address string) (*httptest.Server, *managementResearch) {
		t.Helper()
		m, err := newManagementResearch(c, p)
		if err != nil {
			t.Fatal(err)
		}
		m.access.client = researchDevice(t, roots, map[string]string{"auth." + domain + ":443": identityAddress})
		var listener net.Listener
		if address == "" {
			listener = loopbackTestListener(t)
		} else {
			listener, err = net.Listen("tcp4", address)
			if err != nil {
				t.Fatal(err)
			}
		}
		s := &httptest.Server{Listener: listener, Config: &http.Server{Handler: m}, TLS: m.tls}
		s.StartTLS()
		t.Cleanup(s.Close)
		return s, m
	}
	management, m := startManagement("")
	managementAddress := management.Listener.Addr().String()
	newDevice := func() *http.Client {
		return researchDevice(t, roots, map[string]string{"auth." + domain + ":443": identityAddress, "manage." + domain + ":443": managementAddress})
	}
	installer.Close()
	// Try the operating system's trust store first. Distinguish a missing
	// trust anchor from a broken route, timeout or unexpected certificate.
	unprepared := researchDevice(t, nil, map[string]string{"manage." + domain + ":443": managementAddress})
	response, err := unprepared.Get(origin + "/home/protection")
	if err == nil {
		response.Body.Close()
		t.Fatal("system trust unexpectedly accepted a disposable authority")
	}
	var unknown x509.UnknownAuthorityError
	if !errors.As(err, &unknown) {
		t.Fatalf("unexpected first failure before fixture trust: %v", err)
	}
	t.Log("First return failed on the disposable CA. Subsequent clients use explicitly prepared fixture trust.")
	second := newDevice()
	if response, err := second.Get(installerOrigin + "/auth/local"); err == nil {
		response.Body.Close()
		t.Fatal("second device unexpectedly depends on the installer")
	}
	r, _ = researchSend(t, second, "GET", origin+"/auth/oidc", "", nil)
	for _, cookie := range r.Cookies() {
		if cookie.Name != "__Host-oikela_oidc" || !cookie.Secure || !cookie.HttpOnly || cookie.Domain != "" || cookie.Path != "/" {
			t.Fatal("unsafe management login cookie")
		}
	}
	callback := complete(second, r, http.StatusSeeOther)
	r, _ = researchSend(t, second, "GET", callback, "", nil)
	if r.StatusCode != http.StatusForbidden {
		t.Fatal("OIDC callback replay accepted")
	}
	r, body = researchSend(t, second, "GET", origin+"/home/protection", "", nil)
	if r.StatusCode != http.StatusOK || !strings.Contains(body, "Most recent verified backup") || !strings.Contains(body, "A fresh backup is due") || !strings.Contains(body, window.Start.Format("2 Jan 2006, 15:04:05 UTC")) {
		t.Fatal("owner could not manage from the independent device")
	}
	pendingDevice := newDevice()
	pendingLogin, _ := researchSend(t, pendingDevice, "GET", origin+"/auth/oidc", "", nil)
	changedLink := link
	changedLink.Subject = "changed-administrator"
	researchJSON(t, dir, oidcSettingsFile, changedLink)
	r, _ = researchSend(t, second, "GET", origin+"/home/protection", "", nil)
	if r.StatusCode != http.StatusServiceUnavailable {
		t.Fatal("administrator link change did not invalidate management authority")
	}
	researchJSON(t, dir, oidcSettingsFile, link)
	complete(pendingDevice, pendingLogin, http.StatusForbidden)
	r, _ = researchSend(t, second, "GET", origin+"/home/protection", "", nil)
	if r.StatusCode != http.StatusSeeOther {
		t.Fatal("restoring the previous link revived an ended management session")
	}
	r, _ = researchSend(t, second, "GET", origin+"/auth/oidc", "", nil)
	complete(second, r, http.StatusSeeOther)
	r, body = researchSend(t, second, "GET", origin+"/home/protection", "", nil)
	if r.StatusCode != http.StatusOK {
		t.Fatal("owner could not return after a fresh sign-in")
	}
	t.Log("Owner signed in at the canonical HTTPS management origin after installer shutdown and read protection status.")

	for _, path := range []string{"/claim", "/auth/local", "/auth/settings", "/auth/password", "/auth/ssh", "/auth/updates", "/proxmox/setup/connect", "/api/state", "/action", "/home/photos", "/setup/recovery"} {
		for _, method := range []string{"GET", "POST"} {
			r, _ = researchSend(t, second, method, origin+path, origin, url.Values{"csrf": {m.csrf}})
			if r.StatusCode != http.StatusNotFound {
				t.Fatalf("privileged route reachable: %s %s: %d", method, path, r.StatusCode)
			}
		}
	}
	for _, attack := range []struct{ origin, token string }{{"https://evil.example.test", m.csrf}, {origin, ""}, {"", m.csrf}} {
		r, _ = researchSend(t, second, "POST", origin+"/home/protection", attack.origin, url.Values{"csrf": {attack.token}, "action": {"backup-now"}})
		if r.StatusCode != http.StatusForbidden {
			t.Fatal("cross-origin or CSRF-free backup accepted")
		}
	}
	request := httptest.NewRequest("POST", "http://"+m.host+"/home/protection", nil)
	request.Header.Set("X-Forwarded-Proto", "https")
	request.Header.Set("X-Forwarded-Host", m.host)
	w := httptest.NewRecorder()
	m.ServeHTTP(w, request)
	if w.Code != http.StatusForbidden {
		t.Fatal("forwarded headers substituted for trusted HTTPS")
	}
	wrongHost, _ := http.NewRequest("GET", origin+"/home/protection", nil)
	wrongHost.Host = "evil.example.test"
	response, err = second.Do(wrongHost)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatal("untrusted Host accepted")
	}
	untrusted := researchDevice(t, x509.NewCertPool(), map[string]string{"manage." + domain + ":443": managementAddress})
	if response, err := untrusted.Get(origin + "/home/protection"); err == nil {
		response.Body.Close()
		t.Fatal("untrusted certificate accepted")
	}
	alias := researchDevice(t, roots, map[string]string{"alias.example.test:443": managementAddress})
	if response, err := alias.Get("https://alias.example.test/home/protection"); err == nil {
		response.Body.Close()
		t.Fatal("certificate hostname mismatch accepted")
	}

	mu.Lock()
	subject = "household-only"
	mu.Unlock()
	member := newDevice()
	managementURL, _ := url.Parse(origin)
	member.Jar.SetCookies(managementURL, []*http.Cookie{{Name: "__Host-oikela-home", Value: "synthetic-portal-membership", Path: "/", Secure: true}})
	r, _ = researchSend(t, member, "GET", origin+"/home/access", "", nil)
	complete(member, r, http.StatusForbidden)
	r, _ = researchSend(t, member, "POST", origin+"/home/protection", origin, url.Values{"csrf": {m.csrf}, "action": {"backup-now"}})
	if r.StatusCode != http.StatusUnauthorized {
		t.Fatal("ordinary household membership granted administrative authority")
	}
	t.Log("Denied household-only subject with matching owner email, privileged routes, forged Host, untrusted TLS and cross-origin backup requests.")
	mu.Lock()
	subject = "owner"
	mu.Unlock()

	// Follow the zero-app portal destination through a fresh owner login.
	visitor := newDevice()
	before := p.view("", nil).State.HomePhotos
	entry, _ := researchSend(t, visitor, "GET", origin+"/home/photos/review", "", nil)
	complete(visitor, entry, http.StatusSeeOther)
	if callbackDestination != "/home/photos/review" {
		t.Fatal("sign-in lost Photos destination")
	}
	reviewPage, html := researchSend(t, visitor, "GET", origin+callbackDestination, "", nil)
	if reviewPage.StatusCode != http.StatusOK || !strings.Contains(html, "This is a review only") || strings.Contains(html, `value="install"`) {
		t.Fatal("missing read-only Photos destination")
	}
	post, _ := researchSend(t, visitor, "POST", origin+"/home/photos/review", origin, url.Values{"action": {"install"}, "csrf": {m.csrf}})
	if post.StatusCode != http.StatusNotFound || before != nil || p.view("", nil).State.HomePhotos != nil {
		t.Fatal("Photos review allowed installation")
	}

	// Exercise the real persisted backup request. With no guest credentials in
	// this isolated fixture, capture fails closed before any external operation.
	token := regexp.MustCompile(`name="csrf" value="([^"]+)"`).FindStringSubmatch(body)
	if len(token) != 2 {
		t.Fatal("backup form did not supply CSRF protection")
	}
	r, _ = researchSend(t, second, "POST", origin+"/home/protection", origin, url.Values{"csrf": {token[1]}, "action": {"backup-now"}})
	if r.StatusCode != http.StatusSeeOther {
		t.Fatal("subsequent backup was not initiated")
	}
	p.jobs.Wait()
	state := p.view("", nil).State.HomeProtection
	if state.Status != "interrupted" || state.CaptureID == "" || state.Receipt != last {
		t.Fatal("failed synthetic capture lost the request or previous verified receipt")
	}
	capture := state.CaptureID
	t.Log("Initiated a subsequent backup through the real action; missing synthetic guest credentials caused a safe interruption and preserved the previous receipt.")

	management.Close()
	if response, err := second.Get(origin + "/home/protection"); err == nil {
		response.Body.Close()
		t.Fatal("service interruption was not observed")
	}
	p.cancel()
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	c = openFixture(t, dir)
	p, err = openProvider(dir)
	if err != nil {
		t.Fatal(err)
	}
	management, m = startManagement(managementAddress)
	r, _ = researchSend(t, second, "GET", origin+"/home/protection", "", nil)
	if r.StatusCode != http.StatusSeeOther {
		t.Fatal("session survived a controller restart")
	}
	third := newDevice()
	r, _ = researchSend(t, third, "GET", origin+"/home/access?next=https://other.test", "", nil)
	complete(third, r, http.StatusSeeOther)
	if callbackDestination != "/home/access" {
		t.Fatal("account review lost its fixed destination after restart")
	}
	r, body = researchSend(t, third, "GET", origin+callbackDestination, "", nil)
	if r.StatusCode != http.StatusForbidden || strings.Contains(body, "Synthetic Home") {
		t.Fatal("unbound management administrator received owner details")
	}
	r, body = researchSend(t, third, "GET", origin+"/home/protection", "", nil)
	if r.StatusCode != http.StatusOK || !strings.Contains(body, "latest backup needs attention") {
		t.Fatal("management did not resume with persisted protection status")
	}
	review, reviewBody := researchSend(t, third, "GET", origin+"/home/photos/review", "", nil)
	if review.StatusCode != http.StatusOK || !strings.Contains(reviewBody, "This is a review only") ||
		strings.Contains(reviewBody, `value="install"`) || p.view("", nil).State.HomePhotos != nil {
		t.Fatal("restart did not preserve the zero-app review destination")
	}
	r, receiptBody := researchSend(t, third, "GET", origin+"/home/protection/recovery-receipt", "", nil)
	if r.StatusCode != http.StatusOK || !strings.Contains(receiptBody, last.SnapshotID) || strings.Contains(receiptBody, recovery) {
		t.Fatal("independent recovery receipt unavailable or unsafe")
	}
	r, _ = researchSend(t, third, "POST", origin+"/home/protection", origin, url.Values{"csrf": {m.csrf}, "action": {"backup-now"}})
	p.jobs.Wait()
	if r.StatusCode != http.StatusSeeOther || p.view("", nil).State.HomeProtection.CaptureID != capture {
		t.Fatal("retry did not preserve the interrupted backup identity")
	}
	if source := os.Getenv("OIKELA_TEST_KOPIA"); source != "" {
		verifyManagementRetry(t, p, m.access, source, capture)
		r, receiptBody = researchSend(t, third, "GET", origin+"/home/protection/recovery-receipt", "", nil)
		fresh := p.view("", nil).State.HomeProtection
		if r.StatusCode != http.StatusOK || !strings.Contains(receiptBody, fresh.Receipt.SnapshotID) || !strings.Contains(receiptBody, "CaptureInterval") {
			t.Fatal("new receipt not visible to owner")
		}
	}
	r, _ = researchSend(t, third, "POST", origin+"/auth/logout", origin, url.Values{"csrf": {m.csrf}})
	if r.StatusCode != http.StatusSeeOther {
		t.Fatal("owner could not sign out of management")
	}
	r, _ = researchSend(t, third, "GET", origin+"/home/protection", "", nil)
	if r.StatusCode != http.StatusSeeOther {
		t.Fatal("signed-out management session remained authorized")
	}
	r, _ = researchSend(t, third, "GET", origin+"/auth/oidc", "", nil)
	complete(third, r, http.StatusSeeOther)
	t.Log("Restarted controller state and TLS service at the same origin; a third device reauthenticated, read the prior receipt and retried the recorded backup.")

	provider.Close()
	r, _ = researchSend(t, third, "GET", origin+"/home/protection", "", nil)
	if r.StatusCode != http.StatusOK {
		t.Fatal("identity outage invalidated an existing authorized management session")
	}
	another := newDevice()
	r, _ = researchSend(t, another, "GET", origin+"/auth/oidc", "", nil)
	if r.StatusCode != http.StatusServiceUnavailable {
		t.Fatal("identity outage did not fail closed")
	}
	// Exercise the separate household binding check with an existing
	// session. The mock issuer above uses a random loopback port, so the
	// pinned guest transport is deliberately outside this fixture.
	ownerBinding := householdIdentity{Domain: domain, Clients: household.Clients{Owner: link.Subject, ControllerID: link.ClientID}}
	researchJSON(t, dir, householdIdentityFile, ownerBinding)
	r, body = researchSend(t, third, "GET", origin+"/setup/welcome", "", nil)
	if r.StatusCode != http.StatusOK || !strings.Contains(body, `href="/home/access"`) || strings.Contains(body, "/auth/settings") || strings.Contains(body, "setup-session.js") {
		t.Fatal("private Welcome did not offer the narrow account view")
	}
	for _, want := range []string{`href="/home/photos/review"`, `href="https://` + domain + `"`, "Bookmark this page", "format=guide&amp;point="} {
		if !strings.Contains(body, want) {
			t.Fatalf("private Welcome missing %q", want)
		}
	}
	for _, dead := range []string{`href="/home"`, `href="/home/photos"`, "/home/remote", "127.0.0.1"} {
		if strings.Contains(body, dead) {
			t.Fatalf("private Welcome linked to %q", dead)
		}
	}
	r, body = researchSend(t, third, "GET", origin+"/home/access", "", nil)
	if r.StatusCode != http.StatusOK || r.Header.Get("Cache-Control") != "no-store" || !strings.Contains(body, "Manage access to Synthetic Home") || !strings.Contains(body, "signed in as Alex") || !strings.Contains(body, `href="/setup/welcome"`) || !strings.Contains(body, `action="/auth/logout"`) {
		t.Fatal("bound owner could not review access during issuer outage")
	}
	for _, value := range []string{"/auth/settings", "/auth/password", "/auth/ssh", "/proxmox", "/auth/local", "127.0.0.1", recovery, config.ManagementSecret} {
		if value != "" && strings.Contains(body, value) {
			t.Fatal("private account view exposed controller details")
		}
	}
	r, _ = researchSend(t, third, "POST", origin+"/home/access", origin, url.Values{"csrf": {m.csrf}})
	if r.StatusCode != http.StatusMethodNotAllowed || r.Header.Get("Allow") != "GET" {
		t.Fatal("account review accepted mutation")
	}
	ownerBinding.Clients.Owner = "different-owner"
	researchJSON(t, dir, householdIdentityFile, ownerBinding)
	r, body = researchSend(t, third, "GET", origin+"/home/access", "", nil)
	if r.StatusCode != http.StatusForbidden || strings.Contains(body, "Synthetic Home") {
		t.Fatal("changed owner binding retained account view")
	}
	t.Log("Verified fixed account return and separate read-only owner binding checks. Pinned issuer routing remains untested.")
	// The protected capture includes the origin and TLS identity. Verify that
	// the existing extraction path retains the experiment's private record.
	records, err := managementResearchRecoveryRecords(dir)
	if err != nil || len(records) != 1 || records[0] != managementResearchFile {
		t.Fatal("management endpoint omitted from research recovery records")
	}
	var packet bytes.Buffer
	archive := tar.NewWriter(&packet)
	data, err := os.ReadFile(filepath.Join(dir, records[0]))
	if err != nil {
		t.Fatal(err)
	}
	if err := writeCaptureEntry(archive, "controller/"+records[0], data); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	restored := t.TempDir()
	if err := extractRecovery(&packet, restored); err != nil {
		t.Fatal(err)
	}
	var restoredConfig managementResearchConfig
	if err := readPrivateJSON(filepath.Join(restored, "controller"), managementResearchFile, &restoredConfig); err != nil || restoredConfig != config {
		t.Fatal("management endpoint identity was not recoverable")
	}
	// Rotation of the independent recovery credential also revokes research
	// management sessions, even though the two listeners have separate stores.
	verifier, err := c.recoveryVerifier()
	if err != nil {
		t.Fatal(err)
	}
	changed := sha256.Sum256([]byte("changed-synthetic-recovery"))
	if err := atomicWrite(filepath.Join(dir, "recovery.sha256"), []byte(fmt.Sprintf("%x", changed))); err != nil {
		t.Fatal(err)
	}
	r, _ = researchSend(t, third, "GET", origin+"/home/protection", "", nil)
	if r.StatusCode != http.StatusServiceUnavailable {
		t.Fatal("independent credential rotation did not revoke management")
	}
	if err := atomicWrite(filepath.Join(dir, "recovery.sha256"), []byte(verifier)); err != nil {
		t.Fatal(err)
	}
	management.Close()
	// Permanent namespace loss: a valid replacement certificate is insufficient
	// to transfer an existing household's issuer and account bindings.
	replacement, err := household.NewCertificate("manage.new.example.test", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	changedOrigin := config
	changedOrigin.Origin = "https://manage.new.example.test"
	changedOrigin.Leaf, changedOrigin.Key, changedOrigin.CA = replacement.Leaf, replacement.LeafKey, replacement.CA
	researchJSON(t, dir, managementResearchFile, changedOrigin)
	if _, err := newManagementResearch(c, p); err == nil {
		t.Fatal("changed namespace silently adopted existing household")
	}
	if after, err := installerAccess.record(); err != nil || after != link {
		t.Fatal("failed move changed owner binding")
	}
	if err := os.Remove(filepath.Join(dir, managementResearchFile)); err != nil {
		t.Fatal(err)
	}
	rescueListener := loopbackTestListener(t)
	rescueHost := rescueListener.Addr().String()
	rescueOrigin := "http://" + rescueHost
	rescue := &httptest.Server{Listener: rescueListener, Config: &http.Server{
		Handler: handlerWithIdentity(c, nil, newIdentityAccess(c), rescueHost, "", "rescue-csrf", "", nil),
	}}
	rescue.Start()
	defer rescue.Close()
	rescuer := researchDevice(t, roots, map[string]string{rescueHost: rescueHost})
	r, _ = researchSend(t, rescuer, "POST", rescueOrigin+"/auth/local", rescueOrigin, url.Values{"csrf": {"rescue-csrf"}, "password": {recovery}})
	if r.StatusCode != http.StatusSeeOther {
		t.Fatal("independent rescue failed with management and identity unavailable")
	}
	audit, err := os.ReadFile(filepath.Join(dir, "administrator-access.jsonl"))
	if err != nil || !strings.Contains(string(audit), `"method":"OIDC"`) || !strings.Contains(string(audit), `"method":"local recovery"`) || strings.Contains(string(audit), recovery) {
		t.Fatal("missing or unsafe sign-in attribution")
	}
	t.Log("Preserved local rescue after restart with both the management endpoint and identity service stopped.")
}

// Retry the same scheduled operation with a real disposable repository.
// Substitute the guest producer with a small controller-only archive. This
// verifies byte recovery and receipt continuity, not a working home restore.
func verifyManagementRetry(t *testing.T, p *providerControl, access *identityAccess, source, capture string) {
	t.Helper()
	dir := t.TempDir()
	tool, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "kopia-"+backup.Version), tool, 0700); err != nil {
		t.Fatal(err)
	}
	binary, err := backup.EnsureBinary(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	const password = "synthetic-lake-retry-only"
	cmd := exec.CommandContext(t.Context(), binary, "--config-file="+filepath.Join(dir, "repository.config"), "--no-use-keyring", "--no-persist-credentials", "--disable-file-logging", "--no-progress", "repository", "create", "filesystem", "--path="+filepath.Join(dir, "objects"), "--no-check-for-updates", "--no-enable-actions")
	cmd.Env = append(os.Environ(), "KOPIA_PASSWORD="+password, "XDG_CACHE_HOME="+dir, "XDG_CONFIG_HOME="+dir, "KOPIA_LOG_DIR="+dir)
	if err = cmd.Run(); err != nil {
		t.Fatal(err)
	}
	client, err := backup.NewClient(binary, dir, backup.Binding{Password: password})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	expected, err := os.ReadFile(filepath.Join(p.dir, providerStateFile))
	if err != nil {
		t.Fatal(err)
	}
	restored := t.TempDir()
	err = p.scheduleBackup(access, true, time.Now, func(ctx context.Context, _ providerJob, _ homeBackupOperation, id, series, _ string, profile householdArchiveProfile) (backup.Receipt, error) {
		if id != capture || profile == coreWithPhotosArchive {
			return backup.Receipt{}, fmt.Errorf("wrong operation or profile")
		}
		return client.Capture(ctx, id, series, func(w io.Writer) error {
			start := time.Now().UTC()
			archive := tar.NewWriter(w)
			if err := writeCaptureEntry(archive, "controller/"+providerStateFile, expected); err != nil {
				return err
			}
			if err := archive.Close(); err != nil {
				return err
			}
			return p.recordWindow(id, captureWindow{start, time.Now().UTC()})
		}, func(r io.Reader) error { return extractRecovery(r, restored) })
	})
	if err != nil {
		t.Fatal(err)
	}
	p.jobs.Wait()
	h := p.view("", nil).State.HomeProtection
	actual, err := os.ReadFile(filepath.Join(restored, "controller", providerStateFile))
	if err != nil || !bytes.Equal(actual, expected) || h.Status != "verified" || h.CaptureID != "" || h.Receipt.SnapshotID == "" || !h.Window.known(h.VerifiedAt) {
		t.Fatalf("retry failed: %v %s", err, h.Detail)
	}
	t.Log("Recovered the same interrupted operation with pinned Kopia, compared restored controller bytes and recorded the capture interval.")
}

func TestManagementResearchProtectionControls(t *testing.T) {
	for _, status := range []string{"stopped", "restart-changed", "busy", "offline", "pending", "restart-unknown", "available"} {
		t.Run(status, func(t *testing.T) {
			var body bytes.Buffer
			blocked := status != "available"
			err := setupCheckpoint.ExecuteTemplate(&body, "home-protection", map[string]any{
				"Header":        homeHeader{Management: true, Status: "ready"},
				"Protection":    householdProtection{Status: "verified", Control: photoControl{Status: status, Server: "private-server-id"}},
				"PhotosBlocked": blocked,
			})
			if err != nil {
				t.Fatal(err)
			}
			page := body.String()
			if !strings.Contains(page, "original installer connection") || strings.Contains(page, "/home/photos/service") || strings.Contains(page, "private-server-id") || strings.Contains(page, `value="backup-now"`) == blocked {
				t.Fatal("private protection page offered an unavailable action or lost its return guidance")
			}
		})
	}
}
