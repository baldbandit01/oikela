package managedhome

import (
	"context"
	"errors"
	"testing"
)

type fakeManagedNetworkAgent struct {
	observation        ManagedNetworkObservation
	state              ManagedNetworkState
	creates            int
	failBefore         bool
	failAfter          bool
	missingLink        bool
	missingRoute       bool
	extraBridgeAddress bool
}

func (a *fakeManagedNetworkAgent) Observe(context.Context) (ManagedNetworkObservation, error) {
	return a.observation, nil
}

func (a *fakeManagedNetworkAgent) Create(_ context.Context, plan ManagedNetworkPlan) error {
	a.creates++
	if a.failBefore {
		return errors.New("no effect")
	}
	owned := true
	a.observation.Networks = append(a.observation.Networks, ManagedIncusNetwork{
		Name: plan.NetworkName, Type: "bridge", Status: "Created", Description: "oikela:" + plan.ObservationDigest,
		Managed: &owned, Config: map[string]string{"ipv4.address": "10.231.24.1/24", "ipv4.dhcp": "true", "ipv4.nat": "false", "ipv6.address": "none"},
	})
	if !a.missingLink {
		addresses := []string{"10.231.24.1"}
		if a.extraBridgeAddress {
			addresses = append(addresses, "10.231.24.2")
		}
		a.observation.Links = append(a.observation.Links, ManagedHostLink{Name: plan.NetworkName, Type: "ether", IPv4: addresses})
	}
	if !a.missingRoute {
		a.observation.Routes = append(a.observation.Routes, ManagedHostRoute{Destination: "10.231.24.0/24", Device: plan.NetworkName})
	}
	a.state = ManagedNetworkState{Name: plan.NetworkName, Type: "bridge", Status: "Created",
		Description: "oikela:" + plan.ObservationDigest, Managed: &owned,
		Config: map[string]string{"ipv4.address": "10.231.24.1/24", "ipv4.dhcp": "true", "ipv4.nat": "false", "ipv6.address": "none"}}
	if a.failAfter {
		return errors.New("lost response")
	}
	return nil
}

func (a *fakeManagedNetworkAgent) Readback(context.Context, ManagedNetworkPlan) (ManagedNetworkState, error) {
	return a.state, nil
}

func managedNetworkApplyFixture(t *testing.T) (ManagedNetworkPlan, *fakeManagedNetworkAgent, *fakeMirrorStore) {
	t.Helper()
	observation := managedNetworkFixture()
	plan, err := ReviewManagedNetwork(observation)
	if err != nil {
		t.Fatal(err)
	}
	return plan, &fakeManagedNetworkAgent{observation: observation}, &fakeMirrorStore{}
}

func TestManagedNetworkApplyAndIdenticalReplay(t *testing.T) {
	plan, agent, store := managedNetworkApplyFixture(t)
	if err := ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err != nil {
		t.Fatal(err)
	}
	if agent.creates != 1 || store.record.Phase != "done" || store.record.Allocation != "10.231.24.1/24" || store.saves != 2 {
		t.Fatal("network was not verified after one durable create")
	}
	if err := ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err != nil {
		t.Fatal(err)
	}
	if agent.creates != 1 || store.saves != 2 {
		t.Fatal("identical replay created or saved again")
	}
	changed := plan
	changed.UpstreamGateway = "192.0.2.2"
	if err := ApplyManagedNetworkPlan(context.Background(), changed, changed.ObservationDigest, agent, store); err == nil {
		t.Fatal("changed plan reused the operation journal")
	}
}

func TestManagedNetworkApplyRemembersVerifiedAllocation(t *testing.T) {
	plan, agent, store := managedNetworkApplyFixture(t)
	if err := ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err != nil {
		t.Fatal(err)
	}
	agent.state.Config["ipv4.address"] = "10.231.25.1/24"
	agent.observation.Links[len(agent.observation.Links)-1].IPv4 = []string{"10.231.25.1"}
	agent.observation.Routes[len(agent.observation.Routes)-1].Destination = "10.231.25.0/24"
	if err := ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil ||
		agent.creates != 1 || store.saves != 2 || store.record.Allocation != "10.231.24.1/24" {
		t.Fatal("coordinated renumbering was accepted as the original allocation")
	}
}

func TestManagedNetworkApplyRefusesExtraBridgeAddressOnCreateAndDoneReplay(t *testing.T) {
	plan, agent, store := managedNetworkApplyFixture(t)
	agent.extraBridgeAddress = true
	if err := ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil ||
		agent.creates != 1 || store.saves != 1 || store.record.Phase != "applying" {
		t.Fatal("extra bridge address passed initial creation")
	}
	plan, agent, store = managedNetworkApplyFixture(t)
	if err := ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err != nil {
		t.Fatal(err)
	}
	agent.observation.Links[len(agent.observation.Links)-1].IPv4 = append(
		agent.observation.Links[len(agent.observation.Links)-1].IPv4, "10.231.24.2")
	if err := ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil ||
		agent.creates != 1 || store.saves != 2 || store.record.Phase != "done" {
		t.Fatal("extra bridge address passed completed replay")
	}
}

