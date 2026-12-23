//go:build linux

package managedhome

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"reflect"
)

// ObserveLocalComputePool reads the local Incus daemon and disk topology. A
// caller must already have authenticated, scoped access to this host.
func ObserveLocalComputePool(ctx context.Context) (ComputePoolObservation, error) {
	host, err := ObserveLocalFreshHost(ctx)
	if err != nil {
		return ComputePoolObservation{}, err
	}
	if !host.IncusPresent {
		return ComputePoolObservation{}, fmt.Errorf("Incus is not installed on this compute host")
	}
	serverData, err := exec.CommandContext(ctx, "incus", "query", "/1.0").Output()
	if err != nil || incusUniqueKeys(serverData) != nil {
		return ComputePoolObservation{}, fmt.Errorf("local Incus server could not be read")
	}
	var server struct {
		Environment struct {
			Server     string                  `json:"server"`
			ServerName string                  `json:"server_name"`
			Drivers    []struct{ Name string } `json:"storage_supported_drivers"`
		} `json:"environment"`
	}
	if err := json.Unmarshal(serverData, &server); err != nil || server.Environment.Server != "incus" || server.Environment.ServerName == "" {
		return ComputePoolObservation{}, fmt.Errorf("local Incus server identity is invalid")
	}
	poolData, err := exec.CommandContext(ctx, "incus", "storage", "list", "--format", "json").Output()
	if err != nil || incusUniqueKeys(poolData) != nil {
		return ComputePoolObservation{}, fmt.Errorf("Incus storage pools could not be read")
	}
	var poolRows []struct{ Name string }
	if err := json.Unmarshal(poolData, &poolRows); err != nil {
		return ComputePoolObservation{}, fmt.Errorf("Incus storage pools are ambiguous")
	}
	instanceData, err := exec.CommandContext(ctx, "incus", "list", "--all-projects", "--format", "json").Output()
	if err != nil || incusUniqueKeys(instanceData) != nil {
		return ComputePoolObservation{}, fmt.Errorf("Incus instances could not be read")
	}
	var instances []json.RawMessage
	if err := json.Unmarshal(instanceData, &instances); err != nil {
		return ComputePoolObservation{}, fmt.Errorf("Incus instance inventory is ambiguous")
	}
	observation := ComputePoolObservation{Host: host, ServerName: server.Environment.ServerName, InstanceCount: len(instances)}
	for _, driver := range server.Environment.Drivers {
		observation.Drivers = append(observation.Drivers, driver.Name)
	}
	for _, pool := range poolRows {
		if pool.Name == "" {
			return ComputePoolObservation{}, fmt.Errorf("Incus storage pool identity is missing")
		}
		observation.Pools = append(observation.Pools, pool.Name)
	}
	return observation, nil
}

type LocalComputePoolAgent struct{}

func (LocalComputePoolAgent) Observe(ctx context.Context) (ComputePoolObservation, error) {
	return ObserveLocalComputePool(ctx)
}

func (LocalComputePoolAgent) Create(ctx context.Context, plan ComputePoolPlan) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("compute pool creation requires scoped administrator access")
	}
	// Reobserve immediately before invoking Incus. Incus also independently
	// refuses a nonblank source; no force option is used.
	current, err := ObserveLocalComputePool(ctx)
	if err != nil {
		return err
	}
	refreshed, err := ReviewComputePool(current, plan.Disk)
	if err != nil || !reflect.DeepEqual(refreshed, plan) {
		return fmt.Errorf("compute pool target changed immediately before creation")
	}
	cmd := exec.CommandContext(ctx, "incus", "storage", "create", plan.PoolName, "btrfs",
		"source="+plan.Disk, "--description", "oikela:"+plan.ObservationDigest)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("Incus refused compute pool creation: %w", err)
	}
	return nil
}

func (LocalComputePoolAgent) Readback(ctx context.Context, name string) (ComputePoolState, error) {
	data, err := exec.CommandContext(ctx, "incus", "query", "/1.0/storage-pools/"+name).Output()
	if err != nil || incusUniqueKeys(data) != nil {
		return ComputePoolState{}, fmt.Errorf("Incus pool readback failed")
	}
	var pool struct {
		Name, Driver, Description, Status string
		Config                            map[string]string
	}
	if err := json.Unmarshal(data, &pool); err != nil {
		return ComputePoolState{}, fmt.Errorf("Incus pool readback is ambiguous")
	}
	return ComputePoolState{Name: pool.Name, Driver: pool.Driver, Source: pool.Config["source"],
		Description: pool.Description, Status: pool.Status}, nil
}
