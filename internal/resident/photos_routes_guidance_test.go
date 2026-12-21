package resident

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/household"
	"oikela/internal/proxmox"
)

func TestPhotosRouteReadFailureHasVisibleRecoveryStep(t *testing.T) {
	for _, fallback := range []string{
		"the Photos installation did not confirm a healthy application",
		"Photos did not confirm its protected sign-in configuration",
	} {
		failed := exec.Command("sh", "-c", "exit 77").Run()
		mapped := photosGuestError(photosRouteResult(failed, true), fallback)
		if !errors.Is(mapped, errPhotosRoutesUnreadable) || strings.Contains(mapped.Error(), fallback) {
			t.Fatal("the route-read result became a generic guest failure")
		}
		other := photosGuestError(photosRouteResult(failed, false), fallback)
		if errors.Is(other, errPhotosRoutesUnreadable) || !strings.Contains(other.Error(), fallback) {
			t.Fatal("an unrelated status 77 was reported as a route-read error")
		}
		other = photosGuestError(photosRouteResult(exec.Command("sh", "-c", "exit 2").Run(), true), fallback)
		if errors.Is(other, errPhotosRoutesUnreadable) || !strings.Contains(other.Error(), fallback) {
			t.Fatal("an unrelated guest failure was reported as a route-read error")
		}
	}

	plan := homePreparationPlan{Home: homeIntent{Name: "Fixture home", Domain: "home.example.test"}}
	for _, phase := range []struct {
		name, phase, action string
		owner               bool
	}{
		{"Photos preparation", "applications", "Retry step", false},
		{"Photos access", "photos-access", "Continue preparing Photos", true},
	} {
		t.Run(phase.name, func(t *testing.T) {
			op := &homePreparation{Plan: plan, Status: "interrupted", Phase: phase.phase, Issue: "photos-routes", Detail: errPhotosRoutesUnreadable.Error()}
			model := struct {
				Header                       homeHeader
				OwnerActive                  bool
				PhotosURL, HomeURL           string
				Portal                       bool
				Plan                         homePreparationPlan
				Operation                    *homePreparation
				CSRF, Digest, Error, Warning string
				PhotosRouteIssue             string
			}{Header: homeHeader{Name: plan.Home.Name}, OwnerActive: phase.owner, Plan: plan, Operation: op, PhotosRouteIssue: photosRouteIssue(op)}
			var page bytes.Buffer
			if err := setupCheckpoint.ExecuteTemplate(&page, "home-prepare", model); err != nil {
				t.Fatal(err)
			}
			html := page.String()
			if !strings.Contains(html, `role="alert">Oikela couldn&#39;t read your home&#39;s access settings`) ||
				!strings.Contains(html, "Your existing Photos data was kept") || !strings.Contains(html, phase.action) ||
				strings.Contains(html, "exit status 77") {
				t.Fatal("the homeowner cannot see a safe next step")
			}
			model.PhotosRouteIssue = ""
			page.Reset()
			if err := setupCheckpoint.ExecuteTemplate(&page, "home-prepare", model); err != nil || strings.Contains(page.String(), `role="alert">Oikela couldn&#39;t read`) {
				t.Fatal("stale route guidance survived a cleared issue")
			}
			op.Status = "running"
			if photosRouteIssue(op) != "" || photosRouteIssue(nil) != "" {
				t.Fatal("retry still presents the old route error")
			}
		})
	}

	optional := struct {
		Header                      homeHeader
		Operation                   *homePhotosOperation
		CSRF, Review, URL, Error    string
		OwnerSession, ReviewExpired bool
		RouteIssue                  bool
	}{Header: homeHeader{Name: plan.Home.Name}, Operation: &homePhotosOperation{Status: "interrupted", Phase: "install", Detail: errPhotosRoutesUnreadable.Error()}, OwnerSession: true, RouteIssue: true}
	var page bytes.Buffer
	if err := setupCheckpoint.ExecuteTemplate(&page, "home-photos", optional); err != nil ||
		!strings.Contains(page.String(), `role="alert">Oikela couldn&#39;t read your home&#39;s access settings`) ||
		!strings.Contains(page.String(), "Resume Photos setup") {
		t.Fatal("optional Photos screen lost its visible recovery step", err)
	}
	optional.OwnerSession = false
	page.Reset()
	if err := setupCheckpoint.ExecuteTemplate(&page, "home-photos", optional); err != nil ||
		!strings.Contains(page.String(), "Sign in as owner, then resume Photos setup") ||
		!strings.Contains(page.String(), `href="/auth/oidc"`) ||
		strings.Contains(page.String(), "Use the button below to try again") {
		t.Fatal("signed-out owner was told to retry before signing in", err)
	}
}

