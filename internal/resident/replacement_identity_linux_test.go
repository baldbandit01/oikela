package resident

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"oikela/internal/backup"
	"oikela/internal/household"
)

const drillDomain = "recovery.test"
const drillIssuer = "https://auth." + drillDomain
const drillCallback = "http://127.0.0.1:18794/auth/callback"

// The disposable issuer has no external route. Forward only requests for
// this issuer to its randomly allocated loopback port, like the guest proxy.
type drillTransport string

func (d drillTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || r.URL.Host != "auth."+drillDomain {
		return nil, fmt.Errorf("unexpected fixture endpoint")
	}
	q := r.Clone(r.Context())
	q.Host = r.URL.Host
	q.Header.Set("X-Forwarded-Proto", "https")
	q.URL.Scheme = "http"
	q.URL.Host = string(d)
	return http.DefaultTransport.RoundTrip(q)
}

func drillSecret(t *testing.T) string {
	t.Helper()
	s, err := secret()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type identityDrill struct {
	t            *testing.T
	dir, project string
	client       *http.Client
	stopped      bool
}

func (d *identityDrill) compose(input []byte, args ...string) []byte {
	d.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", append([]string{"compose", "-p", d.project, "-f", "compose.yaml"}, args...)...)
	cmd.Dir = d.dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + d.dir, "DOCKER_HOST=unix:///var/run/docker.sock"}
	cmd.Stdin = bytes.NewReader(input)
	out, err := cmd.Output()
	if err != nil {
		d.t.Fatalf("disposable identity service %s failed: %v", args[0], err)
	}
	return out
}

func (d *identityDrill) stop() {
	if !d.stopped {
		d.stopped = true
		d.compose(nil, "down", "-v", "-t", "5")
	}
}

func (d *identityDrill) serviceToken(name string) string {
	d.t.Helper()
	data := d.compose(nil, "cp", "api:/bootstrap/"+name+".pat", "-")
	ar := tar.NewReader(bytes.NewReader(data))
	h, err := ar.Next()
	if err != nil || h.Typeflag != tar.TypeReg || h.Size < 32 || h.Size > 4096 {
		d.t.Fatal("invalid fixture credential")
	}
	value, err := io.ReadAll(ar)
	if err != nil {
		d.t.Fatal(err)
	}
	return strings.TrimSpace(string(value))
}

