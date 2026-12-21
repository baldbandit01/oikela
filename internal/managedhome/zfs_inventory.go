package managedhome

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ZFSPool is a read-only observation from `zpool list -Hp -o name,size,alloc,free`.
// It does not establish the caller's authority over the pool.
type ZFSPool struct {
	Name                  string
	Size, Allocated, Free uint64
}

// ZFSDataset is a read-only observation from
// `zfs list -Hp -o name,used,available,quota,reservation`.
// Used includes space charged to the dataset, which can include snapshots.
type ZFSDataset struct {
	Name                                string
	Used, Available, Quota, Reservation uint64
	QuotaSet                            bool
}

// ParseZFSPools requires an exact target name and rejects malformed or
// duplicate observations. A missing target is not a zero-capacity pool.
func ParseZFSPools(output []byte, target string) (ZFSPool, error) {
	if !validZFSName(target) || strings.Contains(target, "/") {
		return ZFSPool{}, fmt.Errorf("review the selected storage pool")
	}
	var selected ZFSPool
	seen := map[string]bool{}
	for _, line := range zfsLines(output) {
		fields := strings.Split(line, "\t")
		if len(fields) != 4 || !validZFSName(fields[0]) || strings.Contains(fields[0], "/") || seen[fields[0]] {
			return ZFSPool{}, fmt.Errorf("storage pool inventory is incomplete or repeated")
		}
		seen[fields[0]] = true
		size, okSize := zfsBytes(fields[1])
		allocated, okAllocated := zfsBytes(fields[2])
		free, okFree := zfsBytes(fields[3])
		if !okSize || !okAllocated || !okFree || size == 0 || allocated > size || free > size || allocated > size-free {
			return ZFSPool{}, fmt.Errorf("storage pool capacity could not be verified")
		}
		if fields[0] == target {
			selected = ZFSPool{fields[0], size, allocated, free}
		}
	}
	if selected.Name == "" {
		return ZFSPool{}, fmt.Errorf("the selected storage pool is unavailable")
	}
	return selected, nil
}

// ParseZFSDatasets keeps quota and reservation separate. An unset quota
// cannot be treated as an assigned household limit.
func ParseZFSDatasets(output []byte) (map[string]ZFSDataset, error) {
	result := map[string]ZFSDataset{}
	for _, line := range zfsLines(output) {
		fields := strings.Split(line, "\t")
		if len(fields) != 5 || !validZFSName(fields[0]) || !strings.Contains(fields[0], "/") {
			return nil, fmt.Errorf("storage dataset inventory is incomplete")
		}
		if _, repeated := result[fields[0]]; repeated {
			return nil, fmt.Errorf("storage dataset inventory is repeated")
		}
		used, okUsed := zfsBytes(fields[1])
		available, okAvailable := zfsBytes(fields[2])
		quota, okQuota := zfsBytes(fields[3])
		reservation, okReservation := zfsBytes(fields[4])
		quotaUnset := fields[3] == "-" || fields[3] == "none"
		reservationUnset := fields[4] == "-" || fields[4] == "none"
		if quotaUnset {
			quota, okQuota = 0, true
		}
		if reservationUnset {
			reservation, okReservation = 0, true
		}
		if !okUsed || !okAvailable || !okQuota || !okReservation {
			return nil, fmt.Errorf("storage dataset capacity could not be verified")
		}
		result[fields[0]] = ZFSDataset{fields[0], used, available, quota, reservation, !quotaUnset}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("storage dataset inventory is empty")
	}
	return result, nil
}

// ZFSGrowthReview is a conservative read-only capacity screen. It cannot
// authorize a quota change: pool grants, reserve policy, concurrent writers
// and the actual post-change readback remain separate gates.
type ZFSGrowthReview struct {
	Used, Available, Assigned, Reserved, SafetyReserve, PoolFree uint64
	CurrentLimit, ProposedLimit, Increase                        uint64
	Uncommitted                                                  uint64
	FitsObservedHeadroom                                         bool
}

