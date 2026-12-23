//go:build linux

package managedhome

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strings"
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
	serverData, err := runLocalIncus(ctx, "query", "/1.0")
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
	poolData, err := runLocalIncus(ctx, "storage", "list", "--format", "json")
	if err != nil || incusUniqueKeys(poolData) != nil {
		return ComputePoolObservation{}, fmt.Errorf("Incus storage pools could not be read")
	}
	instanceData, err := runLocalIncus(ctx, "list", "--all-projects", "--format", "json")
	if err != nil || incusUniqueKeys(instanceData) != nil {
		return ComputePoolObservation{}, fmt.Errorf("Incus instances could not be read")
	}
	pools, count, err := parseComputePoolInventory(poolData, instanceData)
	if err != nil {
		return ComputePoolObservation{}, err
	}
	observation := ComputePoolObservation{Host: host, ServerName: server.Environment.ServerName, InstanceCount: count, Pools: pools}
	for _, driver := range server.Environment.Drivers {
		observation.Drivers = append(observation.Drivers, driver.Name)
	}
	return observation, nil
}

// Require JSON arrays: null, blank output and missing inventory are unknown,
// never evidence that a host is empty.
func parseComputePoolInventory(poolData, instanceData []byte) ([]string, int, error) {
	if !strings.HasPrefix(strings.TrimSpace(string(poolData)), "[") || !strings.HasPrefix(strings.TrimSpace(string(instanceData)), "[") {
		return nil, 0, fmt.Errorf("Incus pool or instance inventory is unknown")
	}
	var poolRows []struct{ Name string }
	var instances []json.RawMessage
	if err := json.Unmarshal(poolData, &poolRows); err != nil {
		return nil, 0, fmt.Errorf("Incus storage pools are ambiguous")
	}
	if err := json.Unmarshal(instanceData, &instances); err != nil {
		return nil, 0, fmt.Errorf("Incus instance inventory is ambiguous")
	}
	var pools []string
	for _, pool := range poolRows {
		if pool.Name == "" {
			return nil, 0, fmt.Errorf("Incus storage pool identity is missing")
		}
		pools = append(pools, pool.Name)
	}
	return pools, len(instances), nil
}

// Force the local Unix socket for every Incus observation and effect. The
// default remote can be changed independently of the locally inspected disks.
func runLocalIncus(ctx context.Context, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, "incus", append([]string{"--force-local"}, args...)...).Output()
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
	if _, err := runLocalIncus(ctx, "storage", "create", plan.PoolName, "btrfs",
		"source="+plan.Disk, "--description", "oikela:"+plan.ObservationDigest); err != nil {
		return fmt.Errorf("Incus refused compute pool creation: %w", err)
	}
	return nil
}

func (LocalComputePoolAgent) Readback(ctx context.Context, plan ComputePoolPlan) (ComputePoolState, error) {
	data, err := runLocalIncus(ctx, "query", "/1.0/storage-pools/"+plan.PoolName)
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
	backing, err := exec.CommandContext(ctx, "blkid", "-p", "-s", "UUID", "-o", "value", plan.Disk).Output()
	if err != nil {
		return ComputePoolState{}, fmt.Errorf("selected compute disk UUID could not be read")
	}
	return ComputePoolState{Name: pool.Name, Driver: pool.Driver, Source: pool.Config["source"],
		BackingUUID: strings.TrimSpace(string(backing)), Description: pool.Description, Status: pool.Status}, nil
}
