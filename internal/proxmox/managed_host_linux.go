//go:build linux

package proxmox

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"time"
)

// ReviewManagedHost checks the local provider and kernel route inventory.
// It is intended for the privileged host installer or a host-local worker.
func ReviewManagedHost(ctx context.Context, node, operation string, subnet netip.Prefix) (ManagedSegment, error) {
	if os.Geteuid() != 0 {
		return ManagedSegment{}, fmt.Errorf("managed network review requires the Proxmox host installer")
	}
	hostname, err := os.Hostname()
	if err != nil || strings.SplitN(hostname, ".", 2)[0] != node {
		return ManagedSegment{}, fmt.Errorf("the requested node is not this host")
	}
	return reviewManagedHost(ctx, hostCommand, node, operation, subnet, "/etc/network/interfaces.new")
}

type managedHostCommand func(context.Context, string, ...string) ([]byte, error)

func hostCommand(ctx context.Context, program string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, program, args...).Output()
	if err != nil {
		// Never include command arguments or provider output in an error.
		return nil, fmt.Errorf("host command %s failed: %w", program, err)
	}
	return out, nil
}

func reviewManagedHost(ctx context.Context, run managedHostCommand, node, operation string, subnet netip.Prefix, pendingFile string) (ManagedSegment, error) {
	if _, err := os.Lstat(pendingFile); !os.IsNotExist(err) {
		return ManagedSegment{}, fmt.Errorf("resolve pending host network settings before managed network configuration")
	}
	get := func(ctx context.Context, path string, dst any) error {
		endpoint, query, _ := strings.Cut(path, "?")
		args := []string{"get", endpoint, "--output-format", "json"}
		switch query {
		case "":
		case "pending=1":
			args = append(args, "--pending", "1")
		default:
			return fmt.Errorf("unexpected provider inventory query")
		}
		raw, err := run(ctx, "pvesh", args...)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, dst)
	}

	var nodes []struct{ Node string }
	if err := get(ctx, "/nodes", &nodes); err != nil {
		return ManagedSegment{}, err
	}
	if len(nodes) != 1 || nodes[0].Node != node {
		return ManagedSegment{}, fmt.Errorf("managed networking requires one identified Proxmox node")
	}
	var routes []struct{ Dst string }
	raw, err := run(ctx, "ip", "-j", "-4", "route", "show", "table", "all")
	if err != nil {
		return ManagedSegment{}, err
	}
	if err := json.Unmarshal(raw, &routes); err != nil {
		return ManagedSegment{}, err
	}
	var prefixes []netip.Prefix
	for _, route := range routes {
		if route.Dst == "default" || route.Dst == "0.0.0.0/0" {
			continue
		}
		prefix, err := netip.ParsePrefix(route.Dst)
		if err != nil {
			addr, addrErr := netip.ParseAddr(route.Dst)
			if addrErr != nil || !addr.Is4() {
				return ManagedSegment{}, fmt.Errorf("could not verify host route destination")
			}
			prefix = netip.PrefixFrom(addr, 32)
		}
		prefixes = append(prefixes, prefix.Masked())
	}
	return reviewManagedSegment(ctx, get, node, operation, subnet, prefixes)
}