// ReviewZFSGrowth calculates an illustrative increase for one exactly named
// Oikela-owned dataset. The caller must supply the owned set and an approved
// safety reserve; nil means policy is unknown and the review stops.
func ReviewZFSGrowth(pool ZFSPool, datasets map[string]ZFSDataset, owned []string, target string, increase uint64, reserve *uint64) (ZFSGrowthReview, error) {
	if reserve == nil {
		return ZFSGrowthReview{}, fmt.Errorf("storage reserve policy is needed before reviewing growth")
	}
	if pool.Name == "" || pool.Size == 0 || pool.Free > pool.Size || pool.Allocated > pool.Size-pool.Free || increase == 0 || len(owned) == 0 {
		return ZFSGrowthReview{}, fmt.Errorf("review the selected storage and growth amount")
	}
	var assigned, outstanding, reserved uint64
	seen := map[string]bool{}
	var selected ZFSDataset
	for _, name := range owned {
		if seen[name] || !strings.HasPrefix(name, pool.Name+"/") {
			return ZFSGrowthReview{}, fmt.Errorf("review the owned storage assignments")
		}
		seen[name] = true
		dataset, ok := datasets[name]
		if !ok || dataset.Name != name || !dataset.QuotaSet || dataset.Quota == 0 || dataset.Used > dataset.Quota ||
			dataset.Available > dataset.Quota-dataset.Used || dataset.Reservation > dataset.Quota {
			return ZFSGrowthReview{}, fmt.Errorf("an owned storage limit could not be verified")
		}
		var safe bool
		assigned, safe = addBytes(assigned, dataset.Quota)
		if !safe {
			return ZFSGrowthReview{}, fmt.Errorf("assigned storage exceeds the supported range")
		}
		outstanding, safe = addBytes(outstanding, dataset.Quota-dataset.Used)
		if !safe {
			return ZFSGrowthReview{}, fmt.Errorf("unconsumed storage exceeds the supported range")
		}
		reserved, safe = addBytes(reserved, dataset.Reservation)
		if !safe {
			return ZFSGrowthReview{}, fmt.Errorf("reserved storage exceeds the supported range")
		}
		if name == target {
			selected = dataset
		}
	}
	if selected.Name == "" {
		return ZFSGrowthReview{}, fmt.Errorf("the selected home storage is not owned here")
	}
	proposed, ok := addBytes(selected.Quota, increase)
	if !ok {
		return ZFSGrowthReview{}, fmt.Errorf("the requested storage limit exceeds the supported range")
	}
	review := ZFSGrowthReview{Used: selected.Used, Available: selected.Available, Assigned: assigned,
		Reserved: reserved, SafetyReserve: *reserve, PoolFree: pool.Free, CurrentLimit: selected.Quota, ProposedLimit: proposed, Increase: increase}
	// Counting all unconsumed limits is intentionally conservative. A real
	// grant and concurrent readback are still required before allocation.
	if pool.Free >= *reserve && pool.Free-*reserve >= outstanding {
		review.Uncommitted = pool.Free - *reserve - outstanding
		review.FitsObservedHeadroom = increase <= review.Uncommitted
	}
	return review, nil
}

func validZFSName(value string) bool {
	if value == "" {
		return false
	}
	for _, part := range strings.Split(value, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
		for _, char := range part {
			if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' ||
				char >= '0' && char <= '9' || char == '_' || char == '-' || char == '.' || char == ':' {
				continue
			}
			return false
		}
	}
	return true
}

func zfsBytes(value string) (uint64, bool) {
	if value == "" || value[0] == '-' || value[0] == '+' {
		return 0, false
	}
	bytes, err := strconv.ParseUint(value, 10, 64)
	return bytes, err == nil
}

// Only the command's final line ending may be removed. Trimming whitespace
// would hide empty tab fields or alter an observed dataset name.
func zfsLines(output []byte) []string {
	return strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")
}

func addBytes(a, b uint64) (uint64, bool) {
	if b > math.MaxUint64-a {
		return 0, false
	}
	return a + b, true
}
