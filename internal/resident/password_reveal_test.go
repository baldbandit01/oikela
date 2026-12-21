package resident

import (
	"bytes"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
)

func TestRecoveryPagesOfferSeparateHiddenRevealControls(t *testing.T) {
	for _, page := range []struct {
		name, mode string
		trial      bool
		fields     []string
	}{
		{"setup", "guided", false, []string{"independent-recovery-password", "confirm-recovery-password"}},
		{"verify", "guided", true, []string{"independent-recovery-password"}},
		{"temporary-setup-resume", "local", false, nil},
		{"sign-in", "local-recovery", false, []string{"resume-password"}},
		{"change", "password", false, []string{"current-recovery-password", "new-recovery-password", "confirm-new-recovery-password"}},
	} {
		t.Run(page.name, func(t *testing.T) {
			var output bytes.Buffer
			if page.mode == "guided" {
				err := setupCheckpoint.ExecuteTemplate(&output, "home-recovery", struct {
					Header           homeHeader
					CSRF, Error      string
					Trial, Confirmed bool
				}{Trial: page.trial, CSRF: "fixture-csrf"})
				if err != nil {
					t.Fatal(err)
				}
			} else {
				rec := httptest.NewRecorder()
				renderIdentity(rec, page.mode, "fixture-csrf", "127.0.0.1:18794", "")
				output.Write(rec.Body.Bytes())
			}
			html := output.String()
			if !strings.Contains(html, `<script src="/setup-secrets.js" defer></script>`) {
				t.Fatal("recovery page did not load its password controls")
			}
			if strings.Count(html, `data-password-toggle=`) != len(page.fields) {
				t.Fatal("unexpected number of recovery password controls")
			}
			for _, id := range page.fields {
				if !strings.Contains(html, `id="`+id+`"`) ||
					!strings.Contains(html, `type="button" class="password-reveal" data-password-toggle="`+id+`"`) ||
					!strings.Contains(html, `aria-controls="`+id+`" aria-describedby="`+id+`-visibility"`) ||
					!strings.Contains(html, `id="`+id+`-visibility" class="password-visibility" role="status">Password hidden.`) {
					t.Fatalf("missing hidden reveal control for %s", id)
				}
			}
			if page.name == "temporary-setup-resume" && strings.Contains(html, `data-password-toggle=`) {
				t.Fatal("temporary setup resume received an independent recovery control")
			}
		})
	}
}

func TestRecoveryPasswordRevealKeepsValueAndFocus(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is unavailable for the synthetic client-side behavior check")
	}
	const fixture = `
const assert = require("node:assert/strict");
const vm = require("node:vm");
const fs = require("node:fs");
const fields = {
  first: {type: "password", value: "first fixture secret"},
  second: {type: "password", value: "second fixture secret"},
};
const statuses = {
  "first-visibility": {textContent: "Password hidden."},
  "second-visibility": {textContent: "Password hidden."},
};
const toggles = ["first", "second"].map(id => {
  const toggle = {
    dataset: {passwordToggle: id, passwordLabel: id + " recovery"},
    hidden: true, textContent: "Show password", attributes: {}, handlers: {},
    addEventListener: (name, fn) => { toggle.handlers[name] = fn; },
    setAttribute: (name, value) => { toggle.attributes[name] = value; },
  };
  return toggle;
});
const document = {
  activeElement: toggles[0],
  querySelectorAll: (selector) => selector === "button[data-password-toggle]" ? toggles : [],
  getElementById: (id) => fields[id] || statuses[id] || null,
  querySelector: () => null,
};
vm.runInNewContext(fs.readFileSync(0, "utf8"), {document});
const press = key => {
  if (key === "Tab") document.activeElement = toggles[1];
  if (key === "Space" || key === "Enter") document.activeElement.handlers.click();
};
assert.ok(toggles.every(toggle => !toggle.hidden));
assert.ok(Object.values(fields).every(field => field.type === "password"));
press("Space");
assert.equal(document.activeElement, toggles[0]);
assert.equal(fields.first.type, "text");
assert.equal(fields.second.type, "password");
assert.equal(toggles[0].attributes["aria-label"], "Hide password for first recovery");
assert.equal(statuses["first-visibility"].textContent, "Password visible.");
press("Tab");
assert.equal(document.activeElement, toggles[1]);
press("Enter");
assert.equal(document.activeElement, toggles[1]);
assert.equal(fields.first.type, "text");
assert.equal(fields.second.type, "text");
assert.equal(statuses["second-visibility"].textContent, "Password visible.");
press("Space");
assert.equal(fields.second.type, "password");
assert.equal(statuses["second-visibility"].textContent, "Password hidden.");
assert.equal(toggles[1].attributes["aria-label"], "Show password for second recovery");
assert.equal(fields.first.value, "first fixture secret");
assert.equal(fields.second.value, "second fixture secret");
`
	command := exec.Command(node, "-e", fixture)
	command.Stdin = bytes.NewReader(setupSecretsJS)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("password reveal behavior failed: %v: %s", err, output)
	}
}
