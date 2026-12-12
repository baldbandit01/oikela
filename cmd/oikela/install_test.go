//go:build !windows && oikela_lab

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oikela/internal/proxmox"
)

const installTestKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGwSK8Ep7hkVpuDYvfzw0D7p0YWVm+cEO35wC/kv1bBm"

func TestInstallerHostLifecycle(t *testing.T) {
	for _, scenario := range []struct{ kind, outcome string }{
		{"qemu", "normal"}, {"lxc", "normal"}, {"qemu", "stopped"}, {"qemu", "running"},
		{"lxc", "cleanup"}, {"lxc", "absent"}, {"lxc", "stage retry"}, {"lxc", "conflict"}, {"lxc", "wrong approval"},
	} {
		t.Run(scenario.kind+"/"+scenario.outcome, func(t *testing.T) {
			dir := t.TempDir()
			tools := filepath.Join(dir, "bin")
			if err := os.Mkdir(tools, 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", tools+":"+os.Getenv("PATH"))
			t.Setenv("FIXTURE", dir)
			t.Setenv("KEY", installTestKey)
			checksum := strings.Repeat("a", 128)
			t.Setenv("SHA", checksum)
			const qemuURL = "https://cdimage.debian.org/images/cloud/trixie/20261123-2671/debian-13-genericcloud-amd64-20261123-2671.qcow2"
			const lxcURL = "https://download.proxmox.com/images/system/debian-13-standard_13.6-1_amd64.tar.zst"
			t.Setenv("QEMU_URL", qemuURL)
			t.Setenv("LXC_URL", lxcURL)

			script := func(name, content string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(tools, name), []byte("#!/bin/sh\nset -eu\n"+content), 0700); err != nil {
					t.Fatal(err)
				}
			}
			script("pvesh", `
case "$2" in
/cluster/resources) printf '%s\n' '[{"vmid":900,"type":"lxc","node":"fixture"}]' ;;
/nodes/fixture/lxc/900/config)
    if test -e "$FIXTURE/conflict"; then
        printf '%s\n' '{"net0":"name=eth0,ip=192.0.2.5/28"}'
    else
        printf '%s\n' '{"net0":"name=eth0,ip=192.0.2.4/28"}'
    fi ;;
*) exit 1 ;;
esac
`)
			script("python3", `
helper=$1
shift
if test "$1" = --resolve; then
    case "$2" in qemu) image=$QEMU_URL ;; lxc) image=$LXC_URL ;; *) exit 1 ;; esac
    printf '{"image_url":"%s","image_checksum":"%s"}\n' "$image" "$SHA"
    exit
fi
case "$helper" in
*workload-image.py)
    printf '%s\n' "${7:-stage}" >> "$FIXTURE/image-log"
    case "${7:-stage}" in
    --assert-absent) test ! -e "$FIXTURE/staged" ;;
    --verify-staged) test -e "$FIXTURE/staged" ;;
    --remove-staged) rm -f "$FIXTURE/staged" ;;
    stage) test ! -e "$FIXTURE/fail-stage"; touch "$FIXTURE/staged" ;;
    --resume-staged) touch "$FIXTURE/staged" ;;
    *) exit 1 ;;
    esac ;;
*enroll-workload.py)
    if test "${9:-}" = --revoke; then
        rm "$8"
        touch "$FIXTURE/revoked"
    else
        test "$7" = --credential-file
        (umask 077; printf '%s\n' 'oikela-job-9913@pve!workload=synthetic' > "$8")
    fi ;;
*) exit 1 ;;
esac
`)
			script("perl", `printf '%s\n' "$KEY"`)
			script("ssh", `
cat >> "$FIXTURE/controller-log"
printf '\n' >> "$FIXTURE/controller-log"
test ! -e "$FIXTURE/fail-provider"
`)
			script("pct", `
case "$4" in
sh)
    test "$7" = oikela-operator
    test "$8" = fixtureop
    test "$9" = "$KEY"
    touch "$FIXTURE/operator" ;;
cat) printf '%s fixture-host\n' "$KEY" ;;
*) exit 1 ;;
esac
`)
			site := installSite{
				Target: proxmox.WorkloadPlan{
					Origin: "https://fixture.invalid:8006", Node: "fixture", Kind: scenario.kind,
					ImageStorage: "fixture-images", VMID: 9913, Name: "guest", Storage: "fixture-disks",
					Zone: "fixture-zone", Bridge: "fixture-net", Gateway: "192.0.2.1",
					Operator: "fixtureop", PublicKey: installTestKey,
				},
				Network: "192.0.2.0/28", Reserved: []string{"192.0.2.2"}, Controller: "fixture-controller",
			}
			stateDir := filepath.Join(dir, "state")
			other := filepath.Join(stateDir, "9912")
			if err := os.MkdirAll(other, 0700); err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(installRecord{Plan: proxmox.WorkloadPlan{VMID: 9912, Address: "192.0.2.3/28"}, Phase: "submitted"})
			if err != nil {
				t.Fatal(err)
			}
			if err := saveInstallFile(filepath.Join(other, "state.json"), data); err != nil {
				t.Fatal(err)
			}
			plan := site.Target
			plan.Address, plan.ImageChecksum, plan.Boot = "192.0.2.5/28", checksum, true
			plan.ImageURL = qemuURL
			if plan.Kind == "lxc" {
				plan.ImageURL, plan.Nesting = lxcURL, true
			}
			review, err := plan.Review()
			if err != nil {
				t.Fatal(err)
			}
			if plan.Kind == "lxc" && review.Create.Has("ssh-public-keys") {
				t.Fatal("installer exposes a root bootstrap key")
			}
			var output, log bytes.Buffer
			run := func(mode, answer string) error {
				output.Reset()
				log.Reset()
				input := bufio.NewReader(strings.NewReader(answer + "\nverified\n"))
				h := hostInstaller{stateDir, dir, "unused", input, json.NewEncoder(&output), &log}
				keyPath := ""
				if mode == "running" {
					keyPath = filepath.Join(dir, "trusted-console.pub")
					if err := os.WriteFile(keyPath, []byte(installTestKey), 0600); err != nil {
						t.Fatal(err)
					}
				}
				return h.run(context.Background(), site, mode, keyPath)
			}
			touch := func(name string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			remove := func(name string) {
				t.Helper()
				if err := os.Remove(filepath.Join(dir, name)); err != nil {
					t.Fatal(err)
				}
			}
			expectError := func(mode, want string) {
				t.Helper()
				if err := run(mode, review.Digest); err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("expected %q, got %v (%s)", want, err, &log)
				}
			}
			if scenario.outcome == "wrong approval" {
				if err := run("", "incorrect"); err == nil {
					t.Fatal("unexpected approval")
				}
				if _, err := os.Stat(filepath.Join(stateDir, "9913")); !os.IsNotExist(err) {
					t.Fatal("unapproved operation created a record")
				}
				return
			}
			switch scenario.outcome {
			case "stage retry", "conflict":
				touch("fail-stage")
				expectError("", "staging interrupted")
				remove("fail-stage")
				if scenario.outcome == "conflict" {
					touch("conflict")
					expectError("", "no longer available")
					if _, err := os.Stat(filepath.Join(dir, "controller-log")); !os.IsNotExist(err) {
						t.Fatal("conflicting allocation reached the controller")
					}
					return
				}
			case "stopped", "running", "cleanup", "absent":
				touch("fail-provider")
				expectError("", "provisioning interrupted")
				expectError("", "provider operation uncertain")
				remove("fail-provider")
			}
			mode := ""
			switch scenario.outcome {
			case "stopped", "running", "cleanup", "absent":
				mode = scenario.outcome
			}
			if err := run(mode, review.Digest); err != nil {
				t.Fatalf("%v\n%s", err, &log)
			}
			var saved installRecord
			if err := loadInstallJSON(filepath.Join(stateDir, "9913", "state.json"), &saved); err != nil {
				t.Fatal(err)
			}
			wantPhase := "complete"
			if mode == "cleanup" {
				wantPhase = "cleaned"
			}
			if saved.Plan.Address != plan.Address || saved.Phase != wantPhase || !strings.Contains(output.String(), `"done":true`) {
				t.Fatalf("unexpected result %+v %s", saved, &output)
			}
			for _, path := range []string{filepath.Join(dir, "staged"), filepath.Join(stateDir, "9913", "credential")} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("temporary file still exists: %s", path)
				}
			}
			calls, err := os.ReadFile(filepath.Join(dir, "controller-log"))
			wantCreates := 1
			if mode == "absent" {
				wantCreates = 2 // The second request requires explicit absent recovery.
			}
			if err != nil || strings.Count(string(calls), `"Mode":"create"`) != wantCreates {
				t.Fatalf("expected %d create requests, got %q (%v)", wantCreates, calls, err)
			}
			if (mode == "running" || mode == "stopped") && !strings.Contains(string(calls), fmt.Sprintf(`"Mode":%q`, mode)) {
				t.Fatalf("missing %s recovery: %s", mode, calls)
			}
		})
	}
}

