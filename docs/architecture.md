# Reference architecture

## First engineering target

Follow [managed family hosting](decisions/adr-managed-family-hosting.md). Start with two dedicated machines running fresh Debian 13. Oikela installs and verifies Incus on compute and OpenZFS on storage, then bootstraps a persistent platform service. It provisions each home's controller, network, workloads and storage. Keep independently administered homes separate. Measure isolation and recovery before qualifying a deployment. See [control-plane decisions](control-plane-design.md) and [delivery gates](roadmap.md#managed-family-delivery).

## Earlier one-public-IP reference

The following placement choices document the earlier profile. They do not prescribe the new target. Cross-profile safeguards remain binding.

The binding [Lake Test](decisions/adr-lake-test.md) applies to this and every
future provider/profile. Default household management uses private HTTPS and
guided, explicitly authorized private remote connectivity; the reference
public address does not imply public administration. Preserve stable service
identities and independent loopback rescue. Workstation-exclusive enrollment
authority is an implementation defect, not a permitted profile limitation.

## Decisions

| Area | Reference default | Evidence or remaining qualification |
| --- | --- | --- |
| Ingress | One public IP, standalone Traefik VM, and private NetBird VM | Prove both paths, renewal, NetBird enrollment and relay, and access denial with pinned versions. |
| Identity | Separate private Zitadel and PostgreSQL LXCs. Keep database roles scoped. | Verify canonical issuer, app-local break-glass access, and recovery of both services. |
| Backup | Kopia with application-consistent staging and an encrypted off-site destination | Reuse existing staging patterns. Confirm destination, independent recovery credentials, retention and deletion protection, and restore on a clean guest. Restic remains the alternative if its append-only transport simplifies the chosen backend. |
| Bulk storage | Root-squashed NFSv4.2 on a private storage network | Scratch tests established basic mapped-ID Immich I/O. Qualify runtime interruption, boot, quota, and restore before use. |
| Working storage | Proxmox mirrored NVMe for guests, databases, queue, caches, and bounded Bridge staging | Keep Bridge staging on one filesystem and prove disk-full recovery and worker isolation. |
| Guests and CI | Unprivileged LXCs where qualified. VMs for Traefik, NetBird, Bridge, and untrusted CI. | Keep normal CI away from deployment secrets and management networks. Start deployment with operator-run Ansible. |
| Providers | Inventory supplies placement, DNS, storage, backup destination, and service bindings | Single-host local datasets and a qualified NAS export are supported design profiles. Unraid and TrueNAS are candidates for bring-your-own NAS. |

## Service placement

Apply the [storage decision](decisions/adr-storage-protection.md) across
profiles. Select compute, primary data and protection independently. Keep
local disks, separate storage servers, NAS and cloud options available for
qualification. Verify application semantics and physical backing. Moving
compute off a storage server does not make a backup on its primary pool
independent. Enforce reserves across shared resources.

Name each Proxmox guest for the service it runs. The foundation uses Traefik
and NetBird VMs and separate unprivileged LXCs for Zitadel and
PostgreSQL. An optional Git service belongs outside the foundation. Add workload guests as those services enter scope. For a future
non-hypervisor install, keep service identity, data paths, and recovery
boundaries independent of guest placement. That profile may place separate
Compose projects on one host.

## Traffic and recovery

Traefik terminates direct HTTPS for Zitadel and explicitly public or
compatibility-sensitive services. NetBird Proxy owns certificates for the app
hostnames delegated to it. Use first-level CNAMEs for those apps pointing to the
NetBird proxy cluster hostname, which resolves to the shared public address.
Traefik routes their exact TLS SNI names to the private proxy listener. Validate
NetBird TLS-ALPN renewal on TCP 443, control and relay routing, and the required
UDP STUN path. Keep database and bulk-storage traffic on normal private
networks. Use scoped NetBird routes for operator access and selected resources.

Use independent console or private management access during a NetBird outage.
Use private IPs and temporary canonical-name overrides during DNS recovery.
Recover the Zitadel database, keys, and canonical issuer before requiring OIDC
again. Keep verified release kits, matching source, independent digests and
recovery instructions available offline without GitHub. Back up guest
state, logical databases, and bound bulk data explicitly. Keep DNS, configuration
history, provider access instructions, and decrypt credentials in an independent
recovery packet. Have a second authorized person rehearse its use.

## Household rollout

Start with Immich and Bridge. Test invitations, phone uploads away from home,
synthetic import, export, and an application-level restore. The existing Bridge
deployment pins ARM64. Qualify native AMD64 app, runner, and processor images from
one reviewed revision in the owning Bridge repo, and record the resulting
digests together. Qualify the Immich PostgreSQL extension independently on AMD64.
Qualify provider images and optional ingress independently.

Continue with Nextcloud Files and separate Collabora after their own storage
and restore qualification. Keep provider choices open for later capabilities.
Record each service's data locations, identity mapping, capture and restore
steps, and portable export. For drift within managed settings, show the diff
and let the operator adopt it, restore the managed value, or detach management.

## References