func TestManagedNetworkApplyRefusesUnapprovedOrUnowned(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*ManagedNetworkPlan, *fakeManagedNetworkAgent)
	}{
		{"wrong approval", func(p *ManagedNetworkPlan, _ *fakeManagedNetworkAgent) { p.ObservationDigest = "" }},
		{"changed config", func(p *ManagedNetworkPlan, _ *fakeManagedNetworkAgent) { p.Config["ipv4.nat"] = "true" }},
		{"changed upstream", func(_ *ManagedNetworkPlan, a *fakeManagedNetworkAgent) { a.observation.Routes[0].Gateway = "192.0.2.2" }},
		{"changed unrelated route", func(_ *ManagedNetworkPlan, a *fakeManagedNetworkAgent) {
			a.observation.Routes[1].Destination = "198.51.100.0/24"
		}},
		{"changed unrelated link", func(_ *ManagedNetworkPlan, a *fakeManagedNetworkAgent) { a.observation.Links[0].Name = "other" }},
		{"unowned existing name", func(p *ManagedNetworkPlan, a *fakeManagedNetworkAgent) {
			owned := true
			a.observation.Networks = append(a.observation.Networks, ManagedIncusNetwork{Name: p.NetworkName, Type: "bridge", Managed: &owned})
		}},
		{"partial link", func(p *ManagedNetworkPlan, a *fakeManagedNetworkAgent) {
			a.observation.Links = append(a.observation.Links, ManagedHostLink{Name: p.NetworkName})
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, agent, store := managedNetworkApplyFixture(t)
			test.change(&plan, agent)
			if err := ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil || agent.creates != 0 {
				t.Fatal("uncertain network state was changed")
			}
		})
	}
}

func TestManagedNetworkApplyInterruptedCreate(t *testing.T) {
	plan, agent, store := managedNetworkApplyFixture(t)
	agent.failAfter = true
	if err := ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil || store.record.Phase != "applying" {
		t.Fatal("lost create response did not leave durable intent")
	}
	if err := ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err != nil {
		t.Fatal(err)
	}
	if agent.creates != 1 || store.record.Phase != "done" {
		t.Fatal("retry did not verify the owned network")
	}
}

func TestManagedNetworkApplyRetriesOnlyAfterVerifiedNoEffect(t *testing.T) {
	plan, agent, store := managedNetworkApplyFixture(t)
	agent.failBefore = true
	if err := ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil || store.record.Phase != "applying" {
		t.Fatal("failed create did not preserve intent")
	}
	agent.failBefore = false
	if err := ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err != nil {
		t.Fatal(err)
	}
	if agent.creates != 2 || store.record.Phase != "done" {
		t.Fatal("known no-effect operation was not safely retried")
	}
}

func TestManagedNetworkApplyStopsOnPartialBridgeAfterFailedCreate(t *testing.T) {
	plan, agent, store := managedNetworkApplyFixture(t)
	agent.failBefore = true
	_ = ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store)
	agent.failBefore = false
	agent.observation.Links = append(agent.observation.Links, ManagedHostLink{Name: plan.NetworkName})
	if err := ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil ||
		agent.creates != 1 || store.record.Phase != "applying" {
		t.Fatal("partial bridge was retried automatically")
	}
}

func TestManagedNetworkApplyChecksReviewedHostRoutesAgainstAllocation(t *testing.T) {
	for _, test := range []struct {
		name, route string
		wantSuccess bool
	}{
		{"overlapping host route", "10.231.24.77", false},
		{"unrelated host route", "198.51.100.77", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			observation := managedNetworkFixture()
			observation.Routes = append(observation.Routes, ManagedHostRoute{Destination: test.route, Device: "eth0"})
			plan, err := ReviewManagedNetwork(observation)
			if err != nil {
				t.Fatal(err)
			}
			agent := &fakeManagedNetworkAgent{observation: observation}
			store := &fakeMirrorStore{}
			err = ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store)
			if test.wantSuccess {
				if err != nil || store.record.Phase != "done" {
					t.Fatalf("non-overlap control failed: %v", err)
				}
			} else if err == nil || store.record.Phase != "applying" {
				t.Fatal("original overlapping host route was accepted")
			}
		})
	}
}

