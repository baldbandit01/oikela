package managedhome

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"reflect"
	"slices"
	"sort"
)

type ManagedNetworkState struct {
	Name, Type, Status, Description string
	Managed                         *bool
	Config                          map[string]string
	Project                         string    `json:"project"`
	UsedBy                          *[]string `json:"used_by"`
}

type ManagedNetworkAgent interface {
	Observe(context.Context) (ManagedNetworkObservation, error)
	Create(context.Context, ManagedNetworkPlan) error
	Readback(context.Context, ManagedNetworkPlan) (ManagedNetworkState, error)
}

// ApplyManagedNetworkPlan persists intent before any effect. A replay may
// verify a matching owned bridge, but never adopts one without its journal.
func ApplyManagedNetworkPlan(ctx context.Context, plan ManagedNetworkPlan, approval string, agent ManagedNetworkAgent, store DurableOperationStore) error {
	if approval == "" || approval != plan.ObservationDigest || len(approval) != 64 ||
		plan.HostName == "" || plan.MachineID == "" || plan.ServerName != plan.HostName ||
		plan.NetworkName != "oikela0" || plan.UpstreamName == "" || plan.UpstreamMAC == "" ||
		plan.UpstreamGateway == "" || len(plan.UpstreamIPv4) == 0 ||
		!reflect.DeepEqual(plan.Steps, managedNetworkSteps()) ||
		!reflect.DeepEqual(plan.Config, map[string]string{
			"ipv4.address": "auto", "ipv4.dhcp": "true", "ipv4.nat": "false", "ipv6.address": "none",
		}) {
		return fmt.Errorf("an exact reviewed network plan and approval are required")
	}
	if _, err := hex.DecodeString(plan.ObservationDigest); err != nil {
		return fmt.Errorf("the reviewed network digest is invalid")
	}
	data, err := json.Marshal(plan)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	binding := hex.EncodeToString(sum[:])
	unlock, err := store.Lock()
	if err != nil {
		return err
	}
	defer unlock()
	record, loadErr := store.Load()
	if loadErr != nil && !errors.Is(loadErr, os.ErrNotExist) {
		return loadErr
	}
	if loadErr == nil && (record.Digest != binding || (record.Phase != "applying" && record.Phase != "done")) {
		return fmt.Errorf("another or uncertain network operation is recorded")
	}
	if loadErr == nil && record.Phase == "applying" && record.Allocation != "" {
		return fmt.Errorf("an applying network operation has an unexpected allocation")
	}
	observation, err := agent.Observe(ctx)
	if err != nil {
		return err
	}
	if !managedNetworkBaseMatches(observation, plan) {
		return fmt.Errorf("compute host, existing networks or upstream connection changed")
	}
	if managedNetworkExists(observation, plan.NetworkName) {
		if loadErr != nil {
			return fmt.Errorf("an unjournaled network cannot be adopted")
		}
		allocation, err := verifyManagedNetwork(ctx, observation, plan, agent)
		if err != nil {
			return err
		}
		if record.Phase == "done" {
			if record.Allocation == "" || record.Allocation != allocation {
				return fmt.Errorf("the verified network allocation changed")
			}
			return nil
		}
		return store.Save(DurableOperationRecord{Digest: binding, Phase: "done", Allocation: allocation})
	}
	if loadErr == nil && record.Phase == "done" {
		return fmt.Errorf("the completed network is missing")
	}
	refreshed, err := ReviewManagedNetwork(observation)
	if err != nil || !reflect.DeepEqual(refreshed, plan) {
		return fmt.Errorf("network target changed; stop without writing and reconcile partial state")
	}
	if errors.Is(loadErr, os.ErrNotExist) {
		if err := store.Save(DurableOperationRecord{Digest: binding, Phase: "applying"}); err != nil {
			return err
		}
	}
	if err := agent.Create(ctx, plan); err != nil {
		return fmt.Errorf("network creation stopped; reconcile the same reviewed operation: %w", err)
	}
	after, err := agent.Observe(ctx)
	if err != nil || !managedNetworkBaseMatches(after, plan) || !managedNetworkExists(after, plan.NetworkName) {
		return fmt.Errorf("created network or upstream connection could not be observed")
	}
	allocation, err := verifyManagedNetwork(ctx, after, plan, agent)
	if err != nil {
		return err
	}
	return store.Save(DurableOperationRecord{Digest: binding, Phase: "done", Allocation: allocation})
}

func managedNetworkExists(observation ManagedNetworkObservation, name string) bool {
	for _, network := range observation.Networks {
		if network.Name == name {
			return true
		}
	}
	return false
}

