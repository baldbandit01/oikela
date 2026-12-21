package resident

import (
	"context"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"oikela/internal/proxmox"
)

type readinessInput struct {
	Subnet, Gateway, Address string
	Mode, Exclusions         string `json:",omitempty"`
	Reserved, OwnerChecked   bool
}

type readinessCheck struct {
	Name, Status, Detail string
}

type siteReadiness struct {
	Input             readinessInput
	Target            proxmox.EnrollmentTarget
	Checked           time.Time
	Checks            []readinessCheck
	Address, Firewall string
	Ready             bool
}

func (p *providerControl) canCheckSite() bool {
	job := p.state.Job
	return job == nil || job.Status == "review" || job.RetryBeforeSubmission()
}

func (r *siteReadiness) matches(target proxmox.EnrollmentTarget) bool {
	return r != nil && r.Target == target
}

func (p *providerControl) checkSite(ctx context.Context, form url.Values) error {
	if p.credentials == nil {
		return fmt.Errorf("connect your hardware before checking the network")
	}
	if !p.canCheckSite() {
		return fmt.Errorf("check the test workload’s current state before starting another network check")
	}
	input := readinessInput{
		Subnet:       strings.TrimSpace(form.Get("subnet")),
		Gateway:      strings.TrimSpace(form.Get("gateway")),
		Address:      strings.TrimSpace(form.Get("address")),
		Reserved:     form.Get("reserved") == "yes",
		OwnerChecked: form.Get("owner_checked") == "yes",
	}
	switch form.Get("network_mode") {
	case "", "independent":
	case "adopt":
		adopted, err := adoptNetworkPlan(form.Get("network_plan"))
		if err != nil {
			return err
		}
		adopted.Reserved = form.Get("adopt_reserved") == "yes"
		adopted.OwnerChecked = input.OwnerChecked
		input = adopted
	default:
		return fmt.Errorf("this network management option is not available")
	}
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	previous := p.state.SiteReadiness
	var reviewedFirewall string
	if previous.matches(p.credentials.Target) {
		reviewedFirewall = previous.Firewall
		if form.Get("reviewed_firewall") != reviewedFirewall || previous.Input.Mode != input.Mode {
			input.OwnerChecked = false
		}
	}
	next := p.credentials.assessSite(ctx, input, reviewedFirewall, false)
	if ctx.Err() == context.Canceled {
		return ctx.Err()
	}
	p.state.SiteReadiness = &next
	if err := p.save(); err != nil {
		p.state.SiteReadiness = previous
		return err
	}
	return nil
}

