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
	fmt.Fprint(output, "Authorize a new browser to administer this home using your signed-in server account? [yes/no, default no]: ")
	answer, err := bufio.NewReader(input).ReadString('\n')
	if err != nil {
		return err
	}
	if strings.TrimSpace(strings.ToLower(answer)) != "yes" {
		return fmt.Errorf("no browser access was authorized")
	}
	c := &Controller{dir: dir}
	if _, err := c.recoveryVerifier(); errors.Is(err, os.ErrNotExist) {
		code, err := PrepareClaim(dir)
		if err != nil {
			return err
		}
		PrintManagementHandoffResearch(output, config.Origin+"/claim", code)
		return nil
	}
	code, err := issueServerPairResearch(dir, config.Origin)
	if err != nil {
		return err
	}
	fmt.Fprintf(output, "Open %s/auth/server-pair on your phone. Enter this one-time code within 15 minutes: %s\n", config.Origin, code)
	fmt.Fprintln(output, "This authorizes the existing administrator account. Keep the code private; the original installation computer is not needed.")
	return nil
}

var serverPairPage = template.Must(template.New("pair").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Continue your home setup · Oikela</title><link rel="stylesheet" href="/brand/css/tokens.css"><link rel="stylesheet" href="/direction-d.css"></head>
<body class="direction-d">{{template "dd-home-header" .Header}}<main class="dd-main dd-setup"><section class="dd-panel">
<h1>Continue with server authorization</h1><p>Enter the one-time code shown after you authorized this browser through your server.</p>
<form method="post" action="/auth/server-pair"><input type="hidden" name="csrf" value="{{.CSRF}}">
<label for="server-code">One-time code</label><input id="server-code" name="code" autocomplete="off" autocapitalize="none" spellcheck="false" required>
<div class="dd-actions"><button class="dd-button">Continue securely</button></div></form></section></main></body></html>` + guidedHTML))

func (m *managementResearch) serveServerPair(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = serverPairPage.Execute(w, struct {
			Header homeHeader
			CSRF   string
		}{homeHeader{Status: "preparing"}, m.csrf})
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
	if err := m.access.signIn(w, "server recovery"); err != nil {
		http.Error(w, "Could not record server authorization", http.StatusServiceUnavailable)
		return
	}
	destination := "/setup"
	if op := m.provider.view("", nil).State.HomePreparation; op != nil && op.complete() {
		destination = "/home/protection"
	}
	http.Redirect(w, r, destination, http.StatusSeeOther)
}
