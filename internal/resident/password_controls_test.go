package resident

import (
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func checkPasswordControl(t *testing.T, page, id, label string) {
	t.Helper()
	inputs := regexp.MustCompile(`<input [^>]*id="`+regexp.QuoteMeta(id)+`"[^>]*>`).FindAllString(page, -1)
	if len(inputs) != 1 || !strings.Contains(inputs[0], `type="password"`) || strings.Contains(inputs[0], `value=`) {
		t.Fatalf("expected one blank masked field for %s", id)
	}
	control := `<button type="button" hidden data-reveal="` + label + `" aria-controls="` + id + `">Show</button>`
	if strings.Count(page, control) != 1 || strings.Count(page, `src="/password-visibility.js"`) != 1 {
		t.Fatalf("missing unique non-submitting control for %s", id)
	}
}

func TestResumeAndChangePasswordControls(t *testing.T) {
	for _, mode := range []string{"local", "local-recovery", "password", "home-password"} {
		t.Run(mode, func(t *testing.T) {
			w := httptest.NewRecorder()
			renderIdentity(w, mode, "fixture", "localhost", "Please try again.")
			page := w.Body.String()
			if !strings.Contains(page, "Please try again.") || !strings.Contains(page, "</html>") {
				t.Fatal("incomplete retry form")
			}
			switch mode {
			case "local":
				checkPasswordControl(t, page, "resume-password", "setup recovery password")
			case "local-recovery":
				checkPasswordControl(t, page, "resume-password", "independent recovery password")
			default:
				checkPasswordControl(t, page, "change-current", "current recovery password")
				checkPasswordControl(t, page, "change-next", "new recovery password")
				checkPasswordControl(t, page, "change-repeat", "new recovery password confirmation")
			}
		})
	}
}

func TestReplacementTokenControls(t *testing.T) {
	for _, guided := range []bool{false, true} {
		var page strings.Builder
		view := providerView{State: providerState{EnrollmentPending: true}, Recovery: &enrollmentRecovery{}}
		if err := providerPage.Execute(&page, map[string]any{"Provider": view, "Guided": guided, "CSRF": "fixture", "Nav": adminNav{}}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(page.String(), `name="recovery_scope" value="`+view.Recovery.ReviewScope()+`"`) {
			t.Fatal("missing recovery scope")
		}
		checkPasswordControl(t, page.String(), "audit-value", "read-only token")
		checkPasswordControl(t, page.String(), "workload-value", "workload token")
		if strings.Contains(page.String(), "reveal-on-focus") {
			t.Fatal("keyboard focus must not reveal tokens")
		}
	}
}

func TestDomainAndActivationControls(t *testing.T) {
	render := func(name string, model map[string]any) string {
		t.Helper()
		var page strings.Builder
		model["Header"] = homeHeader{Name: "Example"}
		if err := setupCheckpoint.ExecuteTemplate(&page, name, model); err != nil {
			t.Fatal(err)
		}
		return page.String()
	}
	for _, tc := range []struct {
		dns       *homeDNSOperation
		id, label string
	}{
		{nil, "dns-secret", "domain key secret"},
		{&homeDNSOperation{Phase: "checking"}, "dns-secret", "domain key secret"},
		{&homeDNSOperation{Phase: "verified"}, "acme-dns-secret", "certificate validation key secret"},
	} {
		body := render("home-setup", map[string]any{"Home": homeIntent{Domain: "example.test"}, "Saved": true, "DNS": tc.dns})
		checkPasswordControl(t, body, tc.id, tc.label)
	}
	const oneTime = "one-time-fixture"
	body := render("home-owner", map[string]any{"Activation": oneTime, "Home": "Example"})
	active := regexp.MustCompile("(?s)<noscript>.*?</noscript>").ReplaceAllString(body, "")
	if strings.Count(active, oneTime) != 1 || !strings.Contains(active, `src="/password-visibility.js"`) ||
		!strings.Contains(active, `<input id="owner-activation" type="password" value="`+oneTime+`" readonly autocomplete="off">`) ||
		!strings.Contains(active, `type="button" hidden data-reveal="one-time activation password" aria-controls="owner-activation"`) ||
		!strings.Contains(body, "<noscript><details>") || !strings.Contains(active, "everyday owner password") {
		t.Fatal("expected one masked, non-submitting activation field and a script-free fallback")
	}
}
