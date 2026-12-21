package household

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

func TestPublishedPhotosMarkerShowsPortalCard(t *testing.T) {
	base := t.TempDir()
	operation := strings.Repeat("a", 24) + "\n"
	if err := os.WriteFile(filepath.Join(base, "operation"), []byte(operation), 0600); err != nil {
		t.Fatal(err)
	}
	p := &portal{config: PortalConfig{Domain: "home.example.test", CoreOnly: true}, photosReady: func() bool { return portalPhotosReady(base) }}
	render := func() string {
		w := httptest.NewRecorder()
		p.render(w, true, "")
		return w.Body.String()
	}
	if body := render(); !strings.Contains(body, "Set up Photos") || strings.Contains(body, "Open your household library") {
		t.Fatal("portal advertised Photos before marker publication")
	}
	if err := os.WriteFile(filepath.Join(base, "photos-ready"), []byte(operation), 0600); err != nil {
		t.Fatal(err)
	}
	if body := render(); !strings.Contains(body, "Open your household library") {
		t.Fatal("published Photos marker did not show its portal card")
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
