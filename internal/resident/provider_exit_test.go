package resident

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #60 research only. Start with a working local controller and saved
// recovery material. The retired address has no usable certificate here.
func TestProviderExitLocalRecovery(t *testing.T) {
	p, _ := syntheticHome(t, false)
	const host = "127.0.0.1:18794"
	const domain = "opaque-old.example"
	const password = "synthetic separate recovery password"
	p.state.HomePreparation.Plan.Home = homeIntent{Name: "Household", Domain: domain, Access: "private", AddressMode: "assigned"}
	p.state.HomeCertificateIssue = "The original address can no longer renew its certificate."
	if err := p.save(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	c := openFixture(t, dir)
	initial, err := c.InitializeRecovery()
	if err != nil {
		t.Fatal(err)
	}
	access := newIdentityAccess(c)
	if err := access.changeRecoveryPassword(initial, password, password); err != nil {
		t.Fatal(err)
	}
	for file, record := range map[string]string{
		householdIdentityFile: `{"Domain":"opaque-old.example","Clients":{"Owner":"123","ControllerID":"resident"}}`,
		oidcSettingsFile:      `{"Issuer":"https://auth.opaque-old.example","Subject":"123","ClientID":"resident"}`,
	} {
		if err := atomicWrite(filepath.Join(dir, file), []byte(record)); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	p = restartHome(t, p)
	c = openFixture(t, dir)
	defer c.Close()
	access = newIdentityAccess(c)
	access.client.Transport = portalTestTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("local recovery tried an external provider")
		return nil, nil
	})
	handler := handlerWithIdentity(c, p, access, host, "", "fixture", "", nil)
	var session *http.Cookie
	send := func(path, secret string) *httptest.ResponseRecorder {
		t.Helper()
		method := "GET"
		form := url.Values{}
		if secret != "" {
			method = "POST"
			form.Set("csrf", "fixture")
			form.Set("password", secret)
		}
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(form.Encode()))
		r.Header.Set("Origin", "http://"+host)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if session != nil {
			r.AddCookie(session)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if strings.Contains(w.Body.String(), password) || strings.Contains(w.Body.String(), initial) {
			t.Fatal("credential echoed")
		}
		return w
	}
	const receiptPath = "/home/protection/recovery-receipt"
	if w := send("/auth/oidc", ""); w.Code != 503 || !strings.Contains(w.Body.String(), "/auth/local") {
		t.Fatal("missing certificate did not offer local recovery")
	}
	if w := send(receiptPath, ""); json.Valid(w.Body.Bytes()) {
		t.Fatal("receipt available before sign-in")
	}
	for _, wrong := range []string{initial, password + "!"} {
		if w := send("/auth/local", wrong); w.Code != 401 || len(w.Result().Cookies()) != 0 {
			t.Fatal("accepted replaced or incorrect password")
		}
	}
	login := send("/auth/local", password)
	if login.Code != 303 || login.Header().Get("Location") != "/setup/welcome" || len(login.Result().Cookies()) != 1 {
		t.Fatalf("local recovery failed: %d", login.Code)
	}
	session = login.Result().Cookies()[0]
	if w := send("/setup/welcome", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "can no longer renew") {
		t.Fatalf("missing address warning on return: %d", w.Code)
	}
	receipt := send(receiptPath, "")
	if receipt.Code != 200 || !json.Valid(receipt.Body.Bytes()) || !strings.Contains(receipt.Body.String(), p.state.HomePreparation.Receipt.SnapshotID) {
		t.Fatal("lost previous receipt during address outage")
	}
	link, err := access.record()
	if err != nil || !access.isManagedOwner(link) || !access.currentPrincipal(loginSession{method: "OIDC", issuer: link.Issuer, subject: link.Subject}) {
		t.Fatal("missing original owner binding")
	}
	next := link
	next.Issuer = "https://auth.opaque-new.example"
	if access.isManagedOwner(next) || access.currentPrincipal(loginSession{method: "OIDC", issuer: next.Issuer, subject: link.Subject}) {
		t.Fatal("the same subject on a different issuer inherited access")
	}
	if p.state.HomePreparation.Plan.Home.Domain != domain {
		t.Fatal("local recovery changed the home address")
	}
}
