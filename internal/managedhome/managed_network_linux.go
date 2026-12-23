//go:build linux

package managedhome

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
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
	instanceData, err := runLocalIncus(ctx, "list", "--all-projects", "--format", "json")
	if err != nil || incusUniqueKeys(instanceData) != nil {
		return ManagedNetworkObservation{}, fmt.Errorf("Incus instance inventory could not be read")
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
	count, err := parseManagedNetworkInstanceCount(instanceData)
	if err != nil {
		return ManagedNetworkObservation{}, err
	}
	return ManagedNetworkObservation{Host: host, ServerName: server.Environment.ServerName, InstanceCount: &count,
		Networks: networks, Links: links, Routes: routes}, nil
}

func parseManagedNetworkInstanceCount(data []byte) (int, error) {
	if !strings.HasPrefix(strings.TrimSpace(string(data)), "[") {
		return 0, fmt.Errorf("Incus instance inventory is unknown")
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(data, &rows); err != nil {
		return 0, fmt.Errorf("Incus instance inventory is malformed")
	}
	for _, row := range rows {
		if !strings.HasPrefix(strings.TrimSpace(string(row)), "{") {
			return 0, fmt.Errorf("Incus instance inventory contains an unknown row")
		}
	}
	return len(rows), nil
}

func parseManagedNetworkSources(networkData, linkData, routeData []byte) ([]ManagedIncusNetwork, []ManagedHostLink, []ManagedHostRoute, error) {
	for _, data := range [][]byte{networkData, linkData, routeData} {
		if !strings.HasPrefix(strings.TrimSpace(string(data)), "[") {
			return nil, nil, nil, fmt.Errorf("network, interface or route inventory is unknown")
		}
	}
	var networkRows []struct {
		Name, Type, Status, Description string
		Managed                         *bool
		Config                          map[string]string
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
		networks = append(networks, ManagedIncusNetwork{row.Name, row.Type, row.Status, row.Description, row.Managed, row.Config})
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
	sortManagedHostRoutes(routes)
	return networks, links, routes, nil
}

// LocalManagedNetworkAgent keeps both observation and effects on the selected
// Incus Unix socket, regardless of the caller's default remote.
type LocalManagedNetworkAgent struct{}

// ActiveLeases reads the local Incus DHCP lease file. Unknown or malformed
// evidence blocks rollback review; expired historical leases do not.
func (LocalManagedNetworkAgent) ActiveLeases(_ context.Context, name string) (int, error) {
	if name != "oikela0" {
		return 0, fmt.Errorf("unknown managed bridge")
	}
	path := filepath.Join("/var/lib/incus/networks", name, "dnsmasq.leases")
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return 0, fmt.Errorf("DHCP lease evidence is unavailable: %w", err)
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return 0, fmt.Errorf("DHCP lease evidence is ambiguous")
	}
	data, err := io.ReadAll(io.LimitReader(file, 1<<20+1))
	if err != nil || len(data) > 1<<20 {
		return 0, fmt.Errorf("DHCP lease evidence could not be read")
	}
	return countActiveManagedLeases(data, time.Now())
}

func countActiveManagedLeases(data []byte, now time.Time) (int, error) {
	active := 0
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 5 {
			return 0, fmt.Errorf("DHCP lease evidence is malformed")
		}
		expiry, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil || expiry < 0 {
			return 0, fmt.Errorf("DHCP lease expiry is unknown")
		}
		mac, macErr := net.ParseMAC(fields[1])
		address, addressErr := netip.ParseAddr(fields[2])
		if macErr != nil || len(mac) != 6 || addressErr != nil || !address.Is4() {
			return 0, fmt.Errorf("DHCP lease identity is unknown")
		}
		if expiry == 0 || expiry > now.Unix() {
			active++
		}
	}
	return active, nil
}

// RequireLocalManagedDHCPHelper refuses a bridge operation before journaling
// when the Debian helper needed by Incus-managed DHCP is unavailable.
func RequireLocalManagedDHCPHelper() error {
	if _, err := exec.LookPath("dnsmasq"); err != nil {
		return fmt.Errorf("managed networking requires the reviewed DHCP helper package")
	}
	return nil
}

