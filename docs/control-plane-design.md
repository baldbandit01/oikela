# oikela control-plane decisions

**Status:** Approved product architectural commitments. First-slice implementation preferences and acceptance gates are scoped to their stated workflows. Reference profiles and open decisions are in [architecture](architecture.md).

## Management responsibilities

For [managed family hosting](decisions/adr-managed-family-hosting.md), platform management provisions independent household controllers, private connectivity, workloads and separate storage within a bounded grant. Household management owns membership, applications, portable state and authorized departure. Keep host grants out of portable household material. Preserve a tested recovery route for legacy archives before changing formats. One operation must resume safely after a lost response or browser change. Verify actual resources before recording completion. Legacy Proxmox examples below describe existing behavior only.

## Authority and portable state

Apply [Appendix I](product-specification.md#appendix-i--individual-ownership-and-contracts)
when adding state or changing a boundary. A controller can be authoritative
for its own inventory, operations and household grants. A local workload
owner or authenticated bootstrap administrator does not thereby own personal
content. Keep person references separate from verified login bindings,
membership, resource custody, grants and placement. Retain private provider
details behind the integration. On restore, verify current authorization
separately from recovering content. Restrict uncertain access pending review.
The [requirements register](requirements.md#individual-ownership-and-contracts)
maps each constraint to its ADR, open policy work and evidence.

## Installation workstation independence

The binding [Lake Test](decisions/adr-lake-test.md), owner decision 2026-12-12,
applies before the resident controller exists and across every provider.
Persist discoverable reviewed intent and operation/resource identity on a
server/provider authority before mutation; replacement clients reconcile and
resume without the original journal, keys, cookies or process. Preserve
ownership proof, exact authorization, least privilege and target-side rollback.
Provide separate private HTTPS management, guided private away connectivity,
stable identities and independent loopback rescue. Separate opt-in public installer access
from the household’s ongoing access and administrator permissions. The early durable authority and pairing/provider
contracts remain under investigation; the product is not yet compliant.

## Use Go for the product control plane

Go is the primary language for oikela's bootstrap, resident controller,
CLI, recovery tooling, and future web backend. Under [managed family hosting](decisions/adr-managed-family-hosting.md), target Incus first. Keep install-specific settings
in inventory and provider operations behind the controller workflow.

Start with a Linux AMD64 executable built with cgo disabled. Verify the
release on the customer host without installing a language runtime there.
Keep the bootstrap small. The controller owns routine orchestration, and
the future browser wizard can call the same workflow as the CLI. Importers
and services remain replaceable integrations with their own runtimes.

Keep the existing Python bootstrap and Ansible baseline to run the first
early provider rehearsal and provide behavioral reference fixtures for Go.
They are transitional tools. Qualify the Go slice independently before
replacing the Python operator path.

## Keep Ansible out of the required product runtime

The resident controller should be able to install, run, and recover without
Ansible or a separate Python environment on the controller. Preserve the
existing Ansible role as a reference and a rehearsal tool until equivalent
guest configuration is qualified. A Debian guest may still carry Python
for its own tooling, including Cloud-Init.

Use Cloud-Init for VM enrollment and first-boot configuration. Where Proxmox
custom Cloud-Init snippets are useful, qualify snippet storage visibility
and avoid putting reusable credentials in seed metadata. An LXC needs a
separate provider enrollment path and its own access tests. After enrollment,
use supported APIs and declarative, versioned configuration such as systemd
units and Compose projects. Cloud-Init does not reconcile existing systems.
Routine configuration still needs ownership rules, staged updates, readback,
and recovery. Introduce a narrowly scoped agent only if the first guest
workflow exposes a requirement that existing interfaces cannot meet.
[Proxmox VE administration guide](https://pve.proxmox.com/pve-docs/pve-admin-guide.pdf)

Acceptance: start the controller from the reviewed bundle with no Ansible
installed. Create and enroll a disposable VM and LXC, verify operator access
and permissions, and demonstrate a repeatable configuration update.

## Run imports in disposable workers

The controller schedules imports, records decisions and progress, and reports
results. The importer owns format parsing and provider-specific semantics.
Use the existing Immich-Bridge boundary for the Photos slice. Qualify the
importer against fixtures before choosing a worker or comparing alternatives.
Worker implementation languages are independent of the control plane.

Grant the job read-only access to source data, bounded staging, and a scoped
destination credential. Persist checkpoints and the import report outside
the container so a restart does not replay completed imports or lose the
record of unresolved metadata. Preserve source data and record omissions,
conflicts, and duplicate or album decisions. Remove the worker at completion
under the job's cleanup policy. Keep reports and staged outputs according to
the agreed retention policy.

Acceptance: interrupt an import, resume it, and verify originals, albums,
metadata, and duplicate handling. Confirm the controller remains responsive
and reports what needs operator attention.

## Require target-side rollback for management changes

Model host network and firewall changes as a confirmed operation. Capture a
recoverable prior configuration, serialize changes to the same target, and
arm the rollback on the affected host before applying. Persist pending state
and define conservative behavior on target reboot. Restore through the
provider's supported configuration and apply path. An atomic ruleset update
alone cannot revert a valid ruleset that locks out management.

Confirmation must match the specific pending change and verify fresh access
over the intended management path. If the change affects both the controller
and the operator's browser path, verify both before confirming. A surviving
existing connection is insufficient. If confirmation is missing or late,
the target restores the previous configuration without reaching the
controller. Keep independent console recovery available. Choose the timeout
from rehearsal results and provider behavior. There is no fixed 60-second
requirement. [VyOS confirmed commit](https://docs.vyos.io/en/1.5/cli.html)

Acceptance: deliberately sever the controller path, restart the controller
mid-change, and rehearse target reboot with a pending change. Confirm that
unconfirmed changes revert, legitimate confirmation commits the specific
change, and unrelated owner configuration is preserved. Run this as a
separately scoped network rehearsal before cutover. The first controller
bootstrap uses an existing reviewed test network.

### Managed household segment experiment

For a first bounded Proxmox profile, prefer an additive, single-node SDN
segment (new zone, VNet and IPv4 subnet) over editing an existing bridge,
taking over the router, or replacing a host firewall. The
[Proxmox SDN guide](https://pve.proxmox.com/pve-docs/pve-admin-guide.pdf)
describes Simple Zones and separate SDN apply. A routed overlay can provide
remote reachability later, but it does not by itself allocate or isolate
the household's local segment.

The Go plan constructor consumes an explicitly delegated private prefix
rather than inferring authority from an apparently unused IP. It denies
overlap and active/pending name collisions against supplied inventory and
assigns a gateway and household address within that prefix. Fixture coverage
includes exact, nested and covering overlap, non-private addresses, invalid
prefixes and name conflicts. This is a planning primitive only. Discovery
must gather the reviewed allocation and pending state, and staging/apply
must reject unrelated pending changes and have independent target-side
rollback before enabling a supported managed mode. Neither routing/NAT nor
effective network isolation is established by this increment.

#### Isolated apply and rollback rehearsal

`tests/lab/managed-segment.sh` exercised the nested host kernel using a
transient systemd service with a private network namespace. A separate peer
namespace reached the new segment gateway over the bridge. Neither namespace
had an uplink or a default route. A target-local deadline starts before link
creation. In the confirmed case, peer connectivity survived the original
deadline. In the unconfirmed case, the worker expired and both namespace
processes exited. Existing bridge IPv4 addresses and main-table routes
matched before and after. A fresh pinned SSH connection verified host access
after the experiment.

The rehearsal covers an ephemeral isolated segment. A product managed mode
still needs to bind the reviewed plan to Proxmox SDN staging, guard the
provider-wide apply operation, and persist rollback across reboot. The
existing setup paths retain their current behavior.

#### Native Proxmox SDN apply and timeout rollback

An isolated harness exercised native apply on the pinned single-node
designated disposable Proxmox host. It acquired the Proxmox global SDN lock with
pending changes disallowed, armed a host-local timer, staged a Simple
Zone, VNet, and private subnet, and applied them through Proxmox. Readback
found the gateway on the new bridge and an empty bridge-port inventory.
The target-side timer removed the subnet, VNet, and zone and applied the
restored configuration while retaining the provider lock. The test
verified an empty running inventory, no segment bridge, and matching
management and household addresses and routes after rollback.

The first rehearsal uncovered a zone-prefixed subnet identifier and
synchronous task output from pvesh. The retained lock allowed exact
cleanup. The corrected rehearsal completed unattended. The native
rehearsal covers the empty SDN, single-node lab with a transient timer.
A fresh pinned SSH connection also confirmed the exact live VNet before
the timer deadline in a separate run. The VNet survived that deadline and
the rehearsal then explicitly removed it under the original provider lock.
Persistent rollback across reboot, workload attachment, and onboarding
integration still require qualification.

#### Durable native recovery and attached peer

The native SDN rehearsal now stores its rollback state privately on disk
and enables persistent systemd calendar timers before the first provider
mutation. The first timer rolls back an unconfirmed change. The second
removes the disposable segment after a confirmed exercise even if the
observing process exits. Confirmation requires the original boot identity,
an unexpired deadline, and a fresh peer probe. The peer is a short-lived
Linux network namespace attached through a veth on the new VNet.

Both timer paths passed on the live nested host. The confirmed path
passed a gateway ping from the peer, survived the confirmation deadline,
and was removed by the second timer. The unconfirmed path rolled back
through the first timer. Existing addresses and routes matched after
both runs. A separate check rejected confirmation against a changed boot
identity and either expired clock. The timers were enabled and their
state directory was private.

A repeat on the nested Proxmox host attached a fresh Debian VM to the
native VNet and reached it at its configured IPv4 address before reboot.
After the host booted, the persistent rollback timer destroyed the
rehearsal VM and removed the segment through the native API. Verification
confirmed a changed boot identity, an empty running SDN inventory, and
matching host addresses and routes. The kernel reassigned one bridge
interface index during boot, so verification excludes that field.
The rehearsal units were removed and the pre-existing validation VM
with autostart disabled was returned to its pretest running state.
Guided setup integration remains open.

#### Managed setup execution boundary

Use a host-local executor enrolled during the existing privileged host
installation. The controller keeps its scoped audit and workload identities.
The host executor accepts only a reviewed single-node managed-segment plan
bound to an operation ID and a reserved workload VM ID. The authorization
must cover the exact node, allocation, SDN identifiers, and attachment.
Using the controller's enrollment credential directly for SDN would depend
on the browser session and controller reachability at the point when
rollback may be needed. Using a persistent cluster administrator token
would also extend the authority of a compromised controller.

Before changing the provider, the host executor must acquire the native
SDN lock with pending changes disallowed, recheck the reviewed inputs, and
persist the operation and its recovery deadline. Keep the lock through
provider apply and workload verification. Verify the intended controller
management path and household client path separately using fresh
connections. The lab's gateway and host-to-guest pings establish native
attachment. The isolated test VNet had no uplink, so it supplies no evidence
for either product access path.

On expiry, the host executor detaches or removes only resources owned by
the unsettled operation, restores the previous SDN state under the
provider lock, and records a result that guided setup can reconcile
after reconnecting. Repeated requests must return the recorded result
or resume reconciliation without creating additional resources. Expose
managed activation after the host executor, reachability checks, and
guided recovery have been exercised together.

The initial product host worker is implemented in
`internal/proxmox/managed_transaction_linux.go`, with the recovery units in
`bootstrap/managed-network/`. The root-only command revalidates the kernel
route inventory and native configuration under the provider lock and keeps
an operation journal separate from the redacted status receipt. This first
implementation requires an empty native SDN inventory on a single-node
host. It accepts only a reserved IPv4 allocation and fresh workload ID.
The periodic systemd service checks the recorded wall and monotonic
deadlines and immediately invalidates an unsettled change on another boot.

The source-built worker was installed temporarily on the nested
designated disposable Proxmox host. It applied the reviewed Simple Zone and VNet with
a reviewed gateway and a fresh VM. It answered at the reviewed address
with the matching operation marker. After a real reboot, the periodic recovery service
removed the VM, restored the empty native SDN inventory, removed the
segment interface and released the provider lock before the original
deadline. The recorded status returned `rolled-back` on request replay.
A second build archived that result when a new operation was attempted,
rejected its overlapping allocation, and still returned the previous
receipt without creating resources. The pre-existing guests were all
running again and the temporary units, worker and rehearsal journal were
removed.

The host worker also accepts a single bounded JSON request for applying an
explicitly authorized operation or reading its status. The privileged
installer must record the exact node, operation, allocation and workload
ID. That authorization is checked under the journal lock, including when
requests are repeated. Authorization and revocation remain privileged
local commands. A live nested-host check returned the expected initial
status, refused a different workload ID and an unsupported recovery
action, and refused a status request after revocation. No SDN changes
were made in that check and the temporary authorization was removed.

The controller transport now binds a listener to an exact private IPv4
address, checks the enrolled controller's source and pinned client
certificate, and has no generic host command or forwarding endpoint.
The controller pins the host certificate and validates each response
against its reviewed operation. A live status request from the existing
controller VM passed with a temporary input rule scoped to that VM,
listener address and port. Connections without a controller certificate
and requests for a different VM were denied. The temporary rule,
certificates, listener and authorization were removed.

Guided preview can reconcile status through this transport when enrollment
material is present. Automated enrollment, workload and household access
verification, and confirmation still remain open. The isolated guest
attachment was exercised through Proxmox during the lab test.

The same enrolled transport can carry a pinned OpenSSH session to the
reviewed VM. The host resolves the destination independently from its
unsettled journal, verifies the VM ownership marker, running state, native
VNet attachment, address, gateway and kernel route, and opens only port 22
of that VM. The controller still verifies the guest SSH host key and its
own guest identity. A local two-way TLS fixture exercised the stream and
denial for a different workload. Live guided VM placement and separate
household ingress still require qualification.

Live nested-lab follow-up: the enrolled controller initiated the native
transaction over mutual TLS. A disposable VM attached to the isolated VNet
was unreachable over its ordinary controller route but accepted the controller's
host-key-pinned SSH through the scoped transport. Authenticated cancellation
returned the terminal rollback receipt. Independent host readback found no
disposable VM, VNet, or SDN lock; the temporary authorization and listener were
removed. This complements the separate reboot-triggered rollback result; it
does not establish independent household ingress or guided confirmation.

Guided setup can now select a dedicated segment with an exact host
enrollment. It stages the verified image before requesting native SDN
activation and attaches the verification VM with the scoped Proxmox
identity. The controller verifies the guest key from the serial console
and connects through the scoped tunnel. The existing host timer still owns
rollback. Guided setup can read the rollback receipt or request early
removal. Keeping the segment still requires a separate household-device
proof and a durable host confirmation step.

The nested lab exercised the verification guest's temporary device check.
A separate network namespace attached as a household device reached the
guest and read its short-lived code. A request from the host gateway
received HTTP 404. The authenticated controller then requested retention.
Host status and a subsequent recovery run returned the durable kept
receipt, the VM and VNet remained present, the provider lock was gone,
and trial cancellation was refused. Fixture cleanup removed the disposable
VM and SDN objects. An independent live trial read the device code and
then exercised rollback instead. Controller tests reject absent, wrong,
and expired codes before contacting the host. The live test used a dedicated
device namespace and host transport. It did not exercise the browser setup
form or verify application HTTPS on this segment.

A follow-up ran the normal guided setup handler on the enrolled nested
controller against the same live host. The Connect page offered the guest
check URL. Submitting a wrong code left the host in its awaiting-access
phase. Submitting the exact code returned to the separate device advanced
the controller's guided state and produced the host's durable kept receipt.
Recovery preserved the segment, and fixture teardown removed the test VM
and SDN objects. The test used a prepared controller job record to exercise
the confirmation path against the live host. The new managed profile still
needs a fresh end-to-end browser walkthrough from hardware enrollment
through household HTTPS.

### Fresh managed browser walkthrough

On December 11, a separate Chromium session claimed a fresh controller
state on the nested lab. It discovered Proxmox, previewed the reserved
managed range, selected its exact VM number, and created limited provider
identities through the normal setup forms. The first review exposed a
validation error. The trial requested the auto-boot setting reserved for
controller VMs. Removing that setting let the regular workload review
continue and start the verification VM through the existing explicit
start task.

A second fresh browser run verified and staged the Debian image, applied
native Proxmox SDN, and created a disposable VM through the scoped workload identity.
The controller captured the guest key through the normal serial-console
path. The Connect screen displayed the device check. Chromium submitted a
wrong code and received an error. A separate namespace attached to the VNet
retrieved the actual code. Submitting it through the same page advanced
the controller to Environment connection verified and kept the segment.
A fresh browser through that separate namespace then reached a named TLS
fixture on the retained VM. The test verified the hostname and pinned the
disposable fixture certificate for this browser.

The retained guest had the reviewed default gateway. The isolated lab's
forwarding policy denied its path to the DNS and package services. A fresh
deployment of the household portal and identity stack over this managed
segment therefore remains unverified. Qualification of the whole home
requires a supported upstream route to the household's expected DNS,
package and other chosen services. The TLS fixture verified device
reachability without extending the lab firewall or giving the managed
segment access to other networks.

### Real household HTTPS on the managed segment

The follow-up used the same dedicated segment and a new synthetic household
at `managed.oikela.test`. The lab used narrow routes for the managed guest's required DNS, package
HTTPS and backup traffic. It allowed the controller to verify guest HTTPS.
The separate device uses the test zone and can reach guest HTTPS. Direct
connections from that device to Proxmox management and the guest's SSH
port were denied under the lab rules. The rules used the existing nested
bridge and NAT tables and were scoped to the disposable workload and
device. The lab DNS container allowed the managed device to query this
household's test zone without opening other zones.

The browser prepared the core household on the retained VM, installed the
actual Traefik and Zitadel services, and activated a permanent owner. This
exposed a mismatch when a disposable controller ran alongside the standing
controller on a different loopback port. Registration and portal links
now use the resident's actual bound loopback address, with the original
default preserved for existing households. The resumed browser flow
completed the controller callback and signed into the real household
portal over the managed device path. Both household DNS names resolved
to the managed address from that device. Chromium used an isolated trust
database containing the household CA. Independent OpenSSL verification
also verified both hostnames and the certificate chain.

The owner recovery check passed in a separate browser. Setup reached
Welcome after the encrypted backup was stored and restored. The retired
setup password was refused. An independent retrieval from the lab Kopia
repository matched the receipt's archive digest. Replay into a fresh
isolated PostgreSQL instance recovered the recorded Zitadel owner.

This is a managed-core lab qualification with a private household CA,
scoped private DNS and a lab Kopia destination. The owner walkthrough
and final product approval remain separate. Traefik and WireGuard stay
in place for that review.

The completed guest was rebooted and a clean browser signed in again
through the same managed HTTPS path after the issuer became ready. The
first sign-in attempt immediately after the portal health check did
not finish while the guest services were starting. The later fresh sign-in
reached the portal and its Manage Home link targeted the correct controller.
A separate browser without the household CA rejected the issuer certificate.

For the owner walkthrough, start with a fresh claim and a prepared
managed lab reservation. Follow the browser journey through dedicated
network review, the second device check, address and protection choices,
owner activation, independent recovery, and the first backup. Open the
real HTTPS household from that separate device and use the independent
recovery password in a fresh browser context. Review what happens when
a wrong device code is entered and before the household CA is trusted.
Record approval only after the owner has exercised this journey.

### Reset for an owner bootstrap walkthrough

Treat a reset as a separate lab lifecycle operation. Record the resources
owned by the rehearsal, remove only those resources, validate the preserved
support services, and start fresh with reviewed assets and placement.
The earlier reset prepared a clean native walkthrough. It did not qualify
household usability or production operations.
