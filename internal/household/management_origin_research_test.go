//go:build oikela_management_research

package household

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResearchPortalLinksExactHouseholdManagementOrigin(t *testing.T) {
	config := PortalConfig{Domain: "home.example.test", Name: "Synthetic Home", Owner: "Alex", CoreOnly: true,
		ControllerOrigin: "https://manage.home.example.test"}
	if !researchPortalOrigin(config) {
		t.Fatal("canonical management origin rejected")
	}
	for _, origin := range []string{"http://manage.home.example.test", "https://manage.other.example.test", "https://manage.home.example.test/", "https://manage.home.example.test:443", "https://manage.home.example.test:", "https://manage.home.example.test?next=evil", "https://manage.home.example.test@evil.example.test"} {
		invalid := config
		invalid.ControllerOrigin = origin
		if researchPortalOrigin(invalid) {
			t.Fatalf("unreviewed origin accepted: %s", origin)
		}
	}
	p := &portal{config: config}
	w := httptest.NewRecorder()
	p.render(w, true, "")
	if body := w.Body.String(); !strings.Contains(body, "Review Photos") || strings.Contains(body, "Set up Photos") || !strings.Contains(body, `href="https://manage.home.example.test/home/protection"`) ||
		!strings.Contains(body, `href="https://manage.home.example.test/home/photos/review"`) || strings.Contains(body, "127.0.0.1") || strings.Contains(body, `href="https://manage.home.example.test/home/photos"`) {
		t.Fatal("research portal lost the canonical link or exposed an unsupported management operation")
	}
	w = httptest.NewRecorder()
	p.render(w, false, "")
	if strings.Contains(w.Body.String(), config.ControllerOrigin) {
		t.Fatal("management link was advertised before household sign-in")
	}
}
