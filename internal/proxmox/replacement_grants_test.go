package proxmox

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Exercise the production scope check against a synthetic provider clock.
// Expiry and revocation are assumptions to qualify on the actual provider.
func TestReplacementGrantLifetime(t *testing.T) {
	type grant struct {
		target  EnrollmentTarget
		expires time.Time
		revoked bool
	}
	old := EnrollmentTarget{Origin: "https://provider.example", Node: "node", VMID: 9913, Zone: "zone", Bridge: "dev", DiskStorage: "disks", ImageStorage: "staging"}
	next := old
	next.VMID++
	now := time.Unix(100, 0)
	records := map[string]grant{
		"persistent": {target: old},
		"job":        {target: old, expires: now.Add(time.Minute)},
	}
	transport := rehearsalTransport(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		if r.Method != "GET" || r.URL.Path != "/api2/json/access/permissions" {
			t.Fatal("unexpected provider call")
		}
		for key, g := range records {
			if r.Header.Get("Authorization") != "PVEAPIToken="+key || g.revoked || (!g.expires.IsZero() && !now.Before(g.expires)) {
				continue
			}
			permissions := map[string]map[string]int{}
			for _, scope := range g.target.ManagementGrants() {
				permissions[scope.Path] = map[string]int{}
				for _, priv := range scope.Privileges {
					permissions[scope.Path][priv] = 0
				}
			}
			if err := json.NewEncoder(w).Encode(map[string]any{"data": permissions}); err != nil {
				t.Fatal(err)
			}
			return w.Result(), nil
		}
		w.WriteHeader(http.StatusForbidden)
		return w.Result(), nil
	})
	check := func(key string, target EnrollmentTarget, allowed bool) {
		t.Helper()
		// Reopen without the prior controller's session on every attempt.
		client := Reader{origin: target.Origin, token: key, client: &http.Client{Transport: transport}}
		err := client.VerifyGrants(context.Background(), target.ManagementGrants())
		if (err == nil) != allowed {
			t.Fatalf("%s on %d: expected allowed=%v, got %v", key, target.VMID, allowed, err)
		}
	}
	for _, key := range []string{"persistent", "job"} {
		check(key, old, true)
		check(key, next, false)
	}
	// Controller disappears before revocation reaches the provider.
	now = now.Add(time.Minute)
	check("job", old, false)
	check("persistent", old, true)
	// Lost acknowledgment after provider-side revocation.
	records["persistent"] = grant{target: old, revoked: true}
	check("persistent", old, false)
	check("replacement", next, false)
	records["replacement"] = grant{target: next, expires: now.Add(time.Minute)}
	check("replacement", next, true)
	check("replacement", old, false)
	check("persistent", next, false)
	now = now.Add(time.Minute)
	check("replacement", next, false)
}
