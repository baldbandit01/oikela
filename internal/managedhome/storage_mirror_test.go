package managedhome

import (
	"strings"
	"testing"
)

func storageMirrorFixture() (StorageMirrorObservation, [2]string) {
	_, host, selection := freshPairFixture()
	host.ZFSPresent = true
	return StorageMirrorObservation{Host: host}, selection.StorageDisks
}

func TestStorageMirrorReviewBindsPostPackageDisks(t *testing.T) {
	observation, selected := storageMirrorFixture()
	plan, err := ReviewStorageMirror(observation, selected)
	if err != nil {
		t.Fatal(err)
	}
	if plan.PoolName != "oikela" || plan.RootDisk != observation.Host.Disks[1].StableID ||
		plan.Disks != selected || len(plan.ObservationDigest) != 64 ||
		!strings.Contains(strings.Join(plan.Steps, " "), "erases both selected disks") {
		t.Fatal("mirror plan omitted scope or effect")
	}
	observation.Host.Disks[2].SizeBytes++
	changed, err := ReviewStorageMirror(observation, selected)
	if err != nil || changed.ObservationDigest == plan.ObservationDigest {
		t.Fatal("changed disk observation reused the reviewed digest")
	}
}

func TestStorageMirrorReviewRefusesSystemDiskAndChangedState(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*StorageMirrorObservation, *[2]string)
	}{
		{"actual root selected", func(o *StorageMirrorObservation, s *[2]string) { s[0] = o.Host.Disks[1].StableID }},
		{"first mirror collides with root", func(o *StorageMirrorObservation, _ *[2]string) { o.Host.Disks[0].StableID = o.Host.Disks[1].StableID }},
		{"second mirror collides with root", func(o *StorageMirrorObservation, _ *[2]string) { o.Host.Disks[2].StableID = o.Host.Disks[1].StableID }},
		{"root identity missing", func(o *StorageMirrorObservation, _ *[2]string) { o.Host.Disks[1].StableID = "" }},
		{"existing pool", func(o *StorageMirrorObservation, _ *[2]string) { o.Pools = []string{"unowned"} }},
		{"ZFS missing", func(o *StorageMirrorObservation, _ *[2]string) { o.Host.ZFSPresent = false }},
		{"Incus on storage", func(o *StorageMirrorObservation, _ *[2]string) { o.Host.IncusPresent = true }},
		{"unexpected partition", func(o *StorageMirrorObservation, _ *[2]string) {
			o.Host.Disks[2].Children = []FreshDisk{{Type: "part"}}
		}},
		{"disk signature", func(o *StorageMirrorObservation, _ *[2]string) { o.Host.Disks[2].HasSignatures = true }},
		{"disk swapped", func(o *StorageMirrorObservation, _ *[2]string) { o.Host.Disks[2].StableID = "/dev/disk/by-id/another" }},
		{"same selected disk twice", func(_ *StorageMirrorObservation, s *[2]string) { s[1] = s[0] }},
	} {
		t.Run(test.name, func(t *testing.T) {
			observation, selected := storageMirrorFixture()
			test.change(&observation, &selected)
			if _, err := ReviewStorageMirror(observation, selected); err == nil {
				t.Fatal("unsafe mirror selection was reviewed")
			}
		})
	}
}