func TestPhotosConnectCarriesOnlyMarkedRouteFailure(t *testing.T) {
	var capture photosStderr
	large := append(bytes.Repeat([]byte("x"), 1<<20), '\n')
	if n, err := capture.Write(large); err != nil || n != len(large) || capture.marked || len(capture.line) != 0 {
		t.Fatal("long guest output spoofed or filled the marker scanner")
	}
	if _, err := capture.Write([]byte("unrelated-" + photosRouteReadMarker + "\n")); err != nil || capture.marked {
		t.Fatal("a partial marker was treated as the route read result")
	}
	if _, err := capture.Write([]byte(photosRouteReadMarker[:12])); err != nil || capture.marked {
		t.Fatal("incomplete marker was accepted")
	}
	if _, err := capture.Write([]byte(photosRouteReadMarker[12:] + "\n")); err != nil || !capture.marked {
		t.Fatal("complete marker after long output was missed")
	}
	dir := t.TempDir()
	ssh := filepath.Join(dir, "ssh")
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	for _, marked := range []bool{true, false} {
		body := "#!/bin/sh\ncat >/dev/null\n"
		if marked {
			body += "echo OIKELA_PHOTOS_ROUTE_READ_ERROR >&2\n"
		}
		body += "exit 77\n"
		if err := os.WriteFile(ssh, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
		err := runPhotosConnect(t.Context(), nil, "synthetic-operation", "true")
		if errors.Is(err, errPhotosRoutesUnreadable) != marked {
			t.Fatal("Photos connect confused a route read error with another exit 77", err)
		}
	}
}

func TestPhotosRouteFailurePersistsAndSetupRetryClearsIt(t *testing.T) {
	for _, phase := range []struct {
		name, action, waiting string
	}{
		{"preparation", "retry", "owner-activation"},
		{"access", "connect-photos", "access-verification"},
	} {
		t.Run(phase.name, func(t *testing.T) {
			p, access := syntheticHome(t, false)
			target := proxmox.EnrollmentTarget{DiskStorage: "fixture-storage"}
			p.credentials = &providerCredentials{Target: target}
			p.state.SiteReadiness = &siteReadiness{Target: target, Ready: true}
			p.state.Job = &providerJob{Status: "ready"}
			p.state.Home = &homeIntent{Name: "Fixture home", Owner: "owner", Domain: "example.test", Access: "private", PrimaryStorage: target.DiskStorage}
			p.state.HomeDNS = &homeDNSOperation{Domain: "example.test", Phase: "verified", VerifiedAt: time.Now().UTC()}
			p.state.HomeBackup.ID = "fixture-backup"
			p.state.HomePreparation = &homePreparation{Plan: homePreparationPlan{CoreOnly: false}}
			plan, ok := p.view("", nil).preparationPlan()
			if !ok || plan.CoreOnly {
				t.Fatal("synthetic preparation plan unavailable")
			}
			op := &homePreparation{Plan: plan, Status: "interrupted", Phase: "applications"}
			if phase.action == "connect-photos" {
				op.Phase = "photos-access"
				link := identityLink{Issuer: "https://auth.example.test", ClientID: "fixture-client", Subject: "fixture-owner"}
				identity := householdIdentity{Domain: "example.test", Clients: household.Clients{Owner: link.Subject, ControllerID: link.ClientID}}
				for _, dir := range []string{p.dir, access.controller.dir} {
					for name, value := range map[string]any{householdIdentityFile: identity, oidcSettingsFile: link} {
						data, err := json.Marshal(value)
						if err != nil || atomicWrite(filepath.Join(dir, name), data) != nil {
							t.Fatal("could not prepare synthetic owner")
						}
					}
				}
			}
			p.state.HomePreparation = op
			fault := filepath.Join(t.TempDir(), "route-read-fault")
			if err := os.WriteFile(fault, []byte("synthetic"), 0600); err != nil {
				t.Fatal(err)
			}
			guestCalls := 0
			guest := func(context.Context) error {
				guestCalls++
				if _, err := os.Stat(fault); err == nil {
					failed := exec.Command("sh", "-c", "exit 77").Run()
					return photosRouteResult(failed, true)
				}
				return nil
			}
			setGuest := func(p *providerControl) {
				if phase.action == "retry" {
					p.syntheticHomeRun.prepare = guest
				} else {
					p.syntheticHomeRun.access = guest
				}
			}
			form := url.Values{"action": {phase.action}, "csrf": {"fixture-csrf"}, "digest": {plan.digest()}}
			submit := func(p *providerControl) {
				request := httptest.NewRequest(http.MethodPost, "http://localhost/setup/prepare", strings.NewReader(form.Encode()))
				request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				request.Header.Set("Origin", "http://localhost")
				post := httptest.NewRecorder()
				p.serveHomePrepare(post, request, "localhost", "fixture-csrf", access)
				if post.Code != http.StatusSeeOther {
					t.Fatal("the visible retry control did not start a new attempt", post.Code, post.Body.String())
				}
				p.jobs.Wait()
			}
			setGuest(p)
			submit(p)
			if guestCalls != 1 || p.state.HomePreparation.Issue != "photos-routes" || p.state.HomePreparation.Status != "interrupted" {
				t.Fatal("the first controller retry did not reach the failing guest")
			}
			p = restartHome(t, p)
			p.credentials = &providerCredentials{Target: target}
			page := httptest.NewRecorder()
			p.serveHomePrepare(page, httptest.NewRequest(http.MethodGet, "http://localhost/setup/prepare", nil), "localhost", "fixture-csrf", access)
			if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Your existing Photos data was kept") {
				t.Fatal("saved route guidance was not visible after reopening", page.Code)
			}
			if err := os.Remove(fault); err != nil {
				t.Fatal(err)
			}
			setGuest(p)
			submit(p)
			if guestCalls != 2 || p.state.HomePreparation.Issue != "" || p.state.HomePreparation.Status != "waiting" ||
				p.state.HomePreparation.Phase != phase.waiting || p.state.HomeBackup.ID != "fixture-backup" {
				t.Fatal("successful controller retry did not reach the next saved stage")
			}
			p = restartHome(t, p)
			p.credentials = &providerCredentials{Target: target}
			page = httptest.NewRecorder()
			p.serveHomePrepare(page, httptest.NewRequest(http.MethodGet, "http://localhost/setup/prepare", nil), "localhost", "fixture-csrf", access)
			if strings.Contains(page.Body.String(), "Your existing Photos data was kept") || page.Code != http.StatusOK ||
				p.state.HomePreparation.Status != "waiting" || p.state.HomePreparation.Phase != phase.waiting {
				t.Fatal("successful retry did not persist after reopening")
			}
		})
	}
}