func managedNetworkBaseMatches(observation ManagedNetworkObservation, plan ManagedNetworkPlan) bool {
	host := observation.Host
	if host.Name != plan.HostName || host.MachineID != plan.MachineID || host.OSID != "debian" ||
		host.VersionID != "13" || host.Architecture != "x86_64" || !host.IncusPresent || host.ZFSPresent ||
		observation.ServerName != plan.ServerName || observation.Networks == nil ||
		observation.InstanceCount == nil || *observation.InstanceCount != 0 {
		return false
	}
	baseline := make([]string, 0, len(observation.Networks))
	baselineNetworks := make([]ManagedIncusNetwork, 0, len(observation.Networks))
	seen := map[string]bool{}
	for _, network := range observation.Networks {
		if network.Name == "" || seen[network.Name] || network.Managed == nil {
			return false
		}
		seen[network.Name] = true
		if network.Name != plan.NetworkName {
			if *network.Managed {
				return false
			}
			baseline = append(baseline, network.Name)
			baselineNetworks = append(baselineNetworks, network)
		} else if !*network.Managed {
			return false
		}
	}
	slices.Sort(baseline)
	sort.Slice(baselineNetworks, func(i, j int) bool { return baselineNetworks[i].Name < baselineNetworks[j].Name })
	if !slices.Equal(baseline, plan.ExistingNetworks) || !reflect.DeepEqual(baselineNetworks, plan.BaselineNetworks) {
		return false
	}
	upstreamCount, defaultCount := 0, 0
	linkNames := make([]string, 0, len(observation.Links))
	baselineLinks := make([]ManagedHostLink, 0, len(observation.Links))
	seenLinks := map[string]bool{}
	for _, link := range observation.Links {
		if link.Name == "" || seenLinks[link.Name] {
			return false
		}
		seenLinks[link.Name] = true
		if link.Name != plan.NetworkName {
			linkNames = append(linkNames, link.Name)
			baselineLinks = append(baselineLinks, link)
		}
		if link.Name == plan.UpstreamName && link.MAC == plan.UpstreamMAC && slices.Equal(link.IPv4, plan.UpstreamIPv4) {
			upstreamCount++
		}
	}
	slices.Sort(linkNames)
	sort.Slice(baselineLinks, func(i, j int) bool { return baselineLinks[i].Name < baselineLinks[j].Name })
	if !slices.Equal(linkNames, plan.ExistingLinks) || !reflect.DeepEqual(baselineLinks, plan.BaselineLinks) {
		return false
	}
	baseRoutes := make([]ManagedHostRoute, 0, len(observation.Routes))
	for _, route := range observation.Routes {
		if route.Device != plan.NetworkName {
			baseRoutes = append(baseRoutes, route)
		}
		if route.Destination == "default" {
			if route.Device != plan.UpstreamName || route.Gateway != plan.UpstreamGateway {
				return false
			}
			defaultCount++
		}
	}
	sortManagedHostRoutes(baseRoutes)
	return upstreamCount == 1 && defaultCount == 1 && slices.Equal(baseRoutes, plan.ExistingRoutes)
}

func verifyManagedNetwork(ctx context.Context, observation ManagedNetworkObservation, plan ManagedNetworkPlan, agent interface {
	Readback(context.Context, ManagedNetworkPlan) (ManagedNetworkState, error)
}) (string, error) {
	state, err := agent.Readback(ctx, plan)
	if err != nil {
		return "", fmt.Errorf("network readback failed: %w", err)
	}
	return verifyManagedNetworkState(observation, plan, state)
}

// verifyManagedNetworkState evaluates ownership, address and route against
// one Incus readback. Policy decisions must not rely on a different read.
func verifyManagedNetworkState(observation ManagedNetworkObservation, plan ManagedNetworkPlan, state ManagedNetworkState) (string, error) {
	if state.Managed == nil || !*state.Managed || state.Name != plan.NetworkName ||
		state.Type != "bridge" || state.Status != "Created" || state.Description != "oikela:"+plan.ObservationDigest ||
		state.Config["ipv4.dhcp"] != "true" || state.Config["ipv4.nat"] != "false" ||
		state.Config["ipv6.address"] != "none" {
		return "", fmt.Errorf("network ownership or effective configuration could not be verified")
	}
	address, err := netip.ParsePrefix(state.Config["ipv4.address"])
	if err != nil || !address.Addr().Is4() || address.Bits() < 20 || address.Bits() > 28 ||
		!privateManagedNetwork(address) || address.Addr() == address.Masked().Addr() ||
		!address.Contains(address.Addr().Next()) {
		return "", fmt.Errorf("Incus did not select a usable private IPv4 range")
	}
	bridgeLinks, bridgeRoutes := 0, 0
	for _, link := range observation.Links {
		if link.Name == plan.NetworkName {
			if link.Type != "ether" || len(link.IPv4) != 1 || link.IPv4[0] != address.Addr().String() {
				return "", fmt.Errorf("the bridge does not hold the selected address")
			}
			bridgeLinks++
		}
	}
	for _, link := range plan.BaselineLinks {
		for _, value := range link.IPv4 {
			addr, err := netip.ParseAddr(value)
			if err != nil || !addr.Is4() {
				return "", fmt.Errorf("an existing interface address is unknown")
			}
			if address.Contains(addr) {
				return "", fmt.Errorf("selected network overlaps another interface address")
			}
		}
	}
	for _, route := range observation.Routes {
		if route.Destination == "default" {
			continue
		}
		if route.Device == plan.NetworkName {
			if route.Gateway != "" || route.Destination != address.Masked().String() {
				return "", fmt.Errorf("the bridge route differs from the selected range")
			}
			bridgeRoutes++
			continue
		}
		other, err := managedHostRoutePrefix(route.Destination)
		if err != nil {
			return "", fmt.Errorf("an existing host route is unknown")
		}
		if other.Contains(address.Masked().Addr()) || address.Masked().Contains(other.Addr()) {
			return "", fmt.Errorf("selected network overlaps another host route")
		}
	}
	if bridgeLinks != 1 || bridgeRoutes != 1 {
		return "", fmt.Errorf("effective bridge interface or route could not be verified")
	}
	for _, upstream := range plan.UpstreamIPv4 {
		addr, err := netip.ParseAddr(upstream)
		if err != nil || address.Contains(addr) {
			return "", fmt.Errorf("selected network overlaps the upstream interface")
		}
	}
	return address.String(), nil
}

func privateManagedNetwork(prefix netip.Prefix) bool {
	for _, text := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"} {
		private := netip.MustParsePrefix(text)
		if prefix.Bits() >= private.Bits() && private.Contains(prefix.Masked().Addr()) {
			return true
		}
	}
	return false
}