func (c *providerCredentials) assessSite(ctx context.Context, input readinessInput, reviewedFirewall string, uploaded bool) siteReadiness {
	result := siteReadiness{Input: input, Target: c.Target, Checked: time.Now().UTC()}
	add := func(name, status, detail string) {
		result.Checks = append(result.Checks, readinessCheck{name, status, detail})
	}
	audit, workload, err := c.clients(ctx)
	if err != nil {
		add("Hardware access", "Needs attention", "Oikela could not reach Proxmox or confirm its permissions. Check that your hardware is online and the connection credentials are still active.")
		return result
	}
	add("Hardware access", "Checked", "Oikela reached Proxmox and rechecked both limited credentials.")

	stores, storeErr := audit.NodeStorage(ctx, c.Target.Node)
	visible, visibleErr := workload.NodeStorage(ctx, c.Target.Node)
	choose := proxmox.RecommendStorage
	if uploaded {
		choose = proxmox.StorageAfterUpload
	}
	storageOK := storeErr == nil && visibleErr == nil && choose(stores).CheckSetup(c.Target.DiskStorage, c.Target.ImageStorage) == nil &&
		choose(visible).CheckSetup(c.Target.DiskStorage, c.Target.ImageStorage) == nil
	if storageOK {
		add("Storage", "Checked", "The selected system and setup file storage are still available.")
	} else {
		add("Storage", "Needs attention", "Check that the selected system storage and separate setup file storage are online, visible and have enough free space.")
	}

	// Proxmox filters bridge listings by SDN.Use or SDN.Audit. The
	// scoped workload identity already has SDN.Use on the selected bridge.
	networkOK := workload.CheckActiveBridge(ctx, c.Target) == nil
	if networkOK {
		add("Selected network", "Checked", "The selected network is active on the computer that will run the test workload.")
	} else {
		add("Selected network", "Needs attention", "Ask your network owner to make the selected network available on this computer, then check again.")
	}

	firewall, firewallErr := audit.HostFirewall(ctx, c.Target.Node)
	if firewallErr == nil {
		result.Firewall = firewall.Digest
		status := "Owner review"
		detail := "Oikela read Proxmox’s host firewall settings and rules."
		if firewall.Disabled {
			detail = "Proxmox reports its host firewall disabled."
		}
		if reviewedFirewall != "" && reviewedFirewall != firewall.Digest {
			result.Input.OwnerChecked = false
			detail += " The host firewall changed. Ask your network owner to review the rules and confirm again."
		} else if input.OwnerChecked {
			status = "Owner confirmed"
			detail += " You confirmed the effective policy and independent console access."
		} else {
			detail += " Ask your network owner to confirm that management stays private and that console recovery is available."
		}
		add("Firewall and recovery", status, detail)
	} else {
		add("Firewall and recovery", "Needs attention", "Oikela could not read the host firewall settings. Ask your network owner to check the saved connection permissions and try again.")
	}

	hints := readWorkloadNetwork(ctx, workload, c.Target)
	if hints.CIDR == "" {
		hints = readWorkloadNetwork(ctx, audit, c.Target)
	}
	if input.Subnet == "" {
		result.Input.Subnet = hints.CIDR
	}
	if input.Gateway == "" {
		result.Input.Gateway = hints.Gateway
	}
	var addressOK bool
	switch {
	case !input.Reserved || input.Address == "":
		add("Reserved address", "Needs attention", "Oikela can’t confirm a reservation for your new home apps. Your hardware connection is saved. Get a reservation from whoever manages your router, then return here to check it.")
	case visibleProxmoxHostAddress(c.Target.Origin, hints.BridgeAddress, input.Address):
		add("Reserved address", "Needs attention", "This address belongs to Proxmox. Ask for a separate address for your home apps, then check again.")
	case (hints.CIDR != "" && hints.CIDR != result.Input.Subnet) || (hints.Gateway != "" && hints.Gateway != result.Input.Gateway):
		add("Reserved address", "Needs attention", "The network details you entered differ from what Proxmox reports. Ask your network owner to verify the address range and gateway.")
	default:
		used, err := audit.VMAllocations(ctx, c.Target.VMID)
		if err != nil || workload.CheckVacantVM(ctx, c.Target.VMID) != nil {
			add("Reserved address", "Needs attention", "Oikela could not confirm that the workload number is unused or check existing guest addresses. Ask your network owner to check Proxmox inventory.")
			break
		}
		// Keep discovered exclusions even if the limited identity cannot read the
		// SDN configuration again. The owner confirms external reservations.
		ranges := strings.Join(append(append([]string(nil), c.Network.DHCPRanges...), hints.DHCPRanges...), " ")
		ranges += " " + input.Exclusions
		requested, _ := netip.ParseAddr(input.Address)
		if used[requested] {
			add("Reserved address", "Needs attention", "Another guest already uses this address. Ask your network owner to reserve a different address, then check again.")
			break
		}
		address, err := proxmox.SelectStaticIPv4(result.Input.Subnet, result.Input.Gateway, input.Address, ranges, used)
		if err != nil {
			add("Reserved address", "Needs attention", "Check the address, range and gateway with your network owner. The address must be usable on this network, outside automatic address pools and unused by existing guests.")
			break
		}
		addressOK = true
		result.Address = address
		add("Reserved address", "Checked", "You confirmed the reservation. Oikela found no clash with the address ranges and guest configurations it could read.")
	}
	if !addressOK {
		result.Input.Reserved = false
		result.Input.OwnerChecked = false
		for i := range result.Checks {
			if result.Checks[i].Name == "Firewall and recovery" && result.Checks[i].Status == "Owner confirmed" {
				result.Checks[i].Status = "Owner review"
				result.Checks[i].Detail = "The address check did not pass. Ask your network owner to reconfirm private management and console recovery for a corrected address."
			}
		}
	}
	result.Ready = storageOK && networkOK && result.Firewall != "" && result.Input.OwnerChecked && addressOK
	return result
}

func visibleProxmoxHostAddress(origin, bridgeAddress, address string) bool {
	if address == "" {
		return false
	}
	if bridgeAddress != "" && address == bridgeAddress {
		return true
	}
	server, err := url.Parse(origin)
	return err == nil && address == server.Hostname()
}

func (r *siteReadiness) confirmsJob(plan proxmox.WorkloadPlan) bool {
	return r != nil && r.Ready && r.Target.Node == plan.Node && r.Target.VMID == plan.VMID &&
		r.Target.Bridge == plan.Bridge && r.Target.Zone == plan.Zone &&
		r.Address == plan.Address && r.Input.Gateway == plan.Gateway
}

func (r *siteReadiness) reservation() string {
	if addr, err := netip.ParsePrefix(r.Address); err == nil {
		return addr.Addr().String()
	}
	return ""
}

func (c *providerCredentials) recheckSite(ctx context.Context, site *siteReadiness, uploaded bool) error {
	if site == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	current := c.assessSite(ctx, site.Input, site.Firewall, uploaded)
	if !current.Ready || current.Address != site.Address || current.Firewall != site.Firewall {
		for _, check := range current.Checks {
			if check.Name == "Storage" && check.Status != "Checked" {
				return &proxmox.StorageCheckError{Message: "The selected storage needs attention. Check that both locations are online, have enough free space and still allow the selected files. Return to Guided Setup before trying again."}
			}
		}
		return fmt.Errorf("The storage, network or firewall check no longer passes. Return to Guided Setup and check the connection again.")
	}
	return nil
}