func TestOptionalPhotosRouteFailureKeepsCoreOnResume(t *testing.T) {
	p, access := syntheticHome(t, false)
	p.state.HomePreparation.Plan.Home = homeIntent{Name: "Fixture home", Domain: "example.test"}
	p.state.Job = &providerJob{Status: "ready"}
	p.credentials = &providerCredentials{}
	review := photosReview(p.state.HomePreparation)
	if review == "" {
		t.Fatal("core fixture is not complete")
	}
	link := identityLink{Issuer: "https://auth.example.test", ClientID: "fixture-client", Subject: "fixture-owner"}
	identity := householdIdentity{Domain: "example.test", ProvisioningRetired: true, Clients: household.Clients{Owner: link.Subject, ControllerID: link.ClientID}}
	for _, dir := range []string{p.dir, access.controller.dir} {
		for name, value := range map[string]any{householdIdentityFile: identity, oidcSettingsFile: link} {
			data, err := json.Marshal(value)
			if err != nil || atomicWrite(filepath.Join(dir, name), data) != nil {
				t.Fatal("could not prepare synthetic owner")
			}
		}
	}
	op := &homePhotosOperation{Review: review, Status: "interrupted", Phase: "install"}
	p.state.HomePhotos = op
	coreReceipt := p.state.HomePreparation.Receipt
	fault := filepath.Join(t.TempDir(), "route-read-fault")
	if err := os.WriteFile(fault, []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	guestCalls := 0
	guest := func(context.Context) error {
		guestCalls++
		if _, err := os.Stat(fault); err == nil {
			failed := exec.Command("sh", "-c", "exit 77").Run()
			return photosRouteResult(failed, true)
		}
		return nil
	}
	p.syntheticHomeRun.photos = guest
	if err := p.startHouseholdPhotos(review, "synthetic-owner-token", link); err != nil {
		t.Fatal("owner-authorized Photos attempt did not start", err)
	}
	p.jobs.Wait()
	if guestCalls != 1 || p.state.HomePhotos.Status != "interrupted" || p.state.HomePhotos.Detail != errPhotosRoutesUnreadable.Error() {
		t.Fatal("the first optional Photos attempt did not reach the failing guest")
	}
	p = restartHome(t, p)
	p.credentials = &providerCredentials{}
	page := httptest.NewRecorder()
	p.serveHouseholdPhotos(page, httptest.NewRequest(http.MethodGet, "http://localhost/home/photos", nil), "localhost", "fixture-csrf", "OIDC", access)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Your existing Photos data was kept") ||
		!strings.Contains(page.Body.String(), "Resume Photos setup") {
		t.Fatal("optional Photos resume guidance was lost after reopening", page.Code)
	}
	signedOut := httptest.NewRecorder()
	p.serveHouseholdPhotos(signedOut, httptest.NewRequest(http.MethodGet, "http://localhost/home/photos", nil), "localhost", "fixture-csrf", "local", access)
	if signedOut.Code != http.StatusOK || !strings.Contains(signedOut.Body.String(), "Sign in as owner, then resume Photos setup") ||
		!strings.Contains(signedOut.Body.String(), `href="/auth/oidc"`) ||
		strings.Contains(signedOut.Body.String(), "Use the button below to try again") {
		t.Fatal("signed-out Photos page did not place sign-in before Resume")
	}
	access.managedClientFactory = func(household.Certificate, string) (*http.Client, error) {
		return &http.Client{Transport: portalTestTransport(func(r *http.Request) (*http.Response, error) {
			body := `{"issuer":"https://auth.example.test","authorization_endpoint":"https://auth.example.test/authorize","token_endpoint":"https://auth.example.test/token","jwks_uri":"https://auth.example.test/keys"}`
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
		})}, nil
	}
	form := url.Values{"action": {"install"}, "csrf": {"fixture-csrf"}, "review": {review}}
	request := httptest.NewRequest(http.MethodPost, "http://localhost/home/photos", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Origin", "http://localhost")
	post := httptest.NewRecorder()
	p.serveHouseholdPhotos(post, request, "localhost", "fixture-csrf", "OIDC", access)
	if post.Code != http.StatusSeeOther || !strings.HasPrefix(post.Header().Get("Location"), "https://auth.example.test/authorize") {
		t.Fatal("Resume Photos setup did not enter the owner authorization flow", post.Code, post.Body.String())
	}
	if err := os.Remove(fault); err != nil {
		t.Fatal(err)
	}
	p.syntheticHomeRun.photos = guest
	if err := p.startHouseholdPhotos(review, "synthetic-owner-token", link); err != nil {
		t.Fatal("owner-authorized Resume did not start", err)
	}
	p.jobs.Wait()
	if guestCalls != 2 || !p.state.HomePreparation.complete() || p.state.HomePreparation.Receipt != coreReceipt ||
		p.state.HomePhotos.Status != "waiting" || p.state.HomePhotos.Phase != "owner" ||
		p.state.HomePhotos.Detail == errPhotosRoutesUnreadable.Error() {
		t.Fatal("optional retry did not reach its owner stage or changed the ready core")
	}
	p = restartHome(t, p)
	if !p.state.HomePreparation.complete() || p.state.HomePreparation.Receipt != coreReceipt ||
		p.state.HomePhotos.Status != "waiting" || p.state.HomePhotos.Phase != "owner" {
		t.Fatal("successful optional Photos retry did not persist")
	}
}
