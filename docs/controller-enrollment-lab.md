# Enrollment and qualification

## The Lake Test

On current main, `bash tests/cloud-development.sh verify` runs the
[twelve-case synthetic coordinator fixture](lake-coordinator-lab.md) and
legacy failure cases. For the separate, historical combined trace, use the
[isolated research revision](https://github.com/baldbandit01/oikela/tree/3126997961b1397ff5f896116deabc7bb0b84971).
At that revision, run `bash tests/cloud-development.sh research-management`
after the [development setup](development.md). Its coordinator has ten cases,
while the current fixture adds delayed-create and lost-start cases. Read the
historical trace in three parts.

1. Ten historical synthetic coordinator checkpoints cover client loss and
   an ambiguous create response. The five legacy installer cases deliberately
   reproduce the missing workstation dependency. Run the [current fixture's
   twelve cases](lake-coordinator-lab.md) separately with the command in that
   guide to include a delayed create response and an unacknowledged start.
2. Nine seeded resident cases start at claim and continue through routine
   use. The first client without the fixture CA fails at TLS. With explicitly
   prepared trust, repeat claim after losing the response, deny code-only
   access, and verify the permanent recovery transition. The receipt is seeded.
3. The separate lifecycle test closes the installer, signs in again and
   reads protection. Set up Photos returns through owner sign-in to a
   read-only review. Backup stops at missing guest credentials and retry
   retains the capture ID. Restart and namespace-loss rescue use local fixtures.

These are separate experiments. They leave the [continuous household
journey](household-ownership-qualification.md), clean-device trust, next-day
return and the #35/#38/#43 prerequisites open. No #71 sequencing change.

The binding [owner decision](decisions/adr-lake-test.md) and R-WORKSTATION-001 /
F-SETUP-LAKE apply to **all providers**. Before each run, record exact candidate,
provider and mobile/browser versions and separately authorize any live target.
Run both physical infrastructure-console and separate-workstation scenarios,
including a server elsewhere using explicitly authorized private connectivity.
No computers are physically damaged.

At every checkpoint, permanently discard the initiating client: stop its
processes, remove its entire profile/enrollment directory, cookies, keys,
local trust files and receipts, and make its networking unavailable. Do not
copy essential material from it to the replacement. Use only independently
authorized server access and independently retained owner recovery authority.
Start a clean browser profile on another device. A reload or restart using
the original files is insufficient. Keep server resources, immutable evidence
and the original reviewed operation identity intact.

| Loss checkpoint | Required survivor and resumed outcome | Current evidence |
|---|---|---|
| Before plan approval | Server/provider ownership discovery; no mutation before new verified approval | Architecture/adapter gap |
| Approved, before first write | Server-owned reviewed intent, operation ID, allocation and recovery authority | Legacy candidate retains only client journal/key: fails |
| Image verification/upload | Same checksum-bound artifact and staging ownership; reconcile incomplete transfer | Synthetic coordinator and legacy reproducer. Native loss test open |
| Create accepted, response lost | Discover exact owned guest/task; never issue a second create on uncertainty | Synthetic task readback and stale retry denial. Native discovery open |
| Start accepted, response lost | Verify one operation-bound task and the running guest before accepting the host key | Synthetic readback, interruption and stale retry checks. Native task association open |
| Provider task in progress | Durable task/result identity; independent status readback and same operation | Full native loss test open |
| First boot and host trust | Trusted server/console readback; guided re-enrollment without old private key | Client key/host-trust dependency remains |
| Private HTTPS/initial claim | Rediscover same trusted name; server-authorized new claim invalidates old code | Tagged HTTPS claim/claim-rotation fixture |
| Connection/network setup | Same server journal; authenticated new browser opens the saved state | Tagged resident checkpoint fixture |
| Owner activation/linking | Verify existing identity or complete the same operation; no email-based linking or duplicate account | Tagged authorization checkpoint; full provider side effects open |
| Access verification/recovery | New authorized device; no browser-only proof or workstation-only recovery material | Tagged checkpoint; real phone and issuance open |
| First backup/setup retirement | Preserve exact capture/receipt; never retire the only recoverable authorization | Tagged checkpoint plus separate existing archive tests; interrupted full first capture open |
| Immediately after Welcome | Fresh phone sign-in, protection/receipt and new backup initiation after installer loss | Tagged management/OIDC/mutation fixture; full completed backup and mobile run open |
| Normal operation/server restart | Same identity/name and persisted jobs; new sign-in, same interrupted-operation retry; independent rescue | Tagged lifecycle and Kopia rescue regression evidence; real infrastructure restart open |

For **every** row also deny wrong-owner/household-only identities, expired and
replayed codes, forged Host/forwarded headers and direct unauthenticated
mutations. Verify no duplicate guest, orphaned staging/token/account or
unattributed write; use independent provider/guest readback, not only UI state.
Exercise simultaneous replacement clients, issuer/DNS/coordination outage,
certificate expiry/renewal, interrupted callback migration and cleanup.
Network membership never proves administration. A public fallback or TLS
warning bypass is a failure.

`TestLakeTestLegacyEnrollmentLosesItsOnlyJournalAndConnectionKey` invokes the
real local preparation/resume functions with synthetic plans, deletes the
client directory, and reproduces the early dependency without a provider
write. Its expected failure is a **negative reproducer**, not compliance.
`TestLakeTestResearchServerEnrollmentContinuation` deletes synthetic client
profiles at nine seeded resident checkpoints and reauthorizes a fresh client
through the authenticated server ceremony. The HTTP/TLS/authorization exchanges
are real; provisioning/checkpoint side effects are seeded and the server
process is retained. It does not qualify native early enrollment or reboot.

The tagged protocol experiments are exclusive to the research revision. Use intended Android/iOS browsers and an
ordinary nontechnical participant for mobile acceptance; desktop HTTP clients
and a mobile viewport alone cannot establish supported phone usability.
Record each row as passed, failed, blocked or untested and retain limitations.
The complete product must remain unqualified until every applicable row passes.

## Repeatable local qualification

| Layer | Procedure | Evidence |
|---|---|---|
| Installer lifecycle | `python3 -B -m unittest discover -s tests` | Approval, simulated provider/SSH, interruption, retry, key cleanup and receipts. |
| Enrollment API | Build a development binary and run `python3 -B tests/lab/api.py BINARY` with disposable loopback access. | Real Go TLS against a simulated provider, independent CA, scoped token rejection and safe error paths. |
| Guest firewall | `bash tests/lab/firewall.sh` in a disposable Linux environment that supports user and network namespaces, iproute2 and nftables. | Real kernel policy and rollback with synthetic routes, including fresh operator access and denial of an unlisted source. |
| Debian boot | `bash tests/lab/boot-controller.sh SEED_QCOW2 TRUSTED_SHA512` with QEMU, qemu-img and cloud-localds. | Checksum-bound seed, disposable overlay, software-emulated NoCloud first boot without a network adapter. |
| Backup and restore | Exercise Go tests with synthetic archives. For a designated lab rehearsal, use the developer scripts for core capture and independent archive verification with synthetic household data. | Archive digest, scope and restore receipts. PostgreSQL replay and provider independence need their own test setup. |

The earlier enrollment verification denied an invalid token and an untrusted
TLS connection. Kernel firewall timeout rollback passed across fresh namespaces.
A verified Debian seed powered off correctly after direct-kernel QEMU/NoCloud
boot. Firmware-only emulation stalled after GRUB. This evidence leaves native
Proxmox boot, live firewall, and actual operator/device acceptance separate.

The installer writes a private enrollment receipt after operator access
confirmation or records the interrupted stage on handled failure. Retain
approved evidence off-host. A missing receipt leaves the outcome unknown.

## Dedicated nested qualification environment

Use a designated disposable site with scoped operational authorization,
verified provider/admin identity, and an allocation for your run. Prepare an
independent access path, reviewed Debian images, isolated DNS and backup
targets, and a second device. Keep credentials, actual topology and raw
receipts in the environment's approved storage. Confirm known-good access
before changing management networks. Exercise timeout rollback before retaining
a tested configuration. Reconcile created resources and temporary grants on
completion. The host-specific provision, routing and browser tunnel helpers
from earlier runs stay with their historical records.

For synthetic managed-segment and CGNAT rehearsals on a separately authorized
disposable Linux host, set `OIKELA_QUALIFICATION_HOST` to its verified short
hostname. Run `tests/lab/managed-segment.sh` for a systemd-managed namespace
watchdog or `tests/lab/private-remote-access.sh` for private remote access
with task-owned network namespaces. These require root and the documented
Linux tools. The scripts check the selected host and use disposable state.
Source verification checks their syntax without launching a privileged lab.

The private access rehearsal needs exclusive control of its namespace names
for the run. Its exit handler signals background jobs started by the script,
then removes the namespaces it created in reverse order after checking each
device and inode. A failed check or deletion fails the run. Keep the unresolved
names in the private record and confirm ownership before any manual cleanup.
A signal between creation and identity registration leaves that name unresolved
and does not authorize automatic deletion.
A name check cannot prevent concurrent replacement during deletion. The
in-memory list cannot recover after worker loss or an uncatchable signal.

Run `python3 -B -m unittest discover -s tests -p test_private_lab.py` for
simulated allocation, interruption and cleanup checks. These use command
doubles. A separate authorized run must still verify kernel behavior, fixture
server shutdown and survival of unrelated services.

### Go-led workload installer (local development)

Build the development binary with `go build -tags oikela_lab ./cmd/oikela`.
The resulting `oikela install` command runs from the operator workstation and provisions one reviewed
fresh workload per invocation. Use the same site settings and operator identity
in the VM and LXC profiles. The host saves the exact approved address, image and
operation phase. The controller receives its temporary scoped token over pinned
SSH on standard input. The workstation uses its local private key to prove login,
Debian 13, hostname, static IPv4 address and default route, and passwordless
sudo. The VM first waits for Cloud-Init and takes its host key from the Proxmox
serial socket. The LXC takes its host key from `pct exec`.

The development workflow starts after controller enrollment and site setup.
The previously qualified controller launcher remains the controller entry point.
The workload path needs a trusted SSH alias for the Proxmox root connection and a
trusted SSH alias on that host for its non-root connection to the controller.
Install the same reviewed Go binary at `/usr/local/bin/oikela` on the host and
controller. Place the matching `workload-image.py`, `enroll-workload.py` and
`capture-controller-host-key.pl` from the matching `bootstrap/` sources in the host's
`/usr/local/lib/oikela`. The host needs Python 3, Perl, Proxmox's installed
publisher keyring and `sqv` for LXC metadata verification. The controller needs
TLS trust for the provider origin. An optional `controller_ca_file` refers to a
file on the controller.

Prepare one root-owned JSON profile per target on the Proxmox node. This example
uses documentation addresses. Replace the public key and all site values before
use.

```json
{
  "network": "192.0.2.0/28",
  "reserved_ipv4": ["192.0.2.2", "192.0.2.3"],
  "controller_ssh": "oikela-controller",
  "target": {
    "origin": "https://provider.example:8006",
    "node": "pve-lab",
    "kind": "qemu",
    "vmid": 9913,
    "name": "fresh-vm",
    "image_storage": "oikela-dev-images",
    "storage": "guest-disks",
    "zone": "dev-zone",
    "bridge": "dev-net",
    "gateway": "192.0.2.1",
    "operator": "oikela",
    "public_key": "ssh-ed25519 REPLACE_WITH_OPERATOR_PUBLIC_KEY"
  }
}
```

For LXC, select `"kind": "lxc"`, a different name and a different available
VMID in the allocated disposable range. The installer selects the static address
from the existing IPv4 network (/16 through /30), accounting for gateway,
listed reservations, Proxmox guest configuration and other installer records.
Include manually configured guest addresses, infrastructure, IPAM assignments
and any DHCP pools in the authoritative reservation list. Use one designated
installer host and reserve the reviewed ID and allocation against concurrent
manual or external changes. The installer rechecks conflicts before submitting
create. Use a pre-existing, restricted, image-only directory storage with the
required `import` or `vztmpl` content. The installer removes its staged file
and retains the site's storage entry. The image storage and guest storage are
separate.

Example workstation invocation after separate live approval:

```sh
oikela install --host proxmox-lab --config /etc/oikela/fresh-vm.json \
  --identity ~/.ssh/oikela_ed25519 --jump proxmox-lab
```

Omit `--jump` when the workstation reaches the guest directly. Review the
artifact, checksum, static address/prefix/gateway, create form and effective
grant proposal before entering the digest. For LXC the host uses the trusted
console to install Debian's OpenSSH and sudo packages if needed, adds the
operator and disables SSH password and root login. This path starts without
creating a root SSH key. Legacy root-based rehearsal plans still work through
`provider workload`. The guest remains running with host autostart disabled.

For Debian 13 AMD64 VMs, both resolvers check the dated SHA-512 list. If
the latest list names a dated build and an alias, both must agree. Duplicate
candidates or conflicting checksums stop selection. This checks consistency
over HTTPS. It cannot prove publisher identity independently or detect a
consistent replay of old metadata.

The host staging helper can verify a complete, previously staged volume
against the approved plan without contacting the publisher. A mismatched
volume stays in place for inspection. A missing volume or a fresh native VM
download needs online confirmation of the dated checksum. Preserve the
original plan on retry. Resolving latest again would start a new review.

#### Inspect and recover

The operation directory is `/var/lib/oikela/install/<vmid>` on the selected
Proxmox node. Preserve its `state.json`, `plan.json` and VM `host-key` across
retry. The root-only `credential` file is temporary and must remain private.
The normal success path revokes the job identity, verifies ACL, role and user
removal, deletes the reviewed staging file and records completion. It retains
the static allocation and guest. Interrupted operations report the saved phase.

- Retry the same command with the same profile after resolving a staging or
  workstation access failure. Staging retries verify the exact pinned bytes or
  fetch the same dated artifact. An interrupted download with an unhandled
  process kill may leave a `.partial-<volume>.*` file in image storage. Inspect
  it and confirm the download process is gone before removing that file.
- After an uncertain provider response, inspect the exact guest ID and the
  create/start task history on the approved host. Use `--recover-stopped`
  for the confirmed matching stopped guest. It repeats readback and submits one
  start. Use `--recover-running` for the matching running guest. It uses
  read-only provider reconciliation. If serial capture was interrupted, supply
  `--recovered-host-key /absolute/host/path` for a VM public key obtained through
  its trusted console. The workstation still verifies the pinned key.
- Use `--recover-absent` only after confirming that the intended guest is absent,
  prior tasks have ended and there are no partial disks or other unresolved
  resources. The installer rechecks ID and address and resubmits the same
  reviewed create. A conflict stops the attempt without reallocating the IP.
- Use `--cleanup` after reconciling tasks to revoke confirmed credentials and
  remove a confirmed staging file. Cleanup preserves the guest and allocation
  record. An expired credential, an interrupted enrollment with incomplete
  ownership evidence, and disposal of the guest or its volumes require host
  reconciliation. A fully confirmed absent guest can retry from cleaned state
  under its original digest.

#### Local qualification

The Go
host lifecycle fixtures exercised VM and LXC success, static allocation
against manual and provider claims plus an existing installer reservation,
conflicting retry, wrong approval, pinned staging retry, stopped and running
reconciliation, confirmed absent retry and interrupted cleanup. Provider
fixtures exercised string-valued QEMU memory, SSH key encoding, static
readback, task handling and single create/start submission. Workstation SSH
fixtures checked host-key pinning, selected identity, jump and readiness
command. Python tests exercised image verification and scoped enrollment,
including retry after interrupted revocation and preservation of unrelated
identities and roles.

Actual Proxmox VM and LXC first boot, the container package and SSH setup,
workstation SSH and sudo against real guests, and effective denial of staging
writes remain live qualification items. The local host has no Proxmox or QEMU
runtime. The Docker smoke test inside the nested unprivileged LXC remains
separate. The reviewed profile keeps `nesting=1` without adding `keyctl`.

#### Release candidate validation

The final local qualification reran the Go race suite and vet, all 78 Python
tests (including the three Unix-socket host-key capture tests), and Go's
vulnerability scanner (govulncheck v1.10.0, no known vulnerabilities reported).
The race detector identified concurrent diagnostic writes during serial capture
and controller SSH; the corrected implementation passed five randomized race
runs and subsequent full reruns. The static AMD64 archive and standalone
launcher passed their checksum checks, including both workload Python helpers.
This evidence is local. The real provider's least-privilege denial checks and
VM/LXC first-boot qualification remain separate.

### Controller-only VM and LXC rehearsal

On a disposable site, the direct VM and unprivileged LXC paths staged
checksum-bound images, booted, used scoped provider credentials, verified
trusted SSH as the non-root operator, and cleaned up allocated resources.
A stopped-VM readback problem required a separate reviewed start during one
run. Controller-only VM qualification also exercised denial, revocation,
and image staging. Exercise permission denial, cleanup and workload
compatibility under the exact next candidate profile.

### Private household walkthrough

Start at Claim and follow Connect, Make It Yours, Prepare and Welcome.
Verify the actual service origins, permanent owner sign-in and access, an
independent recovery login, a stored encrypted backup and a restored sample.
Check session expiry and resumption, dependency invalidation, and first use
from a separate endpoint. Keep the product's five-stage requirements in the
[accepted decision](decisions/adr-onboarding-refinement.md).

### Owner walkthrough observations

The walkthrough found issues in session/navigation recovery, provider
permission review, network choice, optional app sequencing, persistent
identity activation and protection. The linked [onboarding decision](decisions/adr-onboarding-refinement.md)
preserves approved outcomes and boundaries. Household acceptance still
requires the intended participant completing the journey with the intended
devices and recovery.

### Onboarding refinement follow-up

The refinements preserve progress across interruptions, require independent
recovery and usable protected core readiness, and defer optional Photos.
Exercise actual access, backup, replacement and recovery against each intended
profile. Browser fixtures and recorded lab results establish distinct scopes.

#### Real core-only private household qualification

An independently managed private household reached Welcome with permanent owner
sign-in, private DNS and a trusted private CA, automatic portal access proof,
first encrypted Kopia backup and independent database replay. Recovery
worked while the household guest was stopped, and fresh sign-in worked after
restart. Live managed-network results are recorded in
[control-plane decisions](control-plane-design.md#real-household-https-on-the-managed-segment).
Default public-trust addressing, full replacement rebind, physical device
trust and nontechnical household-owner acceptance remain open.

### Optional Photos after core onboarding

After a usable core home, the permanent owner reviewed Photos, installed it,
signed in with their identity and uploaded a synthetic original. Independent
retrieval and extraction matched the archive digest, both database catalogs
and original bytes. The core home stayed accessible during observed Photos
failures and controller refreshes. Native phone upload, all provider versions,
large-library import, full application replacement and household usability
retain their own gates.

### Private owner sign-in through an enrolled relay

An isolated carrier NAT topology verified an outbound WireGuard path to exact
household TLS origins. Unenrolled and revoked peers, an incorrect TLS name and
the management listener were denied. Local HTTPS survived revocation and
removing the private interface. The actual disposable household subsequently
verified owner sign-in through the scoped relay, enable/disable and fresh
proof of tunneled requests. A fabricated local forwarding header could not
stand in for remote traffic. See the [overlay comparison](private-access-comparison.md)
for the limits of device enrollment and replacement evidence.
