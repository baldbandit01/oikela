//go:build oikela_management_research

package resident

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oikela/internal/backup"
	"oikela/internal/household"
)

// Use the isolated Compose issuer's loopback transport in place of the
// guest TLS proxy. No guest route, live home or browser is involved.
func TestManagementResearchPrivateExchange(t *testing.T) {
	if os.Getenv("OIKELA_TEST_IDENTITY_RESTORE") != "1" {
		t.Skip("opt in to disposable Docker Compose identity recovery")
	}
	const origin = "https://manage." + drillDomain
	ctx := t.Context()
	bin, binding, _, stop := disposableRepository(t, ctx, t.TempDir())
	defer stop()
	master, activation, password := drillSecret(t)[:32], drillSecret(t)+"Aa9!", drillSecret(t)+"Aa9!"
	src := launchIdentityDrill(t, master, activation, nil)
	reg := household.Registry{Client: src.client, Issuer: drillIssuer, Token: src.serviceToken("provision"), ControllerOrigin: origin}
	clients, err := reg.Register(ctx, drillSecret(t)[:24], "owner@"+drillDomain, drillDomain, origin+"/auth/callback", household.Clients{}, true, func(household.Clients) error { return nil })
	if err != nil || clients.ControllerSecret == "" {
		t.Fatal("private client registration failed")
	}
	token := src.serviceToken("login-client")
	exchange := func(d *identityDrill, state householdIdentity, token, activation string, saved identityLink) identityLink {
		t.Helper()
		c := openFixture(t, filepath.Join(t.TempDir(), "state"))
		defer c.Close()
		if _, err := c.InitializeRecovery(); err != nil {
			t.Fatal(err)
		}
		a := newIdentityAccess(c)
		a.client = d.client
		a.researchOrigin = origin
		a.researchClientPost = true
		linking := saved.Subject == ""
		if !linking {
			researchJSON(t, c.dir, oidcSettingsFile, saved)
		}
		first := httptest.NewRecorder()
		if err := a.signIn(first, "local recovery"); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", origin+"/setup/owner", nil)
		r.AddCookie(first.Result().Cookies()[0])
		link := state.controllerLink()
		if !linking && link != saved {
			t.Fatal("restored registration did not match the saved owner")
		}
		login := household.NewSetupLogin(d.client, drillDomain, token)
		if err := login.Authenticate(ctx, link.Subject, activation, password); err != nil {
			t.Fatal("owner authentication failed")
		}
		if linking {
			// Reproduce the old native-only construction. A successful password
			// check by itself cannot create an owner session or save the link.
			incomplete := link
			incomplete.ClientSecret = ""
			rejected := httptest.NewRecorder()
			err := a.finishOwnerLogin(rejected, r, incomplete, true, login, "", nil)
			if err == nil || err.Error() != "the identity provider did not accept the sign-in" || len(rejected.Result().Cookies()) != 0 || a.session(r) != "local recovery" {
				t.Fatal("missing client credential did not fail at token exchange")
			}
			if current, err := a.record(); err != nil || current.Subject != "" {
				t.Fatal("failed exchange changed owner binding")
			}
			login = household.NewSetupLogin(d.client, drillDomain, token)
			if err := login.Authenticate(ctx, link.Subject, "", password); err != nil {
				t.Fatal("owner could not retry with the chosen password")
			}
		}
		w := httptest.NewRecorder()
		if err := a.finishOwnerLogin(w, r, link, linking, login, "", nil); err != nil {
			t.Fatalf("private code exchange failed (%T)", err)
		}
		stored, err := a.record()
		if err != nil || stored != link || stored.ClientSecret != clients.ControllerSecret {
			t.Fatal("linked private owner changed")
		}
		cookies := w.Result().Cookies()
		if len(cookies) != 1 || cookies[0].Name != "__Host-oikela_session" || !cookies[0].Secure || !cookies[0].HttpOnly || strings.Contains(w.Body.String(), clients.ControllerSecret) {
			t.Fatal("unsafe owner response")
		}
		next := httptest.NewRequest("GET", origin+"/setup/prepare", nil)
		next.AddCookie(cookies[0])
		if a.session(next) != "OIDC" {
			t.Fatal("signed-in owner session unavailable")
		}
		return stored
	}
	saved := exchange(src, householdIdentity{Domain: drillDomain, Clients: clients}, token, activation, identityLink{})
	if err := reg.RetireSetup(ctx, "owner@"+drillDomain, clients, true); err != nil {
		t.Fatal(err)
	}
	verifier, err := prepareRecoveryVerifier(drillSecret(t))
	if err != nil {
		t.Fatal(err)
	}
	writer, err := backup.NewClient(bin, t.TempDir(), binding)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	receipt := src.capture(&writer, master, token, verifier, clients, saved)
	src.stop()
	dest := filepath.Join(t.TempDir(), "replacement")
	if err := RecoverHouseholdArchive(ctx, binding, receipt, dest, filepath.Dir(bin), 64<<20); err != nil {
		t.Fatal(err)
	}
	guest := func(name string) []byte {
		data, err := os.ReadFile(filepath.Join(dest, "guest", name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	var restored householdIdentity
	if readPrivateJSON(filepath.Join(dest, "controller"), householdIdentityFile, &restored) != nil || restored.Clients != clients || !restored.ProvisioningRetired {
		t.Fatal("private registration changed across recovery")
	}
	key, ok := strings.CutPrefix(strings.TrimSpace(string(guest("identity/.env"))), "MASTERKEY=")
	if !ok || key != master {
		t.Fatal("identity key changed")
	}
	replacement := launchIdentityDrill(t, key, "", guest("identity.dump"))
	var restoredLink identityLink
	if readPrivateJSON(filepath.Join(dest, "controller"), oidcSettingsFile, &restoredLink) != nil || restoredLink != saved {
		t.Fatal("controller link changed during recovery")
	}
	exchange(replacement, restored, string(guest("login-client.pat")), "", restoredLink)
}
