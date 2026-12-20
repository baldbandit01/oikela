package household

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCorePortalDoesNotAdvertiseUninstalledPhotos(t *testing.T) {
	p := &portal{config: PortalConfig{Domain: "home.example.test", Name: "Family Home", Owner: "Alex", CoreOnly: true}}
	w := httptest.NewRecorder()
	p.render(w, true, "")
	if body := w.Body.String(); strings.Contains(body, "https://photos.home.example.test") || !strings.Contains(body, "Set up Photos") {
		t.Fatal("core home advertises an uninstalled app")
	}
	p.photosReady = func() bool { return true }
	w = httptest.NewRecorder()
	p.render(w, true, "")
	if !strings.Contains(w.Body.String(), "https://photos.home.example.test") {
		t.Fatal("verified post-setup Photos did not appear in the home")
	}
	p.photosReady = nil
	p.config.CoreOnly = false
	w = httptest.NewRecorder()
	p.render(w, true, "")
	if !strings.Contains(w.Body.String(), "https://photos.home.example.test") {
		t.Fatal("legacy Photos-positive home lost its app link")
	}
}

func TestHouseholdEntryReusesExistingPortalSession(t *testing.T) {
	p := &portal{config: PortalConfig{Domain: "home.example.test", CoreOnly: true},
		sessions: map[string]time.Time{"valid": time.Now().Add(time.Minute)}}
	req := httptest.NewRequest(http.MethodGet, "https://home.example.test/sign-in", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	req.AddCookie(&http.Cookie{Name: "__Host-oikela-home", Value: "valid"})
	w := httptest.NewRecorder()
	p.ServeHTTP(w, req)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" {
		t.Fatal("valid household session should not require another identity exchange")
	}
}

func TestControllerHomeKeepsLocalSetup(t *testing.T) {
	w := httptest.NewRecorder()
	ServeControllerHome(w, "Family Home", "Alex", "home.example.test", "test-token", false)
	body := w.Body.String()
	if !strings.Contains(body, `href="/home/photos"`) || !strings.Contains(body, "Set up Photos") || strings.Contains(body, "/home/photos/review") || strings.Contains(body, "separate administrator connection") {
		t.Fatal("controller home misdirected setup to private review")
	}
}
