package resident

import (
	"bytes"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"

	"oikela/internal/backup"
	"oikela/internal/proxmox"
)

func TestStoragePageOffersHiddenBackupPasswordControls(t *testing.T) {
	page := homeStoragePage{Home: &homeIntent{Access: "private"}, Storage: proxmox.NodeStorage{ID: "disks", Available: 32 << 30}, CSRF: "fixture-csrf"}
	page.Mounts = mountChoices([]backup.MountedDestination{{}})
	var output bytes.Buffer
	if err := setupCheckpoint.ExecuteTemplate(&output, "home-storage", page); err != nil {
		t.Fatal(err)
	}
	html := output.String()
	if !strings.Contains(html, `<script src="/setup-secrets.js" defer></script>`) {
		t.Fatal("storage page did not load its password controls")
	}
	for _, id := range []string{"mount-backup-password", "confirm-mount-backup-password", "backup-account-password"} {
		if !strings.Contains(html, `id="`+id+`"`) ||
			!strings.Contains(html, `type="button" class="password-reveal" data-password-toggle="`+id+`"`) ||
			!strings.Contains(html, `aria-controls="`+id+`" aria-describedby="`+id+`-visibility"`) ||
			!strings.Contains(html, `id="`+id+`-visibility" class="password-visibility" role="status">Password hidden.`) {
			t.Fatalf("missing hidden reveal control for %s", id)
		}
	}
	if got := strings.Count(html, `data-password-toggle=`); got != 3 {
		t.Fatalf("got %d backup password controls, want three", got)
	}
}

