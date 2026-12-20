package resident

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"oikela/internal/proxmox"
)

// Test-only projection. The household has retained control of its name and
// has a separate record of the expected issuer and owner. None of these
// fields authorize a request or carry a provider credential.
type fixtureHousehold struct {
	Name, Domain, Issuer, Subject, Client string
}

type fixturePlacement struct {
	home  fixtureHousehold
	grant providerCredentials
}

func sourcePlacement() fixturePlacement {
	return fixturePlacement{
		fixtureHousehold{"Willow", "willow.test", "https://auth.willow.test", "person-1", "controller"},
		providerCredentials{Target: proxmox.EnrollmentTarget{
			Origin: "https://original.invalid", Node: "first", VMID: 9913, DiskStorage: "original-disk", ImageStorage: "original-images", Zone: "oldzone", Bridge: "oldnet",
		}, Audit: "old-audit-fixture", Workload: "old-work-fixture"},
	}
}

func replacementGrant() providerCredentials {
	return providerCredentials{Target: proxmox.EnrollmentTarget{
		Origin: "https://replacement.invalid", Node: "second", VMID: 9914, DiskStorage: "fresh-disk", ImageStorage: "fresh-images", Zone: "newzone", Bridge: "newnet",
	}, Audit: "new-audit-fixture", Workload: "new-work-fixture"}
}

// Serialize synthetic records under the same filenames as a protected point.
// Real installations also need independently issued client and guest keys.
func (s fixturePlacement) records(t *testing.T) map[string][]byte {
	t.Helper()
	state := providerState{Home: &homeIntent{Name: s.home.Name, Domain: s.home.Domain, PrimaryStorage: s.grant.Target.DiskStorage}}
	link := identityLink{Issuer: s.home.Issuer, Subject: s.home.Subject, ClientID: s.home.Client}
	identity := householdIdentity{Domain: s.home.Domain}
	identity.Clients.ControllerID = s.home.Client
	identity.Clients.Owner = s.home.Subject
	records := map[string][]byte{}
	for name, value := range map[string]any{providerStateFile: state, providerSecretsFile: s.grant, oidcSettingsFile: link, householdIdentityFile: identity} {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		records["controller/"+name] = data
	}
	return records
}

// Read the data as evidence only. Never open the archived provider or send
// its credentials to a different endpoint.
func inspectPlacement(dir string, expected fixtureHousehold) (fixturePlacement, error) {
	var state providerState
	var old providerCredentials
	access := newIdentityAccess(&Controller{dir: dir})
	link, err := access.record()
	if err != nil || !access.isManagedOwner(link) || readPrivateJSON(dir, providerStateFile, &state) != nil || state.Home == nil ||
		readPrivateJSON(dir, providerSecretsFile, &old) != nil || old.Target.Validate() != nil || old.Target.Origin == "" ||
		state.Home.PrimaryStorage != old.Target.DiskStorage || old.Audit == "" || old.Workload == "" {
		return fixturePlacement{}, errors.New("incomplete recovery evidence")
	}
	home := fixtureHousehold{state.Home.Name, state.Home.Domain, link.Issuer, link.Subject, link.ClientID}
	if home != expected || home.Issuer != "https://auth."+home.Domain {
		return fixturePlacement{}, errors.New("service identity requires review")
	}
	return fixturePlacement{home, old}, nil
}

// The independent fixture issuer models a new grant for one reviewed site.
// It cannot prove real host identity, origin loss or provider-side revocation.
func (s fixturePlacement) rebind(candidate providerCredentials) (fixturePlacement, error) {
	issued := replacementGrant()
	if candidate.Target != issued.Target || candidate.Target.Validate() != nil ||
		candidate.Audit != issued.Audit || candidate.Workload != issued.Workload ||
		candidate.Audit == s.grant.Audit || candidate.Workload == s.grant.Workload {
		return fixturePlacement{}, errors.New("fresh placement and authority required")
	}
	return fixturePlacement{s.home, issued}, nil
}

func TestProviderRebinding(t *testing.T) {
	old := sourcePlacement()
	dir := t.TempDir()
	for name, data := range old.records(t) {
		if err := atomicWrite(filepath.Join(dir, filepath.Base(name)), data); err != nil {
			t.Fatal(err)
		}
	}
	for _, vary := range []func(*fixtureHousehold){
		func(h *fixtureHousehold) { h.Issuer = "https://different.invalid" },
		func(h *fixtureHousehold) { h.Subject = "person-2" },
		func(h *fixtureHousehold) { h.Client = "different" },
		func(h *fixtureHousehold) { h.Domain = "another.test" },
	} {
		expected := old.home
		vary(&expected)
		if _, err := inspectPlacement(dir, expected); err == nil {
			t.Fatal("accepted different household")
		}
	}
	for _, vary := range []func(*providerCredentials){
		func(g *providerCredentials) { g.Audit = old.grant.Audit },
		func(g *providerCredentials) { g.Workload = old.grant.Workload },
		func(g *providerCredentials) { g.Target.VMID = old.grant.Target.VMID },
		func(g *providerCredentials) { g.Target.Origin = old.grant.Target.Origin },
		func(g *providerCredentials) { g.Target.DiskStorage = old.grant.Target.DiskStorage },
		func(g *providerCredentials) { g.Target.Bridge = old.grant.Target.Bridge },
	} {
		grant := replacementGrant()
		vary(&grant)
		if _, err := old.rebind(grant); err == nil {
			t.Fatal("accepted stale placement or grant")
		}
	}
	if err := atomicWrite(filepath.Join(dir, householdIdentityFile), []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if _, err := inspectPlacement(dir, old.home); err == nil {
		t.Fatal("accepted missing owner evidence")
	}
}
