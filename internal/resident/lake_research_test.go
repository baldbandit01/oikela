//go:build oikela_management_research

package resident

import (
	"bytes"
	"crypto/x509"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
	"oikela/internal/household"
)

func TestLakeTestResearchServerEnrollmentContinuation(t *testing.T) {
	const domain = "home.example.test"
	const origin = "https://manage." + domain
	cert, err := household.NewCertificate("manage."+domain, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM([]byte(cert.CA))
	// These are saved controller checkpoints, not a rehearsal of the guest
	// creation/provider side effects before a resident controller exists.
	for _, stage := range []string{"claim", "connect", "network", "owner-activation", "access-verification", "recovery", "backup", "complete", "normal-operation"} {
		t.Run(stage, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "server")
			c := openFixture(t, dir)
			defer c.Close()
			p, err := openProvider(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer p.cancel()
			p.state.Home = &homeIntent{Name: "Lake Test Home", Owner: "Alex", Domain: domain}
			var originalClaim string
			if stage == "claim" {
				originalClaim, err = PrepareClaim(dir)
			} else {
				_, err = c.InitializeRecovery()
			}
			if err != nil {
				t.Fatal(err)
			}
			if stage != "claim" && stage != "connect" && stage != "network" {
				now := time.Now().UTC()
				op := &homePreparation{Plan: homePreparationPlan{Home: *p.state.Home, CoreOnly: true}, Status: "waiting", Phase: stage}
				if stage == "complete" || stage == "normal-operation" {
					op.Status, op.Phase = "complete", "complete"
					op.Receipt = backup.Receipt{SnapshotID: "synthetic-lake-receipt", SHA256: strings.Repeat("b", 64)}
					op.AccessVerifiedAt, op.RecoveryVerifiedAt, op.SetupRetiredAt, op.BackupVerifiedAt = now, now, now, now
					researchJSON(t, dir, oidcSettingsFile, identityLink{Issuer: "https://auth." + domain, Subject: "owner", ClientID: "native-client"})
				}
				p.state.HomePreparation = op
			}
			if err := p.save(); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(filepath.Join(dir, providerStateFile))
			if err != nil {
				t.Fatal(err)
			}
			researchJSON(t, dir, managementResearchFile, managementResearchConfig{Origin: origin, Leaf: cert.Leaf, Key: cert.LeafKey, CA: cert.CA, BindAddress: "192.168.50.21:443"})
			m, err := newManagementResearch(c, p)
			if err != nil {
				t.Fatal(err)
			}
			s := httptest.NewUnstartedServer(m)
			s.TLS = m.tls
			s.StartTLS()
			defer s.Close()
			workstation := filepath.Join(t.TempDir(), "discarded-workstation")
			if err := os.Mkdir(workstation, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(workstation, "profile"), []byte("discarded cookies, keys and local configuration"), 0600); err != nil {
				t.Fatal(err)
			}
			original := researchDevice(t, roots, map[string]string{"manage." + domain + ":443": s.Listener.Addr().String()})
			response, err := original.Get(origin + "/claim")
			if err != nil {
				t.Fatal(err)
			}
			response.Body.Close()
			if err := os.RemoveAll(workstation); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(workstation); !os.IsNotExist(err) {
				t.Fatal("original workstation was not destroyed")
			}
			original.CloseIdleConnections()
			original = nil
			var handoff bytes.Buffer
			if err := RecoverBrowserResearch(dir, strings.NewReader("yes\n"), &handoff); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(handoff.String(), "127.0.0.1") || strings.Contains(handoff.String(), "ssh -") {
				t.Fatal("ordinary recovery exposed technical transport instructions")
			}
			code := regexp.MustCompile(`(?:here: |minutes: )([a-f0-9]{32,64})`).FindStringSubmatch(handoff.String())
			if len(code) != 2 {
				t.Fatal("authenticated server handoff omitted its one-time code")
			}
			phone := researchDevice(t, roots, map[string]string{"manage." + domain + ":443": s.Listener.Addr().String()})
			phoneURL, _ := url.Parse(origin)
			if len(phone.Jar.Cookies(phoneURL)) != 0 {
				t.Fatal("replacement device inherited workstation credentials")
			}
			if stage == "claim" {
				r, _ := researchSend(t, phone, "POST", origin+"/claim", origin, url.Values{"code": {originalClaim}})
				if r.StatusCode != http.StatusForbidden {
					t.Fatal("lost workstation claim was not revoked")
				}
				r, _ = researchSend(t, phone, "POST", origin+"/claim", origin, url.Values{"code": {code[1]}})
				if r.StatusCode != http.StatusOK {
					t.Fatal("replacement phone could not claim through trusted private HTTPS")
				}
			} else {
				r, body := researchSend(t, phone, "GET", origin+"/auth/server-pair", "", nil)
				csrf := regexp.MustCompile(`name="csrf" value="([^"]+)"`).FindStringSubmatch(body)
				if r.StatusCode != http.StatusOK || len(csrf) != 2 {
					t.Fatal("guided server authorization page unavailable")
				}
				form := url.Values{"csrf": {csrf[1]}, "code": {code[1]}}
				r, _ = researchSend(t, phone, "POST", origin+"/auth/server-pair", "https://evil.example.test", form)
				if r.StatusCode != http.StatusForbidden {
					t.Fatal("foreign-origin pairing accepted")
				}
				r, _ = researchSend(t, phone, "POST", origin+"/auth/server-pair", origin, form)
				if r.StatusCode != http.StatusSeeOther {
					t.Fatal("server-authorized replacement phone could not resume")
				}
				audit, err := os.ReadFile(filepath.Join(dir, "administrator-access.jsonl"))
				if err != nil || !strings.Contains(string(audit), `"method":"server recovery"`) || strings.Contains(string(audit), code[1]) {
					t.Fatal("missing or unsafe server-authorization attribution")
				}
				r, _ = researchSend(t, phone, "POST", origin+"/auth/server-pair", origin, form)
				if r.StatusCode != http.StatusForbidden {
					t.Fatal("one-time server authorization replayed")
				}
				path := "/proxmox"
				if stage == "complete" || stage == "normal-operation" {
					path = "/home/protection"
				}
				r, _ = researchSend(t, phone, "GET", origin+path, "", nil)
				if r.StatusCode != http.StatusOK {
					t.Fatal("replacement phone could not open the saved administrator state")
				}
			}
			after, err := os.ReadFile(filepath.Join(dir, providerStateFile))
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("device replacement changed or duplicated enrollment intent")
			}
			if stage == "backup" {
				// Model legitimate setup retirement after a restored first backup:
				// the long-running private handler must adopt the final authority
				// once, then narrow its routes without a workstation or restart.
				researchJSON(t, dir, oidcSettingsFile, identityLink{Issuer: "https://auth." + domain, Subject: "owner", ClientID: "web-client"})
				verifier, err := prepareRecoveryVerifier("independently-retained-lake-recovery")
				if err != nil {
					t.Fatal(err)
				}
				if err := atomicWrite(filepath.Join(dir, "recovery.sha256"), []byte(verifier)); err != nil {
					t.Fatal(err)
				}
				op := p.state.HomePreparation
				op.Status, op.Phase = "complete", "complete"
				now := time.Now().UTC()
				op.Receipt = backup.Receipt{SnapshotID: "synthetic-retirement", SHA256: strings.Repeat("d", 64)}
				op.AccessVerifiedAt, op.RecoveryVerifiedAt, op.SetupRetiredAt, op.BackupVerifiedAt = now, now, now, now
				if err := p.save(); err != nil {
					t.Fatal(err)
				}
				r, _ := researchSend(t, phone, "GET", origin+"/home/protection", "", nil)
				if r.StatusCode != http.StatusOK {
					t.Fatal("private access did not survive setup credential retirement")
				}
				r, _ = researchSend(t, phone, "GET", origin+"/auth/settings", "", nil)
				if r.StatusCode != http.StatusNotFound {
					t.Fatal("completed home retained bootstrap identity-linking routes")
				}
			}
		})
	}
}

