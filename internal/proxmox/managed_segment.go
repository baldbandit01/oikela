package proxmox

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
)

// ReviewManagedSegment checks provider allocations before preparing a preview.
// Upstream allocations and host routing still require independent verification.
func (r *Reader) ReviewManagedSegment(ctx context.Context, node, operation string, delegated netip.Prefix) (ManagedSegment, error) {
	return reviewManagedSegment(ctx, r.get, node, operation, delegated, nil)
}

type managedInventoryReader func(context.Context, string, any) error

func reviewManagedSegment(ctx context.Context, get managedInventoryReader, node, operation string, delegated netip.Prefix, routes []netip.Prefix) (ManagedSegment, error) {
	if !label.MatchString(node) {
		return ManagedSegment{}, fmt.Errorf("invalid Proxmox node")
	}
	var interfaces []struct{ Iface, CIDR, Address, Method string }
	if err := get(ctx, "/nodes/"+node+"/network", &interfaces); err != nil {
		return ManagedSegment{}, err
	}
	observed := append([]netip.Prefix(nil), routes...)
	var names []string
	for _, iface := range interfaces {
		names = append(names, iface.Iface)
		if iface.CIDR == "" && iface.Address == "" && iface.Method != "dhcp" {
			continue
		}
		cidr, err := netip.ParsePrefix(iface.CIDR)
		if err != nil || !cidr.Addr().Is4() {
			return ManagedSegment{}, fmt.Errorf("could not verify an existing host IPv4 allocation")
		}
		observed = append(observed, cidr.Masked())
	}
	var zones []struct{ Zone, State string }
	if err := get(ctx, "/cluster/sdn/zones?pending=1", &zones); err != nil {
		return ManagedSegment{}, err
	}
	for _, zone := range zones {
		if zone.State != "" || !label.MatchString(zone.Zone) {
			return ManagedSegment{}, fmt.Errorf("resolve pending or unrecognized Proxmox SDN configuration before reviewing managed networking")
		}
		names = append(names, zone.Zone)
	}
	var vnets []struct{ VNet, State string }
	if err := get(ctx, "/cluster/sdn/vnets?pending=1", &vnets); err != nil {
		return ManagedSegment{}, err
	}
	for _, vnet := range vnets {
		if vnet.State != "" || !label.MatchString(vnet.VNet) {
			return ManagedSegment{}, fmt.Errorf("resolve pending or unrecognized Proxmox SDN configuration before reviewing managed networking")
		}
		names = append(names, vnet.VNet)
		var subnets []struct{ CIDR, State string }
		if err := get(ctx, "/cluster/sdn/vnets/"+vnet.VNet+"/subnets?pending=1", &subnets); err != nil {
			return ManagedSegment{}, err
		}
		for _, subnet := range subnets {
			cidr, err := netip.ParsePrefix(subnet.CIDR)
			if err != nil || subnet.State != "" {
				return ManagedSegment{}, fmt.Errorf("could not verify existing Proxmox SDN allocations")
			}
			observed = append(observed, cidr.Masked())
		}
	}
	return PlanManagedSegment(node, operation, delegated, observed, names)
}

var privateIPv4Blocks = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
}

// ManagedSegment is a narrow, additive single-node SDN plan. It does not
// authorize applying pending provider configuration or changing a host route.
type ManagedSegment struct {
	Node, Zone, VNet   string
	Subnet             netip.Prefix
	Gateway, Household netip.Addr
}

// PlanManagedSegment accepts an explicitly delegated private allocation, not
// an arbitrary unused range inferred from a guest scan. observed must include
// reviewed host, provider and upstream allocations; names includes active
// and pending SDN and host bridge names.
func PlanManagedSegment(node, operation string, delegated netip.Prefix, observed []netip.Prefix, names []string) (ManagedSegment, error) {
	if !label.MatchString(node) || !operationID.MatchString(operation) ||
		!delegated.IsValid() || !delegated.Addr().Is4() || delegated != delegated.Masked() ||
		delegated.Bits() < 24 || delegated.Bits() > 29 ||
		!slices.ContainsFunc(privateIPv4Blocks, func(block netip.Prefix) bool { return block.Contains(delegated.Addr()) }) {
		return ManagedSegment{}, fmt.Errorf("a reviewed private /24 through /29 allocation and exact node operation are required")
	}
	for _, existing := range observed {
		if !existing.IsValid() || existing != existing.Masked() {
			return ManagedSegment{}, fmt.Errorf("existing network allocations could not be verified")
		}
		if existing.Overlaps(delegated) {
			return ManagedSegment{}, fmt.Errorf("the delegated household network overlaps an existing allocation")
		}
	}
	// Proxmox SDN VNet identifiers are short; a collision must cause a new
	// plan, never adoption or deletion of a similarly named resource.
	zone, vnet := "oz"+operation[:6], "ov"+operation[:6]
	if slices.Contains(names, zone) || slices.Contains(names, vnet) {
		return ManagedSegment{}, fmt.Errorf("the proposed household segment names are already in use")
	}
	gateway := delegated.Addr().Next()
	return ManagedSegment{Node: node, Zone: zone, VNet: vnet, Subnet: delegated, Gateway: gateway, Household: gateway.Next()}, nil
}
