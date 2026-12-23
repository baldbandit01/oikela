package managedhome

import (
	"encoding/json"
	"strings"
	"testing"
)

func managedNetworkFixture() ManagedNetworkObservation {
	host, _, _ := freshPairFixture()
	host.IncusPresent = true
	unmanaged := false
	instanceCount := 0
	return ManagedNetworkObservation{
		Host: host, ServerName: host.Name, InstanceCount: &instanceCount,
		Networks: []ManagedIncusNetwork{
			{Name: "lo", Type: "loopback", Managed: &unmanaged}, {Name: "eth0", Type: "physical", Managed: &unmanaged},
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
		{"existing managed network", func(o *ManagedNetworkObservation) { managed := true; o.Networks[1].Managed = &managed }},
		{"unknown networks", func(o *ManagedNetworkObservation) { o.Networks = nil }},
		{"unknown ownership", func(o *ManagedNetworkObservation) { o.Networks[1].Managed = nil }},
		{"name collision", func(o *ManagedNetworkObservation) { o.Networks[1].Name = "oikela0" }},
		{"host route name collision", func(o *ManagedNetworkObservation) { o.Routes[1].Device = "oikela0" }},
		{"unknown host route", func(o *ManagedNetworkObservation) { o.Routes[1].Destination = "unknown" }},
		{"host name collision", func(o *ManagedNetworkObservation) { o.Links[0].Name = "oikela0" }},
		{"duplicate unrelated host links", func(o *ManagedNetworkObservation) {
			o.Links = append(o.Links, ManagedHostLink{Name: "aux0"}, ManagedHostLink{Name: "aux0"})
		}},
		{"duplicate network", func(o *ManagedNetworkObservation) { o.Networks[1].Name = "lo" }},
		{"no default route", func(o *ManagedNetworkObservation) { o.Routes = o.Routes[1:] }},
		{"two default routes", func(o *ManagedNetworkObservation) { o.Routes = append(o.Routes, o.Routes[0]) }},
		{"unobserved upstream", func(o *ManagedNetworkObservation) { o.Routes[0].Device = "missing" }},
		{"no upstream gateway", func(o *ManagedNetworkObservation) { o.Routes[0].Gateway = "" }},
		{"malformed gateway", func(o *ManagedNetworkObservation) { o.Routes[0].Gateway = "unknown" }},
		{"IPv6 gateway", func(o *ManagedNetworkObservation) { o.Routes[0].Gateway = "2001:db8::1" }},
		{"unspecified gateway", func(o *ManagedNetworkObservation) { o.Routes[0].Gateway = "0.0.0.0" }},
		{"no IPv4", func(o *ManagedNetworkObservation) { o.Links[1].IPv4 = nil }},
		{"unknown unrelated IPv4", func(o *ManagedNetworkObservation) { o.Links[0].IPv4 = []string{"unknown"} }},
		{"bad MAC", func(o *ManagedNetworkObservation) { o.Links[1].MAC = "unknown" }},
		{"server mismatch", func(o *ManagedNetworkObservation) { o.ServerName = "remote" }},
		{"wrong host role", func(o *ManagedNetworkObservation) { o.Host.ZFSPresent = true }},
		{"unknown instance inventory", func(o *ManagedNetworkObservation) { o.InstanceCount = nil }},
		{"existing workload", func(o *ManagedNetworkObservation) { count := 1; o.InstanceCount = &count }},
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

func TestManagedNetworkReviewRefusesSavedUnknownOwnership(t *testing.T) {
	observation := managedNetworkFixture()
	encoded, err := json.Marshal(observation)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := json.Unmarshal(encoded, &saved); err != nil {
		t.Fatal(err)
	}
	networks := saved["Networks"].([]any)
	delete(networks[0].(map[string]any), "Managed")
	for _, value := range []any{nil, networks} {
		saved["Networks"] = value
		encoded, err := json.Marshal(saved)
		if err != nil {
			t.Fatal(err)
		}
		var restored ManagedNetworkObservation
		if err := json.Unmarshal(encoded, &restored); err != nil {
			t.Fatal(err)
		}
		if _, err := ReviewManagedNetwork(restored); err == nil {
			t.Fatal("saved unknown network ownership was accepted")
		}
	}
}
