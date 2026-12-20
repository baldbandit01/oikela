package resident

import (
	"strings"
	"testing"
)

// Check full-page responses without a browser. Native focus behavior and
// screen reader announcements still need device testing.
func TestSetupErrorFocus(t *testing.T) {
	for _, name := range []string{"claim", "claimed", "home-setup", "home-storage", "core-owner", "home-recovery", "recovery-trial", "home-photos"} {
		t.Run(name, func(t *testing.T) {
			for _, message := range []string{"", "Check <this> entry"} {
				model := map[string]any{"Header": homeHeader{Name: "Fixture", Status: "preparing"}, "Error": message, "Home": homeIntent{Access: "private"}, "CoreOnly": true, "New": true, "Trial": name == "recovery-trial"}
				var out strings.Builder
				var err error
				switch name {
				case "claim", "claimed":
					if name == "claimed" {
						model["Password"] = "temporary"
					}
					err = claimPage.Execute(&out, model)
				case "home-storage":
					err = setupCheckpoint.ExecuteTemplate(&out, name, homeStoragePage{Home: &homeIntent{Access: "private"}, Error: message})
				default:
					templateName := name
					if name == "recovery-trial" {
						templateName = "home-recovery"
					}
					err = setupCheckpoint.ExecuteTemplate(&out, templateName, model)
				}
				if err != nil {
					t.Fatal(err)
				}
				html := out.String()
				if message == "" {
					if strings.Contains(html, "autofocus") {
						t.Fatal("initial page stole focus")
					}
					continue
				}
				if strings.Count(html, "autofocus") != 1 || !strings.Contains(html, "Check &lt;this&gt; entry") {
					t.Fatal("missing unique error target")
				}
				if name == "claim" {
					if !strings.Contains(html, `aria-describedby="claim-help claim-note claim-error" aria-invalid="true" autofocus`) {
						t.Fatal("claim code lost error context")
					}
				} else if !strings.Contains(html, `role="alert" tabindex="-1" autofocus>Check &lt;this&gt; entry`) {
					t.Fatal("error target must stay outside normal tab order")
				}
			}
		})
	}
}
