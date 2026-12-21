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

func TestExpiredPhotosRequestOffersFreshReadOnlyReview(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "controller")
	controller := openFixture(t, dir)
	defer controller.Close()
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
				{"ended sign-in", "install", csrf, review, "local", "sign-in ended", "/auth/oidc"},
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
	badOrigin := send(http.MethodPost, "install", csrf, review, "OIDC", "http://another.test")
	if badOrigin.Code != http.StatusForbidden || strings.Contains(badOrigin.Body.String(), "private-progress") {
		t.Fatal("untrusted origin received a Photos review")
	}
}
