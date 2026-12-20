//go:build oikela_management_research

package resident

import (
	"bytes"
	"crypto/x509"
	"errors"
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
	"oikela/internal/proxmox"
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
	for _, stage := range []string{"claim", "connect", "network", "home", "storage", "owner-activation", "access-verification", "recovery", "backup", "retiring", "complete", "normal-operation"} {
		t.Run(stage, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "server")
			c := openFixture(t, dir)
			defer c.Close()
			p, err := openProvider(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer p.cancel()
			if stage != "claim" && stage != "connect" {
				target := proxmox.EnrollmentTarget{Node: "fixture", VMID: 106, Zone: "zone", Bridge: "private", DiskStorage: "disks"}
				p.credentials = &providerCredentials{Target: target}
				if stage != "network" {
					plan := proxmox.WorkloadPlan{Node: target.Node, VMID: target.VMID, Zone: target.Zone, Bridge: target.Bridge, Address: "192.0.2.106/24", Gateway: "192.0.2.1"}
					p.state.Job = &providerJob{Status: "ready", Review: proxmox.WorkloadReview{Plan: plan, Digest: "fixture-review"}}
					p.state.SiteReadiness = &siteReadiness{Ready: true, Target: target, Address: plan.Address, Input: readinessInput{Gateway: plan.Gateway}}
					p.state.Home = &homeIntent{Name: "Lake Test Home", Owner: "Alex", Domain: domain, PrimaryStorage: target.DiskStorage, Access: "private"}
					if stage != "home" {
						p.state.HomeDNS = &homeDNSOperation{Domain: domain, Phase: "verified", VerifiedAt: time.Now().UTC()}
					}
				}
			}
			ownerPassword, err := secret()
			if err != nil {
				t.Fatal(err)
			}
			var originalClaim string
			if stage == "claim" {
				originalClaim, err = PrepareClaim(dir)
			} else {
				ownerPassword, err = c.InitializeRecovery()
			}
			if err != nil {
				t.Fatal(err)
			}
			if p.state.HomeDNS != nil && stage != "storage" {
				p.state.HomeBackup = &homeBackupOperation{Phase: "verified", ID: "fixture-destination"}
				plan, ok := p.view("", nil).preparationPlan()
				if !ok {
					t.Fatal("invalid seeded preparation")
				}
				now := time.Now().UTC()
				op := &homePreparation{Plan: plan, Status: "waiting", Phase: stage}
				if stage == "backup" || stage == "retiring" {
					op.Status = "interrupted"
				}
				if stage == "access-verification" || stage == "recovery" || stage == "complete" || stage == "normal-operation" {
					// The owner has already chosen a password. A paired replacement
					// still needs that owner's sign-in before recovery can resume.
					researchJSON(t, dir, oidcSettingsFile, identityLink{Issuer: "https://auth." + domain, Subject: "owner", ClientID: "native-client"})
					researchJSON(t, dir, householdIdentityFile, householdIdentity{Domain: domain, Clients: household.Clients{ControllerID: "native-client", Owner: "owner"}})
				}
				if stage == "complete" || stage == "normal-operation" {
					op.Status, op.Phase = "complete", "complete"
					op.Receipt = backup.Receipt{SnapshotID: "synthetic-lake-receipt", SHA256: strings.Repeat("b", 64)}
					op.AccessVerifiedAt, op.RecoveryVerifiedAt, op.SetupRetiredAt, op.BackupVerifiedAt = now, now, now, now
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
			researchJSON(t, dir, managementResearchFile, managementResearchConfig{InitialOwnerDigest: claimDigest(ownerPassword), Origin: origin, Leaf: cert.Leaf, Key: cert.LeafKey, CA: cert.CA, BindAddress: "192.168.50.21:443"})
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
			if stage == "claim" {
				unprepared := researchDevice(t, x509.NewCertPool(), map[string]string{"manage." + domain + ":443": s.Listener.Addr().String()})
				resp, err := unprepared.Get(origin + "/claim")
				if err == nil {
					resp.Body.Close()
					t.Fatal("untrusted device accepted fixture CA")
				}
				var unknown x509.UnknownAuthorityError
				if !errors.As(err, &unknown) {
					t.Fatal("expected missing trust root", err)
				}
				t.Log("First unassisted attempt stopped at CA trust. Remaining steps use an explicit fixture root.")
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
				_, page := researchSend(t, phone, "GET", origin+"/claim", "", nil)
				fields := regexp.MustCompile(`name="csrf" value="([^"]+)"`).FindStringSubmatch(page)
				if len(fields) != 2 || !strings.Contains(page, `action="/claim"`) {
					t.Fatal("missing private claim form")
				}
				form := url.Values{"csrf": {fields[1]}, "code": {originalClaim}, "password": {ownerPassword}}
				r, _ := researchSend(t, phone, "POST", origin+"/claim", origin, form)
				if r.StatusCode != http.StatusForbidden {
					t.Fatal("superseded claim worked")
				}
				form.Set("code", code[1])
				form.Set("password", strings.Repeat("a", 64))
				r, _ = researchSend(t, phone, "POST", origin+"/claim", origin, form)
				if r.StatusCode != http.StatusForbidden {
					t.Fatal("installer code alone claimed the home")
				}
				form.Set("password", ownerPassword)
				r, _ = researchSend(t, phone, "POST", origin+"/claim", origin, form)
				if r.StatusCode != http.StatusSeeOther {
					t.Fatal("owner could not claim")
				}
				// Lose the response and the newly created session before first use.
				phone.CloseIdleConnections()
				phone = researchDevice(t, roots, map[string]string{"manage." + domain + ":443": s.Listener.Addr().String()})
				r, _ = researchSend(t, phone, "POST", origin+"/claim", origin, form)
				if r.StatusCode != http.StatusForbidden {
					t.Fatal("claim replayed")
				}
				next, err := issueServerPairResearch(dir, origin)
				if err != nil {
					t.Fatal(err)
				}
				code[1] = next
			}
			{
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
				if r.StatusCode != http.StatusForbidden {
					t.Fatal("helper paired without owner proof")
				}
				form.Set("password", ownerPassword)
				r, _ = researchSend(t, phone, "POST", origin+"/auth/server-pair", origin, form)
				if r.StatusCode != http.StatusForbidden {
					t.Fatal("failed proof did not consume code")
				}
				next, err := issueServerPairResearch(dir, origin)
				if err != nil {
					t.Fatal(err)
				}
				form.Set("code", next)
				var expired serverPairResearch
				if err := readPrivateJSON(dir, serverPairResearchFile, &expired); err != nil {
					t.Fatal(err)
				}
				expired.Expires = time.Now().Add(-time.Minute)
				researchJSON(t, dir, serverPairResearchFile, expired)
				r, _ = researchSend(t, phone, "POST", origin+"/auth/server-pair", origin, form)
				if r.StatusCode != http.StatusForbidden {
					t.Fatal("expired grant accepted")
				}
				next, err = issueServerPairResearch(dir, origin)
				if err != nil {
					t.Fatal(err)
				}
				form.Set("code", next)
				r, _ = researchSend(t, phone, "POST", origin+"/auth/server-pair", origin, form)
				if r.StatusCode != http.StatusSeeOther {
					t.Fatal("server-authorized replacement phone could not resume")
				}
				destination := r.Header.Get("Location")
				audit, err := os.ReadFile(filepath.Join(dir, "administrator-access.jsonl"))
				method := "local recovery"
				if stage == "complete" || stage == "normal-operation" {
					method = "server recovery"
				}
				if err != nil || !strings.Contains(string(audit), `"method":"`+method+`"`) || strings.Contains(string(audit), next) || strings.Contains(string(audit), ownerPassword) {
					t.Fatal("missing or unsafe server-authorization attribution")
				}
				r, _ = researchSend(t, phone, "POST", origin+"/auth/server-pair", origin, form)
				if r.StatusCode != http.StatusForbidden {
					t.Fatal("one-time server authorization replayed")
				}
				want := "/setup/prepare"
				switch stage {
				case "claim", "connect":
					want = "/proxmox/setup/connect"
				case "network":
					want = "/setup"
				case "home":
					want = "/setup/home"
				case "storage":
					want = "/setup/storage"
				case "complete", "normal-operation":
					want = "/home/protection"
				}
				for hop := 0; hop < 4; hop++ {
					if !strings.HasPrefix(destination, "/") || strings.HasPrefix(destination, "//") {
						t.Fatal("invalid continuation")
					}
					r, body = researchSend(t, phone, "GET", origin+destination, "", nil)
					if r.StatusCode != http.StatusSeeOther {
						break
					}
					destination = r.Header.Get("Location")
				}
				if r.StatusCode != http.StatusOK || destination != want || !strings.Contains(body, "</html>") {
					t.Fatalf("resume landed on %s (%d), want %s", destination, r.StatusCode, want)
				}
				t.Log("Replacement opened", destination)
				marker := map[string]string{"owner-activation": "Choose your owner password", "access-verification": "Confirm your owner access", "recovery": "Confirm your owner access", "backup": "Retry protection", "retiring": "Retry protection"}[stage]
				if !strings.Contains(body, marker) {
					t.Fatal("missing next step", marker)
				}
				if stage == "owner-activation" || stage == "access-verification" || stage == "recovery" {
					if !strings.Contains(body, `action="/setup/owner"`) || strings.Contains(body, `action="/setup/recovery"`) {
						t.Fatal("missing owner gate")
					}
					empty := url.Values{"csrf": {m.csrf}, "action": {"confirm-owner"}}
					bad, _ := researchSend(t, phone, "POST", origin+"/setup/owner", "https://other.test", empty)
					valid, page := researchSend(t, phone, "POST", origin+"/setup/owner", origin, empty)
					if bad.StatusCode != http.StatusForbidden || valid.StatusCode != http.StatusBadRequest || !strings.Contains(page, "Use at least 12 characters") {
						t.Fatalf("unexpected owner validation status: %d / %d", bad.StatusCode, valid.StatusCode)
					}
				}
				if stage == "complete" {
					redirect, _ := researchSend(t, phone, "GET", origin+"/setup/prepare", "", nil)
					if redirect.StatusCode != http.StatusSeeOther || redirect.Header.Get("Location") != "/setup/welcome" {
						t.Fatal("Prepare lost Welcome after retirement")
					}
					welcome, page := researchSend(t, phone, "GET", origin+"/setup/welcome", "", nil)
					if welcome.StatusCode != http.StatusOK || !strings.Contains(page, "Welcome to Lake Test Home") || !strings.Contains(page, "/home/photos/review") || strings.Contains(page, "original workstation") || strings.Contains(page, "/auth/settings") || strings.Contains(page, "/home/remote") {
						t.Fatal("invalid private Welcome", welcome.StatusCode)
					}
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
				op := p.state.HomePreparation
				pending := pendingHomeRecovery{Verifier: verifier}
				if p.retireSetupRecovery(m.access, pending, op) == nil {
					t.Fatal("retired before backup verification")
				}
				oldCode, err := issueServerPairResearch(dir, origin)
				if err != nil {
					t.Fatal(err)
				}
				now := time.Now().UTC()
				op.Receipt = backup.Receipt{SnapshotID: "synthetic-retirement", SHA256: strings.Repeat("d", 64)}
				op.AccessVerifiedAt, op.RecoveryVerifiedAt, op.BackupVerifiedAt = now, now, now
				if err := p.retireSetupRecovery(m.access, pending, op); err != nil {
					t.Fatal(err)
				}
				op.Status, op.Phase, op.SetupRetiredAt = "complete", "complete", now
				stale, _ := researchSend(t, phone, "POST", origin+"/auth/server-pair", origin, url.Values{"csrf": {m.csrf}, "password": {"independently-retained-lake-recovery"}, "code": {oldCode}})
				if stale.StatusCode != http.StatusForbidden {
					t.Fatal("pre-retirement code authorized new credential")
				}
				if err := p.save(); err != nil {
					t.Fatal(err)
				}
				r, _ := researchSend(t, phone, "GET", origin+"/home/protection", "", nil)
				if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/auth/oidc" {
					t.Fatal("setup session survived retirement")
				}
				pair := func(password string) int {
					next, err := issueServerPairResearch(dir, origin)
					if err != nil {
						t.Fatal(err)
					}
					resp, _ := researchSend(t, phone, "POST", origin+"/auth/server-pair", origin, url.Values{"csrf": {m.csrf}, "password": {password}, "code": {next}})
					return resp.StatusCode
				}
				if pair(ownerPassword) != http.StatusForbidden || pair("independently-retained-lake-recovery") != http.StatusSeeOther {
					t.Fatal("recovery password transition failed")
				}
				r, _ = researchSend(t, phone, "GET", origin+"/home/protection", "", nil)
				if r.StatusCode != http.StatusOK {
					t.Fatal("permanent recovery failed")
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
