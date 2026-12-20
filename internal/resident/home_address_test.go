package resident

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"os"
	"testing"

	"oikela/internal/dnsprovider"
	"oikela/internal/proxmox"
)

func TestAssignedAddressUsesProviderNameAndIndependentValidation(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	privateKey := base64.StdEncoding.EncodeToString(make([]byte, 32))
	publicKey := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 32))
	const domain = "assigned.home.example"
	private, err := dnsprovider.NewBinding("192.0.2.53", domain, "private.", privateKey)
	if err != nil {
		t.Fatal(err)
	}
	validation, err := dnsprovider.NewBinding("192.0.2.54", domain, "validation.", publicKey)
	if err != nil {
		t.Fatal(err)
	}
	assignment := assignedHomeAddress{Domain: domain, Provider: "Household access provider", Directory: "https://ca.example/directory",
		Terms: "https://ca.example/terms", PrivateDNS: private, ValidationDNS: validation}
	write := func(profile assignedHomeAddress) error {
		data, err := json.Marshal(profile)
		if err != nil {
			t.Fatal(err)
		}
		return EnrollAssignedHomeAddress(dir, bytes.NewReader(data))
	}
	shared := assignment
	shared.ValidationDNS = shared.PrivateDNS
	if err := write(shared); err == nil {
		t.Fatal("shared DNS authority was accepted")
	}
	if err := write(assignment); err != nil {
		t.Fatal(err)
	}
	replacement := assignment
	replacement.Provider = "Different provider"
	if err := write(replacement); err == nil {
		t.Fatal("replaced previously enrolled provider")
	}
	// A new address with independently valid DNS configuration does not
	// authorize rewriting an existing household after provider exit.
	replacement.Domain = "opaque-new.example"
	replacement.PrivateDNS.Zone = replacement.Domain + "."
	replacement.ValidationDNS.Zone = replacement.Domain + "."
	if !replacement.valid() {
		t.Fatal("invalid replacement fixture")
	}
	if err := write(replacement); err == nil {
		t.Fatal("silently changed the household namespace")
	}
	if got, err := loadAssignedHomeAddress(dir); err != nil || got != assignment {
		t.Fatal("failed migration damaged the original assignment")
	}
	if err := write(assignment); err != nil {
		t.Fatal("original assignment could not resume")
	}
	target := proxmox.EnrollmentTarget{Node: "node", VMID: 106, Zone: "localnetwork", Bridge: "vmbr1"}
	plan := proxmox.WorkloadPlan{Node: target.Node, VMID: target.VMID, Zone: target.Zone, Bridge: target.Bridge, Address: "192.0.2.106/24", Gateway: "192.0.2.1"}
	p := &providerControl{dir: dir, credentials: &providerCredentials{Target: target}, state: providerState{
		Job:           &providerJob{Status: "ready", Review: proxmox.WorkloadReview{Plan: plan}},
		SiteReadiness: &siteReadiness{Ready: true, Target: target, Address: plan.Address, Input: readinessInput{Gateway: plan.Gateway}},
	}}
	form := url.Values{"home_name": {"Our Home"}, "owner_name": {"Owner"}, "domain": {"unrelated.example"}, "access": {"private"}, "address_mode": {"assigned"}}
	if _, err := p.saveHomeIntent(form); err == nil {
		t.Fatal("accepted unreviewed certificate terms")
	}
	form.Set("assigned_terms_accepted", "yes")
	intent, err := p.saveHomeIntent(form)
	if err != nil || intent.Domain != domain || intent.AddressMode != "assigned" || intent.CertificateMode != "acme" || intent.Name != "Our Home" {
		t.Fatalf("assigned household intent did not preserve its independent address: %+v, %v", intent, err)
	}
	var profile homeACMEProfile
	if err := readPrivateJSON(dir, homeACMEFile, &profile); err != nil || profile.DNS != validation ||
		profile.Domain != domain || profile.Terms != assignment.Terms || len(profile.AccountKey) == 0 {
		t.Fatal("recorded certificate validation did not match the assignment")
	}
}
