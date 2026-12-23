package managedhome

import (
	"strings"
	"testing"
)

func freshPairFixture() (FreshHost, FreshHost, FreshPairSelection) {
	makeSystem := func(path string) FreshDisk {
		return FreshDisk{Name: path[5:], Path: path, Type: "disk", SizeBytes: 48 << 30,
			StableID: "/dev/disk/by-id/system-" + path[5:],
			Children: []FreshDisk{{Name: path[5:] + "1", Path: path + "1", Type: "part", SizeBytes: 47 << 30, FSType: "ext4", Mountpoints: []string{"/"}}}}
	}
	makeData := func(path, id string) FreshDisk {
		return FreshDisk{Name: path[5:], Path: path, Type: "disk", SizeBytes: 64 << 30,
			StableID: "/dev/disk/by-id/" + id, SignaturesChecked: true}
	}
	compute := FreshHost{Name: "compute.example", MachineID: "machine-compute", OSID: "debian", VersionID: "13", Architecture: "x86_64", CPUThreads: 8, MemoryBytes: 23 << 30,
		Disks: []FreshDisk{makeData("/dev/sda", "compute-data"), makeSystem("/dev/sdb")}}
	storage := FreshHost{Name: "storage.example", MachineID: "machine-storage", OSID: "debian", VersionID: "13", Architecture: "x86_64", CPUThreads: 4, MemoryBytes: 7 << 30,
		Disks: []FreshDisk{makeData("/dev/sdb", "mirror-one"), makeSystem("/dev/sda"), makeData("/dev/sdc", "mirror-two")}}
	selection := FreshPairSelection{
		ComputeDisk:  "/dev/disk/by-id/compute-data",
		StorageDisks: [2]string{"/dev/disk/by-id/mirror-one", "/dev/disk/by-id/mirror-two"},
	}
	return compute, storage, selection
}

func TestFreshPairReviewProtectsSystemDisksAndBindsObservation(t *testing.T) {
	compute, storage, selection := freshPairFixture()
	plan, err := ReviewFreshPair(compute, storage, selection)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.ObservationDigest) != 64 || plan.ComputeDisk != selection.ComputeDisk || plan.StorageDisks != selection.StorageDisks ||
		len(plan.Steps) != 5 || !strings.Contains(strings.Join(plan.Steps, " "), "erase") {
		t.Fatal("fresh host preview omitted identity, disk impact or preparation steps")
	}
	storage.Disks[0].SizeBytes++
	changed, err := ReviewFreshPair(compute, storage, selection)
	if err != nil || changed.ObservationDigest == plan.ObservationDigest {
		t.Fatal("changed disk observation reused the reviewed digest")
	}
}

func TestFreshPairScopesDiskIdentityToEachHost(t *testing.T) {
	compute, storage, selection := freshPairFixture()
	// Independent hosts can legitimately use the same by-id label. Its
	// binding is the verified host identity plus the local symlink target.
	storage.Disks[0].StableID = compute.Disks[0].StableID
	selection.StorageDisks[0] = storage.Disks[0].StableID
	if _, err := ReviewFreshPair(compute, storage, selection); err != nil {
		t.Fatal("the same disk label on separate verified hosts was treated as one disk", err)
	}
}

