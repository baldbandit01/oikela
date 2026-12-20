package resident

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
	"oikela/internal/household"
)

func TestCoreRecoveryIndependentConfirmation(t *testing.T) {
	p, a, link := completedPhotosFixture(t, "example.test", household.Clients{Owner: "123", ControllerID: "client"})
	op := &homePreparation{Status: "waiting", Phase: "recovery", AccessVerifiedAt: time.Now(), Plan: homePreparationPlan{CoreOnly: true, WorkloadDigest: "fixture", Home: homeIntent{Name: "Home", Domain: "example.test"}}}
	p.state.HomePreparation = op
	setup, err := a.controller.recoveryVerifier()
	if err != nil {
		t.Fatal(err)
	}
	const choose = "/setup/recovery"
	const check = "/setup/recovery-check"
	const pass = "separate fixture recovery password"
	const changed = "a corrected fixture recovery password"
	host := p.listenerHost
	origin := "http://" + host
	var session *http.Cookie
	var h http.Handler
	signIn := func() {
		a = newIdentityAccess(a.controller)
		w := httptest.NewRecorder()
		if err := a.signInAs(w, "OIDC", link); err != nil {
			t.Fatal(err)
		}
		session = w.Result().Cookies()[0]
		h = handlerWithIdentity(a.controller, p, a, host, "", "fixture", "", nil)
	}
	send := func(path string, form url.Values, owner bool, status int) *httptest.ResponseRecorder {
		t.Helper()
		method := "GET"
		if form != nil {
			method = "POST"
			form.Set("csrf", "fixture")
		}
		req := httptest.NewRequest(method, origin+path, strings.NewReader(form.Encode()))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if owner {
			req.AddCookie(session)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s got %d, want %d", method, path, w.Code, status)
		}
		for _, s := range []string{pass, changed, setup} {
			if strings.Contains(w.Body.String(), s) {
				t.Fatal("credential reflected")
			}
		}
		return w
	}
	pending := func() pendingHomeRecovery {
		t.Helper()
		var data pendingHomeRecovery
		if err := readPrivateJSON(p.dir, pendingHomeRecoveryFile, &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	signIn()
	send(choose, url.Values{"password": {pass}}, false, 401)
	page := send(choose, nil, true, 200).Body.String()
	if strings.Count(page, `type="password"`) != 1 || !strings.Contains(page, `aria-controls="recovery-password"`) || !strings.Contains(page, "saved copy") {
		t.Fatal("unexpected recovery form")
	}
	op.Plan.CoreOnly = false
	if old := send(choose, nil, true, 200); !strings.Contains(old.Body.String(), `name="confirm"`) {
		t.Fatal("older setup path lost its separate confirmation")
	}
	send(choose, url.Values{"password": {pass}}, true, 400)
	op.Plan.CoreOnly = true
	send(choose, url.Values{"password": {"short"}}, true, 400)
	send(choose, url.Values{"password": {pass}, "confirm": {"different"}}, true, 400)
	if pending().Verifier != "" {
		t.Fatal("invalid password saved")
	}
	if send(choose, url.Values{"password": {pass}}, true, 303).Header().Get("Location") != check {
		t.Fatal("missing independent check")
	}
	data, err := os.ReadFile(filepath.Join(p.dir, pendingHomeRecoveryFile))
	if err != nil || strings.Contains(string(data), pass) || !pending().ConfirmedAt.IsZero() {
		t.Fatal("pending record contains plaintext or premature confirmation")
	}
	signIn()
	if send("/setup/prepare", nil, true, 303).Header().Get("Location") != check {
		t.Fatal("interrupted check restarted password choice")
	}
	op.Plan.WorkloadDigest = "different"
	if send("/setup/prepare", nil, true, 303).Header().Get("Location") != choose {
		t.Fatal("foreign recovery challenge reused")
	}
	send(check, url.Values{"password": {pass}}, false, 400)
	op.Plan.WorkloadDigest = "fixture"
	mismatch := send(check, url.Values{"password": {pass + "!"}}, false, 400)
	if !strings.Contains(mismatch.Body.String(), "Change recovery password") || !pending().ConfirmedAt.IsZero() {
		t.Fatal("wrong password did not offer correction")
	}
	send(choose, url.Values{"password": {changed}}, true, 303)
	send(check, url.Values{"password": {pass}}, false, 400)
	if !pending().ConfirmedAt.IsZero() {
		t.Fatal("replaced password accepted")
	}
	// No destination in this fixture. Independent proof succeeds, backup cannot start.
	failed := send(check, url.Values{"password": {changed}}, false, 400)
	if pending().ConfirmedAt.IsZero() || !strings.Contains(failed.Body.String(), "couldn’t start") || strings.Contains(failed.Body.String(), "is restoring a copy") {
		t.Fatal("incorrect outcome on unavailable backup")
	}
	if err := p.retireSetupRecovery(a, pending(), op); err == nil {
		t.Fatal("retired setup before backup")
	}
	if current, err := a.controller.recoveryVerifier(); err != nil || current != setup {
		t.Fatal("temporary setup access changed early")
	}
	// Supply a synthetic verified receipt to exercise the retirement guard.
	op.Receipt = backup.Receipt{SnapshotID: "fixture", SHA256: "digest"}
	op.BackupVerifiedAt = time.Now()
	if err := p.retireSetupRecovery(a, pending(), op); err != nil {
		t.Fatal(err)
	}
	if current, err := a.controller.recoveryVerifier(); err != nil || !matchesRecoveryPassword(current, changed) || current == setup {
		t.Fatal("corrected recovery did not become active")
	}
}
