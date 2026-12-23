//go:build linux

package managedhome

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComputePoolInventoryRequiresArrays(t *testing.T) {
	for _, test := range []struct {
		name, pools, instances string
		valid                  bool
	}{
		{"empty arrays", `[]`, `[]`, true},
		{"pool null", `null`, `[]`, false},
		{"instance null", `[]`, `null`, false},
		{"pool blank", ``, `[]`, false},
		{"instance blank", `[]`, ``, false},
		{"pool object", `{}`, `[]`, false},
		{"instance object", `[]`, `{}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, _, err := parseComputePoolInventory([]byte(test.pools), []byte(test.instances))
			if (err == nil) != test.valid {
				t.Fatalf("inventory acceptance mismatch: %v", err)
			}
		})
	}
}

func TestIncusCommandsForceLocalWithDifferentDefaultRemote(t *testing.T) {
	path := t.TempDir()
	// The fake default remote reports the same server name. Only the local
	// endpoint identifies the machine whose disks were actually inspected.
	script := "#!/bin/sh\nif [ \"$1\" = --force-local ]; then printf local; else printf remote-same-name; fi\n"
	if err := os.WriteFile(filepath.Join(path, "incus"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", path+":"+os.Getenv("PATH"))
	for _, args := range [][]string{{"query", "/1.0"}, {"storage", "list", "--format", "json"},
		{"list", "--all-projects", "--format", "json"}, {"storage", "create", "oikela", "btrfs"},
		{"query", "/1.0/storage-pools/oikela"}} {
		out, err := runLocalIncus(context.Background(), args...)
		if err != nil || strings.TrimSpace(string(out)) != "local" {
			t.Fatalf("Incus call did not force the inspected local daemon: %v", err)
		}
	}
}
