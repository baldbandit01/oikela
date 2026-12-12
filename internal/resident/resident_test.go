package resident

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func openFixture(t *testing.T, dir string) *Controller {
	t.Helper()
	c, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func act(t *testing.T, c *Controller, action, review string) {
	t.Helper()
	if op, err := c.Act(action, review); err != nil || op.Status != "succeeded" {
		t.Fatalf("%s: %+v %v", action, op, err)
	}
}

func TestDriftAndIndependentRestore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "original")
	c := openFixture(t, dir)
	defer c.Close()
	act(t, c, "create", "")
	if err := os.WriteFile(c.target(), []byte(contents("version 2")), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Act("restore", "version 1"); err == nil {
		t.Fatal("stale review accepted")
	}
	act(t, c, "restore", "version 2")
	if got := c.View().Observed; got != "version 1" {
		t.Fatal(got)
	}
	if err := os.WriteFile(c.target(), []byte(contents("version 2")), 0600); err != nil {
		t.Fatal(err)
	}
	act(t, c, "adopt", "version 2")
	config, err := c.Export()
	if err != nil {
		t.Fatal(err)
	}
	clean := openFixture(t, filepath.Join(t.TempDir(), "clean"))
	defer clean.Close()
	if _, err := clean.RestoreConfig(config); err != nil {
		t.Fatal(err)
	}
	if got := clean.View(); !got.State.Managed || got.Observed != "version 2" || len(got.State.Operations) != 1 {
		t.Fatalf("%+v", got)
	}
	if _, err := clean.RestoreConfig(config); err == nil {
		t.Fatal("restore overwrote populated target")
	}
	if err := os.WriteFile(c.target(), []byte("owner edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Act("restore", "different"); err == nil {
		t.Fatal("unknown configuration overwritten")
	}
	act(t, c, "detach", "")
	if b, err := os.ReadFile(c.target()); err != nil || string(b) != "owner edit" {
		t.Fatalf("%q %v", b, err)
	}
}

func TestRestartReconciliation(t *testing.T) {
	for _, exists := range []bool{false, true} {
		t.Run(map[bool]string{false: "absent", true: "present"}[exists], func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "restart")
			c := openFixture(t, dir)
			if exists {
				if err := os.WriteFile(c.target(), []byte(contents("version 1")), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := c.save(State{Schema: 1, Mode: "version 1", Operations: []Operation{{ID: "fixture", Action: "create", Status: "running"}}}); err != nil {
				t.Fatal(err)
			}
			if err := c.Close(); err != nil {
				t.Fatal(err)
			}
			c = openFixture(t, dir)
			defer c.Close()
			view := c.View()
			if view.State.Operations[0].Status != "interrupted" || view.State.Managed || view.CanRetry == exists {
				t.Fatalf("%+v", view)
			}
			if _, err := c.Act("create", ""); err == nil {
				t.Fatal("create bypassed review")
			}
			if exists {
				if _, err := c.Act("recover", ""); err == nil {
					t.Fatal("ambiguous workload overwritten")
				}
			} else {
				act(t, c, "recover", "")
			}
		})
	}
}

func TestLocalRecoveryAfterRestart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "restart")
	c := openFixture(t, dir)
	password, err := c.InitializeRecovery()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.InitializeRecovery(); err == nil {
		t.Fatal("credential replaced")
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	c = openFixture(t, dir)
	defer c.Close()
	verifier, err := c.recoveryVerifier()
	if err != nil || verifier == password {
		t.Fatal("recovery verifier unavailable or plaintext")
	}
	const host = "127.0.0.1:18794"
	h := Handler(c, host, verifier, "fixture-csrf", "", nil)
	request := func(method, path, user, origin, body string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
		r.SetBasicAuth(user, password)
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := request("GET", "/api/state", "household", "", ""); w.Code != http.StatusUnauthorized {
		t.Fatal(w.Code)
	}
	if w := request("GET", "/", "admin", "", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Create reference workload") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("POST", "/action", "admin", "http://"+host, "action=create"); w.Code != http.StatusForbidden {
		t.Fatal(w.Code)
	}
	if w := request("POST", "/action", "admin", "http://"+host, "action=create&csrf=fixture-csrf"); w.Code != http.StatusSeeOther {
		t.Fatal(w.Code)
	}
	if w := request("GET", "/api/state", "admin", "", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"managed":true`) {
		t.Fatal(w.Code, w.Body.String())
	}
}
