//go:build linux

package managedhome

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestFreshPackagesPresentFromDebianStatus(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
case "$FAKE_DPKG_MODE" in
  absent) echo "dpkg-query: no packages found matching $3"; exit 1 ;;
  installed) echo "install ok installed" ;;
  residual) echo "deinstall ok config-files" ;;
  notinstalled) echo "unknown ok not-installed" ;;
  unexpected) echo "dpkg-query: database unavailable"; exit 1 ;;
  failed) echo "dpkg-query: failure"; exit 2 ;;
  blank) exit 0 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "dpkg-query"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	for _, test := range []struct {
		mode                   string
		wantPresent, wantError bool
	}{
		{"absent", false, false},
		{"notinstalled", false, false},
		{"installed", true, false},
		{"residual", true, false},
		{"unexpected", false, true},
		{"failed", false, true},
		{"blank", false, true},
	} {
		t.Run(test.mode, func(t *testing.T) {
			t.Setenv("FAKE_DPKG_MODE", test.mode)
			present, err := freshPackagesPresent(context.Background(), "incus")
			if present != test.wantPresent || (err != nil) != test.wantError {
				t.Fatalf("mode %s: present=%v err=%v", test.mode, present, err)
			}
		})
	}
}

func TestFreshPackagesPresentMissingQuery(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := freshPackagesPresent(context.Background(), "incus"); err == nil {
		t.Fatal("missing package query was accepted")
	}
}

func TestFreshPackagesPresentUnexecutableQuery(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "dpkg-query"), []byte("not executable"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if _, err := freshPackagesPresent(context.Background(), "incus"); err == nil {
		t.Fatal("unexecutable package query was accepted")
	}
}
