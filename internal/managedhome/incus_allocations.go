package managedhome

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"unicode"
)

// IncusInstanceID names one instance across the all-projects inventory.
type IncusInstanceID struct {
	Project string
	Name    string
}

// IncusAllocation is an observed declared limit, including stopped instances.
// RosterMatch does not independently prove ownership or inventory completeness.
type IncusAllocation struct {
	ID          IncusInstanceID
	CPU         uint64
	MemoryBytes uint64
	RosterMatch bool
}

// IncusAllocationInventory describes declared allocations on one host. It
// deliberately has no available-capacity or fits-request result.
type IncusAllocationInventory struct {
	ServerName     string
	Instances      []IncusAllocation
	DeclaredCPU    uint64
	DeclaredMemory uint64
	RosterCPU      uint64
	RosterMemory   uint64
}

// ParseIncusAllocations reads a supplied GET /1.0/instances?all-projects=true&recursion=1
// response. The caller must verify the endpoint, query scope, grant, roster
// provenance and freshness. A missing or nonnumeric limit stops the review.
func ParseIncusAllocations(response []byte, selectedServer string, roster []IncusInstanceID) (IncusAllocationInventory, error) {
	if !validIncusObservationID(selectedServer) {
		return IncusAllocationInventory{}, fmt.Errorf("select a compute host before reviewing allocations")
	}
	rosterSet := make(map[IncusInstanceID]bool)
	for _, id := range roster {
		if !validIncusObservationID(id.Project) || !validIncusObservationID(id.Name) || rosterSet[id] {
			return IncusAllocationInventory{}, fmt.Errorf("review the recorded home allocations")
		}
		rosterSet[id] = true
	}
	var instances []struct {
		Project        string            `json:"project"`
		Name           string            `json:"name"`
		Location       string            `json:"location"`
		Type           string            `json:"type"`
		ExpandedConfig map[string]string `json:"expanded_config"`
	}
	if err := incusMetadata(response, &instances); err != nil || instances == nil {
		return IncusAllocationInventory{}, fmt.Errorf("compute instance inventory could not be verified")
	}
	result := IncusAllocationInventory{ServerName: selectedServer}
	seen := make(map[IncusInstanceID]bool)
	matched := make(map[IncusInstanceID]bool)
	for _, instance := range instances {
		id := IncusInstanceID{instance.Project, instance.Name}
		if !validIncusObservationID(id.Project) || !validIncusObservationID(id.Name) ||
			!validIncusObservationID(instance.Location) || seen[id] {
			return IncusAllocationInventory{}, fmt.Errorf("compute instance identity is missing or repeated")
		}
		seen[id] = true
		if instance.Location != selectedServer {
			continue
		}
		if instance.Type != "container" && instance.Type != "virtual-machine" {
			return IncusAllocationInventory{}, fmt.Errorf("compute instance type could not be verified")
		}
		cpu, errCPU := incusCPUCount(instance.ExpandedConfig["limits.cpu"])
		memory, errMemory := incusMemoryLimit(instance.ExpandedConfig["limits.memory"])
		if errCPU != nil || errMemory != nil {
			return IncusAllocationInventory{}, fmt.Errorf("an instance has an unbounded or unsupported CPU or memory limit")
		}
		var ok bool
		result.DeclaredCPU, ok = addBytes(result.DeclaredCPU, cpu)
		if !ok {
			return IncusAllocationInventory{}, fmt.Errorf("declared CPU exceeds the supported range")
		}
		result.DeclaredMemory, ok = addBytes(result.DeclaredMemory, memory)
		if !ok {
			return IncusAllocationInventory{}, fmt.Errorf("declared memory exceeds the supported range")
		}
		rosterMatch := rosterSet[id]
		if rosterMatch {
			matched[id] = true
			result.RosterCPU, ok = addBytes(result.RosterCPU, cpu)
			if !ok {
				return IncusAllocationInventory{}, fmt.Errorf("recorded CPU exceeds the supported range")
			}
			result.RosterMemory, ok = addBytes(result.RosterMemory, memory)
			if !ok {
				return IncusAllocationInventory{}, fmt.Errorf("recorded memory exceeds the supported range")
			}
		}
		result.Instances = append(result.Instances, IncusAllocation{id, cpu, memory, rosterMatch})
	}
	for id := range rosterSet {
		if !matched[id] {
			return IncusAllocationInventory{}, fmt.Errorf("a recorded home allocation was not found on the selected host")
		}
	}
	sort.Slice(result.Instances, func(i, j int) bool {
		a, b := result.Instances[i].ID, result.Instances[j].ID
		if a.Project != b.Project {
			return a.Project < b.Project
		}
		return a.Name < b.Name
	})
	return result, nil
}

func validIncusObservationID(value string) bool {
	if value == "" {
		return false
	}
	for _, char := range value {
		if unicode.IsSpace(char) || !unicode.IsPrint(char) {
			return false
		}
	}
	return true
}

func incusCPUCount(value string) (uint64, error) {
	count, err := strconv.ParseUint(value, 10, 64)
	if err != nil || count == 0 {
		return 0, fmt.Errorf("CPU limit must be a positive count")
	}
	return count, nil
}

func incusMemoryLimit(value string) (uint64, error) {
	i := 0
	for i < len(value) && value[i] >= '0' && value[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0, fmt.Errorf("memory limit must be a positive byte size")
	}
	count, err := strconv.ParseUint(value[:i], 10, 64)
	if err != nil || count == 0 {
		return 0, fmt.Errorf("memory limit must be a positive byte size")
	}
	units := map[string]uint64{
		"": 1, "B": 1, "kB": 1000, "MB": 1000000, "GB": 1000000000,
		"TB": 1000000000000, "KiB": 1 << 10, "MiB": 1 << 20,
		"GiB": 1 << 30, "TiB": 1 << 40,
	}
	multiplier, ok := units[value[i:]]
	if !ok || count > math.MaxUint64/multiplier {
		return 0, fmt.Errorf("memory limit has an unsupported size")
	}
	return count * multiplier, nil
}