- [NetBird external reverse proxy](https://docs.netbird.io/selfhosted/external-reverse-proxy)
- [NetBird reverse proxy and custom domains](https://docs.netbird.io/manage/reverse-proxy)
- [Kopia verification](https://kopia.io/docs/advanced/consistency/)
- [Restic append-only guidance](https://restic.readthedocs.io/en/stable/060_forget.html)

## Cross-profile architecture and trust boundaries

This section records accepted design constraints and explicitly open design questions.
The [project baseline](project.md) indexes product commitments, requirements,
roadmap and status; the [decision register](decisions/README.md) distinguishes
accepted commitments, reference choices and unresolved questions. Retain the
first-profile topology above without assuming every provider has the same
network, guest type, storage or credential model.

### Responsibility and trust boundaries

See the [defensive evidence review](defensive-evidence.md) for synthetic denial checks and remaining recovery gaps.

| Boundary | Responsibility and constraints |
|---|---|
| Operator / bootstrap host | Establish initial trust, verify release and seed, review scoped allocation, prove independent console/SSH recovery. Private operator key stays with operator. Host-side provider enrollment and staging are privileged operations separate from normal controller operation. |
| Resident control plane | Go orchestration, health/intent, plan and progress, policy, lifecycle and recovery. CLI and eventual browser experience share workflows; no required Ansible/Python runtime. Durable state, API/authentication, secret store and service lifecycle design remain open. |
| Infrastructure adapter | Separate observation from authorized changes; translate inventory/placement into provider-specific operation, validate ownership and readback, record task outcome. Proxmox is first; do not expose its VM IDs or ACL model as universal contracts. |
| Guest boundary | Fresh supported upstream image per workload, exact artifact provenance, VM Cloud-Init and distinct unprivileged LXC enrollment. Automated post-boot configuration through supported APIs/declarative files. Establish identity, access and security before declaring readiness. |
| Service / application adapter | Independent application runtime, data path, identities, configuration, health, compatibility and recovery. Map common capability intent to provider-specific semantics; define owner-managed boundaries; adapter/agent interface not finalized. |
| Household and administrative access | Common people/groups and invitations mapped to scoped application access; separate privileged administration from daily use. Authenticate, authorize and audit management actions. Recovery must not depend on the failed identity provider or original administrator. Exact trust model open. |
| Ingress, management and internal traffic | Public HTTPS or scoped remote access only as profile requires; private management, database and storage channels; separate dev and untrusted CI from production credentials and management access. Verify intended endpoint and denial; confirmed target-local rollback for disruptive management changes. |
| Data, import and protection | Owner data remains independently recoverable and exportable. Read-only import source, bounded worker staging, scoped destination, external checkpoints/report; encrypted independent recovery material and backup destination, actual clean restore. |
| Artifact and update supply chain | Verify publisher/release trust separately from approval digest; record exact version/checksum, test compatibility before normal promotion, preserve offline staged recovery. Signature/trust policy and upgrade orchestration open. |

The intended direction is an orchestration layer, not a new hypervisor, app
platform, identity server or backup engine. Preserve independent recovery
paths even when controller, GitHub, DNS, identity or proxy fails.
No current implementation proves the entire boundary model.
See [requirements](requirements.md) and [review questions](decisions/README.md#architectural-questions-for-owner-review)
for acceptance and decisions needed before expanding the profile.


## Managed database placement

Follow [the managed database decision](decisions/adr-managed-database-services.md) for the family profile. Keep database maintenance independent of optional app availability. The integration declares compatible placements and the platform verifies the selected one. [#53](https://github.com/baldbandit01/oikela/issues/53) is the first upgrade case. Existing alpha placement describes the baseline only.

## Core and optional application boundary

The [accepted onboarding refinement decision](decisions/adr-onboarding-refinement.md)
requires independently provisioned, verified and protected core household
capabilities, including identity, household access, storage, recovery and
service management. Optional applications have independent operation,
configuration, readiness, backup and restore contracts. Preserve existing
combined household archives and operations as compatibility cases, not as the
core-only readiness contract. Addressing, DNS, private connectivity and trusted
HTTPS form a shared platform responsibility with provider choice and trust
architecture open pending evidence.

### Household HTTPS and private remote access

DNS-01 validation authorizes certificate issuance through a scoped TXT record.
It needs no incoming connection to the home and can use a DNS authority
separate from the private resolver for the household's service records. The
home and identity names terminate HTTPS at the private household reverse proxy.
Publicly logged certificate names are a disclosure to review with the selected
authority. Private addresses and management endpoints remain private.

For a home with no usable inbound address, the first private access candidate
uses an outbound connection to a separately operated overlay or relay. An
enrolled device can reach only the household HTTPS names. Device authorization
at the tunnel and owner or member authorization at the application are separate
checks. Use a revocable device identity and preserve independent local recovery
if the remote transport or identity provider becomes unavailable. Oikela does
not operate the household's relay or domain infrastructure.

One public IP can support explicit public services with a shared edge reverse
proxy and exact TLS names, as in the one-public-IP reference profile. Private
households do not need this edge or router port forwarding. Direct inbound
WireGuard depends on reachable ingress and is unsuitable as a default for
carrier NAT. A managed overlay can simplify identity, NAT traversal and relay
selection, while an owner-operated relay gives more control and requires its own
availability and recovery arrangements. Keep the product's private transport
contract independent of that provider choice.

The scoped WireGuard adapter uses a household-selected relay with independent
device enrollment. The relay routes the household workload's HTTPS address
as a host route and gives each approved device a distinct overlay address;
remote DNS resolves the exact household names to that routed address. The
household guest initiates UDP to the relay and accepts only TCP 443, addressed
to the household workload, from its enrolled device IPs on the tunnel.
Traefik still terminates HTTPS; the household identity service still
authenticates the user. The relay is trusted to enforce its device-to-address
bindings, but is not a TLS terminator or a household identity provider.
The adapter does not expose management, forward whole LANs, or require an
inbound port forward. Relay and device route/DNS provisioning are currently
external prerequisites, not automatic Oikela services.
