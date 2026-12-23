# Architecture decision register

Register adopted 2026-12-02. Existing decisions retain their recorded status.
This is an index to existing rationale, not an attempt to retroactively approve
implementation. Create new standalone ADRs for consequential decisions; existing
decision sections need not be duplicated. Each new ADR records ID/title, status,
context, alternatives, decision, rationale, consequences and scope, requirements,
approval source/date, validation and supersession.

## Accepted decisions

| Decision | Evidence / scope | Alternatives and implications |
|---|---|---|
| [Managed family hosting](adr-managed-family-hosting.md) | Class C, December 21, 2026. Dedicated Incus compute and separate OpenZFS storage. Oikela provisions and operates homes after bootstrap. | Replaces Proxmox-first sequencing. Appliance packaging follows the trusted family profile. Qualification open. |
| Bounded engineering delegation | [Accepted direction](adr-bounded-delegation.md), owner decision 2026-12-12; [standing A/B amendment](https://github.com/baldbandit01/oikela/issues/67#issuecomment-7900613236), 2026-12-20 | In-turn A/B selection is active under the owner mandate. Unattended dispatch and automatic Ready remain paused pending #58/#67 qualification and activation. |
| [Individual ownership across households](adr-individual-sovereignty.md) | Class C, 2026-12-18 · F-PEOPLE, R-EXIT-001, R-PORTABILITY-001 | Membership changes leave personal ownership intact. |
| [Identity independent of sign-in and placement](adr-identity-independence.md) | Class C, 2026-12-18 · F-PEOPLE, F-ADMIN, R-PORTABILITY-001 | Verify sign-in bindings independently of person and placement. |
| [Separate administration, access and delegated recovery](adr-separate-authority.md) | Class C, 2026-12-18 · F-PEOPLE, F-ADMIN, R-SUCCESSION-001, N-SEC | Distinguish grants, assistance and succession. |
| [Personal resources, sharing and copies](adr-personal-resource-lifecycle.md) | Class C, 2026-12-18 · F-APPS, F-PEOPLE, R-EXIT-001 | Separate removal, revocation, giving a copy, transfer and deletion. |
| [Disclose application and storage trust](adr-integration-trust.md) | Class C, 2026-12-18 · F-APPS, N-SEC, R-SECRETS-001, R-EXIT-001 | Declare actual privacy, custody and recovery limits. |
| [Recovery with current authorization](adr-recovery-authority.md) | Class C, 2026-12-18 · R-BACKUP-001, R-BACKUP-002, R-CONFIGREC-001, F-PEOPLE, N-SEC | Restrict uncertain grants when restoring prior state. |
| [Replaceable infrastructure and application bindings](adr-integration-independence.md) | Class C, 2026-12-18 · R-PROVIDER-001, R-PORTABILITY-001, F-APPS, F-MANAGE | Keep intent independent of provider-specific bindings. |
| [Managed database services](adr-managed-database-services.md) | Class C, December 21, 2026 · #201. One management experience with independent homes, isolated Identity and per-app Redis or Valkey. | Dedicated first. Require evidence before sharing SQL inside one home. #53 tracks upstream qualification. |
| [Versioned contracts for independent implementation](adr-versioned-contracts.md) | Class C, 2026-12-18 · F-APPS, F-MANAGE, R-CONFIGREC-001, R-UPGRADE-001, R-EXIT-001 | Version externally relied-on meanings and evidence separately from application builds. |
| Minimum household ownership before household-scale Photo Import | [Accepted ADR](adr-minimum-household-ownership.md), direct Class C owner approval 2026-12-12 and installation-first qualification refinement approved 2026-12-16; demonstration remains open in #70. | Adds a narrow continuous ownership gate before household-scale M5 qualification; preserves isolated importer experiments and full M4–M7 obligations. |
| Experimental distribution | [Accepted ADR](adr-private-prereleases.md), amended 2026-12-20. | Public v0.4.0 alpha delivery after qualification. Stable and Latest retain separate approval. |
| Authorized project development | [Accepted ADR](adr-authorized-development.md), owner amendment effective 2026-12-12. | Retain external DCO certification and document assignment evidence for direct agent work. |
| Core household readiness and onboarding refinement | [Accepted ADR](adr-onboarding-refinement.md); owner assignment and explicit confirmation 2026-12-09. | Supersedes Photos-required setup and public-domain-ownership implication, preserves security/protection and the five-stage design; provider strategies remain open. |
| Fresh upstream image provisioning | [Fresh-image ADR](adr-fresh-image-infrastructure-provisioning.md); direct owner statement in *Codex Governance Advice*, 2026-12-01 (purposefully create both VM/LXC from scratch, latest upstream rather than outdated templates). | Reject persistent preconfigured templates and clone shortcuts. Verified upstream caches/archives are not golden templates. Historical template experiments remain evidence only. |
| Go control plane | [Control-plane decisions](../control-plane-design.md#use-go-for-the-product-control-plane); explicit approved status in the decision document. | Python/Ansible transitional rehearsal, not primary runtime; initial standalone Linux AMD64 executable; other integration languages independent. |
| No required Ansible runtime | [Control-plane decisions](../control-plane-design.md#keep-ansible-out-of-the-required-product-runtime). | VM Cloud-Init first boot, distinct LXC enrollment; APIs/declarative config thereafter. Agent only on evidenced gap. Do not remove historical references prematurely. |
| Disposable imports | [Control-plane decisions](../control-plane-design.md#run-imports-in-disposable-workers). | Don't embed import parsing in controller or couple worker runtime to Go; persist reports/checkpoints outside disposable worker, protect source and controller responsiveness. |
| Target-local confirmed management rollback | [Control-plane decisions](../control-plane-design.md#require-target-side-rollback-for-management-changes). | Reject controller-dependent rollback or atomic apply alone; independent rollback survives path loss, verify fresh intended access, no fixed 60-second requirement. |
| Seamless controller enrollment | [Approved installer milestone](../controller-bootstrap.md#approved-installer-milestone-complete-single-command-enrollment); owner-approved controller enrollment milestone. | Reject manual multi-step orchestration as normal experience; dynamic publisher/latest discovery resolves exact artifact, support staged offline recovery; human review of actual change. |
| Storage and protection | [Accepted outcomes](adr-storage-protection.md), owner approval 2026-12-13 Mountain. | Requires verified protection off the primary pool and enforced core reserves. Placement, mechanisms and numeric targets remain open. |
| Photos owner stop | [Accepted ADR](adr-photos-owner-stop.md), owner approval 2026-12-13. | A durable owner stop overrides backup recovery until the owner explicitly starts Photos. |
| Resident state and independent recovery | [Resident state ADR](adr-resident-state-and-recovery.md), owner approval 2026-12-04. | Local transactional authority, versioned configuration export, optional Git history backup. |
| Ownership without a required operator | [Household independence](adr-household-independence.md), owner direction 2026-12-17 | Delegate routine work while preserving recovery and exit even if the operator disappears. No hosting business required. |
| Installation workstation independence — The Lake Test | [Binding owner decision](adr-lake-test.md), 2026-12-12. | Disposable installation client even during enrollment; guided private HTTPS, authorized private remote access, ordinary phone administration, server-owned continuation and independent loopback rescue across every provider. |
| Routine operation — The Six-Month Test | [Owner-directed outcome](adr-six-month-test.md), 2026-12-17 | Observe actual effort and protection for both owner profiles. Protocol proposed, evidence open and separate from #70. |
| Administrator SSO and independent recovery | [Administrator access ADR](adr-administrator-access-and-recovery.md), owner approval 2026-12-04. | An administrator can link SSO to an Oikela account and retain a separate local recovery login. |
| Operator review of managed drift | [Original discovery §19](../../brand/reference/Product-discovery-draft-original.md#19-managed-state-customization-and-drift), [reference architecture](../architecture.md#household-rollout), and owner confirmation 2026-12-04. | M3 shows changes to managed settings and offers explicit adopt, restore, or detach. Preserve unknown configuration and leave the workload intact on detach. |
| Provider credential boundaries | [Provider credential ADR](adr-provider-credential-boundaries.md), owner approval 2026-12-04. | Separate inspection and workload identities, end enrollment authority at enrollment completion, recover credentials independently. |
| Product and development commitments | [Constitution](../product-constitution.md), [development agreement](../development.md); owner adoption 2026-11-29 documented in AGENTS.md. | No lock-in, nontechnical normal operation, integral protection, constrained autonomous implementation; separate consequential decisions from operational authorization. |

## Reference decisions and implementation choices (not universal commitments)

[Architecture](../architecture.md) records the historical one-IP profile: Traefik direct
HTTPS and private NetBird proxy, exact SNI routing, separate Zitadel/
PostgreSQL guests and databases/roles, private DB/storage traffic, Kopia with
encrypted offsite data, NFS root-squash/mapped IDs, NVMe working storage,
unprivileged LXCs where qualified and VMs for proxy/VPN/Bridge/untrusted CI.
The historical provider strategy used inventory-based placement/DNS/storage/backup bindings,
Proxmox first, replaceability and portable service identity/data. The initial tenant implementation is not evidence that these are permanently approved.
Review alternative providers only against capability, security, licensing,
operability and portability requirements.

Current narrow implementation choices include host-side Go create plus shell
installer, verified serial-console host-key capture and temporary enrollment
identity, separate provider audit and scoped grant experiments, Debian 13 AMD64
image profiles, fresh image stage helper, synthetic browser preview and 24-hour
evidence threshold. These are inspected choices or scoped experiments; do not
turn them into cross-provider commitments. See [status](../status.md).

## Conflicts and superseded approaches

| ID | Evidence / conflict | Disposition for review |
|---|---|---|
| C1 | Early template-based rehearsal suggested promotion and cloning; a later experiment refined that path before the fresh-image decision. | Superseded by explicit fresh-image decision. The concurrent implementation work replaced clone code with direct fresh create; reserve historical templates as tenant evidence only. The qualification guide retains the relevant observations. |
| C2 | [Bootstrap install contract](../bootstrap.md#install-contract) and reference architecture prescribe Ansible for guest/service configuration; guest baseline is Ansible. | Scope to transitional operator rehearsal; accepted Go/no-required-Ansible commitment prevails for product. External Python image/enrollment helper experimental, not a permanent runtime decision. |
| C3 | Product requires nontechnical administration and builtin protection; CLI-only releases and synthetic preview are not an authenticated resident controller/admin UI. | Gap, not architectural approval. Do not label production-ready or skip administration/protection because provisioning works. |
| C4 | Discovery requires tested version promotion; fresh images require latest supported upstream. | Both requirements stand. Determine approved release/image freshness and compatibility policy; don't silently equate latest publisher release with tested application promotion. |
| C5 | Older README, parity and operator docs described live enrollment as pending; the enrollment lab records v0.2.9 success. | Temporal conflict resolved by dated narrow evidence; the affected documents now distinguish historical and current qualification. Does not establish ongoing health. |
| C6 | Existing Proxmox firewall/role fixtures and NIC firewall flag do not establish actual network isolation or least privilege for every workload. LXC initial root differs from VM non-root operator. | Qualification and trust design pending; no reuse of rehearsal claims as general management authority. |
| C7 | The original licensing proposal required an explicit owner decision. | Owner adopted [component terms](../licensing.md) and open-source continuity. Confirm provenance, compatibility and notices before publishing. |

Rejected product approaches and rationale are in discovery §§19,26,41:
monolithic rewrites waste solved upstream work; app-store/installer/link
dashboard omits ownership lifecycle; unknown-state overwrite violates ownership;
privacy-only inconvenience fails consumer standard; captive economics contradict
exit. Git-backed history, a universal adapter schema, permanent agent, Restic
and alternative providers are *not rejected* — they are candidates or open.
See [roadmap](../roadmap.md#explicitly-later--candidate-work).

## Accepted application decisions

The owner approved both Class C decisions on December 21, 2026. They resolve the direction for Q6. Concrete formats, storage policies and implementation evidence remain open.

| Record | Accepted direction | Evidence |
|---|---|---|
| [Native application capabilities](adr-native-capabilities.md) · [#198](https://github.com/baldbandit01/oikela/issues/198) | Demonstrate a gap before replacing supported upstream behavior. | #66, #91, #96, #195 |
| [Catalog and lifecycle API](adr-application-catalog.md) · [#199](https://github.com/baldbandit01/oikela/issues/199) | Add supported integrations without modifying or rebuilding core. | #42, #43, #194, #196 |

## Architectural questions for owner review

[Household access and sharing](household-access-options.md) records the three household scenarios for #229. Q5 and #60 retain the provider, default and tenancy choices.

The [Lake Test](adr-lake-test.md) is binding across enrollment, management and
all providers. Separate private HTTPS with narrow management routes and
independent loopback rescue is accepted. Choose installer reachability separately from household access
after setup. Keep administration private by default. Remaining decisions concern
bootstrap trust, pre-controller state and server/private-connectivity authority;
do not seek reapproval of the accepted direction.

The [household addressing and trusted HTTPS comparison](adr-household-addressing-candidates.md)
records candidate strategies and the recommended incremental qualification
path for Q5; provider selection remains open.

The [durable management investigation and executable experiment](https://github.com/baldbandit01/oikela/pull/89)
addresses the installer/workstation dependency across Q3, Q5 and Q8. The
implementation is isolated on a research branch. The exact trust and
provider contracts remain open.

| ID / Priority | Question | Recommendation or alternatives; consequences |
|---|---|---|
| Q1 / before M2 qualification | How to qualify latest supported OS artifacts, publisher authenticity, trusted metadata/signatures, verified caches, staged retries and upgrades? | Resolve latest within explicitly supported distro/release/arch; pin exact verified bytes for each operation; define trust roots/signature policy and offline recovery. Current checksum-over-HTTPS is not proof of independent publisher signature. |
| Q2 / before broader enrollment | Who owns enrollment and lifecycle credentials, scopes, revocation and recovery across providers? | The [provider credential ADR](adr-provider-credential-boundaries.md) settles identity separation, enrollment lifetime and recovery. Use M2 host-intervention evidence to choose job-scoped or persistent workload credentials. Exact grants, rotation, LXC root transition and the protection backend remain open. |
| Q3 / before M3 integration | What is the resident controller/state architecture and admin access model? | Recommend minimal evidence-driven admin slice before full Photos provisioning. The [resident state ADR](adr-resident-state-and-recovery.md) settles local authority and restart behavior. The [administrator access ADR](adr-administrator-access-and-recovery.md) settles linked SSO and independent local recovery. Authentication implementation, sessions, authorization details, audit policy and the API/UI boundary remain open. |
| Q4 / before managed configuration | How represent desired state, ownership, exceptions, history and secrets? | Apply the independent export decision. Define desired-state representation, history, audit and the distinction between managed, drifted and unmanaged settings. No plaintext secrets. Define how the accepted adopt, restore, and detach behaviors are persisted and reconciled across controller restart. |
| Q5 / before production | How enforce ingress, remote access, admin/CI isolation, certificates, management rollback and recovery? | Qualify the reference NetBird/Traefik routing, TLS-ALPN renewal, relay/STUN, DNS independence, fresh operator+controller checks and target reboot rollback. Consider other supported topologies later; keep console independent. |
| Q6 / before Photos | What are the application/provider contract and storage boundaries? | Start narrow Immich/Bridge adapter with version/dependency, identity, storage, backup, data ownership and export contracts. Avoid premature universal schema. Decide NFS failure semantics, quota, local vs NAS/object placement, native AMD64 qualification; preserve upstream source ownership. |
| Q7 / before household release | Protection level, key ownership, destination, retention and recovery policy? | Minimum valid backup, monitor/verify actual restore, independent recoverable config and encrypted credentials, understandable residual loss and cost. Compare Kopia and Restic only if backend warrants. |
| Q8 / before household release | Administrative succession and common identity? | Decide individual roles, groups, invitation/delegation, MFA, break-glass, compromise recovery and successor mechanism; evaluate designated successors/quorum/escrow without backdoors. |
| Q9 / before release promotion | Version compatibility/support, upstream abandonment/license changes, supply chain and release signing? | Define tested matrix, pin upgrades and recover, separate unsupported customization, independently trusted artifacts and offline recovery. No implicit licensing adoption. |
| Q10 / later | Portability, provider disappearance, registrar/DNS failure, migration semantics and future topology? | Review supported moves, provider-specific vs generic import/export mapping, independent recovery; define scope before promising multi-node, CGNAT or other provider support. |
| Q11 / later | Hosted economics, legal liability, self-managed viability, licensing, stable 1.0 scope? | Preserve exit and free ownership capabilities; follow the component terms in C7 and qualify the complete lifecycle. |

These group all original discovery §29 questions; that source retains their
exact wording. Unanswered questions remain open. Approval of the documentation
baseline is separate from approval of any recommendation above.
