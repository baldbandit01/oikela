package resident

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"oikela/internal/proxmox"
)

func TestWorkloadPlanningDefaultsKeepAddressExclusions(t *testing.T) {
	target := proxmox.EnrollmentTarget{VMID: 101}
	hints := proxmox.NetworkDetails{CIDR: "10.77.30.0/24", Gateway: "10.77.30.1", DHCPRanges: []string{"10.77.30.50-10.77.30.149"}}
	form := url.Values{"address": {"10.77.30.101"}}
	if _, err := workloadAddressInputs(target, hints, form); err == nil {
		t.Fatal("approved allocation without address authority confirmation")
	}
	form.Set("allocation_confirmed", "yes")
	review, err := workloadAddressInputs(target, hints, form)
	if err != nil || review.Name != "oikela-validation-101" || review.Network != hints.CIDR || review.Gateway != hints.Gateway {
		t.Fatalf("failed to use reviewed defaults: %+v: %v", review, err)
	}
	if _, err := proxmox.SelectStaticIPv4(review.Network, review.Gateway, review.Requested, review.Reservations, nil); err == nil {
		t.Fatal("accepted an address in Proxmox's DHCP range")
	}
	form.Set("address", "10.77.30.151")
	review, err = workloadAddressInputs(target, hints, form)
	if got, err := proxmox.SelectStaticIPv4(review.Network, review.Gateway, review.Requested, review.Reservations, nil); err != nil || got != "10.77.30.151/24" {
		t.Fatalf("rejected supplied reservation: %q: %v", got, err)
	}
}

func TestWorkloadBootstrapHintsRequireSameNetwork(t *testing.T) {
	dir := t.TempDir()
	target := proxmox.EnrollmentTarget{Origin: "https://pve.example", Node: "pve", Zone: "zone", Bridge: "test"}
	previous := proxmox.EnrollmentPreferences{EnrollmentTarget: target, Network: &proxmox.NetworkDetails{CIDR: "10.0.0.0/24"}}
	data, err := json.Marshal(previous)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "storage-preferences.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if got := workloadNetworkHints(dir, target, proxmox.NetworkDetails{}); got.CIDR != previous.Network.CIDR {
		t.Fatal("ignored matching bootstrap selection")
	}
	target.Bridge = "other"
	if got := workloadNetworkHints(dir, target, proxmox.NetworkDetails{}); got.CIDR != "" {
		t.Fatal("reused the bootstrap subnet from another network")
	}
}
