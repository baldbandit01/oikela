package resident

import (
	"strings"
	"testing"
)

func TestClaimErrorReturnsFocusToCode(t *testing.T) {
	for _, test := range []struct {
		name, errorText string
		codeError       bool
	}{
		{name: "initial"},
		{name: "invalid code", errorText: "Check the <claim> code and try again.", codeError: true},
		{name: "unverified request", errorText: "Open the claim URL again."},
	} {
		t.Run(test.name, func(t *testing.T) {
			var page strings.Builder
			if err := claimPage.Execute(&page, map[string]any{"Host": "fixture", "Error": test.errorText, "CodeError": test.codeError}); err != nil {
				t.Fatal(err)
			}
			html := page.String()
			if test.errorText == "" {
				if strings.Contains(html, "autofocus") || strings.Contains(html, `aria-invalid="true"`) {
					t.Fatal("initial claim page must not announce an error or take focus")
				}
				return
			}
			if strings.Count(html, "autofocus") != 1 {
				t.Fatal("failed claim must have one error focus target")
			}
			if test.codeError {
				if !strings.Contains(html, `aria-describedby="claim-help claim-note claim-error" aria-invalid="true" autofocus`) ||
					!strings.Contains(html, `<p id="claim-error" class="dd-alert" role="alert">Check the &lt;claim&gt; code and try again.</p>`) {
					t.Fatal("invalid code must focus its field and announce escaped guidance")
				}
			} else if strings.Contains(html, `aria-invalid="true"`) || !strings.Contains(html, `<p id="claim-error" class="dd-alert" role="alert" tabindex="-1" autofocus>Open the claim URL again.</p>`) {
				t.Fatal("request error must focus its alert without marking the code invalid")
			}
		})
	}
}
