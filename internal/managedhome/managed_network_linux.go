//go:build linux

package managedhome

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"sort"
	"strings"
)

// ObserveLocalManagedNetwork reads the local Incus daemon and host routes.
// The default Incus remote is ignored, as it may point to another machine.
func ObserveLocalManagedNetwork(ctx context.Context) (ManagedNetworkObservation, error) {
	host, err := ObserveLocalFreshHost(ctx)
	if err != nil {
		return ManagedNetworkObservation{}, err
	}
	serverData, err := runLocalIncus(ctx, "query", "/1.0")
	if err != nil || incusUniqueKeys(serverData) != nil {
		return ManagedNetworkObservation{}, fmt.Errorf("local Incus server could not be read")
	}
	var server struct {
		Environment struct {
			Server     string `json:"server"`
			ServerName string `json:"server_name"`
		} `json:"environment"`
	}
	if err := json.Unmarshal(serverData, &server); err != nil || server.Environment.Server != "incus" || server.Environment.ServerName == "" {
		return ManagedNetworkObservation{}, fmt.Errorf("local Incus server identity is invalid")
	}
	networkData, err := runLocalIncus(ctx, "network", "list", "--format", "json")
	if err != nil || incusUniqueKeys(networkData) != nil {
		return ManagedNetworkObservation{}, fmt.Errorf("Incus network inventory could not be read")
	}
	linkData, err := exec.CommandContext(ctx, "ip", "-j", "address", "show").Output()
	if err != nil || incusUniqueKeys(linkData) != nil {
		return ManagedNetworkObservation{}, fmt.Errorf("host interface inventory could not be read")
	}
	routeData, err := exec.CommandContext(ctx, "ip", "-j", "-4", "route", "show", "table", "main").Output()
	if err != nil || incusUniqueKeys(routeData) != nil {
		return ManagedNetworkObservation{}, fmt.Errorf("host route inventory could not be read")
	}
	networks, links, routes, err := parseManagedNetworkSources(networkData, linkData, routeData)
	if err != nil {
		return ManagedNetworkObservation{}, err
	}
	return ManagedNetworkObservation{Host: host, ServerName: server.Environment.ServerName,
		Networks: networks, Links: links, Routes: routes}, nil
}

func parseManagedNetworkSources(networkData, linkData, routeData []byte) ([]ManagedIncusNetwork, []ManagedHostLink, []ManagedHostRoute, error) {
	for _, data := range [][]byte{networkData, linkData, routeData} {
		if !strings.HasPrefix(strings.TrimSpace(string(data)), "[") {
			return nil, nil, nil, fmt.Errorf("network, interface or route inventory is unknown")
		}
	}
	var networkRows []struct {
		Name, Type, Status string
		Managed            *bool
		Config             map[string]string
	}
	var linkRows []struct {
		Name string `json:"ifname"`
		MAC  string `json:"address"`
		Type string `json:"link_type"`
		Info []struct {
			Local, Scope, Family string
		} `json:"addr_info"`
	}
	var routeRows []struct {
		Destination string `json:"dst"`
		Gateway     string `json:"gateway"`
		Device      string `json:"dev"`
	}
	if json.Unmarshal(networkData, &networkRows) != nil || json.Unmarshal(linkData, &linkRows) != nil ||
		json.Unmarshal(routeData, &routeRows) != nil {
		return nil, nil, nil, fmt.Errorf("network inventory is malformed")
	}
	networks := make([]ManagedIncusNetwork, 0, len(networkRows))
	for _, row := range networkRows {
		if row.Name == "" || row.Type == "" || row.Managed == nil {
			return nil, nil, nil, fmt.Errorf("Incus network identity is missing")
		}
		networks = append(networks, ManagedIncusNetwork{row.Name, row.Type, row.Status, row.Managed, row.Config})
	}
	var links []ManagedHostLink
	for _, row := range linkRows {
		if row.Name == "" {
			return nil, nil, nil, fmt.Errorf("host interface identity is missing")
		}
		link := ManagedHostLink{Name: row.Name, MAC: row.MAC, Type: row.Type}
		for _, address := range row.Info {
			if address.Family == "inet" && address.Scope == "global" {
				link.IPv4 = append(link.IPv4, address.Local)
			}
		}
		sort.Strings(link.IPv4)
		links = append(links, link)
	}
	var routes []ManagedHostRoute
	for _, row := range routeRows {
		if row.Destination == "" || row.Device == "" {
			return nil, nil, nil, fmt.Errorf("host route identity is missing")
		}
		routes = append(routes, ManagedHostRoute{row.Destination, row.Gateway, row.Device})
	}
	sort.Slice(networks, func(i, j int) bool { return networks[i].Name < networks[j].Name })
	sort.Slice(links, func(i, j int) bool { return links[i].Name < links[j].Name })
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].Destination != routes[j].Destination {
			return routes[i].Destination < routes[j].Destination
		}
		if routes[i].Device != routes[j].Device {
			return routes[i].Device < routes[j].Device
		}
		return routes[i].Gateway < routes[j].Gateway
	})
	return networks, links, routes, nil
}
