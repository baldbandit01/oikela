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
					!strings.Contains(html, `data-password-toggle="`+id+`"`) ||
					!strings.Contains(html, `aria-controls="`+id+`" aria-pressed="false"`) {
					t.Fatalf("missing hidden reveal control for %s", id)
				}
			}
			if strings.Contains(html, `value="fixture-secret"`) {
				t.Fatal("recovery password was rendered into the page")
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
const field = {type: "password", value: "fixture-secret"};
let click;
const toggle = {
  dataset: {passwordToggle: "recovery", passwordLabel: "independent recovery password"},
  hidden: true, textContent: "Show password", attributes: {},
  addEventListener: (name, fn) => { if (name === "click") click = fn; },
  setAttribute: (name, value) => { toggle.attributes[name] = value; },
};
const document = {
  activeElement: toggle,
  querySelectorAll: (selector) => selector === "button[data-password-toggle]" ? [toggle] : [],
  getElementById: (id) => id === "recovery" ? field : null,
  querySelector: () => null,
};
vm.runInNewContext(fs.readFileSync(0, "utf8"), {document});
assert.equal(toggle.hidden, false);
assert.equal(field.type, "password");
assert.equal(field.value, "fixture-secret");
click();
assert.equal(field.type, "text");
assert.equal(field.value, "fixture-secret");
assert.equal(toggle.attributes["aria-pressed"], "true");
assert.equal(toggle.attributes["aria-label"], "Hide independent recovery password");
assert.equal(document.activeElement, toggle);
click();
assert.equal(field.type, "password");
assert.equal(toggle.attributes["aria-pressed"], "false");
assert.equal(toggle.attributes["aria-label"], "Show independent recovery password");
assert.equal(document.activeElement, toggle);
`
	command := exec.Command(node, "-e", fixture)
	command.Stdin = bytes.NewReader(setupSecretsJS)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("password reveal behavior failed: %v: %s", err, output)
	}
}
