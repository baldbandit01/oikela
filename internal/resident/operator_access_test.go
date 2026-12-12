package resident

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oikela/internal/proxmox"
)

func testOperatorKey(value byte) string {
	wire := []byte("\x00\x00\x00\x0bssh-ed25519\x00\x00\x00\x20")
	return "ssh-ed25519 " + base64.StdEncoding.EncodeToString(append(wire, bytes.Repeat([]byte{value}, 32)...))
}

func TestControllerOwnerKeyUpdateKeepsEnrollmentAndUnmanagedKeys(t *testing.T) {
	home := t.TempDir()
	dir, err := privateSSHDir(home, true)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "authorized_keys")
	before := testOperatorKey(1) + " enrollment\n"
	if err := os.WriteFile(file, []byte(before), 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeControllerOwnerKey(home, testOperatorKey(2)); err != nil {
		t.Fatal(err)
	}
	unmanaged := testOperatorKey(4) + " another-operator\n"
	out, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := out.WriteString(unmanaged); err != nil {
		out.Close()
		t.Fatal(err)
	}
	out.Close()
	if err := writeControllerOwnerKey(home, testOperatorKey(3)+" owner"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), before) || !strings.HasSuffix(string(data), unmanaged) ||
		strings.Contains(string(data), testOperatorKey(2)) || !strings.Contains(string(data), testOperatorKey(3)) ||
		strings.Count(string(data), ownerKeyBegin) != 1 {
		t.Fatal("unexpected change to authorized keys")
	}
	if err := writeControllerOwnerKey(home, testOperatorKey(3)+"\n"+testOperatorKey(5)); err == nil {
		t.Fatal("accepted a multi-line public key")
	}
}

func TestWorkloadOperatorDefaultsArePersistedAndPrefilled(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "controller")
	c := openFixture(t, dir)
	defer c.Close()
	const host = "127.0.0.1:18794"
	form := url.Values{"csrf": {"fixture"}, "action": {"operator-defaults"},
		"operator": {"example-operator"}, "public_key": {testOperatorKey(1)}}
	post := func(authorized bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://"+host+"/auth/ssh", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", "http://"+host)
		w := httptest.NewRecorder()
		c.operatorAccess(w, r, host, "fixture", true, authorized)
		return w
	}
	if got := post(false); got.Code != 403 {
		t.Fatal("accepted operator defaults without a browser session")
	}
	form.Set("operator", "root")
	if got := post(true); got.Code != 400 {
		t.Fatal("accepted root as the workload operator")
	}
	form.Set("operator", "example-operator")
	if got := post(true); got.Code != 303 {
		t.Fatalf("could not save operator defaults: %s", got.Body.String())
	}
	var saved operatorDefaults
	raw, err := os.ReadFile(filepath.Join(dir, operatorDefaultsFile))
	if err != nil || json.Unmarshal(raw, &saved) != nil || saved.Username != "example-operator" {
		t.Fatal("operator defaults were not saved")
	}
	p := &providerControl{dir: dir, credentials: &providerCredentials{Target: proxmox.EnrollmentTarget{Node: "pve"}}}
	view := p.view("", nil)
	if view.Defaults.Get("operator") != saved.Username || view.Defaults.Get("public_key") != saved.PublicKey {
		t.Fatal("workload form did not receive saved defaults")
	}
}
