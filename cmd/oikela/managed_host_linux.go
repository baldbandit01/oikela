//go:build linux

package main

import (
	"context"
	"flag"
	"fmt"
	"net/netip"
	"os"

	"oikela/internal/proxmox"
)

func init() {
	managedHost = runManagedHost
}

func runManagedHost(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("managed-network-host", flag.ContinueOnError)
	node := flags.String("node", "", "exact Proxmox node")
	operation := flags.String("operation", "", "reviewed operation ID")
	allocation := flags.String("allocation", "", "reserved private IPv4 subnet")
	vmid := flags.Int("vmid", 0, "reserved fresh household workload number")
	listener := flags.String("listener-config", "", "root-installed private listener configuration")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("managed-network-host requires review, authorize, revoke, apply, request, serve, or recover")
	}
	action := flags.Arg(0)
	if action == "serve" {
		if flags.NFlag() != 1 || *listener == "" {
			return fmt.Errorf("serve requires only the root-installed listener configuration")
		}
		return proxmox.ListenManagedHost(ctx, *listener)
	}
	if *listener != "" {
		return fmt.Errorf("listener configuration is only used by the host service")
	}
	if action == "request" {
		if flags.NFlag() != 0 {
			return fmt.Errorf("request uses the enclosed authorized operation")
		}
		return proxmox.ServeManagedHostRequest(ctx, os.Stdin, os.Stdout)
	}
	if action == "recover" {
		if flags.NFlag() != 0 {
			return fmt.Errorf("recover uses the private host operation journal")
		}
		result, err := proxmox.RecoverManagedHost(ctx)
		if err != nil {
			return err
		}
		return printJSON(result)
	}
	subnet, err := netip.ParsePrefix(*allocation)
	if err != nil {
		return fmt.Errorf("invalid reserved private subnet")
	}
	switch action {
	case "authorize":
		return proxmox.AuthorizeManagedHost(ctx, proxmox.ManagedHostIntent{Node: *node, Operation: *operation, Allocation: subnet, VMID: *vmid})
	case "revoke":
		return proxmox.RevokeManagedHost(proxmox.ManagedHostIntent{Node: *node, Operation: *operation, Allocation: subnet, VMID: *vmid})
	case "review":
		plan, err := proxmox.ReviewManagedHost(ctx, *node, *operation, subnet)
		if err != nil {
			return err
		}
		return printJSON(plan)
	case "apply":
		result, err := proxmox.ApplyManagedHost(ctx, proxmox.ManagedHostIntent{Node: *node, Operation: *operation, Allocation: subnet, VMID: *vmid})
		if err != nil {
			return err
		}
		return printJSON(result)
	default:
		return fmt.Errorf("unknown managed network host action")
	}
}
