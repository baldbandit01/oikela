package proxmox

import "testing"

// Model one planned library, one recovery and one backup per pool. Multiple
// observations of a role require proof that they refer to the same write.
// Never collapse independent filesystem or quota limits into a pool total.
func combinePhysicalLimits(rows []capacityLimit) ([]capacityLimit, string) {
	out := make([]capacityLimit, 0, len(rows))
	pools := map[string]int{}
	type role struct {
		pool string
		kind int
	}
	seen := map[role]string{}
	for _, row := range rows {
		if !row.physical {
			out = append(out, row)
			continue
		}
		if row.pool == "" {
			return nil, "unconfirmed physical backing"
		}
		for kind, used := range []bool{row.live, row.backup, row.restore} {
			if !used {
				continue
			}
			key := role{row.pool, kind}
			if id, ok := seen[key]; ok && (id == "" || id != row.allocation) {
				return nil, "unconfirmed shared writes"
			}
			seen[key] = row.allocation
		}
		i, ok := pools[row.pool]
		if !ok {
			pools[row.pool] = len(out)
			out = append(out, row)
			continue
		}
		total := &out[i]
		if !row.fresh || !total.fresh {
			return nil, "stale storage readings"
		}
		if total.free != row.free || total.reserve != row.reserve {
			return nil, "inconsistent storage readings"
		}
		if total.dailyGrowth == nil || row.dailyGrowth == nil {
			total.dailyGrowth = nil
		} else if *total.dailyGrowth != *row.dailyGrowth {
			return nil, "inconsistent storage readings"
		}
		total.label = "shared storage"
		total.live = total.live || row.live
		total.backup = total.backup || row.backup
		total.restore = total.restore || row.restore
	}
	return out, ""
}

func TestLibraryBackingAliases(t *testing.T) {
	const gb = 1_000_000_000
	flat := uint64(0)
	plan := libraryEstimate{selected: 100 * gb, recovery: 108 * gb, churn: 2 * gb}
	// Labels describe consumer-facing roles. Only the fixture's independently
	// established backing identity tells us which views share a constraint.
	rows := []capacityLimit{
		{label: "library", pool: "a", physical: true, live: true, free: 250 * gb, reserve: 10 * gb, fresh: true, dailyGrowth: &flat},
		{label: "destination", pool: "a", physical: true, backup: true, free: 250 * gb, reserve: 10 * gb, fresh: true, dailyGrowth: &flat},
		{label: "replacement", pool: "b", physical: true, restore: true, free: 200 * gb, reserve: 10 * gb, fresh: true, dailyGrowth: &flat},
	}
	check := func(name string, want capacityFinding) {
		t.Helper()
		var visit func(int)
		visit = func(start int) {
			if start == len(rows) {
				if got := assessLibrary(plan, rows, 7); got != want {
					t.Fatalf("%s got %+v want %+v", name, got, want)
				}
				return
			}
			for i := start; i < len(rows); i++ {
				rows[start], rows[i] = rows[i], rows[start]
				visit(start + 1)
				rows[start], rows[i] = rows[i], rows[start]
			}
		}
		visit(0)
	}
	check("two directories on one disk", capacityFinding{blocked: "backup shares primary pool"})
	rows[1].pool = "b"
	rows[1].free = 200 * gb
	check("backup plus recovery exceeds free bytes", capacityFinding{blocked: "shared storage"})
	rows[1].free, rows[2].free = 220*gb, 220*gb
	check("one reserve per physical pool", capacityFinding{})
	rows[2].free++
	check("conflicting views", capacityFinding{unknown: "inconsistent storage readings"})
	rows[2].free--
	rows[2].fresh = false
	check("stale alias", capacityFinding{unknown: "stale storage readings"})
	rows[2].fresh = true
	rows[2].pool = ""
	check("unidentified recovery pool", capacityFinding{unknown: "unconfirmed physical backing"})
	rows[2].pool = "b"
	rows[2].allocation = "restore-once"
	rows = append(rows, rows[2])
	rows[3].allocation = "other"
	check("distinct recovery writes", capacityFinding{unknown: "unconfirmed shared writes"})
	rows[3].allocation = rows[2].allocation
	check("same recovery request under another path", capacityFinding{})
	rows[3].reserve++
	check("different reserves for one pool", capacityFinding{unknown: "inconsistent storage readings"})
	rows = rows[:3]
	rows[1].dailyGrowth = nil
	check("missing growth", capacityFinding{unknown: "shared storage"})
	growth := uint64(2 * gb)
	rows[1].dailyGrowth = &growth
	check("conflicting growth", capacityFinding{unknown: "inconsistent storage readings"})
	rows[2].dailyGrowth = &growth
	check("no growth headroom", capacityFinding{warning: "shared storage", days: 0})
	rows[1].free, rows[2].free = 236*gb, 236*gb
	check("additional space verified", capacityFinding{})
	rows = append(rows, capacityLimit{label: "filesystem quota", free: 101 * gb, backup: true, fresh: true, dailyGrowth: &flat})
	check("quota still limits destination", capacityFinding{blocked: "filesystem quota"})
	rows = rows[:3]
	rows[2].physical = false
	check("logical replacement only", capacityFinding{unknown: "unconfirmed physical backing"})
}
