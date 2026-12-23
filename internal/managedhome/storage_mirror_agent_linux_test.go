//go:build linux

package managedhome

import "testing"

func TestParseStorageMirrorStatus(t *testing.T) {
	const good = `  pool: oikela
 state: ONLINE
config:

	NAME                                            STATE     READ WRITE CKSUM
	oikela                                          ONLINE       0     0     0
	  mirror-0                                      ONLINE       0     0     0
	    /dev/disk/by-id/disk-one-part1              ONLINE       0     0     0
	    /dev/disk/by-id/disk-two-part1              ONLINE       0     0     0

errors: No known data errors
`
	members, err := parseStorageMirrorStatus([]byte(good), "oikela")
	if err != nil || members != ([2]string{"/dev/disk/by-id/disk-one", "/dev/disk/by-id/disk-two"}) {
		t.Fatalf("matching mirror was not parsed: %v %v", members, err)
	}
	for _, bad := range []string{
		"", "config:\nNAME STATE\noikela ONLINE\nmirror-0 ONLINE\n/dev/disk/by-id/disk-one ONLINE\n",
		"config:\nNAME STATE\noikela ONLINE\nmirror-0 ONLINE\n/dev/disk/by-id/disk-one ONLINE\n/dev/disk/by-id/disk-two DEGRADED\n",
		"config:\nNAME STATE\noikela ONLINE\nmirror-0 ONLINE\n/dev/disk/by-id/disk-one ONLINE\n/dev/disk/by-id/disk-two ONLINE\n/dev/disk/by-id/extra ONLINE\n",
		"config:\nNAME STATE\noikela ONLINE\nmirror-0 ONLINE\n/dev/disk/by-id/disk-one ONLINE\n/dev/disk/by-id/disk-two ONLINE\n\nlogs ONLINE\n",
	} {
		if _, err := parseStorageMirrorStatus([]byte(bad), "oikela"); err == nil {
			t.Fatal("unexpected mirror status was accepted")
		}
	}
}
