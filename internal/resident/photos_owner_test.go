package resident

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oikela/internal/proxmox"
)

func TestPhotoOwnerControl(t *testing.T) {
	p, access := syntheticHome(t, true)
	c := access.controller
	for name, record := range map[string]string{
		householdIdentityFile: `{"Domain":"home.test","Clients":{"Owner":"123","ControllerID":"resident"}}`,
		oidcSettingsFile:      `{"Issuer":"https://auth.home.test","Subject":"123","ClientID":"resident"}`,
	} {
		if err := atomicWrite(filepath.Join(c.dir, name), []byte(record)); err != nil {
			t.Fatal(err)
		}
	}
	plan := proxmox.WorkloadPlan{
		Origin: "https://fixture.invalid", Node: "lab", Kind: "qemu", ImageURL: "https://cdimage.debian.org/images/cloud/trixie/20261123-2671/debian-13-genericcloud-amd64-20261123-2671.qcow2",
		ImageChecksum: strings.Repeat("a", 128), ImageStorage: "local", Address: "192.0.2.12/24", Gateway: "192.0.2.1", Operator: "owner",
		PublicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGwSK8Ep7hkVpuDYvfzw0D7p0YWVm+cEO35wC/kv1bBm",
		Boot:      true, VMID: 9913, Name: "oikela-test", Storage: "local-zfs", Zone: "srzone", Bridge: "srdev", OperationID: strings.Repeat("a", 24)}
	review, err := plan.Review()
	if err != nil {
		t.Fatal(err)
	}
	p.state.Job = &providerJob{Status: "ready", HostKey: plan.PublicKey, Review: review}
	p.state.HomePreparation.Plan.WorkloadDigest = review.Digest
	p.credentials = &providerCredentials{GuestKey: []byte("fixture")}
	p.running = true // a paused capture must not block the owner
	server, stop := strings.Repeat("b", 64), strings.Repeat("c", 32)
	dir := t.TempDir()
	log := filepath.Join(dir, "invoked")
	t.Setenv("PATH", dir)
	t.Setenv("FIXTURE_LOG", log)
	script := `#!/bin/bash
read -r workload
read -r action
printf '%s\n' "$action" >>"$FIXTURE_LOG"
if [[ $action == "action='status'" ]]; then echo "` + server + " " + stop + ` stopped"; fi
/bin/cat >/dev/null
`
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	const host = "127.0.0.1:18794"
	const origin = "http://" + host
	handler := handlerWithIdentity(c, p, access, host, "", "csrf", "", nil)
	login := func(method string) *http.Cookie {
		w := httptest.NewRecorder()
		link, err := access.record()
		if err != nil {
			t.Fatal(err)
		}
		if err := access.signInAs(w, method, link); err != nil {
			t.Fatal(err)
		}
		return w.Result().Cookies()[0]
	}
	owner := login("OIDC")
	post := func(cookie *http.Cookie, from, csrf, action, target, token string) int {
		values := url.Values{"action": {action}, "csrf": {csrf}, "server": {target}, "stop": {token}}
		r := httptest.NewRequest("POST", origin+"/home/photos/service", strings.NewReader(values.Encode()))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		r.Header.Set("Origin", from)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w.Code
	}
	for _, code := range []int{
		post(nil, origin, "csrf", "stop", server, ""),
		post(login("local recovery"), origin, "csrf", "stop", server, ""),
		post(owner, "http://foreign.test", "csrf", "stop", server, ""),
		post(owner, origin, "wrong", "stop", server, ""),
		post(owner, origin, "csrf", "stop", "bad", ""),
		post(owner, origin, "csrf", "start", server, ""),
	} {
		if code < 400 {
			t.Fatal("invalid request accepted", code)
		}
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Fatal("unexpected guest command")
	}
	if code := post(owner, origin, "csrf", "stop", server, ""); code != 303 {
		t.Fatal(code)
	}
	r := httptest.NewRequest("GET", origin+"/home/protection", nil)
	r.AddCookie(owner)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), "Start Photos") || !strings.Contains(w.Body.String(), stop) {
		t.Fatal(w.Body.String())
	}
	if code := post(owner, origin, "csrf", "start", server, stop); code != 303 {
		t.Fatal(code)
	}
	if err := atomicWrite(filepath.Join(c.dir, oidcSettingsFile), []byte(`{"Issuer":"https://auth.home.test","Subject":"other","ClientID":"resident"}`)); err != nil {
		t.Fatal(err)
	}
	if code := post(owner, origin, "csrf", "stop", server, ""); code != 401 {
		t.Fatal(code)
	}
	got, err := os.ReadFile(log)
	if err != nil || string(got) != "action='stop'\naction='status'\naction='start'\n" {
		t.Fatal(string(got), err)
	}
}
