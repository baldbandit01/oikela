package managedhome

import (
	"strings"
	"testing"
)

const computeAptFixture = `Reading package lists...
The following NEW packages will be installed:
  incus incus-base
Inst incus-base (6.0.4-2+deb13u12 Debian:13/stable [amd64])
Inst incus (6.0.4-2+deb13u12 Debian:13/stable [amd64])
Conf incus-base (6.0.4-2+deb13u12 Debian:13/stable [amd64])
Conf incus (6.0.4-2+deb13u12 Debian:13/stable [amd64])
`

const computeStorageAptFixture = `Reading package lists...
The following NEW packages will be installed:
  btrfs-progs libreiserfscore0t64
Inst libreiserfscore0t64 (1.2.3-1 Debian:13/stable [amd64])
Inst btrfs-progs (6.12-1 Debian:13/stable [amd64])
Conf libreiserfscore0t64 (1.2.3-1 Debian:13/stable [amd64])
Conf btrfs-progs (6.12-1 Debian:13/stable [amd64])
`

const computeNetworkAptFixture = `Reading package lists...
The following NEW packages will be installed:
  dnsmasq-base
Inst dnsmasq-base (2.91-1+deb13u2 Debian:13/stable [amd64])
Conf dnsmasq-base (2.91-1+deb13u2 Debian:13/stable [amd64])
`

const computePlatformAptFixture = computeAptFixture + computeStorageAptFixture + computeNetworkAptFixture

const storageAptFixture = `Reading package lists...
Inst linux-headers-6.12.122+deb13-amd64 (6.12.122-1 Debian:13/stable [amd64])
Inst zfs-dkms (2.3.9-0+deb13u1 Debian:13/stable [all])
Inst zfsutils-linux (2.3.9-0+deb13u1 Debian:13/stable [amd64])
Inst zfs-zed (2.3.9-0+deb13u1 Debian:13/stable [amd64])
`

func TestDebianPackagePreviewBindsRoleAndTransaction(t *testing.T) {
	for _, test := range []struct {
		role, fixture string
		packages      int
	}{
		{"compute-platform", computePlatformAptFixture, 5},
		{"compute", computeAptFixture, 2},
		{"compute-storage", computeStorageAptFixture, 2},
		{"compute-network", computeNetworkAptFixture, 1},
		{"storage", storageAptFixture, 4},
	} {
		plan, err := ReviewDebianPackageInstall(test.role, "machine-A", "debian", "13", "x86_64", "6.12.122+deb13-amd64", []byte(test.fixture))
		if err != nil || len(plan.Install) != test.packages || len(plan.Digest) != 64 || !strings.Contains(plan.Summary, "no existing package") {
			t.Fatalf("valid %s package preview failed: %v", test.role, err)
		}
		if test.role == "compute-storage" && !strings.Contains(plan.Summary, "same dedicated compute machine") {
			t.Fatal("backend package preview suggests a separate machine")
		}
		if test.role == "compute-network" && !strings.Contains(plan.Summary, "same dedicated compute machine") {
			t.Fatal("network package preview suggests a separate machine")
		}
		changed, err := ReviewDebianPackageInstall(test.role, "machine-B", "debian", "13", "x86_64", "6.12.122+deb13-amd64", []byte(test.fixture))
		if err != nil || changed.Digest == plan.Digest {
			t.Fatal("preview digest did not bind the machine identity")
		}
	}
}

func TestDebianPackagePreviewRefusesUnsafeTransactions(t *testing.T) {
	for _, test := range []struct {
		name, role, os, kernel, simulation string
	}{
		{"removal", "compute", "debian", "6.12.122+deb13-amd64", computeAptFixture + "Remv old-package [1.0]\n"},
		{"upgrade", "compute", "debian", "6.12.122+deb13-amd64", "Inst incus [1.0] (2.0 Debian:13/stable [amd64])\n"},
		{"missing required", "storage", "debian", "6.12.122+deb13-amd64", storageAptFixture[:strings.Index(storageAptFixture, "Inst zfs-zed")]},
		{"missing compute backend", "compute-storage", "debian", "6.12.122+deb13-amd64", "Inst libreiserfscore0t64 (1.2.3-1 Debian:13/stable [amd64])\n"},
		{"missing compute networking", "compute-network", "debian", "6.12.122+deb13-amd64", "Inst other (1.2.3-1 Debian:13/stable [amd64])\n"},
		{"missing bundled Btrfs", "compute-platform", "debian", "6.12.122+deb13-amd64", computeAptFixture + computeNetworkAptFixture},
		{"missing bundled DHCP helper", "compute-platform", "debian", "6.12.122+deb13-amd64", computeAptFixture + computeStorageAptFixture},
		{"duplicate", "compute", "debian", "6.12.122+deb13-amd64", computeAptFixture + "Inst incus (6.0.4-2+deb13u12 Debian:13/stable [amd64])\n"},
		{"unexpected name", "compute", "debian", "6.12.122+deb13-amd64", computeAptFixture + "Inst incus/evil (1.0 Debian:13/stable [amd64])\n"},
		{"unexpected configuration", "compute", "debian", "6.12.122+deb13-amd64", computeAptFixture + "Conf surprise (1.0 Debian:13/stable [amd64])\n"},
		{"wrong configuration version", "compute", "debian", "6.12.122+deb13-amd64", strings.Replace(computeAptFixture, "Conf incus (6.0.4-2+deb13u12", "Conf incus (9.9", 1)},
		{"unsupported OS", "compute", "ubuntu", "6.12.122+deb13-amd64", computeAptFixture},
		{"invalid kernel", "storage", "debian", "../evil", storageAptFixture},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := ReviewDebianPackageInstall(test.role, "machine-A", test.os, "13", "x86_64", test.kernel, []byte(test.simulation)); err == nil {
				t.Fatal("unsafe package preparation was reviewed")
			}
		})
	}
}
