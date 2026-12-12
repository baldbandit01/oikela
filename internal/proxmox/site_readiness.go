package proxmox

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
)

// HostFirewallSnapshot describes Proxmox's node-level configuration.
// The datacenter firewall and any external policy are separate controls.
type HostFirewallSnapshot struct {
	Disabled bool
	Digest   string
}

func (r *Reader) HostFirewall(ctx context.Context, node string) (HostFirewallSnapshot, error) {
	if !label.MatchString(node) {
		return HostFirewallSnapshot{}, fmt.Errorf("invalid Proxmox node")
	}
	path := "/nodes/" + node + "/firewall"
	var settings struct {
		Disabled statusFlag
		Digest   string
	}
	if err := r.get(ctx, path+"/options", &settings); err != nil {
		return HostFirewallSnapshot{}, err
	}
	if settings.Digest == "" {
		return HostFirewallSnapshot{}, fmt.Errorf("provider did not identify the host firewall settings")
	}
	var rules []map[string]json.RawMessage
	if err := r.get(ctx, path+"/rules", &rules); err != nil {
		return HostFirewallSnapshot{}, err
	}
	data, err := json.Marshal(rules)
	if err != nil {
		return HostFirewallSnapshot{}, err
	}
	digest := sha256.Sum256(append([]byte(settings.Digest+"\n"), data...))
	return HostFirewallSnapshot{Disabled: bool(settings.Disabled), Digest: hex.EncodeToString(digest[:])}, nil
}

func (r *Reader) CheckActiveBridge(ctx context.Context, target EnrollmentTarget) error {
	bridges, err := r.NetworkBridges(ctx, target.Node)
	if err != nil {
		return err
	}
	if !slices.Contains(bridges, target.Bridge) {
		return fmt.Errorf("the selected network is no longer active on the chosen computer")
	}
	return nil
}
