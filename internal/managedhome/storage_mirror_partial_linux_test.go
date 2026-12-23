//go:build linux

package managedhome

import (
	"fmt"
	"strings"
	"testing"
)

func partialLayoutFixture() string {
	disk := func(name string) string {
		return fmt.Sprintf(`{"name":%q,"path":%q,"type":"disk","size":68719476736,"fstype":null,"mountpoints":[],"parttype":null,"partlabel":null,"ro":false,"rm":false,"children":[{"name":%q,"path":%q,"type":"part","size":68708990976,"fstype":null,"mountpoints":[],"parttype":"%s","partlabel":"zfs-0123456789abcdef","ro":false,"rm":false},{"name":%q,"path":%q,"type":"part","size":8388608,"fstype":null,"mountpoints":[],"parttype":"%s","partlabel":null,"ro":false,"rm":false}]}`,
			name, "/dev/"+name, name+"1", "/dev/"+name+"1", zfsDataPartitionType, name+"9", "/dev/"+name+"9", zfsReservedPartitionType)
	}
	return `{"blockdevices":[` + disk("sdb") + `,` + disk("sdc") + `]}`
}

func TestParseStorageMirrorPartialLayout(t *testing.T) {
	observation, selected := storageMirrorFixture()
	plan, err := ReviewStorageMirror(observation, selected)
	if err != nil {
		t.Fatal(err)
	}
	good := partialLayoutFixture()
	if members, err := parseStorageMirrorPartialLayout([]byte(good), observation.Host, plan); err != nil ||
		members != ([2]string{selected[0] + "-part1", selected[1] + "-part1"}) {
		t.Fatalf("owned partial layout refused: %v %v", members, err)
	}
	for _, test := range []struct{ name, data string }{
		{"wrong partition type", strings.Replace(good, zfsDataPartitionType, "unowned-type", 1)},
		{"wrong partition label", strings.Replace(good, "zfs-0123456789abcdef", "family-data", 1)},
		{"filesystem signature", strings.Replace(good, `"fstype":null`, `"fstype":"ext4"`, 1)},
		{"mounted disk", strings.Replace(good, `"mountpoints":[]`, `"mountpoints":["/home"]`, 1)},
		{"extra partition", strings.Replace(good, `"children":[`, `"children":[{"name":"sdb2","path":"/dev/sdb2","type":"part","size":1},`, 1)},
		{"wrong reserved size", strings.Replace(good, `"size":8388608`, `"size":1048576`, 1)},
		{"duplicate disk key", strings.Replace(good, `"name":"sdb"`, `"name":"sdb","name":"sdb"`, 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := parseStorageMirrorPartialLayout([]byte(test.data), observation.Host, plan); err == nil {
				t.Fatal("unexpected partial state accepted")
			}
		})
	}
}

func TestPartialZFSLabelReadback(t *testing.T) {
	good := []byte("failed to unpack label 0\nfailed to unpack label 1\nfailed to unpack label 2\nfailed to unpack label 3\n")
	if !emptyZFSLabels(good) || emptyZFSLabels([]byte("pool_guid: 123")) || emptyZFSLabels(good[:len(good)-24]) {
		t.Fatal("partial label check accepted data or refused empty labels")
	}
	if partitionName("nvme0n1", 1) != "nvme0n1p1" || partitionName("sdb", 9) != "sdb9" {
		t.Fatal("partition name construction changed")
	}
}
