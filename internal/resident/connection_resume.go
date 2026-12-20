package resident

import (
	"errors"
	"net/url"
	"strconv"
	"time"

	"oikela/internal/proxmox"
)

const hardwareAuthorizationLifetime = 5 * time.Minute

// Keep only the last form's public options to recognize a late submission.
// Never retain a Reader, authorization token, managed-network approval or proof.
type expiredConnection struct {
	id                  string
	create              bool
	target              proxmox.EnrollmentTarget
	nodes               []string
	networks            []proxmox.GuestNetwork
	disks, stores, isos []proxmox.NodeStorage
}

// Caller holds p.mu. Also check the deadline on requests so a delayed timer
// cannot keep a draft usable. Old timers cannot expire a newer connection.
func (p *providerControl) expireConnection(now time.Time) {
	d := p.draft
	if d == nil || d.expires.IsZero() || now.Before(d.expires) {
		return
	}
	p.draft = nil
	p.expired = &expiredConnection{id: d.ID, create: d.Create, target: d.Target, nodes: d.Nodes, networks: d.Networks, disks: d.Disks, stores: d.Stores, isos: d.ISOs}
}

func (d *expiredConnection) choices(form url.Values) (proxmox.EnrollmentTarget, bool) {
	target := d.target
	switch form.Get("action") {
	case "select-node":
		if target.Node == "" {
			for _, node := range d.nodes {
				if node == form.Get("node") {
					return proxmox.EnrollmentTarget{Origin: target.Origin, Node: node}, true
				}
			}
		}
	case "select-site":
		if target.Node == "" || target.DiskStorage != "" || !proxmox.HasStorage(d.disks, form.Get("disk_storage")) {
			break
		}
		for _, network := range d.networks {
			if network.Zone+"/"+network.Bridge == form.Get("network_choice") {
				target.Zone, target.Bridge = network.Zone, network.Bridge
				target.DiskStorage = form.Get("disk_storage")
				vmid, err := strconv.Atoi(form.Get("vmid"))
				target.VMID = vmid
				return target, err == nil && target.Validate() == nil
			}
		}
	case "select-staging":
		image, iso := form.Get("image_storage"), form.Get("iso_storage")
		if target.DiskStorage != "" && target.ImageStorage == "" && proxmox.HasStorage(d.stores, image) && (iso == "" || proxmox.HasStorage(d.isos, iso)) {
			target.ImageStorage, target.ISOStorage = image, iso
			return target, target.Validate() == nil
		}
	}
	return target, false
}

func (p *providerControl) reconnect(form url.Values) error {
	const reconnect = "Sign in to Proxmox again to check the current hardware and review permissions."
	if d := p.expired; d != nil && equal(d.id, form.Get("draft")) {
		if target, ok := d.choices(form); ok {
			if err := p.saveConnectionChoices(&providerDraft{Target: target, Create: d.create}); err != nil {
				return errors.New("Oikela couldn’t save your last selection. " + reconnect)
			}
			p.expired = nil
			return errors.New("Your five minutes of hardware access ended. Oikela saved your selection. " + reconnect)
		}
	}
	return errors.New("Your hardware connection ended. " + reconnect)
}

// Choosing the same server again must not erase its preferences before
// rediscovery has reached the placement and storage steps.
func (p *providerControl) saveDiscoveredChoices(d *providerDraft) error {
	target := d.Target
	if d.Preferences.Origin == target.Origin && (target.Node == "" || target.Node == d.Preferences.Node) {
		target = d.Preferences
	}
	return p.saveConnectionChoices(&providerDraft{Target: target, Create: d.Create})
}