func (LocalManagedNetworkAgent) Observe(ctx context.Context) (ManagedNetworkObservation, error) {
	return ObserveLocalManagedNetwork(ctx)
}

func (LocalManagedNetworkAgent) Create(ctx context.Context, plan ManagedNetworkPlan) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("network creation requires scoped administrator access")
	}
	if err := RequireLocalManagedDHCPHelper(); err != nil {
		return err
	}
	current, err := ObserveLocalManagedNetwork(ctx)
	if err != nil {
		return err
	}
	refreshed, err := ReviewManagedNetwork(current)
	if err != nil || !reflect.DeepEqual(refreshed, plan) {
		return fmt.Errorf("network target changed immediately before creation")
	}
	return runLocalManagedNetworkCreate(ctx, plan)
}

func runLocalManagedNetworkCreate(ctx context.Context, plan ManagedNetworkPlan) error {
	output, err := exec.CommandContext(ctx, "incus", "--force-local", "network", "create", plan.NetworkName,
		"ipv4.address=auto", "ipv4.dhcp=true", "ipv4.nat=false", "ipv6.address=none",
		"--description", "oikela:"+plan.ObservationDigest).CombinedOutput()
	if err == nil {
		return nil
	}
	detail := strings.TrimSpace(string(output))
	if len(detail) > 2048 {
		detail = detail[:2048]
	}
	if detail == "" {
		return fmt.Errorf("Incus refused managed network creation: %w", err)
	}
	return fmt.Errorf("Incus refused managed network creation: %w (%s)", err, detail)
}

func (LocalManagedNetworkAgent) Readback(ctx context.Context, plan ManagedNetworkPlan) (ManagedNetworkState, error) {
	data, err := runLocalIncus(ctx, "query", "/1.0/networks/"+plan.NetworkName)
	if err != nil || incusUniqueKeys(data) != nil {
		return ManagedNetworkState{}, fmt.Errorf("local Incus network readback failed")
	}
	var state ManagedNetworkState
	if err := json.Unmarshal(data, &state); err != nil {
		return ManagedNetworkState{}, fmt.Errorf("local Incus network readback is ambiguous")
	}
	return state, nil
}

// DisableRouting rechecks the owned bridge immediately before updating the
// native Incus policy. The separate isolation journal is held by the caller.
func (agent LocalManagedNetworkAgent) DisableRouting(ctx context.Context, plan ManagedNetworkIsolationPlan) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("network isolation requires scoped administrator access")
	}
	allocation, routing, err := verifiedIsolationRead(ctx, plan.Network, agent)
	if err != nil || allocation != plan.Allocation {
		return fmt.Errorf("network ownership, allocation or upstream changed immediately before update")
	}
	if routing != "" && routing != "true" {
		return fmt.Errorf("network routing policy changed immediately before update")
	}
	output, err := exec.CommandContext(ctx, "incus", "--force-local", "network", "set", plan.Network.NetworkName,
		"ipv4.routing=false").CombinedOutput()
	if err == nil {
		return nil
	}
	detail := strings.TrimSpace(string(output))
	if len(detail) > 2048 {
		detail = detail[:2048]
	}
	if detail == "" {
		return fmt.Errorf("Incus refused routing policy: %w", err)
	}
	return fmt.Errorf("Incus refused routing policy: %w (%s)", err, detail)
}

// Delete repeats the full unused-bridge check immediately before asking the
// local Incus daemon to remove only this owned bridge.
func (agent LocalManagedNetworkAgent) Delete(ctx context.Context, plan ManagedNetworkRollbackPlan) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("network rollback requires scoped administrator access")
	}
	if err := verifiedRollbackTarget(ctx, plan.Network, plan.Allocation, agent); err != nil {
		return fmt.Errorf("network rollback target changed immediately before deletion: %w", err)
	}
	output, err := exec.CommandContext(ctx, "incus", "--force-local", "network", "delete", plan.Network.NetworkName).CombinedOutput()
	if err == nil {
		return nil
	}
	detail := strings.TrimSpace(string(output))
	if len(detail) > 2048 {
		detail = detail[:2048]
	}
	if detail == "" {
		return fmt.Errorf("Incus refused network removal: %w", err)
	}
	return fmt.Errorf("Incus refused network removal: %w (%s)", err, detail)
}