func TestResearchPrivateAccessChoiceAndBoundary(t *testing.T) {
	for _, test := range []struct {
		input, mode         string
		approved, wantError bool
	}{{"\n", "home", false, false}, {"2\nyes\n", "home-and-away", true, false}, {"2\nno\n", "", false, true}, {"public\n", "", false, true}} {
		var out bytes.Buffer
		mode, approved, err := ChooseManagementAccessResearch(strings.NewReader(test.input), &out)
		if (err != nil) != test.wantError || mode != test.mode || approved != test.approved {
			t.Fatal("access choice did not reflect owner authorization")
		}
		for _, word := range []string{"loopback", "SSH tunnel", "public access"} {
			if strings.Contains(out.String(), word) {
				t.Fatal("technical/public option leaked into ordinary choice")
			}
		}
	}
	for _, address := range []string{"127.0.0.1:443", "0.0.0.0:443", "[::]:443", "203.0.113.10:443", "192.168.1.5:0"} {
		if err := validateResearchManagementAccess(managementResearchConfig{Origin: "https://manage.home.example.test", BindAddress: address}); err == nil {
			t.Fatalf("non-private management bind accepted: %s", address)
		}
	}
	for _, address := range []string{"192.168.1.5:443", "100.100.1.5:443", "[fd00::5]:443"} {
		if err := validateResearchManagementAccess(managementResearchConfig{Origin: "https://manage.home.example.test", BindAddress: address}); err != nil {
			t.Fatal(err)
		}
	}
	// Approval alone cannot create a route. An unenrolled client fails before
	// TLS; the same stable service name works after a scoped fixture route is
	// supplied. Actual connectivity-provider enrollment is a separate gate.
	client := researchDevice(t, x509.NewCertPool(), map[string]string{})
	r, err := client.Get("https://manage.home.example.test/")
	if err == nil {
		_, _ = io.Copy(io.Discard, r.Body)
		r.Body.Close()
		t.Fatal("an unenrolled device acquired connectivity")
	}
}