func TestManagedNetworkApplyChecksReviewedLinkAddressesAgainstAllocation(t *testing.T) {
	for _, test := range []struct {
		name, address string
		wantSuccess   bool
	}{
		{"conflicting address without main route", "10.231.24.77", false},
		{"non-overlapping address without main route", "198.51.100.77", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			observation := managedNetworkFixture()
			observation.Links = append(observation.Links, ManagedHostLink{Name: "aux0", Type: "ether", IPv4: []string{test.address}})
			plan, err := ReviewManagedNetwork(observation)
			if err != nil {
				t.Fatal(err)
			}
			agent := &fakeManagedNetworkAgent{observation: observation, failAfter: !test.wantSuccess}
			store := &fakeMirrorStore{}
			err = ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store)
			if test.wantSuccess {
				if err != nil || store.record.Phase != "done" {
					t.Fatalf("non-overlapping address was refused: %v", err)
				}
				if err := ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err != nil ||
					agent.creates != 1 || store.saves != 2 {
					t.Fatalf("non-overlapping address did not replay: %v", err)
				}
				return
			}
			if err == nil || store.record.Phase != "applying" {
				t.Fatal("lost response was not preserved for conflict replay")
			}
			if err := ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil ||
				agent.creates != 1 || store.saves != 1 || store.record.Phase != "applying" {
				t.Fatal("unchanged baseline address conflict passed applying replay")
			}
		})
	}
}

func TestManagedNetworkApplyRefusesBaselineAddressChangeOnDoneReplay(t *testing.T) {
	observation := managedNetworkFixture()
	observation.Links = append(observation.Links, ManagedHostLink{Name: "aux0", Type: "ether", IPv4: []string{"198.51.100.77"}})
	plan, err := ReviewManagedNetwork(observation)
	if err != nil {
		t.Fatal(err)
	}
	agent := &fakeManagedNetworkAgent{observation: observation}
	store := &fakeMirrorStore{}
	if err := ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err != nil {
		t.Fatal(err)
	}
	agent.observation.Links[2].IPv4 = []string{"10.231.24.77"}
	if err := ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil ||
		agent.creates != 1 || store.saves != 2 || store.record.Phase != "done" {
		t.Fatal("changed baseline address passed completed replay")
	}
}

func TestManagedNetworkApplyRefusesBadReadback(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*fakeManagedNetworkAgent)
	}{
		{"wrong marker", func(a *fakeManagedNetworkAgent) { a.state.Description = "other" }},
		{"NAT enabled", func(a *fakeManagedNetworkAgent) { a.state.Config["ipv4.nat"] = "true" }},
		{"public range", func(a *fakeManagedNetworkAgent) { a.state.Config["ipv4.address"] = "198.51.100.1/24" }},
		{"overlapping route", func(a *fakeManagedNetworkAgent) {
			a.observation.Routes = append(a.observation.Routes, ManagedHostRoute{Destination: "10.231.24.0/24", Device: "eth0"})
		}},
		{"missing bridge link", func(a *fakeManagedNetworkAgent) {
			a.observation.Links = a.observation.Links[:len(a.observation.Links)-1]
		}},
		{"missing bridge route", func(a *fakeManagedNetworkAgent) {
			a.observation.Routes = a.observation.Routes[:len(a.observation.Routes)-1]
		}},
		{"same-name unrelated link changed address", func(a *fakeManagedNetworkAgent) {
			a.observation.Links[0].IPv4 = []string{"127.0.0.2"}
		}},
		{"same-name unmanaged network changed config", func(a *fakeManagedNetworkAgent) {
			a.observation.Networks[0].Config = map[string]string{"other": "changed"}
		}},
		{"network endpoint", func(a *fakeManagedNetworkAgent) {
			a.state.Config["ipv4.address"] = "10.231.24.0/24"
			a.observation.Links[len(a.observation.Links)-1].IPv4 = []string{"10.231.24.0"}
		}},
		{"broadcast endpoint", func(a *fakeManagedNetworkAgent) {
			a.state.Config["ipv4.address"] = "10.231.24.255/24"
			a.observation.Links[len(a.observation.Links)-1].IPv4 = []string{"10.231.24.255"}
		}},
		{"missing bridge address", func(a *fakeManagedNetworkAgent) {
			a.observation.Links[len(a.observation.Links)-1].IPv4 = nil
		}},
		{"extra bridge address", func(a *fakeManagedNetworkAgent) {
			a.observation.Links[len(a.observation.Links)-1].IPv4 = append(
				a.observation.Links[len(a.observation.Links)-1].IPv4, "10.231.24.2")
		}},
		{"extra bridge route", func(a *fakeManagedNetworkAgent) {
			a.observation.Routes = append(a.observation.Routes, ManagedHostRoute{Destination: "198.51.100.0/24", Device: "oikela0"})
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, agent, store := managedNetworkApplyFixture(t)
			agent.failAfter = true
			_ = ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store)
			test.change(agent)
			if err := ApplyManagedNetworkPlan(context.Background(), plan, plan.ObservationDigest, agent, store); err == nil ||
				agent.creates != 1 || store.saves != 1 || store.record.Phase != "applying" {
				t.Fatal("unverified bridge was adopted or recreated")
			}
		})
	}
}
