package resident

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestPhotosRouteReadFailureHasVisibleRecoveryStep(t *testing.T) {
	for _, fallback := range []string{
		"the Photos installation did not confirm a healthy application",
		"Photos did not confirm its protected sign-in configuration",
	} {
		failed := exec.Command("sh", "-c", "exit 77").Run()
		mapped := photosGuestError(failed, fallback)
		if !errors.Is(mapped, errPhotosRoutesUnreadable) || strings.Contains(mapped.Error(), fallback) {
			t.Fatal("the route-read result became a generic guest failure")
		}
		other := photosGuestError(exec.Command("sh", "-c", "exit 2").Run(), fallback)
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
	}{Header: homeHeader{Name: plan.Home.Name}, Operation: &homePhotosOperation{Status: "interrupted", Phase: "install", Detail: errPhotosRoutesUnreadable.Error()}, OwnerSession: true}
	var page bytes.Buffer
	if err := setupCheckpoint.ExecuteTemplate(&page, "home-photos", optional); err != nil ||
		!strings.Contains(page.String(), `role="alert">Oikela couldn&#39;t read your home&#39;s access settings`) ||
		!strings.Contains(page.String(), "Resume Photos setup") {
		t.Fatal("optional Photos screen lost its visible recovery step", err)
	}
}
