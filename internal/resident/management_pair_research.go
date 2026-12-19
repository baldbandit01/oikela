//go:build oikela_management_research

package resident

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const serverPairResearchFile = "server-pair-research.json"

type serverPairResearch struct {
	Digest, Origin, RecoveryDigest string
	Expires                        time.Time
}

// This proposed pairing ceremony requires the authenticated server service
// account's protected filesystem authority. There is no network endpoint that
// issues pairing grants, no reset of owner identity and no shared backdoor.
func issueServerPairResearch(dir, origin string) (string, error) {
	lock, err := claimLock(dir)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	c := &Controller{dir: dir}
	verifier, err := c.recoveryVerifier()
	if err != nil {
		return "", err
	}
	code, err := secret()
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(serverPairResearch{claimDigest(code), origin, claimDigest(verifier), time.Now().Add(15 * time.Minute)})
	if err != nil {
		return "", err
	}
	if err := atomicWrite(filepath.Join(dir, serverPairResearchFile), data); err != nil {
		return "", err
	}
	return code, nil
}

func RecoverBrowserResearch(dir string, input io.Reader, output io.Writer) error {
	var config managementResearchConfig
	if err := readPrivateJSON(dir, managementResearchFile, &config); err != nil {
		return err
	}
	if err := validateResearchManagementAccess(config); err != nil {
		return err
	}
	fmt.Fprint(output, "Issue a one-time code for the owner to use with their independent recovery password? [yes/no, default no]: ")
	answer, err := bufio.NewReader(input).ReadString('\n')
	if err != nil {
		return err
	}
	if strings.TrimSpace(strings.ToLower(answer)) != "yes" {
		return fmt.Errorf("no browser access was authorized")
	}
	c := &Controller{dir: dir}
	if _, err := c.recoveryVerifier(); errors.Is(err, os.ErrNotExist) {
		if len(config.InitialOwnerDigest) != 64 {
			return fmt.Errorf("independent owner setup proof is missing")
		}
		code, err := PrepareClaim(dir)
		if err != nil {
			return err
		}
		if code == "" {
			return fmt.Errorf("claim state changed, request a new handoff")
		}
		PrintManagementHandoffResearch(output, config.Origin+"/claim", code)
		fmt.Fprintln(output, "Use the setup recovery password you kept separately.")
		return nil
	}
	code, err := issueServerPairResearch(dir, config.Origin)
	if err != nil {
		return err
	}
	fmt.Fprintf(output, "Open %s/auth/server-pair on your phone. Enter this one-time code within 15 minutes: %s\n", config.Origin, code)
	fmt.Fprintln(output, "The owner must also enter their recovery password on the private website. Keep the code private; the original installation computer is not needed.")
	return nil
}