func TestFreshPairReviewRefusesUnexpectedOrAmbiguousTargets(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*FreshHost, *FreshHost, *FreshPairSelection)
	}{
		{"system disk selected", func(c, _ *FreshHost, s *FreshPairSelection) { s.ComputeDisk = "/dev/disk/by-id/system" }},
		{"system and data share stable ID", func(c, _ *FreshHost, _ *FreshPairSelection) { c.Disks[1].StableID = c.Disks[0].StableID }},
		{"system stable ID absent", func(c, _ *FreshHost, _ *FreshPairSelection) { c.Disks[1].StableID = "" }},
		{"storage system and mirror share stable ID", func(_, s *FreshHost, _ *FreshPairSelection) { s.Disks[1].StableID = s.Disks[0].StableID }},
		{"missing root", func(c, _ *FreshHost, _ *FreshPairSelection) { c.Disks[1].Children[0].Mountpoints = nil }},
		{"root disk reordered", func(c, _ *FreshHost, _ *FreshPairSelection) {
			c.Disks[0], c.Disks[1] = c.Disks[1], c.Disks[0]
			c.Disks[0].Children[0].Mountpoints = nil
		}},
		{"existing filesystem", func(c, _ *FreshHost, _ *FreshPairSelection) { c.Disks[0].FSType = "ext4" }},
		{"existing partition", func(c, _ *FreshHost, _ *FreshPairSelection) { c.Disks[0].Children = []FreshDisk{{Type: "part"}} }},
		{"signature found", func(c, _ *FreshHost, _ *FreshPairSelection) { c.Disks[0].HasSignatures = true }},
		{"signature check missing", func(c, _ *FreshHost, _ *FreshPairSelection) { c.Disks[0].SignaturesChecked = false }},
		{"mounted candidate", func(c, _ *FreshHost, _ *FreshPairSelection) { c.Disks[0].Mountpoints = []string{"/srv"} }},
		{"unstable identity", func(c, _ *FreshHost, s *FreshPairSelection) {
			c.Disks[0].StableID = "/dev/sda"
			s.ComputeDisk = "/dev/sda"
		}},
		{"path traversal", func(c, _ *FreshHost, s *FreshPairSelection) {
			c.Disks[0].StableID = "/dev/disk/by-id/../sda"
			s.ComputeDisk = c.Disks[0].StableID
		}},
		{"repeated mirror disk", func(_, _ *FreshHost, s *FreshPairSelection) { s.StorageDisks[1] = s.StorageDisks[0] }},
		{"duplicate device path", func(c, _ *FreshHost, _ *FreshPairSelection) {
			c.Disks[1].Path = c.Disks[0].Path
			c.Disks[1].Name = c.Disks[0].Name
		}},
		{"duplicate host identity", func(c, s *FreshHost, _ *FreshPairSelection) { s.MachineID = c.MachineID }},
		{"preinstalled service", func(c, _ *FreshHost, _ *FreshPairSelection) { c.IncusPresent = true }},
		{"unsupported OS", func(c, _ *FreshHost, _ *FreshPairSelection) { c.VersionID = "12" }},
		{"extra disk", func(c, _ *FreshHost, _ *FreshPairSelection) {
			c.Disks = append(c.Disks, FreshDisk{Name: "sdc", Path: "/dev/sdc", Type: "disk", SizeBytes: 64 << 30})
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			compute, storage, selection := freshPairFixture()
			test.change(&compute, &storage, &selection)
			if _, err := ReviewFreshPair(compute, storage, selection); err == nil {
				t.Fatal("unsafe or uncertain host preparation was reviewed")
			}
		})
	}
}

func TestFreshBlockDeviceParsingRefusesChangedEvidence(t *testing.T) {
	good := `{"blockdevices":[{"name":"sda","path":"/dev/sda","type":"disk","size":68719476736,"fstype":null,"mountpoints":[],"ro":false,"rm":false}]}`
	if disks, err := ParseFreshBlockDevices([]byte(good)); err != nil || len(disks) != 1 || disks[0].SizeBytes != 64<<30 {
		t.Fatal("valid read-only lsblk projection was not parsed", err)
	}
	for _, bad := range []string{
		`{"blockdevices":[]}`,
		`{"blockdevices":[{"name":"sda","path":"/dev/sdb","type":"disk","size":1}]}`,
		`{"blockdevices":[{"name":"sda","path":"/dev/sda","type":"disk","size":1,"size":2}]}`,
		`{"blockdevices":[{"name":"sda","path":"/dev/sda","type":"disk","size":1,"unexpected":"data"}]}`,
	} {
		if _, err := ParseFreshBlockDevices([]byte(bad)); err == nil {
			t.Fatal("ambiguous disk observation was accepted")
		}
	}
}
