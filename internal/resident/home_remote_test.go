package resident

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"testing"
	"time"

	"oikela/internal/household"
)

func TestPrivateRelayRequiresFreshEnrolledOwnerAndIngress(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	peer := netip.MustParseAddr("10.241.3.3")
	other := netip.MustParseAddr("10.241.3.4")
	for _, tc := range []struct {
		name, subject string
		peer          netip.Addr
		when          time.Time
		packets       int
		want          bool
	}{
		{"genuine", "owner", peer, now, 1, true},
		{"other account", "other", peer, now, 1, false},
		{"other device", "owner", other, now, 1, false},
		{"no observed packets", "owner", peer, now, 0, false},
		{"before installation", "owner", peer, now.Add(-31 * time.Minute), 1, false},
		{"stale", "owner", peer, now.Add(-11 * time.Minute), 1, false},
		{"future", "owner", peer, now.Add(time.Minute), 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proof, err := json.Marshal(household.OwnerSourceProof{Subject: tc.subject, Address: tc.peer, VerifiedAt: tc.when})
			if err != nil {
				t.Fatal(err)
			}
			raw := fmt.Sprintf("%s\n{\"nftables\":[{\"counter\":{\"name\":\"household_https\",\"packets\":%d}}]}", proof, tc.packets)
			_, err = verifyPrivateRelayProof([]byte(raw), []netip.Addr{peer}, "owner", now.Add(-30*time.Minute), now)
			if (err == nil) != tc.want {
				t.Fatalf("verify result: %v", err)
			}
		})
	}
}