var serverPairPage = template.Must(template.New("pair").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Continue your home setup · Oikela</title><link rel="stylesheet" href="/brand/css/tokens.css"><link rel="stylesheet" href="/direction-d.css"></head>
<body class="direction-d">{{template "dd-home-header" .Header}}<main class="dd-main dd-setup"><section class="dd-panel">
<h1>Continue as the owner</h1><p>Enter the server code and the password you kept separately. During setup, use your setup recovery password. After setup, use your permanent recovery password.</p>
<form method="post" action="{{.Path}}"><input type="hidden" name="csrf" value="{{.CSRF}}">
<label for="server-code">One-time code</label><input id="server-code" name="code" autocomplete="off" autocapitalize="none" spellcheck="false" required>
<label for="owner-password">Recovery password</label><input type="password" id="owner-password" name="password" autocomplete="current-password" required>
<div class="dd-actions"><button class="dd-button">Continue securely</button></div></form></section></main></body></html>` + guidedHTML))

func (m *managementResearch) serveServerPair(w http.ResponseWriter, r *http.Request, established bool) {
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = serverPairPage.Execute(w, struct {
			Header     homeHeader
			CSRF, Path string
		}{homeHeader{Status: "preparing"}, m.csrf, r.URL.Path})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	if r.Method != http.MethodPost || r.Header.Get("Origin") != m.origin || r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), m.csrf) {
		http.Error(w, "Reload the secure page and try again", http.StatusForbidden)
		return
	}
	lock, err := claimLock(m.access.controller.dir)
	if err != nil {
		http.Error(w, "Server authorization unavailable", http.StatusServiceUnavailable)
		return
	}
	defer lock.Close()
	if r.URL.Path == "/claim" {
		m.claimWithOwnerProof(w, r)
		return
	}
	var pair serverPairResearch
	err = readPrivateJSON(m.access.controller.dir, serverPairResearchFile, &pair)
	verifier, verifyErr := m.access.controller.recoveryVerifier()
	code := r.PostForm.Get("code")
	if err != nil || verifyErr != nil || len(code) != 64 || !time.Now().Before(pair.Expires) || pair.Origin != m.origin || !equal(pair.RecoveryDigest, claimDigest(verifier)) || !equal(pair.Digest, claimDigest(code)) {
		http.Error(w, "This server authorization is invalid, expired or already used", http.StatusForbidden)
		return
	}
	if err := os.Remove(filepath.Join(m.access.controller.dir, serverPairResearchFile)); err != nil {
		http.Error(w, "Could not consume server authorization", http.StatusServiceUnavailable)
		return
	}
	// Consume even on a wrong password. A code permits one attempt.
	if !matchesRecoveryPassword(verifier, r.PostForm.Get("password")) {
		http.Error(w, "Owner proof failed. Request a new code.", http.StatusForbidden)
		return
	}
	method := "local recovery"
	if established {
		method = "server recovery"
	}
	if err := m.access.signIn(w, method); err != nil {
		http.Error(w, "Could not record server authorization", http.StatusServiceUnavailable)
		return
	}
	destination := "/setup/resume"
	if established {
		destination = "/home/protection"
	}
	http.Redirect(w, r, destination, http.StatusSeeOther)
}

// Caller holds claimLock. Model an independently provisioned random 256-bit
// owner secret. Never generate the only copy in a claim response that can
// disappear. This research fixture does not select its delivery channel.
func (m *managementResearch) claimWithOwnerProof(w http.ResponseWriter, r *http.Request) {
	c := m.access.controller
	var config managementResearchConfig
	var claim claimRecord
	code, password := r.PostForm.Get("code"), r.PostForm.Get("password")
	_, stateErr := c.recoveryVerifier()
	if !errors.Is(stateErr, os.ErrNotExist) || readPrivateJSON(c.dir, managementResearchFile, &config) != nil || config.Origin != m.origin ||
		readPrivateJSON(c.dir, claimFile, &claim) != nil || !time.Now().Before(claim.Expires) ||
		len(code) != 32 || !equal(claim.Digest, claimDigest(code)) || len(password) != 64 || !equal(config.InitialOwnerDigest, claimDigest(password)) {
		http.Error(w, "Check your claim code and independent setup password.", http.StatusForbidden)
		return
	}
	if err := atomicWrite(filepath.Join(c.dir, "recovery.sha256"), []byte(config.InitialOwnerDigest)); err != nil {
		http.Error(w, "Check the claim state before retrying.", http.StatusServiceUnavailable)
		return
	}
	_ = os.Remove(filepath.Join(c.dir, claimFile))
	// Keep the temporary verifier out of future endpoint archives.
	config.InitialOwnerDigest = ""
	data, err := json.Marshal(config)
	if err != nil || atomicWrite(filepath.Join(c.dir, managementResearchFile), data) != nil {
		http.Error(w, "Claim saved. Reconnect with your recovery password and check the server settings.", http.StatusServiceUnavailable)
		return
	}
	if err := m.access.signIn(w, "local recovery"); err != nil {
		http.Error(w, "Claim saved. Reconnect with your recovery password.", http.StatusServiceUnavailable)
		return
	}
	http.Redirect(w, r, "/setup", http.StatusSeeOther)
}
