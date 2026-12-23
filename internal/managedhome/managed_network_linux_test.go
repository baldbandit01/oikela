//go:build linux

package managedhome

import (
	"encoding/json"
	"testing"
)

func TestManagedNetworkInventoryRequiresKnownArrays(t *testing.T) {
	networks := `[{"name":"eth0","type":"physical","managed":false}]`
	links := `[{"ifname":"eth0","link_type":"ether","address":"02:00:00:00:00:11","addr_info":[{"local":"192.0.2.11","scope":"global","family":"inet"},{"local":"fe80::1","scope":"link","family":"inet6"}]}]`
	routes := `[{"dst":"default","gateway":"192.0.2.1","dev":"eth0"}]`
	parsed, selected, routeRows, err := parseManagedNetworkSources([]byte(networks), []byte(links), []byte(routes))
	if err != nil || len(parsed) != 1 || len(selected) != 1 || len(routeRows) != 1 || selected[0].IPv4[0] != "192.0.2.11" {
		t.Fatalf("valid private network inventory was not parsed: %v", err)
	}
	for _, test := range []struct{ name, networks, links, routes string }{
		{"network ownership missing", `[{"name":"eth0","type":"physical"}]`, links, routes},
		{"network ownership null", `[{"name":"eth0","type":"physical","managed":null}]`, links, routes},
		{"network null", `null`, links, routes},
		{"link null", networks, `null`, routes},
		{"route null", networks, links, `null`},
		{"empty network output", ``, links, routes},
		{"network object", `{}`, links, routes},
		{"route missing identity", networks, links, `[{}]`},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, _, _, err := parseManagedNetworkSources([]byte(test.networks), []byte(test.links), []byte(test.routes)); err == nil {
				t.Fatal("unknown network inventory was interpreted as empty")
			}
		})
	}
	emptyNetworks, _, _, err := parseManagedNetworkSources([]byte(`[]`), []byte(links), []byte(routes))
	if err != nil || emptyNetworks == nil || len(emptyNetworks) != 0 {
		t.Fatalf("valid empty network inventory was lost: %v", err)
	}
	observation := managedNetworkFixture()
	observation.Networks = emptyNetworks
	encoded, err := json.Marshal(observation)
	if err != nil {
		t.Fatal(err)
	}
	var restored ManagedNetworkObservation
	if err := json.Unmarshal(encoded, &restored); err != nil || restored.Networks == nil {
		t.Fatal("empty network inventory did not survive a JSON round trip")
	}
	if _, err := ReviewManagedNetwork(restored); err != nil {
		t.Fatalf("known empty network inventory was refused: %v", err)
	}
}

func TestManagedNetworkInstanceInventoryMustBeKnown(t *testing.T) {
	for _, value := range []string{"", "null", "{}", "[null]", "[1]"} {
		if _, err := parseManagedNetworkInstanceCount([]byte(value)); err == nil {
			t.Fatalf("unknown instance inventory %q was accepted", value)
		}
	}
	if count, err := parseManagedNetworkInstanceCount([]byte(`[]`)); err != nil || count != 0 {
		t.Fatal("empty instance inventory was not recognized")
	}
	if count, err := parseManagedNetworkInstanceCount([]byte(`[{"name":"example"}]`)); err != nil || count != 1 {
		t.Fatal("existing instance was not counted")
	}
}
