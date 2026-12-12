//go:build linux

package proxmox

import (
	"context"
	"encoding/json"
	"net/netip"
	"slices"
	"strings"
	"testing"
)

func TestManagedGatewayRequiresExactAppliedAddress(t *testing.T) {
	plan, err := PlanManagedSegment("pve-lab", "abcdef0123456789abcdef01", netip.MustParsePrefix("10.244.6.0/28"), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		addresses string
		valid     bool
	}{
		{`[{"local":"10.244.6.1","prefixlen":28}]`, true},
		{`[{"local":"10.244.6.2","prefixlen":28}]`, false},
		{`[{"local":"10.244.6.1","prefixlen":24}]`, false},
		{`[{"local":"10.244.6.1","prefixlen":28},{"local":"10.244.6.2","prefixlen":28}]`, false},
	} {
		run := func(_ context.Context, program string, args ...string) ([]byte, error) {
			if program != "ip" || !slices.Equal(args, []string{"-j", "-4", "addr", "show", "dev", plan.VNet}) {
				t.Fatal("unexpected gateway verification command")
			}
			return []byte(`[{"ifname":"ovabcdef","addr_info":` + test.addresses + `}]`), nil
		}
		if err := verifyManagedGateway(t.Context(), run, plan); (err == nil) != test.valid {
			t.Errorf("gateway evidence %s, unexpected result %v", test.addresses, err)
		}
	}
}

func TestManagedResultNeverReturnsProviderLock(t *testing.T) {
	record := managedHostRecord{Token: "provider-lock-credential", Phase: "awaiting-access"}
	result, err := json.Marshal(record.result())
	if err != nil || strings.Contains(string(result), record.Token) || strings.Contains(string(result), "Token") {
		t.Fatalf("provider lock credential escaped the host record")
	}
}
