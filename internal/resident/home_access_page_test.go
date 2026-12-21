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

	"oikela/internal/backup"
	"oikela/internal/household"
)

func TestHouseholdAccessStaysWithOwnerAfterSetup(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "controller")
	controller := openFixture(t, dir)
	defer controller.Close()
	if _, err := controller.InitializeRecovery(); err != nil {
		t.Fatal(err)
	}
	const host, domain = "127.0.0.1:18794", "example.test"
	link := identityLink{Issuer: "https://auth." + domain, ClientID: "controller-client", Subject: "owner-id"}
	identity := householdIdentity{Domain: domain, Clients: household.Clients{Owner: link.Subject, ControllerID: link.ClientID}}
	for name, value := range map[string]any{oidcSettingsFile: link, householdIdentityFile: identity} {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := atomicWrite(filepath.Join(dir, name), data); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	op := &homePreparation{
		Plan:   homePreparationPlan{Home: homeIntent{Name: "Fixture home", Domain: domain}, CoreOnly: true},
		Status: "complete", Phase: "complete", BackupVerifiedAt: now,
		AccessVerifiedAt: now, RecoveryVerifiedAt: now, SetupRetiredAt: now,
		Receipt: backup.Receipt{SnapshotID: "snapshot", SHA256: strings.Repeat("a", 64)},
	}
	provider := &providerControl{dir: dir, state: providerState{HomePreparation: op}}
	access := newIdentityAccess(controller)
	access.sessions["owner"] = loginSession{method: "OIDC", issuer: link.Issuer, subject: link.Subject, expires: now.Add(time.Hour), lastActivity: now}
	access.sessions["recovery"] = loginSession{method: "local recovery", expires: now.Add(time.Hour), lastActivity: now}
	access.sessions["other"] = loginSession{method: "OIDC", issuer: link.Issuer, subject: "another-person", expires: now.Add(time.Hour), lastActivity: now}
	handler := handlerWithIdentity(controller, provider, access, host, "", "fixture-csrf", "", nil)
	send := func(path, session string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "http://"+host+path, nil)
		if session != "" {
			r.AddCookie(&http.Cookie{Name: "oikela_session", Value: session})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	for _, tc := range []struct{ path, destination string }{
		{"/home/access", "/auth/oidc?return_to=%2Fhome%2Faccess"},
		{"/auth/settings", "/home/access"},
	} {
		w := send(tc.path, "")
		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != tc.destination || strings.Contains(w.Body.String(), "Fixture home") {
			t.Fatalf("unauthenticated %s leaked or lost its return: %d %q", tc.path, w.Code, w.Header().Get("Location"))
		}
	}
	if w := send("/home/access", "recovery"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Recovery access") || !strings.Contains(w.Body.String(), "/auth/settings?advanced=1") || strings.Contains(w.Body.String(), "Fixture home") || strings.Contains(w.Body.String(), "/auth/oidc") {
		t.Fatalf("recovery session lost local controls or exposed the home: %d %s", w.Code, w.Body.String())
	}
	if w := send("/auth/settings?advanced=1", "recovery"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Manage SSH access") {
		t.Fatalf("recovery could not reach controls while provider was unavailable: %d", w.Code)
	}
	if w := send("/setup/welcome", "recovery"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `href="/home/access"`) {
		t.Fatalf("recovery could not reach access from Welcome: %d", w.Code)
	}
	if w := send("/home/access", "other"); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/auth/oidc?return_to=%2Fhome%2Faccess" || strings.Contains(w.Body.String(), "Fixture home") {
		t.Fatalf("non-owner session exposed the home: %d %s", w.Code, w.Body.String())
	}
	if w := send("/auth/settings", "owner"); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/home/access" {
		t.Fatalf("old account entry did not redirect: %d %s", w.Code, w.Header().Get("Location"))
	}
	w := send("/home/access", "owner")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Fixture home") || !strings.Contains(w.Body.String(), "Change recovery password") || !strings.Contains(w.Body.String(), "/setup/welcome") || strings.Contains(w.Body.String(), `type="password"`) || strings.Contains(w.Body.String(), "Continue to Proxmox") || strings.Contains(w.Body.String(), "Protected &amp; ready") || strings.Contains(w.Body.String(), "Fixture home Setup") {
		t.Fatalf("owner overview incorrect: %d %s", w.Code, w.Body.String())
	}
	for _, protection := range []*householdProtection{
		{Status: "interrupted", Receipt: op.Receipt, VerifiedAt: now.Add(-time.Hour)},
		verifiedProtection(op.Receipt, captureWindow{}, now.Add(-30*24*time.Hour)),
	} {
		provider.state.HomeProtection = protection
		w := send("/home/access", "owner")
		if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "Protected &amp; ready") || !strings.Contains(w.Body.String(), "Fixture home") {
			t.Fatalf("access header overstated protection for %s: %d %s", protection.Status, w.Code, w.Body.String())
		}
	}
	w = send("/auth/settings?advanced=1", "owner")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Continue to Proxmox") {
		t.Fatalf("advanced entry disappeared: %d", w.Code)
	}
	provider.state.HomePreparation = nil
	w = send("/home/access", "owner")
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") == "/home/access" || strings.Contains(w.Body.String(), "Fixture home") {
		t.Fatalf("incomplete setup exposed overview: %d %s", w.Code, w.Body.String())
	}
}

func TestHouseholdReturnIsBoundToOIDCFlow(t *testing.T) {
	for _, tc := range []struct {
		target       string
		linking      bool
		photos, want string
	}{
		{"/home/access", false, "", "/home/access"},
		{"https://attacker.test", false, "", ""},
		{"//attacker.test", false, "", ""},
		{"/home/access", true, "", ""},
		{"/home/access", false, "review", ""},
	} {
		r := httptest.NewRequest(http.MethodGet, "/auth/oidc?return_to="+url.QueryEscape(tc.target), nil)
		got := householdReturnRequest(r, tc.linking, tc.photos)
		if got != tc.want {
			t.Fatalf("return request %q = %q", tc.target, got)
		}
	}
	flow := identityFlow{returnTo: "/home/access"}
	if flow.householdDestination("/setup/welcome") != "/home/access" || flow.householdDestination("/setup/prepare") != "/setup/prepare" {
		t.Fatal("return path escaped the complete household journey")
	}
}
