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
	"time"

	"oikela/internal/backup"
	"oikela/internal/household"
)

func TestExpiredPhotosRequestOffersFreshReadOnlyReview(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "controller")
	controller := openFixture(t, dir)
	defer controller.Close()
	if _, err := controller.InitializeRecovery(); err != nil {
		t.Fatal(err)
	}
	const domain = "example.test"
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
	access := newIdentityAccess(controller)
	now := time.Now().UTC()
	preparation := &homePreparation{
		Plan:   homePreparationPlan{Home: homeIntent{Name: "Private fixture", Domain: domain}, CoreOnly: true},
		Status: "complete", Phase: "complete", BackupVerifiedAt: now,
		AccessVerifiedAt: now, RecoveryVerifiedAt: now, SetupRetiredAt: now,
		Receipt: backup.Receipt{SnapshotID: "snapshot", SHA256: strings.Repeat("a", 64)},
	}
	review := photosReview(preparation)
	if review == "" {
		t.Fatal("fixture did not complete core setup")
	}
	p := &providerControl{dir: dir, state: providerState{HomePreparation: preparation}}
	const host, csrf = "127.0.0.1:18794", "fixture-csrf"
	send := func(method, action, token, digest, session, origin string) *httptest.ResponseRecorder {
		form := url.Values{"action": {action}, "csrf": {token}, "review": {digest}}
		request := httptest.NewRequest(method, "http://"+host+"/home/photos", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.Header.Set("Origin", origin)
		response := httptest.NewRecorder()
		p.serveHouseholdPhotos(response, request, host, csrf, session, access)
		return response
	}
	for _, status := range []string{"running", "interrupted", "ready"} {
		t.Run(status, func(t *testing.T) {
			p.state.HomePhotos = &homePhotosOperation{Review: review, Status: status, Phase: "install", Detail: "private-progress"}
			before, err := json.Marshal(p.state)
			if err != nil {
				t.Fatal(err)
			}
			for _, tc := range []struct {
				name, action, csrf, review, session, want, destination string
			}{
				{"expired page", "install", "old", review, "OIDC", "page expired", "/home/photos"},
				{"changed home", "protect", csrf, "old", "OIDC", "home changed", "/home/photos"},
				{"ended sign-in", "install", csrf, review, "local", "Sign in as the household owner", "/auth/oidc"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					response := send(http.MethodPost, tc.action, tc.csrf, tc.review, tc.session, "http://"+host)
					body := response.Body.String()
					if response.Code != http.StatusForbidden || !strings.Contains(body, tc.want) ||
						!strings.Contains(body, "This request didn’t start any work") ||
						!strings.Contains(body, `role="alert" tabindex="-1" autofocus`) ||
						!strings.Contains(body, `href="`+tc.destination+`"`) ||
						strings.Contains(body, "private-progress") || strings.Contains(body, `http-equiv="refresh"`) ||
						strings.Contains(body, `name="review"`) || strings.Contains(body, `name="action"`) {
						t.Fatalf("unsafe expired request: HTTP %d %s", response.Code, body)
					}
				})
			}
			after, err := json.Marshal(p.state)
			if err != nil || string(before) != string(after) || p.running {
				t.Fatal("rejected Photos request changed saved work")
			}
			fresh := send(http.MethodGet, "", "", "", "OIDC", "")
			if fresh.Code != http.StatusOK || !strings.Contains(fresh.Body.String(), "private-progress") {
				t.Fatal("fresh review did not read current progress")
			}
			after, err = json.Marshal(p.state)
			if err != nil || string(before) != string(after) || p.running {
				t.Fatal("fresh Photos review started work")
			}
		})
	}
	p.state.HomePhotos = &homePhotosOperation{Review: review, Status: "ready", Phase: "complete", Detail: "uncommitted Photos success"}
	p.fatal = os.ErrPermission
	for _, session := range []string{"OIDC", "local"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			response := send(method, "protect", csrf, review, session, "http://"+host)
			body := response.Body.String()
			if response.Code != http.StatusServiceUnavailable || !strings.Contains(body, "couldn’t save Photos progress") ||
				strings.Contains(body, "uncommitted Photos success") || strings.Contains(body, "Open Photos") ||
				strings.Contains(body, `name="action"`) || strings.Contains(body, `http-equiv="refresh"`) {
				t.Fatalf("unsafe Photos save failure response: HTTP %d", response.Code)
			}
			if session == "OIDC" && !strings.Contains(body, "Check again") || session == "local" && !strings.Contains(body, "Sign in as owner") {
				t.Fatal("save failure lost the correct next step")
			}
		}
	}
	p.fatal = nil
	badOrigin := send(http.MethodPost, "install", csrf, review, "OIDC", "http://another.test")
	if badOrigin.Code != http.StatusForbidden || strings.Contains(badOrigin.Body.String(), "private-progress") {
		t.Fatal("untrusted origin received a Photos review")
	}
	// The real router checks an expired session before Photos dispatch.
	// Rejected forms must still give a next step without household details.
	const origin = "http://" + host
	handler := handlerWithIdentity(controller, p, access, host, "", csrf, "", nil)
	access.sessions["local-recovery"] = loginSession{method: "local recovery", expires: time.Now().Add(time.Hour), lastActivity: time.Now()}
	p.state.HomePhotos = &homePhotosOperation{Review: review, Status: "running", Phase: "backup", Detail: "stale running progress"}
	p.fatal = os.ErrPermission
	localRequest := httptest.NewRequest(http.MethodGet, origin+"/home/photos", nil)
	localRequest.AddCookie(&http.Cookie{Name: "oikela_session", Value: "local-recovery"})
	localResponse := httptest.NewRecorder()
	handler.ServeHTTP(localResponse, localRequest)
	if localResponse.Code != http.StatusServiceUnavailable || !strings.Contains(localResponse.Body.String(), "couldn’t save Photos progress") ||
		!strings.Contains(localResponse.Body.String(), "Sign in as owner") || strings.Contains(localResponse.Body.String(), "stale running progress") ||
		strings.Contains(localResponse.Body.String(), `name="action"`) || strings.Contains(localResponse.Body.String(), `http-equiv="refresh"`) {
		t.Fatalf("routed local recovery saw stale Photos work: HTTP %d", localResponse.Code)
	}
	p.fatal = nil
	login := func() *http.Cookie {
		t.Helper()
		w := httptest.NewRecorder()
		if err := access.signInAs(w, "OIDC", link); err != nil {
			t.Fatal(err)
		}
		return w.Result().Cookies()[0]
	}
	routed := func(cookie *http.Cookie, method, from, contentType string, form url.Values) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, origin+"/home/photos", strings.NewReader(form.Encode()))
		r.Header.Set("Origin", from)
		r.Header.Set("Content-Type", contentType)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	form := url.Values{"action": {"install"}, "csrf": {csrf}, "review": {review}}
	expired := login()
	access.mu.Lock()
	session := access.sessions[expired.Value]
	session.expires = time.Now().Add(-time.Minute)
	access.sessions[expired.Value] = session
	access.mu.Unlock()
	p.state.HomePhotos = &homePhotosOperation{Review: review, Status: "running", Phase: "install", Detail: "private-progress"}
	if err := p.save(); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(filepath.Join(dir, providerStateFile))
	if err != nil {
		t.Fatal(err)
	}
	before, err := json.Marshal(p.state)
	if err != nil {
		t.Fatal(err)
	}
	response := routed(expired, http.MethodPost, origin, "application/x-www-form-urlencoded", form)
	body := response.Body.String()
	if response.Code != http.StatusUnauthorized || response.Header().Get("Cache-Control") != "no-store" ||
		!strings.Contains(body, "This request didn’t start any work") ||
		!strings.Contains(body, `href="/auth/oidc">Sign in as owner`) ||
		strings.Contains(body, "Private fixture") || strings.Contains(body, "private-progress") ||
		strings.Contains(body, `name="review"`) || strings.Contains(body, `http-equiv="refresh"`) {
		t.Fatalf("routed expired session lacked safe next step: HTTP %d %s", response.Code, body)
	}
	for _, tc := range []struct {
		name, from, contentType string
		form                    url.Values
	}{
		{"untrusted origin", "http://another.test", "application/x-www-form-urlencoded", form},
		{"wrong content type", origin, "application/json", form},
		{"missing review", origin, "application/x-www-form-urlencoded", url.Values{"action": {"install"}, "csrf": {csrf}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := routed(expired, http.MethodPost, tc.from, tc.contentType, tc.form)
			if w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "Administrator authentication required") ||
				strings.Contains(w.Body.String(), "Sign in as owner") || strings.Contains(w.Body.String(), "Private fixture") {
				t.Fatalf("malformed request exposed the sign-in page: HTTP %d", w.Code)
			}
		})
	}
	after, err := json.Marshal(p.state)
	if err != nil || string(before) != string(after) || p.running {
		t.Fatal("routed expired request changed saved work")
	}
	stillSaved, err := os.ReadFile(filepath.Join(dir, providerStateFile))
	if err != nil || string(saved) != string(stillSaved) {
		t.Fatal("routed expired request changed persisted work")
	}
	owner := login()
	valid := routed(owner, http.MethodPost, origin, "application/x-www-form-urlencoded", form)
	if valid.Code != http.StatusBadRequest || !strings.Contains(valid.Body.String(), "Resume Photos from its recorded stage") ||
		strings.Contains(valid.Body.String(), "Sign in as owner") {
		t.Fatalf("valid owner did not reach Photos handler: HTTP %d", valid.Code)
	}
	after, err = json.Marshal(p.state)
	if err != nil || string(before) != string(after) || p.running {
		t.Fatal("valid-owner fixture unexpectedly started work")
	}
}
