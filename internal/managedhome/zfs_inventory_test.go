package managedhome

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

const gib = uint64(1024 * 1024 * 1024)

func zfsFixture(t *testing.T) (ZFSPool, map[string]ZFSDataset) {
	t.Helper()
	poolText := fmt.Sprintf("other\t%d\t%d\t%d\npool\t%d\t%d\t%d\n", 10*gib, 2*gib, 8*gib, 2000*gib, 800*gib, 1200*gib)
	pool, err := ParseZFSPools([]byte(poolText), "pool")
	if err != nil {
		t.Fatal(err)
	}
	datasetText := fmt.Sprintf("pool/homes/blue\t%d\t%d\t%d\t%d\npool/homes/green\t%d\t%d\t%d\t%d\n",
		100*gib, 400*gib, 500*gib, 0*gib, 50*gib, 250*gib, 300*gib, 20*gib)
	datasets, err := ParseZFSDatasets([]byte(datasetText))
	if err != nil {
		t.Fatal(err)
	}
	return pool, datasets
}

func TestReadOnlyZFSGrowthReview(t *testing.T) {
	pool, datasets := zfsFixture(t)
	reserve := 100 * gib // supplied by the caller; this code does not choose policy
	owned := []string{"pool/homes/blue", "pool/homes/green"}
	review, err := ReviewZFSGrowth(pool, datasets, owned, "pool/homes/blue", 250*gib, &reserve)
	if err != nil {
		t.Fatal(err)
	}
	if !review.FitsObservedHeadroom || review.CurrentLimit != 500*gib || review.ProposedLimit != 750*gib ||
		review.Used != 100*gib || review.Available != 400*gib || review.Assigned != 800*gib ||
		review.PoolFree != 1200*gib || review.Reserved != 20*gib || review.SafetyReserve != 100*gib || review.Uncommitted != 450*gib {
		t.Fatalf("growth review confused limits, usage, reserve or available space: %+v", review)
	}
	// The same observation cannot silently approve growth beyond uncommitted
	// space, even though the selected dataset alone reports 400 GiB available.
	tooLarge, err := ReviewZFSGrowth(pool, datasets, owned, "pool/homes/blue", 500*gib, &reserve)
	if err != nil || tooLarge.FitsObservedHeadroom || tooLarge.Uncommitted != 450*gib {
		t.Fatal("overcommitted growth was approved")
	}
	if _, err := ReviewZFSGrowth(pool, datasets, owned, "pool/homes/blue", 250*gib, nil); err == nil {
		t.Fatal("missing reserve policy was treated as approval")
	}
}

