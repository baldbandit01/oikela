package managedhome

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"sort"
)

// ManagedNetworkObservation is private read-only evidence from one selected
// compute host. Interface addresses and routes stay out of public records.
type ManagedNetworkObservation struct {
	Host          FreshHost
	ServerName    string
	InstanceCount *int
	Networks      []ManagedIncusNetwork
	Links         []ManagedHostLink
	Routes        []ManagedHostRoute
}

type ManagedIncusNetwork struct {
	Name, Type, Status, Description string
	Managed                         *bool
	Config                          map[string]string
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
	UpstreamGateway                                                         string
	UpstreamIPv4                                                            []string
	ExistingNetworks                                                        []string
	ExistingLinks                                                           []string
	ExistingRoutes                                                          []ManagedHostRoute
	BaselineNetworks                                                        []ManagedIncusNetwork
	BaselineLinks                                                           []ManagedHostLink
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
		host.Architecture != "x86_64" || !host.IncusPresent || host.ZFSPresent || observation.ServerName != host.Name ||
		observation.InstanceCount == nil || *observation.InstanceCount != 0 {
		return ManagedNetworkPlan{}, fmt.Errorf("select the dedicated Debian 13 Incus compute host")
	}
	seen := map[string]bool{}
	var existingNetworks []string
	baselineNetworks := make([]ManagedIncusNetwork, 0, len(observation.Networks))
	if observation.Networks == nil {
		return ManagedNetworkPlan{}, fmt.Errorf("Incus network inventory is unknown")
	}
	for _, network := range observation.Networks {
		if network.Name == "" || network.Managed == nil || seen[network.Name] || *network.Managed || network.Name == "oikela0" {
			return ManagedNetworkPlan{}, fmt.Errorf("existing or ambiguous Incus network needs separate reconciliation")
		}
		seen[network.Name] = true
		existingNetworks = append(existingNetworks, network.Name)
		owned := *network.Managed
		copy := network
		copy.Managed = &owned
		copy.Config = maps.Clone(network.Config)
		baselineNetworks = append(baselineNetworks, copy)
	}
	sort.Strings(existingNetworks)
	sort.Slice(baselineNetworks, func(i, j int) bool { return baselineNetworks[i].Name < baselineNetworks[j].Name })
	defaultRoute := ManagedHostRoute{}
	count := 0
	for _, route := range observation.Routes {
		if route.Device == "oikela0" {
			return ManagedNetworkPlan{}, fmt.Errorf("the proposed bridge name already has a host route")
		}
		if route.Destination != "default" {
			if _, err := managedHostRoutePrefix(route.Destination); err != nil {
				return ManagedNetworkPlan{}, fmt.Errorf("a host route destination is unknown")
			}
		}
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
		for _, value := range link.IPv4 {
			if addr, err := netip.ParseAddr(value); err != nil || !addr.Is4() {
				return ManagedNetworkPlan{}, fmt.Errorf("a host interface address is unknown")
			}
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
	upstreamIPv4 := append([]string(nil), upstream.IPv4...)
	sort.Strings(upstreamIPv4)
	existingLinks := make([]string, 0, len(observation.Links))
	baselineLinks := make([]ManagedHostLink, 0, len(observation.Links))
	for _, link := range observation.Links {
		existingLinks = append(existingLinks, link.Name)
		copy := link
		copy.IPv4 = append([]string(nil), link.IPv4...)
		baselineLinks = append(baselineLinks, copy)
	}
	sort.Strings(existingLinks)
	sort.Slice(baselineLinks, func(i, j int) bool { return baselineLinks[i].Name < baselineLinks[j].Name })
	existingRoutes := append([]ManagedHostRoute(nil), observation.Routes...)
	sortManagedHostRoutes(existingRoutes)
	input, err := json.Marshal(observation)
	if err != nil {
		return ManagedNetworkPlan{}, err
	}
	sum := sha256.Sum256(input)
	return ManagedNetworkPlan{HostName: host.Name, MachineID: host.MachineID,
		ServerName: observation.ServerName, UpstreamName: upstream.Name, UpstreamMAC: upstream.MAC,
		UpstreamGateway: defaultRoute.Gateway, UpstreamIPv4: upstreamIPv4, ExistingNetworks: existingNetworks,
		ExistingLinks: existingLinks, ExistingRoutes: existingRoutes,
		BaselineNetworks: baselineNetworks, BaselineLinks: baselineLinks,
		NetworkName: "oikela0", Config: map[string]string{
			"ipv4.address": "auto", "ipv4.dhcp": "true", "ipv4.nat": "false", "ipv6.address": "none",
		}, ObservationDigest: hex.EncodeToString(sum[:]), Steps: managedNetworkSteps()}, nil
}

func managedHostRoutePrefix(destination string) (netip.Prefix, error) {
	if prefix, err := netip.ParsePrefix(destination); err == nil && prefix.Addr().Is4() {
		return prefix.Masked(), nil
	}
	if address, err := netip.ParseAddr(destination); err == nil && address.Is4() {
		return netip.PrefixFrom(address, 32), nil
	}
	return netip.Prefix{}, fmt.Errorf("invalid IPv4 route destination")
}

func sortManagedHostRoutes(routes []ManagedHostRoute) {
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].Destination != routes[j].Destination {
			return routes[i].Destination < routes[j].Destination
		}
		if routes[i].Device != routes[j].Device {
			return routes[i].Device < routes[j].Device
		}
		return routes[i].Gateway < routes[j].Gateway
	})
}
