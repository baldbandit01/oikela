package managedhome

import (
	"strings"
	"testing"
)

func managedNetworkFixture() ManagedNetworkObservation {
	host, _, _ := freshPairFixture()
	host.IncusPresent = true
	return ManagedNetworkObservation{
		Host: host, ServerName: host.Name,
		Networks: []ManagedIncusNetwork{
			{Name: "lo", Type: "loopback"}, {Name: "eth0", Type: "physical"},
		},
		Links: []ManagedHostLink{
			{Name: "lo", Type: "loopback", IPv4: []string{"127.0.0.1"}},
			{Name: "eth0", MAC: "02:00:00:00:00:11", Type: "ether", IPv4: []string{"192.0.2.11"}},
		},
		Routes: []ManagedHostRoute{
			{Destination: "default", Gateway: "192.0.2.1", Device: "eth0"},
			{Destination: "192.0.2.0/24", Device: "eth0"},
		},
	}
}

func TestManagedNetworkReviewExplainsAutomaticIsolatedNetwork(t *testing.T) {
	observation := managedNetworkFixture()
	plan, err := ReviewManagedNetwork(observation)
	if err != nil {
		t.Fatal(err)
	}
	if plan.NetworkName != "oikela0" || plan.UpstreamName != "eth0" || len(plan.ObservationDigest) != 64 ||
		plan.Config["ipv4.address"] != "auto" || plan.Config["ipv4.nat"] != "false" ||
		!strings.Contains(strings.Join(plan.Steps, " "), "no household subnet entry") {
		t.Fatal("network preview omitted identity, isolation or consumer impact")
	}
	observation.Links[1].IPv4[0] = "192.0.2.12"
	changed, err := ReviewManagedNetwork(observation)
	if err != nil || changed.ObservationDigest == plan.ObservationDigest {
		t.Fatal("changed upstream address reused the reviewed digest")
	}
}

func TestManagedNetworkReviewRefusesUnclearOrAdoptedState(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*ManagedNetworkObservation)
	}{
		{"existing managed network", func(o *ManagedNetworkObservation) { o.Networks[1].Managed = true }},
		{"name collision", func(o *ManagedNetworkObservation) { o.Networks[1].Name = "oikela0" }},
		{"duplicate network", func(o *ManagedNetworkObservation) { o.Networks[1].Name = "lo" }},
		{"no default route", func(o *ManagedNetworkObservation) { o.Routes = o.Routes[1:] }},
		{"two default routes", func(o *ManagedNetworkObservation) { o.Routes = append(o.Routes, o.Routes[0]) }},
		{"unobserved upstream", func(o *ManagedNetworkObservation) { o.Routes[0].Device = "missing" }},
		{"no upstream gateway", func(o *ManagedNetworkObservation) { o.Routes[0].Gateway = "" }},
		{"no IPv4", func(o *ManagedNetworkObservation) { o.Links[1].IPv4 = nil }},
		{"bad MAC", func(o *ManagedNetworkObservation) { o.Links[1].MAC = "unknown" }},
		{"server mismatch", func(o *ManagedNetworkObservation) { o.ServerName = "remote" }},
		{"wrong host role", func(o *ManagedNetworkObservation) { o.Host.ZFSPresent = true }},
	} {
		t.Run(test.name, func(t *testing.T) {
			observation := managedNetworkFixture()
			test.change(&observation)
			if _, err := ReviewManagedNetwork(observation); err == nil {
				t.Fatal("uncertain network state was reviewed")
			}
		})
	}
}
