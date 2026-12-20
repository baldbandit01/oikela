package proxmox

import (
	"math"
	"testing"
)

// Isolated #93 experiment. The caller supplies reviewed byte costs and
// reviewed pool identities. Repeated views of one planned allocation
// may share a pool. Growth and reserve are totals for the whole pool.
// Logical limits still constrain fit but cannot prove independence (#61).
type libraryEstimate struct {
	selected, count, perItemIndex, derivatives, staging, churn, recovery uint64
}
type capacityLimit struct {
	pool, allocation      string
	label                 string
	free, reserve         uint64
	dailyGrowth           *uint64
	fresh                 bool
	physical              bool
	live, backup, restore bool
}
type capacityFinding struct {
	blocked, unknown, warning string
	days                      uint64
}

// Report only limiting resource categories, never inventory paths or members.
// Use subtraction so large inventories cannot wrap into a passing decision.
func assessLibrary(e libraryEstimate, limits []capacityLimit, leadDays uint64) capacityFinding {
	limits, problem := combinePhysicalLimits(limits)
	if problem != "" {
		return capacityFinding{unknown: problem}
	}
	var result capacityFinding
	var live, backup, restore bool
	var primaryPool, separateBackup, sharedBackup, recoveryPool bool
	for _, limit := range limits {
		live = live || limit.live
		backup = backup || limit.backup
		restore = restore || limit.restore
		if !limit.fresh {
			result.unknown = limit.label
			continue
		}
		if limit.physical {
			primaryPool = primaryPool || limit.live
			recoveryPool = recoveryPool || limit.restore
			separateBackup = separateBackup || (limit.backup && !limit.live)
			sharedBackup = sharedBackup || (limit.backup && limit.live)
		}
		left := limit.free
		spend := func(n uint64) bool {
			if n > left {
				return false
			}
			left -= n
			return true
		}
		if !spend(limit.reserve) ||
			limit.live && (!spend(e.selected) || !spend(e.derivatives) || !spend(e.staging) ||
				(e.count != 0 && e.perItemIndex > left/e.count) || !spend(e.count*e.perItemIndex)) ||
			limit.backup && (!spend(e.selected) || !spend(e.churn)) ||
			limit.restore && !spend(e.recovery) {
			result.blocked = limit.label
			return result
		}
		if limit.dailyGrowth == nil {
			result.unknown = limit.label
			continue
		}
		if rate := *limit.dailyGrowth; rate > 0 {
			days := left / rate
			if days <= leadDays && (result.warning == "" || days < result.days) {
				result.warning, result.days = limit.label, days
			}
		}
	}
	if !live || !backup || !restore {
		result.unknown = "missing capacity evidence"
	} else if sharedBackup && !separateBackup {
		result.blocked = "backup shares primary pool"
	} else if (!primaryPool || !separateBackup || !recoveryPool) && result.unknown == "" {
		result.unknown = "unconfirmed physical backing"
	}
	return result
}

func TestLibraryCapacityEvidence(t *testing.T) {
	const gb = 1_000_000_000
	growth := uint64(gb)
	estimate := libraryEstimate{selected: 100 * gb, count: 10000, perItemIndex: 100000, derivatives: 8 * gb, staging: 5 * gb, churn: 2 * gb, recovery: 100 * gb}
	limits := []capacityLimit{
		{label: "provisioned guest", free: HomeDiskGiB << 30, fresh: true, live: true, dailyGrowth: &growth},
		{label: "usable filesystem", free: 140 * gb, fresh: true, live: true, dailyGrowth: &growth},
		{label: "physical backing", pool: "primary", physical: true, free: 150 * gb, reserve: 10 * gb, fresh: true, live: true, dailyGrowth: &growth},
		{label: "backup destination", free: 120 * gb, fresh: true, backup: true, dailyGrowth: &growth},
		{label: "recovery space", pool: "replacement", physical: true, free: 130 * gb, fresh: true, restore: true, dailyGrowth: &growth},
	}
	check := func(want capacityFinding) {
		t.Helper()
		if got := assessLibrary(estimate, limits, 7); got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
	// Existing setup artifacts cannot grant space on retry.
	for range 2 {
		check(capacityFinding{blocked: "provisioned guest"})
	}
	// A smaller selection is evaluated on its own. No protection
	// claim follows for either the selected or excluded originals.
	full := estimate
	estimate = libraryEstimate{selected: gb, count: 100, perItemIndex: 100000, derivatives: gb, staging: gb, churn: gb, recovery: gb}
	check(capacityFinding{unknown: "unconfirmed physical backing", warning: "provisioned guest", days: 5})
	estimate = full
	limits[0].free = 160 * gb
	check(capacityFinding{unknown: "unconfirmed physical backing"})
	limits[3].pool = "external"
	limits[3].physical = true
	check(capacityFinding{})
	if got := assessLibrary(estimate, limits[:4], 7); got.unknown == "" {
		t.Fatal("missing recovery evidence")
	}
	limits[2].fresh = false
	check(capacityFinding{unknown: "physical backing"})
	limits[2].fresh = true
	limits[3].dailyGrowth = nil
	check(capacityFinding{unknown: "backup destination"})
	spike := uint64(4 * gb)
	limits[3].dailyGrowth = &spike
	limits[1].dailyGrowth = &spike
	check(capacityFinding{warning: "backup destination", days: 4})
	limits[3].free = 101 * gb
	check(capacityFinding{blocked: "backup destination", warning: "usable filesystem", days: 6})
	limits[3].free = 150 * gb
	check(capacityFinding{warning: "usable filesystem", days: 6})
	limits[1].free = 160 * gb
	check(capacityFinding{})
	// Two logical stores can share the same constrained physical pool.
	limits[2].backup = true
	limits[3].physical = false // logical destination on the primary pool
	check(capacityFinding{blocked: "physical backing"})
	limits[2].free = 300 * gb
	check(capacityFinding{blocked: "backup shares primary pool"})
	// A supplemental same-pool copy may coexist with an independent one.
	limits = append(limits, capacityLimit{label: "external disk", pool: "external", physical: true, free: 150 * gb, fresh: true, backup: true, dailyGrowth: &growth})
	check(capacityFinding{})
	estimate.count = math.MaxUint64
	check(capacityFinding{blocked: "provisioned guest"})
}
