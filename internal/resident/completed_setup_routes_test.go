package resident

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
	"oikela/internal/household"
)

func TestCompletedSetupRetiresOnboardingRoutes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "controller")
	controller := openFixture(t, dir)
	defer controller.Close()
	if _, err := controller.InitializeRecovery(); err != nil {
		t.Fatal(err)
	}
	const host, domain = "127.0.0.1:18795", "example.test"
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
	now := time.Now().UTC()
	op := &homePreparation{
		Plan:               homePreparationPlan{Home: homeIntent{Name: "Fixture home", Domain: domain}, CoreOnly: true},
		Status:             "complete",
		Phase:              "complete",
		BackupVerifiedAt:   now,
		AccessVerifiedAt:   now,
		RecoveryVerifiedAt: now,
		SetupRetiredAt:     now,
		Receipt:            backup.Receipt{SnapshotID: "snapshot", SHA256: strings.Repeat("a", 64)},
	}
	provider := &providerControl{dir: dir, state: providerState{HomePreparation: op}}
	access := newIdentityAccess(controller)
	access.sessions["owner"] = loginSession{method: "OIDC", issuer: link.Issuer, subject: link.Subject, expires: now.Add(time.Hour), lastActivity: now}
	access.sessions["recovery"] = loginSession{method: "local recovery", expires: now.Add(time.Hour), lastActivity: now}
	handler := handlerWithIdentity(controller, provider, access, host, "", "fixture-csrf", "", nil)

	send := func(method, path, session string, form url.Values) *httptest.ResponseRecorder {
		t.Helper()
		var body *strings.Reader
		if form != nil {
			body = strings.NewReader(form.Encode())
		} else {
			body = strings.NewReader("")
		}
		r := httptest.NewRequest(method, "http://"+host+path, body)
		if form != nil {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.Header.Set("Origin", "http://"+host)
		}
		if session != "" {
			r.AddCookie(&http.Cookie{Name: "oikela_session", Value: session})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}

	snapshotState := func() ([]byte, map[string][]byte) {
		t.Helper()
		stateJSON, err := json.Marshal(provider.view("", nil).State)
		if err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		files := make(map[string][]byte, len(entries))
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
			if err != nil {
				t.Fatal(err)
			}
			files[entry.Name()] = data
		}
		return stateJSON, files
	}

	retiredPaths := []string{
		"/setup",
		"/setup/home",
		"/setup/storage",
		"/setup/prepare",
		"/setup/owner",
		"/setup/recovery",
		"/setup/recovery-check",
		"/proxmox/setup/connect",
		"/proxmox/setup/host",
		"/proxmox/setup/placement",
		"/proxmox/setup/storage",
		"/proxmox/setup/review",
		"/proxmox/setup/interrupted",
	}

	stateBefore, filesBefore := snapshotState()

	secretForm := url.Values{
		"csrf":               {"fixture-csrf"},
		"action":             {"discover"},
		"origin":             {"https://stale-provider.test"},
		"bootstrap_user":     {"root@pam"},
		"bootstrap_password": {"stale-secret-must-not-echo"},
		"password":           {"stale-recovery-must-not-echo"},
		"confirm":            {"stale-recovery-must-not-echo"},
		"name":               {"Overwritten home"},
	}

	for _, session := range []string{"owner", "recovery"} {
		for _, path := range retiredPaths {
			w := send(http.MethodGet, path, session, nil)
			if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/setup/welcome" || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("%s GET %s: got %d location=%q cache=%q", session, path, w.Code, w.Header().Get("Location"), w.Header().Get("Cache-Control"))
			}

			w = send(http.MethodPost, path, session, secretForm)
			if w.Code != http.StatusConflict || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("%s POST %s: got %d cache=%q body=%q", session, path, w.Code, w.Header().Get("Cache-Control"), w.Body.String())
			}
			if strings.Contains(w.Body.String(), "stale-secret-must-not-echo") || strings.Contains(w.Body.String(), "stale-recovery-must-not-echo") {
				t.Fatalf("%s POST %s echoed submitted credentials", session, path)
			}

			w = send(http.MethodPut, path, session, nil)
			if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "GET, POST" || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("%s PUT %s: got %d allow=%q cache=%q", session, path, w.Code, w.Header().Get("Allow"), w.Header().Get("Cache-Control"))
			}
		}
	}

	// Unauthenticated callers cannot read household state or replay onboarding writes.
	for _, path := range []string{"/setup", "/setup/home", "/setup/storage", "/setup/prepare", "/proxmox/setup/connect"} {
		if w := send(http.MethodGet, path, "", nil); w.Code != http.StatusOK || strings.Contains(w.Body.String(), "Fixture home") {
			t.Fatalf("unauthenticated GET %s unexpected response: %d", path, w.Code)
		}
		if w := send(http.MethodPost, path, "", secretForm); w.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated POST %s expected 401, got %d", path, w.Code)
		}
	}
	if w := send(http.MethodGet, "/setup/recovery-check", "", nil); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/setup/welcome" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unauthenticated GET /setup/recovery-check: got %d location=%q", w.Code, w.Header().Get("Location"))
	}
	if w := send(http.MethodPost, "/setup/recovery-check", "", secretForm); w.Code != http.StatusConflict || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "Fixture home") {
		t.Fatalf("unauthenticated POST /setup/recovery-check: got %d cache=%q", w.Code, w.Header().Get("Cache-Control"))
	}

	// Retained administrative paths stay available after setup completion.
	for _, path := range []string{"/proxmox", "/auth/settings?advanced=1"} {
		if w := send(http.MethodGet, path, "owner", nil); w.Code != http.StatusOK {
			t.Fatalf("retained admin GET %s failed: %d", path, w.Code)
		}
	}

	stateAfter, filesAfter := snapshotState()
	if !bytes.Equal(stateBefore, stateAfter) {
		t.Fatalf("provider state changed after retired route requests:\nbefore: %s\nafter:  %s", stateBefore, stateAfter)
	}
	if len(filesBefore) != len(filesAfter) {
		t.Fatalf("directory entry count changed: before=%d after=%d", len(filesBefore), len(filesAfter))
	}
	for name, before := range filesBefore {
		if after, ok := filesAfter[name]; !ok || !bytes.Equal(before, after) {
			t.Fatalf("file %s changed after retired route requests", name)
		}
	}

	// Incomplete setup (SetupRetiredAt unset) must still allow onboarding routes.
	op.SetupRetiredAt = time.Time{}
	if w := send(http.MethodGet, "/proxmox/setup/connect", "recovery", nil); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "bootstrap_password") {
		t.Fatalf("incomplete setup blocked /proxmox/setup/connect: %d", w.Code)
	}
	if w := send(http.MethodGet, "/setup", "recovery", nil); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/proxmox/setup/connect" {
		t.Fatalf("incomplete setup redirected /setup away from onboarding: %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := send(http.MethodGet, "/setup/prepare", "recovery", nil); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/setup/storage" {
		t.Fatalf("incomplete setup redirected /setup/prepare away from storage: %d %q", w.Code, w.Header().Get("Location"))
	}
}