func TestWorkstationAccessPinsGuestKey(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("KEY", installTestKey)
	t.Setenv("IDENTITY", filepath.Join(dir, "workstation identity"))
	fake := `#!/bin/sh
set -eu
while test "$#" -gt 0; do
    case "$1" in
        -i) shift; test "$1" = "$IDENTITY"; identity=yes ;;
        StrictHostKeyChecking=yes) strict=yes ;;
        UserKnownHostsFile=*)
            grep -Fx "192.0.2.5 $KEY" "${1#*=}"
            pinned=yes ;;
        ProxyCommand=*) jump=yes ;;
        fixtureop@192.0.2.5)
            shift
            case "$1" in *'sudo -n true'*'192.0.2.5/28'*'192.0.2.1'*) checks=yes ;; esac ;;
    esac
    shift
done
test "${identity:-}${strict:-}${pinned:-}${jump:-}${checks:-}" = yesyesyesyesyes
`
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	access := installAccess{
		Plan: proxmox.WorkloadPlan{
			Origin: "https://fixture.invalid:8006", Node: "fixture", Kind: "lxc",
			ImageURL:      "https://download.proxmox.com/images/system/debian-13-standard_13.6-1_amd64.tar.zst",
			ImageChecksum: strings.Repeat("a", 128), ImageStorage: "fixture-images",
			VMID: 9913, Name: "guest", Storage: "fixture-disks", Zone: "fixture-zone",
			Bridge: "fixture-net", Gateway: "192.0.2.1", Address: "192.0.2.5/28",
			Operator: "fixtureop", PublicKey: installTestKey, Nesting: true, Boot: true,
		},
		HostKey: installTestKey,
	}
	if err := verifyInstallAccess(context.Background(), access, os.Getenv("IDENTITY"), "fixture-jump"); err != nil {
		t.Fatal(err)
	}
	access.HostKey = "invalid"
	if err := verifyInstallAccess(context.Background(), access, os.Getenv("IDENTITY"), "fixture-jump"); err == nil {
		t.Fatal("accepted an invalid host key")
	}
}
