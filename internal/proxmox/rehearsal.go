package proxmox

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// RehearsalPlan creates one stopped, diskless VM for provider qualification.
type RehearsalPlan struct {
	Origin string `json:"origin"`
	Node   string `json:"node"`
	VMID   int    `json:"vmid"`
	Pool   string `json:"pool"`
	Bridge string `json:"bridge"`
}

func (p RehearsalPlan) Review() (url.Values, string, error) {
	u, err := url.Parse(p.Origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || p.Origin != "https://"+u.Host ||
		!label.MatchString(p.Node) || (p.Pool != "" && !label.MatchString(p.Pool)) || !label.MatchString(p.Bridge) ||
		p.VMID < 9900 || p.VMID > 9999 {
		return nil, "", fmt.Errorf("use a bare HTTPS origin, valid node and bridge, an optional existing pool, and a reserved VM ID from 9900 through 9999")
	}
	id := strconv.Itoa(p.VMID)
	form := url.Values{
		"vmid": {id}, "name": {"oikela-rehearsal-" + id},
		"net0":  {"virtio,bridge=" + p.Bridge + ",firewall=1"},
		"start": {"0"}, "onboot": {"0"}, "cores": {"1"}, "memory": {"512"},
	}
	if p.Pool != "" {
		form.Set("pool", p.Pool)
	}
	review, err := json.Marshal([]string{"create-stopped-diskless-qemu-v1", p.Origin, p.Node, form.Encode()})
	if err != nil {
		return nil, "", err
	}
	return form, sum256(review), nil
}

func (r *Reader) CreateRehearsal(ctx context.Context, plan RehearsalPlan, approval string) (string, error) {
	form, digest, err := plan.Review()
	if err != nil {
		return "", err
	}
	if r.origin != plan.Origin || approval != digest {
		return "", fmt.Errorf("origin or provisioning approval does not match reviewed plan")
	}
	base := "/nodes/" + plan.Node
	var task string
	if err := r.request(ctx, http.MethodPost, base+"/qemu", form, &task); err != nil {
		return "", fmt.Errorf("creation not confirmed; inspect VM %d and provider task history before retrying: %w", plan.VMID, err)
	}
	if !strings.HasPrefix(task, "UPID:"+plan.Node+":") {
		return task, fmt.Errorf("unexpected provider task identifier; inspect VM %d before retrying", plan.VMID)
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		var status struct {
			Status     string
			ExitStatus string
		}
		err := r.get(ctx, base+"/tasks/"+url.PathEscape(task)+"/status", &status)
		if err != nil {
			return task, fmt.Errorf("creation not confirmed; inspect the provider task before retrying: %w", err)
		}
		switch status.Status {
		case "stopped":
			if status.ExitStatus != "OK" {
				return task, fmt.Errorf("provider task failed; inspect VM %d and provider task history", plan.VMID)
			}
			return task, r.verifyRehearsal(ctx, base, plan.Bridge, form)
		case "running":
			select {
			case <-ticker.C:
			case <-ctx.Done():
				return task, fmt.Errorf("creation not confirmed; inspect the provider task before retrying: %w", ctx.Err())
			}
		default:
			return task, fmt.Errorf("unexpected provider task status; inspect the provider task before retrying")
		}
	}
}

var rehearsalDevice = regexp.MustCompile(`^(?:(?:ide|sata|scsi|virtio|unused|net)[0-9]+|efidisk0|tpmstate0|vmstate)$`)

func (r *Reader) verifyRehearsal(ctx context.Context, base, bridge string, form url.Values) error {
	guest := base + "/qemu/" + form.Get("vmid")
	var rawConfig json.RawMessage
	if err := r.get(ctx, guest+"/config", &rawConfig); err != nil {
		return err
	}
	var config struct {
		Name   string
		Net0   string
		Onboot statusFlag
	}
	var properties map[string]json.RawMessage
	if json.Unmarshal(rawConfig, &config) != nil || json.Unmarshal(rawConfig, &properties) != nil {
		return fmt.Errorf("malformed VM config readback")
	}
	for key := range properties {
		if key != "net0" && rehearsalDevice.MatchString(key) {
			return fmt.Errorf("unexpected VM device %s in readback", key)
		}
	}
	var status struct{ Status string }
	if err := r.get(ctx, guest+"/status/current", &status); err != nil {
		return err
	}
	network := "," + config.Net0 + ","
	if config.Name != form.Get("name") || bool(config.Onboot) || status.Status != "stopped" ||
		!strings.HasPrefix(config.Net0, "virtio=") ||
		!strings.Contains(network, ",bridge="+bridge+",") ||
		!strings.Contains(network, ",firewall=1,") {
		return fmt.Errorf("VM readback differs from reviewed name, network, or stopped state")
	}
	return nil
}
