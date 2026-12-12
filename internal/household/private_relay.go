package household

import (
	_ "embed"
	"encoding/base64"
	"fmt"
	"net/netip"
	"slices"
	"strings"
)

//go:embed private_relay.sh
var privateRelayScript string

// PrivateRelay is scoped to one household and explicit enrolled device IPs.
// The relay is operated by the household or its chosen provider.
type PrivateRelay struct {
	Domain, Provider        string
	Endpoint                netip.AddrPort
	PublicKey, HouseholdKey string
	OverlayAddress          netip.Addr
	Devices                 []netip.Addr
}

func relayKey(value string) bool {
	raw, err := base64.StdEncoding.Strict().DecodeString(value)
	return err == nil && len(raw) == 32 && slices.ContainsFunc(raw, func(value byte) bool { return value != 0 })
}

func (r PrivateRelay) Validate(domain string, network netip.Prefix, gateway netip.Addr) error {
	if r.Domain != domain || !domainName.MatchString(domain) || r.Provider == "" || len(r.Provider) > 80 || strings.ContainsAny(r.Provider, "\r\n\x00") ||
		!r.Endpoint.IsValid() || !r.Endpoint.Addr().IsGlobalUnicast() || r.Endpoint.Port() == 0 ||
		!relayKey(r.PublicKey) || !relayKey(r.HouseholdKey) || r.PublicKey == r.HouseholdKey ||
		!r.OverlayAddress.Is4() || !r.OverlayAddress.IsPrivate() || network.Contains(r.OverlayAddress) || r.OverlayAddress == r.Endpoint.Addr() ||
		!network.IsValid() || !network.Addr().Is4() || !network.Contains(gateway) || network.Contains(r.Endpoint.Addr()) ||
		len(r.Devices) == 0 || len(r.Devices) > 16 {
		return fmt.Errorf("invalid reviewed outbound relay and household network scope")
	}
	seen := make(map[netip.Addr]bool, len(r.Devices))
	for _, device := range r.Devices {
		if !device.Is4() || !device.IsPrivate() || network.Contains(device) || device == r.OverlayAddress || device == r.Endpoint.Addr() || seen[device] {
			return fmt.Errorf("each enrolled device requires a distinct private overlay address")
		}
		seen[device] = true
	}
	return nil
}

// PreparePrivateRelayScript prepares only the owned WireGuard interface and
// its HTTPS ingress restriction on the already verified household workload.
func PreparePrivateRelayScript(operation, domain string, address netip.Prefix, gateway netip.Addr, relay PrivateRelay) (string, error) {
	if !operationID.MatchString(operation) || !address.IsValid() || address.Addr() == gateway {
		return "", fmt.Errorf("invalid verified household workload")
	}
	if err := relay.Validate(domain, address.Masked(), gateway); err != nil {
		return "", err
	}
	devices := make([]string, 0, len(relay.Devices))
	allowed := make([]string, 0, len(relay.Devices))
	for _, device := range relay.Devices {
		devices = append(devices, device.String())
		allowed = append(allowed, netip.PrefixFrom(device, 32).String())
	}
	config := fmt.Sprintf("[Interface]\nPrivateKey = %s\n[Peer]\nPublicKey = %s\nEndpoint = %s\nAllowedIPs = %s\nPersistentKeepalive = 25\n",
		relay.HouseholdKey, relay.PublicKey, relay.Endpoint, strings.Join(allowed, ","))
	settings := fmt.Sprintf("OIKELA_OPERATION=%s\nOIKELA_HOME_ADDRESS=%s\nOIKELA_RELAY_ADDRESS=%s\nOIKELA_RELAY_DEVICES='%s'\n",
		operation, address.Addr(), relay.OverlayAddress, strings.Join(devices, " "))
	var script strings.Builder
	script.WriteString("set -euo pipefail\numask 077\n")
	fmt.Fprintf(&script, "OIKELA_OPERATION='%s'\nOIKELA_RELAY_SETTINGS='%s'\nOIKELA_RELAY_CONFIG='%s'\n",
		operation, base64.StdEncoding.EncodeToString([]byte(settings)), base64.StdEncoding.EncodeToString([]byte(config)))
	script.WriteString(privateRelayScript)
	return script.String(), nil
}