func TestConnectOffersSeparateHiddenCredentialControls(t *testing.T) {
	for _, guided := range []bool{true, false} {
		var output bytes.Buffer
		if err := providerPage.Execute(&output, map[string]any{
			"Provider": providerView{}, "Guided": guided, "CSRF": "fixture-csrf", "Nav": adminNav{},
		}); err != nil {
			t.Fatal(err)
		}
		html := output.String()
		if !strings.Contains(html, `<script src="/setup-secrets.js" defer></script>`) || strings.Count(html, `data-password-toggle=`) != 4 {
			t.Fatal("Connect must load four independent password controls")
		}
		for _, secret := range []struct{ id, label, noun, nounAttribute string }{
			{"connect-admin-password", "Proxmox administrator", "password", ""},
			{"connect-admin-token", "temporary administrator access", "token", ` data-password-noun="token"`},
			{"connect-audit-token", "read-only access", "token", ` data-password-noun="token"`},
			{"connect-workload-token", "workload access", "token", ` data-password-noun="token"`},
		} {
			button := `type="button" class="password-reveal" data-password-toggle="` + secret.id + `" data-password-label="` + secret.label + `"` + secret.nounAttribute + ` aria-controls="` + secret.id + `" aria-describedby="` + secret.id + `-visibility" aria-label="Show ` + secret.noun + ` for ` + secret.label + `" hidden>Show ` + secret.noun + `</button>`
			statusNoun := strings.ToUpper(secret.noun[:1]) + secret.noun[1:]
			if !strings.Contains(html, `id="`+secret.id+`" type="password"`) ||
				!strings.Contains(html, button) ||
				!strings.Contains(html, `id="`+secret.id+`-visibility" class="password-visibility" role="status">`+statusNoun+` hidden.`) {
				t.Fatalf("Connect secret %s has incorrect hidden reveal wording or wiring", secret.id)
			}
		}
	}
}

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
const listeners = () => ({handlers: {}, addEventListener(name, fn) {
  (this.handlers[name] ||= []).push(fn);
}, dispatch(name) {
  for (const fn of this.handlers[name] || []) fn();
}});
const firstForm = listeners();
const secondForm = listeners();
const fields = {
  first: {type: "password", value: "first fixture secret", form: firstForm},
  second: {type: "password", value: "second fixture secret", form: firstForm},
  third: {type: "password", value: "third fixture secret", form: secondForm},
  token: {type: "password", value: "token fixture secret", form: firstForm},
};
const statuses = {
  "first-visibility": {textContent: "Password hidden."},
  "second-visibility": {textContent: "Password hidden."},
  "third-visibility": {textContent: "Password hidden."},
  "token-visibility": {textContent: "Token hidden."},
};
const methods = [listeners(), listeners()];
const toggles = ["first", "second", "third", "token"].map(id => {
  const toggle = {
    dataset: {passwordToggle: id, passwordLabel: id === "token" ? "workload access" : id + " recovery", passwordNoun: id === "token" ? "token" : undefined},
    hidden: true, textContent: "Show password", attributes: {}, handlers: {},
    addEventListener: (name, fn) => { toggle.handlers[name] = fn; },
    setAttribute: (name, value) => { toggle.attributes[name] = value; },
  };
  return toggle;
});
const document = {
  ...listeners(), hidden: false,
  activeElement: toggles[0],
  querySelectorAll: (selector) => selector === "button[data-password-toggle]" ? toggles : selector === 'input[name="method"]' ? methods : [],
  getElementById: (id) => fields[id] || statuses[id] || null,
  querySelector: () => null,
};
const window = listeners();
vm.runInNewContext(fs.readFileSync(0, "utf8"), {document, window});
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
assert.equal(toggles[0].attributes["aria-pressed"], undefined);
assert.equal(toggles[1].attributes["aria-pressed"], undefined);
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
assert.equal(fields.third.value, "third fixture secret");
document.activeElement = toggles[3];
press("Space");
assert.equal(fields.token.type, "text");
assert.equal(fields.first.type, "text", "token reveal does not hide the independent password");
assert.equal(toggles[3].textContent, "Hide token");
assert.equal(toggles[3].attributes["aria-label"], "Hide token for workload access");
assert.equal(statuses["token-visibility"].textContent, "Token visible.");
assert.equal(fields.token.value, "token fixture secret", "token retained while revealed");
press("Space");
assert.equal(fields.token.type, "password");
assert.equal(statuses["token-visibility"].textContent, "Token hidden.");
assert.equal(fields.token.value, "token fixture secret", "token retained after hiding");
toggles[3].handlers.click();
firstForm.dispatch("invalid");
assert.equal(fields.token.type, "text", "invalid submission keeps the entered token available to correct");
assert.equal(fields.token.value, "token fixture secret", "invalid submission retains the token");
methods[1].dispatch("change");
assert.equal(fields.token.type, "password", "switching authorization methods masks the token");
assert.equal(fields.first.type, "password", "switching authorization methods masks the password");
assert.equal(fields.token.value, "token fixture secret", "method switch retains the token");
document.activeElement = toggles[1];
for (const event of ["submit", "reset"]) {
  if (fields.first.type === "password") toggles[0].handlers.click();
  assert.equal(fields.first.type, "text", event + " before dispatch");
  firstForm.dispatch(event);
  assert.equal(fields.first.type, "password", event);
  assert.equal(toggles[0].attributes["aria-pressed"], undefined, event);
}
toggles[0].handlers.click();
toggles[1].handlers.click();
toggles[2].handlers.click();
toggles[3].handlers.click();
assert.ok(Object.values(fields).every(field => field.type === "text"), "all four visible before drive submit");
firstForm.dispatch("submit");
assert.equal(fields.first.type, "password", "drive password masked on submit");
assert.equal(fields.second.type, "password", "drive confirmation masked on submit");
assert.equal(fields.token.type, "password", "token masked on submit");
assert.equal(fields.token.value, "token fixture secret", "token retained after submit");
assert.equal(fields.third.type, "text", "drive submit must not mask account password");
secondForm.dispatch("submit");
assert.equal(fields.third.type, "password", "account password masked on submit");
for (const event of ["pagehide", "pageshow"]) {
  toggles[0].handlers.click();
  window.dispatch(event);
  assert.equal(fields.first.type, "password", event);
}
toggles[0].handlers.click();
document.hidden = true;
document.dispatch("visibilitychange");
assert.equal(fields.first.type, "password");
assert.equal(fields.first.value, "first fixture secret");
assert.equal(document.activeElement, toggles[1]);
`
	command := exec.Command(node, "-e", fixture)
	command.Stdin = bytes.NewReader(setupSecretsJS)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("password reveal behavior failed: %v: %s", err, output)
	}
	withoutSubmit := bytes.Replace(setupSecretsJS, []byte(`field.form.addEventListener("submit", hide);`), nil, 1)
	if bytes.Equal(withoutSubmit, setupSecretsJS) {
		t.Fatal("submit handler was not found for behavior check")
	}
	command = exec.Command(node, "-e", fixture)
	command.Stdin = bytes.NewReader(withoutSubmit)
	if output, err := command.CombinedOutput(); err == nil || !bytes.Contains(output, []byte("submit")) {
		t.Fatalf("removing submit handler did not fail the behavior check: %v: %s", err, output)
	}
}
