package resident

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"oikela/internal/proxmox"
)

// workloadNetworkHints prefers the selected site's current data. Only reuse
// bootstrap details when they describe the same origin, node and network.
func workloadNetworkHints(dir string, target proxmox.EnrollmentTarget, observed proxmox.NetworkDetails) proxmox.NetworkDetails {
	if observed.CIDR != "" {
		return observed
	}
	var previous proxmox.EnrollmentPreferences
	if readPrivateJSON(dir, "storage-preferences.json", &previous) == nil && previous.Network != nil &&
		previous.Origin == target.Origin && previous.Node == target.Node &&
		previous.Zone == target.Zone && previous.Bridge == target.Bridge {
		return *previous.Network
	}
	return observed
}

func readWorkloadNetwork(ctx context.Context, reader *proxmox.Reader, target proxmox.EnrollmentTarget) proxmox.NetworkDetails {
	return reader.DiscoverNetwork(ctx, target.Node, proxmox.GuestNetwork{Zone: target.Zone, Bridge: target.Bridge})
}

type workloadAddressReview struct {
	Name, Network, Gateway, Requested, Reservations string
}

func workloadAddressInputs(target proxmox.EnrollmentTarget, network proxmox.NetworkDetails, form url.Values) (workloadAddressReview, error) {
	review := workloadAddressReview{
		Name: strings.TrimSpace(form.Get("name")), Network: strings.TrimSpace(form.Get("network")),
		Gateway: strings.TrimSpace(form.Get("gateway")), Requested: strings.TrimSpace(form.Get("address")),
		Reservations: strings.TrimSpace(form.Get("reservations")),
	}
	if review.Name == "" {
		review.Name = "oikela-validation-" + strconv.Itoa(target.VMID)
	}
	if form.Get("allocation_confirmed") != "yes" {
		return review, fmt.Errorf("open Advanced setup and confirm a reserved address or the site's complete address exclusions")
	}
	if review.Network == "" {
		review.Network = network.CIDR
	}
	if review.Gateway == "" {
		review.Gateway = network.Gateway
	}
	if review.Network == "" || review.Gateway == "" {
		return review, fmt.Errorf("enter the missing IPv4 subnet and gateway in Advanced setup")
	}
	// The operator can add exclusions but cannot hide a discovered DHCP range.
	review.Reservations = strings.TrimSpace(review.Reservations + " " + strings.Join(network.DHCPRanges, " "))
	return review, nil
}
