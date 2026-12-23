package managedhome

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
)

// ManagedNetworkObservation is private read-only evidence from one selected
// compute host. Interface addresses and routes stay out of public records.
type ManagedNetworkObservation struct {
	Host       FreshHost
	ServerName string
	Networks   []ManagedIncusNetwork
	Links      []ManagedHostLink
	Routes     []ManagedHostRoute
}

type ManagedIncusNetwork struct {
	Name, Type, Status string
	Managed            *bool
	Config             map[string]string
}

type ManagedHostLink struct {
	Name, MAC, Type string
	IPv4            []string
}

type ManagedHostRoute struct {
	Destination, Gateway, Device string
}

type ManagedNetworkPlan struct {
	HostName, MachineID, ServerName, UpstreamName, UpstreamMAC, NetworkName string
	Config                                                                  map[string]string
	ObservationDigest                                                       string
	Steps                                                                   []string
}

func managedNetworkSteps() []string {
	return []string{
		"Confirm the dedicated compute host, its existing networks and the observed upstream interface.",
		"Create a separate Oikela-owned Incus bridge. Incus will select an internal IPv4 range; no household subnet entry is needed.",
		"Keep NAT and IPv6 disabled. Verify the chosen range, effective route and unchanged upstream connection before attaching any home workload.",
	}
}

// ReviewManagedNetwork makes no network change. It refuses existing managed
// networks because this initial fresh-host profile has no adoption contract.
func ReviewManagedNetwork(observation ManagedNetworkObservation) (ManagedNetworkPlan, error) {
	host := observation.Host
	if host.Name == "" || host.MachineID == "" || host.OSID != "debian" || host.VersionID != "13" ||
		host.Architecture != "x86_64" || !host.IncusPresent || host.ZFSPresent || observation.ServerName != host.Name {
		return ManagedNetworkPlan{}, fmt.Errorf("select the dedicated Debian 13 Incus compute host")
	}
	seen := map[string]bool{}
	if observation.Networks == nil {
		return ManagedNetworkPlan{}, fmt.Errorf("Incus network inventory is unknown")
	}
	for _, network := range observation.Networks {
		if network.Name == "" || network.Managed == nil || seen[network.Name] || *network.Managed || network.Name == "oikela0" {
			return ManagedNetworkPlan{}, fmt.Errorf("existing or ambiguous Incus network needs separate reconciliation")
		}
		seen[network.Name] = true
	}
	defaultRoute := ManagedHostRoute{}
	count := 0
	for _, route := range observation.Routes {
		if route.Destination == "default" {
			defaultRoute = route
			count++
		}
	}
	if count != 1 || defaultRoute.Device == "" || defaultRoute.Gateway == "" {
		return ManagedNetworkPlan{}, fmt.Errorf("one verified upstream route is required")
	}
	gateway, err := netip.ParseAddr(defaultRoute.Gateway)
	if err != nil || !gateway.Is4() || !gateway.IsGlobalUnicast() {
		return ManagedNetworkPlan{}, fmt.Errorf("a usable IPv4 upstream gateway is required")
	}
	links := 0
	upstream := ManagedHostLink{}
	seenLinks := map[string]bool{}
	for _, link := range observation.Links {
		if link.Name == "" || link.Name == "oikela0" || seenLinks[link.Name] {
			return ManagedNetworkPlan{}, fmt.Errorf("host interface names are ambiguous")
		}
		seenLinks[link.Name] = true
		if link.Name == defaultRoute.Device {
			upstream = link
			links++
		}
	}
	if links != 1 || upstream.Type != "ether" || upstream.MAC == "" {
		return ManagedNetworkPlan{}, fmt.Errorf("the upstream interface could not be verified")
	}
	mac, err := net.ParseMAC(upstream.MAC)
	if err != nil || len(mac) != 6 {
		return ManagedNetworkPlan{}, fmt.Errorf("the upstream hardware identity is ambiguous")
	}
	globalIPv4 := false
	for _, value := range upstream.IPv4 {
		addr, err := netip.ParseAddr(value)
		if err == nil && addr.Is4() && addr.IsGlobalUnicast() {
			globalIPv4 = true
		}
	}
	if !globalIPv4 {
		return ManagedNetworkPlan{}, fmt.Errorf("the upstream interface has no usable IPv4 address")
	}
	input, err := json.Marshal(observation)
	if err != nil {
		return ManagedNetworkPlan{}, err
	}
	sum := sha256.Sum256(input)
	return ManagedNetworkPlan{HostName: host.Name, MachineID: host.MachineID,
		ServerName: observation.ServerName, UpstreamName: upstream.Name, UpstreamMAC: upstream.MAC,
		NetworkName: "oikela0", Config: map[string]string{
			"ipv4.address": "auto", "ipv4.dhcp": "true", "ipv4.nat": "false", "ipv6.address": "none",
		}, ObservationDigest: hex.EncodeToString(sum[:]), Steps: managedNetworkSteps()}, nil
}
