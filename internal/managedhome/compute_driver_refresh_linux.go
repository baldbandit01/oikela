//go:build linux

package managedhome

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"reflect"
)

type LocalComputeDriverRefreshAgent struct{}

func (LocalComputeDriverRefreshAgent) Observe(ctx context.Context) (ComputePoolObservation, error) {
	return ObserveLocalComputePool(ctx)
}

func (LocalComputeDriverRefreshAgent) Ready(ctx context.Context, plan ComputeDriverRefreshPlan, requireEmptyNetwork bool) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("Incus driver refresh requires scoped administrator access")
	}
	if _, installed, err := (LocalDebianPackageAgent{}).Installed(ctx, "btrfs-progs"); err != nil || !installed {
		return fmt.Errorf("Btrfs tools must be installed before refreshing Incus")
	}
	if !requireEmptyNetwork {
		return nil
	}
	// An unattached managed bridge still serves DHCP. Check this before
	// journaling and again just before and after the possible service effect.
	network, err := ObserveLocalManagedNetwork(ctx)
	if err != nil {
		return fmt.Errorf("Incus network inventory could not be checked")
	}
	if _, err := ReviewManagedNetwork(network); err != nil {
		return fmt.Errorf("Incus network is not an empty fresh-host baseline")
	}
	return nil
}

func (agent LocalComputeDriverRefreshAgent) Refresh(ctx context.Context, plan ComputeDriverRefreshPlan) error {
	current, err := ObserveLocalComputePool(ctx)
	if err != nil || !computeDriverRefreshTargetMatches(current, plan.Before) ||
		!reflect.DeepEqual(current.Drivers, plan.Before.Drivers) {
		return fmt.Errorf("empty Incus target changed immediately before restart")
	}
	if err := agent.Ready(ctx, plan, true); err != nil {
		return err
	}
	if err := exec.CommandContext(ctx, "systemctl", "restart", "incus.service").Run(); err != nil {
		return fmt.Errorf("local Incus service could not be restarted: %w", err)
	}
	return nil
}