func TestZFSReadbackRejectsWrongOrIncompleteInventory(t *testing.T) {
	pool, datasets := zfsFixture(t)
	reserve := 100 * gib
	owned := []string{"pool/homes/blue", "pool/homes/green"}
	for _, tc := range []struct {
		name, output, target string
	}{
		{"missing pool", "other\t10\t2\t8\n", "pool"},
		{"duplicate pool", "pool\t100\t20\t80\npool\t100\t20\t80\n", "pool"},
		{"short row", "pool\t100\t20\n", "pool"},
		{"human unit", "pool\t100G\t20\t80\n", "pool"},
		{"contradictory bytes", "pool\t100\t80\t30\n", "pool"},
		{"wrong target", "pool\t100\t20\t80\n", "other"},
		{"unsafe name", "pool;host\t100\t20\t80\n", "pool;host"},
		{"empty first column", "\tpool\t100\t20\t80\n", "pool"},
		{"space-prefixed name", " pool\t100\t20\t80\n", "pool"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseZFSPools([]byte(tc.output), tc.target); err == nil {
				t.Fatal("unsafe pool observation accepted")
			}
		})
	}
	for _, tc := range []string{
		"pool/homes/blue\t1\t2\t3\n",
		"pool/homes/blue\t1\t2\t3\t0\t\n",
		" pool/homes/blue\t1\t2\t3\t0\n",
		"pool/homes/blue\t1\t2\t3\t0\npool/homes/blue\t1\t2\t3\t0\n",
		"pool/homes/blue\t1\t2\tunknown\t0\n",
		"pool/homes/blue\t1\t2\t3\t-1\n",
	} {
		if _, err := ParseZFSDatasets([]byte(tc)); err == nil {
			t.Fatal("unsafe dataset observation accepted")
		}
	}
	for _, tc := range []struct {
		name, target string
		owned        []string
		mutate       func(map[string]ZFSDataset)
	}{
		{"unowned target", "pool/homes/other", owned, nil},
		{"duplicate owned", "pool/homes/blue", []string{"pool/homes/blue", "pool/homes/blue"}, nil},
		{"wrong pool", "other/homes/blue", []string{"other/homes/blue"}, nil},
		{"unbounded home", "pool/homes/blue", owned, func(m map[string]ZFSDataset) { x := m["pool/homes/green"]; x.QuotaSet = false; m[x.Name] = x }},
		{"zero home limit", "pool/homes/blue", owned, func(m map[string]ZFSDataset) { x := m["pool/homes/green"]; x.Quota = 0; m[x.Name] = x }},
		{"impossible free space", "pool/homes/blue", owned, func(m map[string]ZFSDataset) { x := m["pool/homes/green"]; x.Available = x.Quota; m[x.Name] = x }},
		{"used beyond limit", "pool/homes/blue", owned, func(m map[string]ZFSDataset) { x := m["pool/homes/green"]; x.Used = x.Quota + 1; m[x.Name] = x }},
		{"reservation beyond limit", "pool/homes/blue", owned, func(m map[string]ZFSDataset) { x := m["pool/homes/green"]; x.Reservation = x.Quota + 1; m[x.Name] = x }},
		{"missing home", "pool/homes/blue", owned, func(m map[string]ZFSDataset) { delete(m, "pool/homes/green") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := make(map[string]ZFSDataset, len(datasets))
			for key, value := range datasets {
				copy[key] = value
			}
			if tc.mutate != nil {
				tc.mutate(copy)
			}
			if _, err := ReviewZFSGrowth(pool, copy, tc.owned, tc.target, 250*gib, &reserve); err == nil {
				t.Fatal("unverified ownership or limit was accepted")
			}
		})
	}
	large := datasets["pool/homes/blue"]
	large.Quota = math.MaxUint64
	datasets[large.Name] = large
	if _, err := ReviewZFSGrowth(pool, datasets, []string{large.Name}, large.Name, 250*gib, &reserve); err == nil || !strings.Contains(err.Error(), "range") {
		t.Fatal("quota overflow was accepted")
	}
	freshPool, freshDatasets := zfsFixture(t)
	if review, err := ReviewZFSGrowth(freshPool, freshDatasets, owned, "pool/homes/blue", 250*gib, &reserve); err != nil || !review.FitsObservedHeadroom {
		t.Fatal("valid pool control did not pass")
	}
	freshPool.Allocated = freshPool.Size
	if _, err := ReviewZFSGrowth(freshPool, freshDatasets, owned, "pool/homes/blue", 250*gib, &reserve); err == nil {
		t.Fatal("contradictory direct pool observation was accepted")
	}
}

func TestZFSUnboundedAndReservationRemainDistinct(t *testing.T) {
	for _, unset := range []string{"none", "-"} {
		datasets, err := ParseZFSDatasets([]byte("pool/homes/blue\t10\t90\t" + unset + "\t" + unset + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		blue := datasets["pool/homes/blue"]
		if blue.QuotaSet || blue.Quota != 0 || blue.Reservation != 0 {
			t.Fatal("unbounded quota was mistaken for a zero-sized assignment")
		}
		reserve := uint64(0)
		if _, err := ReviewZFSGrowth(ZFSPool{Name: "pool", Size: 100, Free: 90}, datasets, []string{blue.Name}, blue.Name, 1, &reserve); err == nil {
			t.Fatal("growth was offered without an enforceable current limit")
		}
	}
}
