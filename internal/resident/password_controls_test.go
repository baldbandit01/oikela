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
