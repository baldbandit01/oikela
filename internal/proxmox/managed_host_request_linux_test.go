//go:build linux

package proxmox

import (
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
)

func TestManagedHostRequestAcceptsOnlyBoundActionsAndIntent(t *testing.T) {
	intent := ManagedHostIntent{Node: "home", Operation: "abcdef0123456789abcdef01", Allocation: netip.MustParsePrefix("10.244.6.0/28"), VMID: 9147}
	for _, action := range []string{"apply", "status", "cancel", "recover", "authorize", "shell"} {
		data, err := json.Marshal(ManagedHostRequest{Action: action, Intent: intent})
		if err != nil {
			t.Fatal(err)
		}
		req, err := decodeManagedHostRequest(strings.NewReader(string(data)))
		if action == "apply" || action == "status" || action == "cancel" {
			if err != nil || req.Intent != intent || req.Action != action {
				t.Fatalf("valid %s request failed: %v", action, err)
			}
		} else if err == nil {
			t.Fatalf("accepted unsupported request action %s", action)
		}
	}
	data, err := json.Marshal(ManagedHostRequest{Action: "apply", Intent: intent})
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{string(data) + " {}", string(data) + strings.Repeat(" ", 4096), strings.TrimSuffix(string(data), "}") + `,"Command":"anything"}`} {
		if _, err := decodeManagedHostRequest(strings.NewReader(invalid)); err == nil {
			t.Fatal("accepted malformed request")
		}
	}
}
