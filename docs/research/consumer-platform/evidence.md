# Evidence ledger and reproduction

[Recommendation](README.md) · [Disposable qualification](qualification.md)

## Scope and provenance

2026-12-12. GitHub default branch and Git remote HEAD agreed on [0185839cf780c12f74b6bf0ed40cdcf89e2bc45f](https://github.com/baldbandit01/oikela/commit/0185839cf780c12f74b6bf0ed40cdcf89e2bc45f). Initial Cloud checkout 2673f2e was stale. Used a separate clean worktree from verified main. No changes to the control plane, decisions, dependency manifests, distribution or lab. Unprivileged Linux AMD64, no effective capabilities, no /dev/kvm. Temporary Unix sockets and local fixtures worked. No hypervisor daemon, host changes, live images, household data or infrastructure credentials used. This cannot establish boot, isolation, throughput or usability.

**Historical evidence reviewed before experiments.** [Status](../../status.md), [qualification](../../controller-enrollment-lab.md) especially lines 158–194 and the core and Photos walkthroughs, [networking](../../networking.md), [recovery](../../protection-and-recovery.md) and [decisions](../../decisions/README.md). The disposable direct paths report checksum-bound VM and unprivileged LXC boot, trusted non-root SSH and cleanup. A stopped VM required reviewed start. Controller-only VM tests cover scoped denial and revocation. Do not extend that to all container grants, nested workloads or automatic issuance. The managed path records host-local rollback after real reboot. Private access, owner login, backup/restore and optional Photos were exercised in specific configurations, some with prepared client trust. No complete consumer replacement, successor, native device trust or unattended blank-host demonstration follows. Historical host-helper work does not satisfy the controller-only credential decision.

## Executed here

**Baseline.** Used [Cloud setup and verify](../../cloud-development.md) and the session probe. Go 1.27.5 checksum and module verification succeeded. At inherited umask 0077 the resident exposed-file test failed (TestProviderRestartKeepsTaskAndDoesNotReplay). The existing fixture issue is tracked separately. With umask 0022, Go tests, vet, 78 Python tests and shell syntax checks passed. No fixture changes. Existing proxmox tests include simulated scope, checksum, stopped guest, transport and allocation checks.

**Proxmox guard.** [pve.go.txt](pve.go.txt) invokes the real requireEmptySDN through a Go test overlay. Synthetic pvesh read results for empty, occupied zones and occupied VNets yielded allow, reject, reject. This is an Oikela managed activation restriction, not a PVE limitation on coexisting networks. No pvesh process ran.

**Incus authority.** [probe.go.txt](probe.go.txt) runs Debian's Go TLS.CheckPermission and Scriptlet.CheckPermission using two synthetic post-authentication client contexts, both restricted to home. It also calls the upstream ETag helper. The following are direct authorization checks, before handler validation, without a TLS handshake or daemon.

| Entitlement and object | Default TLS inspect / manage | Experimental policy inspect / manage |
|---|---|---|
| View app in home | yes / yes | yes / yes |
| Create instances in home | yes / yes | no / yes |
| Create instances elsewhere | no / no | no / no |
| Edit project home | no / no | no / no |
| Edit controller placed in home | yes / yes | no / no |

This negative control demonstrates why labeling two certificates differently is insufficient. The scriptlet is deliberately incomplete. It lacks normal discovery, task access, rotation, emergency administration and broader denial coverage. Do not install it. Keep the controller in a different administrative scope even with policy. In 6.0.4 see internal/server/auth/driver_tls.go:32–101, cmd/incusd/instances.go:37, cmd/incusd/daemon.go setupAuthorizationScriptlet and doc/authorization.md. The latter says TLS still uses TLS authorization when OpenFGA is configured. The daemon selects a replacement scriptlet authorizer. On newer [main](https://github.com/lxc/incus/blob/b9b6b78e00aadafc41b8bd6451ab41366c5a4769/doc/authorization.md), routing by client class matters. Merely setting a policy may leave it unused. Pin and test the actual version. Admin socket access is full authority. An existing site should decline enrollment if safe policy cannot coexist with current admins and tenants. OpenFGA also introduces a separate service to restore.

**Version and interruption.** Missing If-Match passed EtagCheck, an old tag against changed address returned 412, and unchanged fields passed. In cmd/incusd/networks.go:937,1386–1387 the tuple covers name, managed flag, type, description and config. It does not include the ACL or guest state. A same-config replacement can match. A server mutex around network creation does not cover an entire workflow. [client.go.txt](client.go.txt) uses the real Go client and a disposable Unix HTTP fixture. Both virtual-machine and container used project home, one POST with synthetic full fingerprint, no alias, and explicit unprivileged config for the container. The fixture recorded each before dropping the response. The caller got an error, reconnected and read the expected name, type and intent with one POST per case. This tests request and reconciliation mechanics. The fixture echoes fields, cannot prove persistence, effective configuration or guest identity, and a mutable marker alone must never authorize deletion.

**Image transport.** [image.go.txt](image.go.txt) exercised incusDownloadImage for synthetic unified non-OCI bytes. Correct full digest passed, altered payload failed and a matching 12-character prefix passed. Require a complete independently verified digest. This does not exercise Simple Streams, signature verification, image unpacking or boot.

**Recovery model.** [rollback.py](rollback.py) enumerated 8 prepared, 16 bridge and 24 staged SDN timeout/reboot combinations (each prefix × two failure modes × controller present/absent). Local compensation preserved an unrelated object, repeated cleanup was harmless, changed ownership led to review and stale proof could not confirm. The controller-only variant stranded every nonempty prefix during controller loss. This is a logical counterexample, not a reliability measurement. It assumes perfect ownership detection, durable intent, reversible effects and a functioning local executor. It omits partial kernel changes, concurrent external writes, lost disks and a failed watchdog. The counts are model choices, not provider API call counts. Prepared guest-only creation usually needs reconciliation rather than a host watchdog.

### Repeat on disposable development storage

Use Debian 13 AMD64 with authenticated trixie main binary and source indices, dpkg-dev and Go 1.27.5 available on PATH. Use a fresh checkout at the research revision. Debian source [pool](https://deb.debian.org/debian/pool/main/i/incus/) version 6.0.4-2+deb13u12, from APT authenticated indices, dsc SHA-256 below. If rotated, use an authenticated Debian snapshot containing that exact release. The only upstream build adjustment restores the Go module import path for pongo2 in a disposable copy because Debian uses the distribution import path. These are source tests with Go module dependencies, not tests of a running packaged binary. Use isolated caches. No dependencies enter Oikela.

```sh
set -eu
root=$PWD
d=$root/docs/research/consumer-platform
tmp=$(mktemp -d)
export GOCACHE=$tmp/build GOMODCACHE=$tmp/mod GOMAXPROCS=4
export GOPROXY=https://proxy.golang.org GOSUMDB=sum.golang.org
python3 -B "$d/rollback.py"
printf '{"Replace":{"%s/internal/proxmox/household_test.go":"%s/pve.go.txt"}}\n' "$root" "$d" > "$tmp/overlay.json"
go test -count=1 -overlay="$tmp/overlay.json" -run HouseholdSDN -v ./internal/proxmox
cd "$tmp"
apt-get source --download-only incus=6.0.4-2+deb13u12
echo '2b82cb3629d85a4f6aecbb03ce07acb7a0082f4f81ffb7bf8b339ba2cc9a62e6  incus_6.0.4-2+deb13u12.dsc' | sha256sum -c -
dpkg-source -x incus_6.0.4-2+deb13u12.dsc
cd incus-6.0.4
sed -i 's|flosch/pongo2"|flosch/pongo2/v6"|' internal/util/template.go
cp "$d/probe.go.txt" internal/server/auth/household_test.go
cp "$d/client.go.txt" client/household_test.go
cp "$d/image.go.txt" client/household_image_test.go
CGO_ENABLED=0 go test -count=1 -v -timeout 30s -run Household ./internal/server/auth ./client
```

Review results before disposing of the temporary directory. No credentials required.

## Source and documentation findings

Oikela references are at the baseline above. Incus paths below refer to the pinned Debian source unless linked to another revision. PVE references use [upstream documentation a253d3b](https://github.com/proxmox/pve-docs/tree/a253d3b3f2488a87286ff0e4b444b75ef9c2a970), not a claim about a specific installed PVE version.

| Question | Primary evidence | Engineering implication |
|---|---|---|
| Can PVE avoid manual setup? | pve-installation.adoc 470–489 and [installer](https://github.com/proxmox/pve-installer/tree/9868a860f802a8ed0c861b7d70e7a82e849b009f/proxmox-auto-installer) src/utils.rs 561ff and tests/resources/parse_answer/first_boot.toml cover answer files, a required password or hash, disk selection and first boot. | Automatable. Need per-device secrets, safe selection, offline rescue and address stability. Initial DHCP discovery cannot guarantee stable host access after lease changes. |
| Can Incus supply bare metal? | [Installation](https://github.com/lxc/incus/blob/b9b6b78e00aadafc41b8bd6451ab41366c5a4769/doc/installing.md) describes Debian 13 native LTS packages. [IncusOS](https://github.com/lxc/incus-os/blob/76e15c4b74769ff50f174ff05002cc885e775db0/doc/index.md) and its README document separate builds, updates, encryption and storage. | Debian installation, partitioning, rescue and rollback remain product work. IncusOS changes that boundary and hardware assumptions. |
| Who can mutate? | pveum.adoc 84–105, [enrollment.go](../../../internal/proxmox/enrollment.go) 123–269. PVE token privileges intersect user grants. Audit includes /vms visibility. Management covers a VMID, disk allocation, template staging, console and SDN.Use. | Verify effective inherited rights and inventory privacy. Preallocation removes choices, not revoke/rotate or partial-enrollment recovery. Separate controller-only workload API from any separately approved host worker. |
| What is genuinely removed? | pvesdn.adoc 142,182 and [managed transaction](../../../internal/proxmox/managed_transaction_linux.go) 50–77,143–184,282–325,381–434. PVE pending apply can affect the cluster. Oikela checks local flock, SDN token, no pending changes, inventory and VMID, journals a five-minute deadline with boot information, stages zone, VNet, subnet and apply. | An Incus managed bridge removes those particular resources and pending apply. A preconfigured PVE bridge can also avoid that sequence. Preserve refusal on unrelated pending changes. The existing managed subnet uses snat=0, so default Incus NAT is not equivalent. |
| Where does sharing remain? | Incus internal/server/project/project.go 173–205, cmd/incusd/networks.go 348–412, internal/server/network/driver_common.go:286, driver_bridge.go:59 and driver_ovn.go:131. Without features.networks the effective network project is default. With it, the bridge driver inherits Projects=false. OVN advertises true. | Prepare a default-project bridge under host authority and restrict permitted managed NICs/networks (cmd/incusd/api_project.go 1663–1718). Test project restrictions separately from client scope. OVN adds uplink and controller dependencies. |
| Is it isolated? | doc/reference/network_bridge.md and doc/howto/network_acls.md 207ff. Local dnsmasq, DHCP, RA, DNS and NAT. Bridge ACLs normally cover the host boundary, with nftables per-NIC support for intra-bridge filtering and baseline service exceptions. | Separate management and workload segments, explicitly test guest-to-guest and IPv6 denial. Neither NAT nor PVE firewall flags prove isolation. Private DNS, certificate renewal, split resolution and access outside the host remain. |
| How fresh? | [native_vm.go](../../../internal/proxmox/native_vm.go) 26–182 matches Debian latest to dated SHA512SUMS, hashes bytes and binds staging. [workload.go](../../../internal/proxmox/workload.go) 150–190 separates import and LXC paths. Incus doc/reference/image_servers.md calls images: unofficial. doc/image-handling.md describes cache/alias updates. doc/reference/image_format.md requires metadata and payload. | Do not equate a checksum from the same HTTPS endpoint with independent signature verification. Resolve the latest supported promoted publisher build per OS, arch and type. Verify signed manifests where available, pin signer and expiry, record full digests and transformation recipe. For Incus package verified upstream bytes with minimal metadata if needed, verify final fingerprint and provenance before use. Block unresolved provenance or stale fallback. No persistent configured templates. |
| What survives backup? | PVE vzdump.adoc 134–141 excludes bind/device mounts and normally additional CT mounts. Incus doc/backup.md and doc/howto/instances_backup.md 23–26 exclude separate custom volume content from instance backups. doc/howto/storage_backup_volume.md describes driver-specific optimized exports. [Newer Incus](https://github.com/lxc/incus/blob/b9b6b78e00aadafc41b8bd6451ab41366c5a4769/doc/howto/instances_backup.md) documents a dependent-volume exception. | Inventory each data path, quiesce applications, back up external data and restore independently. Do not transfer later-version assumptions to Debian stable. |
| Hardware and storage | pve-system-requirements.adoc 15–46,65, qm-pci-passthrough.adoc, pvesm.adoc. Incus doc/requirements.md, doc/reference/storage_drivers.md and devices_pci.md. [Home sizing](../../../internal/proxmox/home_resources.go) and workload.go. | Current controller/workload plan starts with 2 GiB each, home increases to 6 GiB. PVE recommends at least 2 GiB host plus guests and storage overhead. Start both at 16 GiB, wired NIC, SSD and hardware virtualization, measure lower bound. Compare PVE LVM-thin plus file staging with Incus LVM or directory on equivalent disks. Qualify snapshots, fill behavior and expansion. Raw VM PCI needs appropriate host isolation, container device mapping shares a kernel. Keep acceleration optional with CPU fallback. |
| Servicing and rights | [PVE manager copyright](https://github.com/proxmox/pve-manager/blob/354dda55e7dd5f56339544d7729737cf490a41e5/debian/copyright) AGPL-3+, pve-package-repos.adoc 100–135 recommends enterprise and cautions against no-subscription production. Incus debian/copyright lists Apache-2.0 and exceptions. [Oikela component terms](../../licensing.md). | Neither component license clears an entire ISO, image, trademark or repository. Prefer verified upstream acquisition. Before bundling inventory package, firmware and guest rights, corresponding source and notices, modified network software obligations, redistribution and support terms. Confirm subscription eligibility and cost without assuming redistribution of enterprise packages. Debian integration reduces channel count but security backports and policy compatibility still need monitoring. |

**Residual risk.** Source availability supports independent maintenance but cannot guarantee continued security support, build hosting or signing keys. Track security notices and end-of-support dates for host, guests, QEMU, LXC and storage drivers. Test promoted versions on spare hardware, preserve a trusted recovery set and rehearse loss of a repository. Do not depend on an untested downgrade after schema or pool upgrades.
