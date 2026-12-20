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
if [[ $action == "action='status'" ]]; then echo "` + server + ` $FIXTURE_STATE"; fi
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
		post(nil, origin, "csrf", "confirm-offline", server, ""),
		post(owner, origin, "csrf", "confirm-offline", server, stop),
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
	t.Setenv("FIXTURE_STATE", "none offline")
	p.state.HomeProtection = &householdProtection{Status: "interrupted", Receipt: p.state.HomePreparation.Receipt, VerifiedAt: friday}
	before := *p.state.HomeProtection
	page := func() string {
		r := httptest.NewRequest("GET", origin+"/home/protection", nil)
		r.AddCookie(owner)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatal(w.Code)
		}
		return w.Body.String()
	}
	if body := page(); !strings.Contains(body, "Photos is off.") || !strings.Contains(body, `value="confirm-offline">Confirm stop<`) ||
		strings.Contains(body, `value="start"`) || strings.Contains(body, "Photos access is unconfirmed") ||
		!strings.Contains(body, "previous receipt is still selected") || *p.state.HomeProtection != before {
		t.Fatal("offline recovery must preserve the receipt and require an explicit stop")
	}
	t.Setenv("FIXTURE_STATE", "none busy")
	if body := page(); !strings.Contains(body, ">Stop Photos<") || strings.Contains(body, ">Confirm stop<") {
		t.Fatal("a paused capture must still allow a deliberate stop")
	}
	t.Setenv("FIXTURE_STATE", stop+" offline")
	if body := page(); !strings.Contains(body, "Could not confirm the Photos controls") || strings.Contains(body, ">Confirm stop<") {
		t.Fatal("contradictory control state offered a change")
	}
	t.Setenv("FIXTURE_STATE", stop+" stopped")
	if code := post(owner, origin, "csrf", "confirm-offline", server, ""); code != 303 {
		t.Fatal(code)
	}
	if body := page(); !strings.Contains(body, ">Start Photos<") || !strings.Contains(body, stop) || !strings.Contains(body, "open a photo") {
		t.Fatal("confirmed stop is missing owner restart guidance")
	}
	if code := post(owner, origin, "csrf", "start", server, stop); code != 303 {
		t.Fatal(code)
	}
	if code := post(owner, origin, "csrf", "stop", server, ""); code != 303 {
		t.Fatal(code)
	}
	// A fresh combined receipt must remain available even if Photos later
	// goes offline. A form to run another combined backup would fail.
	now := time.Now().UTC()
	p.running = false
	p.state.HomePhotos.Phase = "complete"
	receipt := p.state.HomePreparation.Receipt
	receipt.SnapshotID = "combined"
	p.state.HomePhotos.Receipt = receipt
	p.state.HomeProtection = verifiedProtection(receipt, captureWindow{now.Add(-time.Minute), now}, now)
	before = *p.state.HomeProtection
	for _, tc := range []struct {
		control string
		ready   bool
	}{
		{"none available", true}, {"none restart-changed", false}, {"none restart-unknown", false}, {"none offline", false}, {"none busy", false},
		{stop + " pending", false}, {stop + " stopped", false}, {"none available", true},
	} {
		t.Setenv("FIXTURE_STATE", tc.control)
		body := page()
		if strings.HasPrefix(tc.control, "none restart-") {
			if !strings.Contains(body, "Photos is running") || !strings.Contains(body, "restart setting") || !strings.Contains(body, ">Stop Photos<") || strings.Contains(body, ">Start Photos<") || strings.Contains(body, ">Confirm stop<") {
				t.Error("changed restart setting lost owner guidance or controls")
			}
		}
		if strings.Contains(body, "Backup current") != tc.ready ||
			strings.Contains(body, "Back up now") != tc.ready ||
			!strings.Contains(body, "Download recovery receipt") ||
			!strings.Contains(body, "It also includes Photos.") ||
			*p.state.HomeProtection != before {
			t.Errorf("service state %q misrepresented the saved copy or available actions", tc.control)
		}
	}
	if err := atomicWrite(filepath.Join(c.dir, oidcSettingsFile), []byte(`{"Issuer":"https://auth.home.test","Subject":"other","ClientID":"resident"}`)); err != nil {
		t.Fatal(err)
	}
	if code := post(owner, origin, "csrf", "stop", server, ""); code != 401 {
		t.Fatal(code)
	}
	got, err := os.ReadFile(log)
	if err != nil || string(got) != "action='status'\naction='status'\naction='status'\naction='confirm-offline'\naction='status'\naction='start'\naction='stop'\n"+strings.Repeat("action='status'\n", 8) {
		t.Fatal(string(got), err)
	}
}
