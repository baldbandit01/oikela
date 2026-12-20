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

// Compare native workload plans using a synthetic issuer. The provider's
// clock, grant visibility and revocation behavior are fixture assumptions.
func TestInterruptedWorkloadRotation(t *testing.T) {
	for _, kind := range []string{"qemu", "lxc"} {
		for _, lifetime := range []string{"persistent", "job"} {
			t.Run(kind+"/"+lifetime, func(t *testing.T) {
				plan := syntheticWorkloadPlan(kind)
				review := func(p WorkloadPlan) WorkloadReview {
					t.Helper()
					r, err := p.Review()
					if err != nil {
						t.Fatal(err)
					}
					return r
				}
				old := review(plan)
				plan.VMID++
				next := review(plan)
				plan.Address = "10.77.30.22/24"
				changed := review(plan)
				if changed.Digest == next.Digest {
					t.Fatal("allocation change missing from approval")
				}
				type issued struct {
					grants  []Grant
					expires int
				}
				grants := map[string]issued{}
				tick := 0
				issue := func(key string, scope []Grant) {
					if _, ok := grants[key]; ok {
						t.Fatal("duplicate issuance")
					}
					g := issued{grants: scope}
					if lifetime == "job" {
						g.expires = tick + 1
					}
					grants[key] = g
				}
				transport := rehearsalTransport(func(req *http.Request) (*http.Response, error) {
					if req.Method != "GET" || req.URL.Path != "/api2/json/access/permissions" {
						t.Fatal("unexpected request")
					}
					w := httptest.NewRecorder()
					for key, g := range grants {
						if req.Header.Get("Authorization") != "PVEAPIToken="+key {
							continue
						}
						if g.expires != 0 && tick >= g.expires {
							break
						}
						effective := map[string]map[string]int{}
						for _, grant := range g.grants {
							effective[grant.Path] = map[string]int{}
							for _, priv := range grant.Privileges {
								effective[grant.Path][priv] = 0
							}
						}
						if err := json.NewEncoder(w).Encode(map[string]any{"data": effective}); err != nil {
							t.Fatal(err)
						}
						return w.Result(), nil
					}
					w.WriteHeader(http.StatusForbidden)
					return w.Result(), nil
				})
				check := func(key string, want WorkloadReview, allowed bool) {
					t.Helper()
					client := Reader{origin: want.Plan.Origin, token: key, client: &http.Client{Transport: transport}}
					err := client.VerifyGrants(t.Context(), want.Grants)
					if (err == nil) != allowed {
						t.Fatalf("scope check for %s on guest %d, expected success=%t: %v", key, want.Plan.VMID, allowed, err)
					}
				}
				issue("original", old.Grants)
				check("original", old, true)
				check("original", next, false)
				// Controller lost before the revoke arrives. No issuer is available.
				tick++
				check("original", old, lifetime == "persistent")
				check("replacement", next, false)
				// Separate issuer returns. A fresh key alone cannot prove revocation.
				issue("replacement", next.Grants)
				check("replacement", next, true)
				check("original", old, lifetime == "persistent")
				delete(grants, "original") // acknowledgement lost after provider commit
				check("original", old, false)
				check("replacement", old, false)
				check("replacement", next, true)
				// Equal ACLs cover distinct plans. Rebinding must also compare approved intent.
				check("replacement", changed, true)
				excessive := append([]Grant{{Path: "/access", Privileges: []string{"Sys.Modify"}}}, next.Grants...)
				issue("overbroad", excessive)
				check("overbroad", next, false)
				delete(grants, "replacement")
				check("replacement", next, false)
			})
		}
	}
}
