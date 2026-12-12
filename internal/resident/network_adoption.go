package resident

import (
	"fmt"
	"net/netip"
	"strings"

	"oikela/internal/proxmox"
)

// adoptNetworkPlan imports an explicit, owner-reserved IPv4 allocation.
// Adoption does not confer authority to alter the upstream network.
func adoptNetworkPlan(raw string) (readinessInput, error) {
	var result readinessInput
	if len(raw) > 2048 {
		return result, fmt.Errorf("the network plan is too long")
	}
	fields := strings.Fields(raw)
	if len(fields) < 2 {
		return result, fmt.Errorf("include the reserved address with its prefix and the gateway")
	}
	prefix, err := netip.ParsePrefix(fields[0])
	if err != nil || !prefix.Addr().Is4() {
		return result, fmt.Errorf("include an IPv4 address with its prefix, for example 192.0.2.20/24")
	}
	router, err := netip.ParseAddr(fields[1])
	if err != nil || !router.Is4() {
		return result, fmt.Errorf("include an IPv4 gateway after the reserved address")
	}
	result = readinessInput{
		Mode: "adopt", Address: prefix.Addr().String(), Subnet: prefix.Masked().String(),
		Gateway: router.String(), Exclusions: strings.Join(fields[2:], " "),
	}
	if _, err := proxmox.SelectStaticIPv4(result.Subnet, result.Gateway, result.Address, result.Exclusions, nil); err != nil {
		return readinessInput{}, fmt.Errorf("the imported reservation conflicts with the network plan: %w", err)
	}
	return result, nil
}