func launchIdentityDrill(t *testing.T, master, activation string, dump []byte) *identityDrill {
	t.Helper()
	d := &identityDrill{t: t, dir: t.TempDir(), project: "oikela-recovery-" + drillSecret(t)[:16]}
	data, err := os.ReadFile("testdata/replacement-identity.yaml")
	if err != nil {
		t.Fatal(err)
	}
	mode := "start-from-init"
	if dump != nil {
		mode = "start"
		before, rest, ok := strings.Cut(string(data), "      # BEGIN first instance")
		_, after, end := strings.Cut(rest, "      # END first instance")
		if !ok || !end || len(dump) == 0 {
			t.Fatal("invalid replay fixture")
		}
		data = []byte(before + after)
	}
	until := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	env := fmt.Sprintf("MODE=%s\nDOMAIN=%s\nDB_PASSWORD=%s\nMASTERKEY=%s\n", mode, drillDomain, drillSecret(t), master)
	if dump == nil {
		env += fmt.Sprintf("OWNER_USERNAME=owner@%s\nOWNER_NAME=Fixture\nOWNER_ACTIVATION=%s\nPROVISION_EXPIRATION=%s\nLOGIN_EXPIRATION=%s\n", drillDomain, activation, until, until)
	}
	for name, b := range map[string][]byte{"compose.yaml": data, ".env": []byte(env)} {
		if err := os.WriteFile(filepath.Join(d.dir, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(d.stop)
	d.compose(nil, "up", "-d", "--wait", "database")
	if dump != nil {
		d.compose(dump, "exec", "-T", "database", "pg_restore", "-U", "zitadel", "-d", "zitadel", "--single-transaction", "--exit-on-error", "--no-owner", "--no-privileges")
	}
	d.compose(nil, "up", "-d", "api")
	addr := strings.TrimSpace(string(d.compose(nil, "port", "api", "8080")))
	host, _, err := net.SplitHostPort(addr)
	if err != nil || host != "127.0.0.1" {
		t.Fatal("identity fixture must listen on loopback")
	}
	d.client = &http.Client{Timeout: 5 * time.Second, Transport: drillTransport(addr), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); {
		if _, err := oidc.NewProvider(oidc.ClientContext(t.Context(), d.client), drillIssuer); err == nil {
			return d
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatal("fixture issuer unavailable")
	return nil
}

// Only identity data and client registrations are real in this core archive.
// Never run a binary, service unit or Compose file from the recovery point.
func (d *identityDrill) capture(client *backup.Client, master, token, verifier string, clients household.Clients, link identityLink) backup.Receipt {
	t := d.t
	t.Helper()
	dump := d.compose(nil, "exec", "-T", "database", "pg_dump", "-U", "zitadel", "-d", "zitadel", "-Fc", "--no-owner", "--no-privileges")
	id := drillSecret(t)[:24]
	registration, err := json.Marshal(householdIdentity{Domain: drillDomain, Clients: clients, ProvisioningRetired: true})
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string][]byte{
		"guest/archive-profile":               []byte("core-v1\n"),
		"guest/identity.dump":                 dump,
		"guest/identity/.env":                 []byte("MASTERKEY=" + master + "\n"),
		"guest/login-client.pat":              []byte(token),
		"guest/guest-capture":                 []byte(id + "\n"),
		"controller/" + householdIdentityFile: registration,
		"controller/recovery.sha256":          []byte(verifier),
	}
	for _, name := range []string{"guest/identity/compose.yaml", "guest/identity/routes.yaml", "guest/identity/ca.pem", "guest/identity/tls.pem", "guest/identity/tls.key", "guest/oikela-home-portal/operation", "guest/oikela-home-portal/config.json", "guest/oikela-home-portal/oikela", "guest/oikela-home-portal.service", "controller/" + providerStateFile, "controller/" + providerSecretsFile, "controller/" + householdCertificateFile, "controller/" + dnsCredentialsFile} {
		entries[name] = []byte("fixture")
	}
	entries["controller/"+oidcSettingsFile], err = json.Marshal(link)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := client.Capture(t.Context(), id, "", func(dst io.Writer) error {
		ar := tar.NewWriter(dst)
		for name, value := range entries {
			if err := writeCaptureEntry(ar, name, value); err != nil {
				return err
			}
		}
		if err := writeCaptureEntry(ar, "capture-complete", []byte(id+"\n")); err != nil {
			return err
		}
		return ar.Close()
	}, func(src io.Reader) error {
		return verifyHouseholdArchiveProfile(src, id, verifier, true, coreOnlyArchive)
	})
	if err != nil {
		t.Fatal(err)
	}
	return receipt
}

func (d *identityDrill) signIn(token, activation, password string, clients household.Clients) {
	t := d.t
	t.Helper()
	ctx := oidc.ClientContext(t.Context(), d.client)
	login := household.NewSetupLogin(d.client, drillDomain, token)
	if err := login.Authenticate(ctx, clients.Owner, activation, password); err != nil {
		t.Fatal(err)
	}
	provider, err := oidc.NewProvider(ctx, drillIssuer)
	if err != nil {
		t.Fatal(err)
	}
	client := oauth2.Config{ClientID: clients.ControllerID, RedirectURL: drillCallback, Endpoint: provider.Endpoint(), Scopes: []string{"openid"}}
	client.Endpoint.AuthStyle = oauth2.AuthStyleInParams
	nonce, verifier := drillSecret(t), oauth2.GenerateVerifier()
	url := client.AuthCodeURL(drillSecret(t), oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier))
	cb, err := login.Authorize(ctx, url, client.ClientID, client.RedirectURL)
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.Exchange(ctx, cb.Query().Get("code"), oauth2.VerifierOption(verifier))
	if err != nil {
		t.Fatal("owner code exchange failed")
	}
	raw, _ := result.Extra("id_token").(string)
	id, err := provider.Verifier(&oidc.Config{ClientID: client.ClientID}).Verify(ctx, raw)
	if err != nil || id.Subject != clients.Owner || id.Nonce != nonce {
		t.Fatal("owner identity did not survive recovery")
	}
}

func TestReplacementOwnerSignIn(t *testing.T) {
	if os.Getenv("OIKELA_TEST_IDENTITY_RESTORE") != "1" {
		t.Skip("opt in to disposable Docker Compose identity recovery")
	}
	ctx := t.Context()
	lab := t.TempDir()
	bin, binding, _, stop := disposableRepository(t, ctx, lab)
	defer stop()
	master, activation, password := drillSecret(t)[:32], drillSecret(t)+"Aa9!", drillSecret(t)+"Aa9!"
	src := launchIdentityDrill(t, master, activation, nil)
	reg := household.Registry{Client: src.client, Issuer: drillIssuer, Token: src.serviceToken("provision")}
	clients, err := reg.Register(ctx, drillSecret(t)[:24], "owner@"+drillDomain, drillDomain, drillCallback, household.Clients{}, true, func(household.Clients) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	token := src.serviceToken("login-client")
	src.signIn(token, activation, password, clients)
	if err := reg.RetireSetup(ctx, "owner@"+drillDomain, clients, true); err != nil {
		t.Fatal(err)
	}
	verifier, err := prepareRecoveryVerifier(drillSecret(t))
	if err != nil {
		t.Fatal(err)
	}
	previous := password
	for generation := 0; generation < 2; generation++ {
		writer, err := backup.NewClient(bin, t.TempDir(), binding)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = writer.Close() })
		receipt := src.capture(&writer, master, token, verifier, clients, identityLink{Issuer: drillIssuer, ClientID: clients.ControllerID, Subject: clients.Owner})
		src.stop()
		dest := filepath.Join(t.TempDir(), "replacement")
		if err := RecoverHouseholdArchive(ctx, binding, receipt, dest, filepath.Dir(bin), 64<<20); err != nil {
			t.Fatal(err)
		}
		guest := func(path string) []byte {
			b, err := os.ReadFile(filepath.Join(dest, "guest", path))
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
		var restored householdIdentity
		if err := readPrivateJSON(filepath.Join(dest, "controller"), householdIdentityFile, &restored); err != nil || restored.Clients != clients {
			t.Fatal("owner registrations changed")
		}
		restoredMaster, ok := strings.CutPrefix(strings.TrimSpace(string(guest("identity/.env"))), "MASTERKEY=")
		if !ok || restoredMaster != master {
			t.Fatal("identity key changed")
		}
		src = launchIdentityDrill(t, restoredMaster, "", guest("identity.dump"))
		token = string(guest("login-client.pat"))
		src.signIn(token, "", password, restored.Clients)
		if generation == 0 {
			next := drillSecret(t) + "Aa9!"
			src.checkPassword(token, "/v2/users/"+clients.Owner+"/password", map[string]any{"currentPassword": password, "newPassword": map[string]any{"password": next, "changeRequired": false}}, http.StatusOK)
			password = next
		}
		src.checkPassword(token, "/v2/sessions", map[string]any{"checks": map[string]any{"user": map[string]string{"userId": clients.Owner}, "password": map[string]string{"password": previous}}, "lifetime": "300s"}, http.StatusBadRequest)
		src.signIn(token, "", password, restored.Clients)
	}
}

func (d *identityDrill) checkPassword(token, path string, body any, want int) {
	d.t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		d.t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(d.t.Context(), http.MethodPost, drillIssuer+path, bytes.NewReader(data))
	if err != nil {
		d.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := d.client.Do(req)
	if err != nil {
		d.t.Fatal("password operation failed")
	}
	defer res.Body.Close()
	if res.StatusCode != want {
		d.t.Fatalf("password operation returned HTTP %d, want %d", res.StatusCode, want)
	}
}
