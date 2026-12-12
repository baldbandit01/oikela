package resident

import (
	"encoding/json"
	"net/netip"
	"os"
	"testing"

	"oikela/internal/proxmox"
)

func TestAdoptNetworkPlanRejectsInvalidAndConflictingReservations(t *testing.T) {
	for _, plan := range []string{
		"", "192.0.2.20 192.0.2.1", "2001:db8::4/64 2001:db8::1",
		"192.0.2.20/24 192.0.3.1", "192.0.2.1/24 192.0.2.1",
		"192.0.2.20/24 192.0.2.1 192.0.2.10-192.0.2.50",
		"192.0.2.20/24 192.0.2.1 not-an-exclusion",
	} {
		if _, err := adoptNetworkPlan(plan); err == nil {
			t.Errorf("accepted plan %q", plan)
		}
	}
	plan, err := adoptNetworkPlan("192.0.2.20/24\n192.0.2.1\n192.0.2.100-192.0.2.200")
	if err != nil || plan.Subnet != "192.0.2.0/24" || plan.Reserved || plan.OwnerChecked {
		t.Fatalf("unexpected import or unwarranted confirmation: %+v %v", plan, err)
	}
}

// The lab snapshot contains only the live bridge and configured VM addresses.
// It exercises the production import and address selector without enrolling a
// second controller over the addresses of an existing household.
func TestLiveAdoptionInventory(t *testing.T) {
	path := os.Getenv("OIKELA_ADOPTION_INVENTORY")
	if path == "" {
		t.Skip("requires a read-only nested lab inventory")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var inventory struct {
		Bridge    string
		Addresses map[string]string
	}
	if err := json.Unmarshal(data, &inventory); err != nil {
		t.Fatal(err)
	}
	bridge, err := netip.ParsePrefix(inventory.Bridge)
	if err != nil {
		t.Fatal(err)
	}
	own, err := netip.ParsePrefix(inventory.Addresses["101"])
	if err != nil || !bridge.Contains(own.Addr()) {
		t.Fatalf("reviewed household address does not match live bridge: %v", err)
	}
	used := map[netip.Addr]bool{}
	for id, value := range inventory.Addresses {
		if id == "101" {
			continue
		}
		address, err := netip.ParsePrefix(value)
		if err != nil {
			t.Fatal(err)
		}
		used[address.Addr()] = true
	}
	plan, err := adoptNetworkPlan(own.String() + " " + bridge.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := proxmox.SelectStaticIPv4(plan.Subnet, plan.Gateway, plan.Address, plan.Exclusions, used); err != nil || got != own.String() {
		t.Fatalf("existing reserved address did not reconcile: %s %v", got, err)
	}
	conflicting, err := adoptNetworkPlan(inventory.Addresses["103"] + " " + bridge.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := proxmox.SelectStaticIPv4(conflicting.Subnet, conflicting.Gateway, conflicting.Address, conflicting.Exclusions, used); err == nil {
		t.Fatal("adoption accepted the separate repeat household's live address")
	}
	t.Log("live vmbr1 reservation reconciled and separate household address rejected")
}
