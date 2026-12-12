package proxmox

import (
	"context"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"testing"
)

func TestReviewManagedSegmentReadsHostAndSDNAllocations(t *testing.T) {
	for _, tc := range []struct {
		name, vnets, allocation string
		wantError               string
	}{
		{"free", `[{"vnet":"existing"}]`, "10.244.6.0/28", ""},
		{"host overlap", `[{"vnet":"existing"}]`, "10.245.7.0/28", "overlaps"},
		{"SDN overlap", `[{"vnet":"existing"}]`, "172.29.51.0/28", "overlaps"},
		{"pending SDN", `[{"vnet":"existing","state":"changed"}]`, "10.244.6.0/28", "pending"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := NewReader("https://pve.example:8006", "audit@pve!fixture=secret", nil)
			if err != nil {
				t.Fatal(err)
			}
			responses := map[string]string{
				"/nodes/pve-lab/network":                        `[{"iface":"vmbr1","cidr":"10.245.7.1/24"}]`,
				"/cluster/sdn/zones?pending=1":                  `[{"zone":"house"}]`,
				"/cluster/sdn/vnets?pending=1":                  tc.vnets,
				"/cluster/sdn/vnets/existing/subnets?pending=1": `[{"cidr":"172.29.51.0/24"}]`,
			}
			r.client.Transport = transportFunc(func(req *http.Request) (*http.Response, error) {
				if req.Method != http.MethodGet {
					t.Fatalf("preview made a %s request", req.Method)
				}
				body, ok := responses[strings.TrimPrefix(req.URL.RequestURI(), "/api2/json")]
				if !ok {
					t.Fatalf("unexpected request %s", req.URL)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":` + body + `}`))}, nil
			})
			plan, err := r.ReviewManagedSegment(context.Background(), "pve-lab", "abcdef0123456789abcdef01", netip.MustParsePrefix(tc.allocation))
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("wanted %q, got %v", tc.wantError, err)
				}
			} else if err != nil || plan.Subnet.String() != tc.allocation {
				t.Fatalf("unexpected preview %+v, %v", plan, err)
			}
		})
	}
}

func TestManagedSegmentRequiresDelegationAndPreservesExistingNetworks(t *testing.T) {
	const operation = "abcdef0123456789abcdef01"
	delegated := netip.MustParsePrefix("10.244.6.0/28")
	plan, err := PlanManagedSegment("pve-lab", operation, delegated, []netip.Prefix{netip.MustParsePrefix("172.30.0.0/16")}, []string{"vmbr0", "vmbr1"})
	if err != nil || plan.Zone != "ozabcdef" || plan.VNet != "ovabcdef" || plan.Gateway.String() != "10.244.6.1" || plan.Household.String() != "10.244.6.2" {
		t.Fatalf("unexpected additive plan %+v, %v", plan, err)
	}
	for _, overlap := range []string{"10.244.0.0/16", "10.244.6.8/29", "10.244.6.0/28"} {
		if _, err := PlanManagedSegment("pve-lab", operation, delegated, []netip.Prefix{netip.MustParsePrefix(overlap)}, nil); err == nil {
			t.Errorf("accepted overlap %s", overlap)
		}
	}
	for _, invalid := range []string{"8.8.8.0/24", "100.64.0.0/24", "10.244.6.1/28", "10.244.6.0/30", "fd00::/64"} {
		if _, err := PlanManagedSegment("pve-lab", operation, netip.MustParsePrefix(invalid), nil, nil); err == nil {
			t.Errorf("accepted invalid allocation %s", invalid)
		}
	}
	if _, err := PlanManagedSegment("pve-lab", operation, delegated, nil, []string{plan.VNet}); err == nil {
		t.Fatal("adopted an occupied provider name")
	}
}
