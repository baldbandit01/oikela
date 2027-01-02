# Requirements register

Adopted 2026-12-02. The [constitution](product-constitution.md) and
[original discovery](../brand/reference/Product-discovery-draft-original.md)
preserve the product requirements. Register labels support traceability.
Qualification is in [status](status.md); architecture and alternatives in the
[decision register](decisions/README.md).

## Managed family hosting

Approved December 21 and amended December 23, 2026 under [managed family hosting](decisions/adr-managed-family-hosting.md). These are acceptance criteria for the new profile. Evidence is pending. Preserve earlier alpha results within their tested conditions.

| ID | Required outcome | Evidence and issue |
|---|---|---|
| F-HOME-PREP | Start with two dedicated fresh Debian 13 hosts. Show roles, intended changes and selected resources for approval. Oikela installs, configures, verifies and maintains Incus on compute and OpenZFS on storage. | #191 #193 #194. Repeat from a clean baseline without manual package or pool setup. Interrupt preparation, restart and retry without duplicating effects. Reorder disks, put the OS on a non-first device and present existing data or an unfamiliar installation. Protect system disks and refuse ambiguous or unauthorized changes. Verify service health after restart and report maintenance failures. |
| F-HOME-BOOT | After a single authorized bootstrap, create a core-only home and its controller from a browser. No guest, project, address or mount preparation per home. | #192 #193 #24 #59 #88. Lose the initiating device after allocation. Retry exactly once in effect. A changed target requires fresh checks. No stale success, duplicate resources or lost rollback. |
| F-HOME-NET | Establish private connectivity for the intended home within delegated resources. | #193 #28 #29. Verify permitted and denied paths, restart and rollback. Show unrelated management and upstream access remain intact. |
| F-HOME-SPACE | Show used, assigned, available and reserved capacity. Explain consequences and enforce changes on separate storage. | #194 #61 #93–95. Assign 500 GB and add 250 GB as examples. Verify actual access and backend limits. Race requests, fill a library and disconnect storage. Protect reserves, stop unsafe writes and recover without manual mounts. |
| F-HOME-CARE | Manage apps, protection, health, updates and ordinary recovery in the UI. Show actionable progress, retry and failure. | #193 #195 #52 #175. Observe an operator and a household owner separately. Core works without Photos. Add Photos later. Any routine terminal or provider console intervention fails the journey. |
| F-HOME-EXIT | Restore a usable household with a successor on clean infrastructure using off-pool protection without the former operator or original provider credentials. | #195 #35 #39 #51 #70. Verify sign-in, revoked access, original export and a fresh backup. Preserve older recovery paths. Record downtime and temporary space. |
| F-HOME-SHARE | Maintain two independently owned homes on shared hardware. Explain host privileges, delegated care and failure boundaries. | #196 #129. Use overlapping filenames. Check denied cross-home access, pressure, independent updates, restore and departure. Verify the other home is unchanged and usable. Measure cost per home. |

## Existing hard requirements

All R-* entries originate in discovery §11 and are preserved by the
constitution. The evidence column describes a future acceptance test, not a
claim of completion.

| ID | Status | Requirement and acceptance intent |
|---|---|---|
| R-DOMAIN-001 | Non-negotiable | Stable namespace; guide acquisition or connection where needed. Private access need not require public domain ownership; default supported devices use trusted HTTPS without manual CA installation. No normal managed production solely on unstable IP. |
| R-DNS-001 | Non-negotiable | Manage authoritative/delegated DNS with appropriately scoped provider credentials; normal service creation needs no manual records. |
| R-BACKUP-001 | Non-negotiable | Block production-ready setup with zero valid backup destinations. Require [verified encrypted protection outside the primary pool](decisions/adr-storage-protection.md) and independent recovery access. Retain local external options and explain weaker protection, limitations and residual risk. |
| R-BACKUP-002 | Decided capability | Schedule, execute, retry, monitor capacity/availability and backup health, verify recoverability and alert when intervention needed; demonstrate actual restore. Preserve the last good point and fresh core protection during optional failure under the [storage decision](decisions/adr-storage-protection.md). Honor the [durable owner stop](decisions/adr-photos-owner-stop.md) during Photos recovery. |
| R-SECRETS-001 | Non-negotiable | Built-in creation, distribution, secure storage and rotation; controlled technical retrieval, no plaintext configuration history. |
| R-UPGRADE-001 | Non-negotiable | Test compatibility, upgrade and recovery before upstream promotion; intentional unapproved versions outside managed guarantee. |
| R-NONTECH-001 | Non-negotiable | Nontechnical setup, onboarding, administration, app selection, daily operation, backup, updates, remote use, monitoring and routine recovery. Observe real journeys, not just API success. |
| R-CONFIGREC-001 | Decided capability; storage open | Reconstruct sufficient managed configuration independently of user-data backup; user-selected storage, optional encrypted hosted recovery. |
| R-REMOTE-001 | Decided capability | Validate service use from intended remote endpoint, including client acquisition, authentication, device enrollment and connectivity; mere tunnel reachability insufficient. |
| R-PORTABILITY-001 | Requirement; implementation open | Move capabilities between supported home/VPS/hosted/hybrid/multi-node placements without manual reconstruction or identity change. |
| R-PROVIDER-001 | Requirement; implementation open | Replace providers where feasible preserving data, metadata, identity, permissions, relationships and intent; capability distinct from provider. |
| R-WORKSTATION-001 | Non-negotiable, owner decision 2026-12-12 | The Lake Test: discard the installation computer at any stage; no essential workstation-only state, credential or recovery material. Guided server-authorized private HTTPS continuation and ordinary mobile management, no duplicate/orphan resources or manual tunnels/routes; every provider. See F-SETUP-LAKE and the [binding decision](decisions/adr-lake-test.md). |
| R-SUCCESSION-001 | Decided capability; trust model open | Authorized successor can operate/recover/control without sharing original personal password or introducing an unreviewed backdoor. |
| R-EXIT-001 | Non-negotiable | Export, migrate, detach and leave without artificial penalty; underlying apps independently operable where practical. |
| R-HOSTED-001 | Future principle | Hosted convenience must preserve viable self-management and migration; economics unresolved. |

## Functional requirements and architecture-derived gates

| Traceability label | Source and status | Required outcome / qualification intent |
|---|---|---|
| F-BOOT | Legacy Proxmox profile only. [Approved installer milestone](controller-bootstrap.md#approved-installer-milestone-complete-single-command-enrollment) | Single guided controller workflow; verified current release and dated seed; operator key choices, read-only discovery, reviewed allocations, automatic selection and durable recording of managed static guest IPs without DHCP, create/validate/boot, SSH/sudo, runtime verification and read-only provider inspection; safe offline staged recovery and a host-verified, single-use browser claim. No Oikela software or operator SSH session on Proxmox is required for native controller creation. |
| F-IMAGE | [Accepted fresh-image ADR](decisions/adr-fresh-image-infrastructure-provisioning.md) | Fresh upstream VM image or LXC distribution archive, not local golden template/clone. Resolve current supported release/arch, authenticate and checksum exact artifact, bind approval/record provenance, automate first boot, validate identity/readiness/security, repeat and recover. Verified caching permissible subject to freshness and integrity. |
| F-ENROLL | [Control-plane decisions](control-plane-design.md), controller bootstrap; required direction | Provider-specific enrollment behind common workflow; distinct read-only and scoped management authority; verify guest access independently, no operator private-key transfer, temporary identity cleanup, later guided API setup. For the legacy profile, provision the same installer-selected non-root operator username and public key across VMs and LXCs. VM Cloud-Init and separately qualified LXC path. |
| F-MANAGE | Discovery §§19–20; documented requirement | Inventory, health, plan/review, ownership, observed vs desired settings, safe changes, progress/task status, retry/interruption/recovery; detect drift and offer adopt/restore/detach, preserve unknown state; auditable recoverable history. State implementation open. |
| F-PEOPLE | Discovery §§14,16,24; requirement | Common people, groups, identity, authorization intent, invitations, onboarding, lifecycle and delegated administration mapped to applications; verify separation and successor access. |
| F-DB-MANAGE | [Managed database services](decisions/adr-managed-database-services.md) · #201 | Manage engines and caches in the UI. Keep homes, Identity and management state isolated. Test per-application cache boundaries and independent SQL recovery before consolidation. Under [#53](https://github.com/baldbandit01/oikela/issues/53), detect upstream changes and stale checks separately from promotion. Verify clean install, migration, interruption and working restore. |
| F-APPS | Discovery §§7–8,18,26; requirement | Zero optional apps is a valid completed core home. Independent post-onboarding capability installation must not block core readiness; lifecycle through replaceable integration contract; prerequisites, placement, dependencies, health, identity, network, DNS/TLS, storage, secrets, protection, compatibility, rollback, migration/export, branding, navigation and limitations. Contract schema open. |
| F-IMPORT | [Control-plane decisions](control-plane-design.md), discovery §15; accepted boundary | Controller schedules, disposable importer parses; read-only source, scoped destination, bounded staging, persistent checkpoints/reports, explicit decisions and recoverable failures. Verify albums, metadata, duplicates, sources and restart/resume. |
| F-ADMIN | Discovery §§14,19,34–36; documented user need | Understand environment readiness, health, pending work, protection, services, users and actionable failures; technical mode exposes reviewed details. No general-purpose hypervisor console implied. Prove identity linking to the existing administrator, independent recovery during an issuer outage, household-only denial, and audit attribution. Site setup uses discovered options and explains the infrastructure prerequisites in operator language. |
| F-UX | Discovery §§3–6,17,31–37 and [brand](../brand/README.md); documented requirement | Coherent navigation, plain language, accessible responsive experience, truthful risk/limitations; evaluate nontechnical users, attention burden, recovery, portability and exit. Environment branding where practical. |

## Acceptance examples for F-APPS

The owner approved [native capability reuse](decisions/adr-native-capabilities.md) and [the catalog and lifecycle contract](decisions/adr-application-catalog.md). These tests still require implementation evidence.

- **#198 / protection.** With an application writing data, demonstrate a recoverable match between its native export and persistent files. Reject stale or incomplete material. A slow destination must not extend an application pause. Keep the last verified point and restore legacy backups.
- **#199 / integration.** Install a reviewed provider and a different synthetic integration through one unchanged core build. Verify placement, permissions, retry, protection, restore, export and removal. A missing capability must produce a clear explanation and leave existing services usable.

## Non-functional and trust requirements

| Label | Source | Acceptance intent |
|---|---|---|
| N-SEC | Discovery §25; constitution | Foundational threat model, least privilege, separated user/admin/provider/deployment identities, protected secrets and keys, trusted release/image verification, secure defaults, audit, compromise recovery and succession. Verify denial, not just allowed access. |
| N-ROLLBACK | [Accepted control-plane decision](control-plane-design.md#require-target-side-rollback-for-management-changes) | Confirmed target-local rollback before disruptive management changes; fresh intended controller/operator access, timeout/reboot/controller interruption exercises, independent console and preserve unrelated settings. |
| N-RUNTIME | [Control-plane decisions](control-plane-design.md) | Go primary bootstrap/controller/CLI/recovery/web backend; initial Linux AMD64 standalone executable. No required controller Ansible or Python runtime. External transitional tooling allowed within scope; guest Cloud-Init may use Python. |
| N-REPRO | [Bootstrap contract](bootstrap.md), fresh-image ADR | Deterministic reviewed plan tied to exact artifacts and allocation, fail closed on conflict, ownership/readback, inspect ambiguous partial state before retry; portable recovery bundle independent of installed stack. |
| N-ISOLATE | [Architecture](architecture.md), [development](development.md) | Separate household, management, CI, storage and development trust boundaries; least privilege and preserve unrelated workloads/source data; qualified unprivileged LXC, VM where needed. Enforce [core reserves and workload bounds](decisions/adr-storage-protection.md) across shared backing. |
| N-OPS | Discovery §§10,12–13,36–37; constitution | Safe automation, actionable alerts only when attention needed, truthful qualification, protection health, known restore age/time and dependencies, storage/capacity/failure handling. No unapproved numeric availability or performance SLA. |
| N-ACCESS | [Brand handoff](../brand/reference/START-HERE.md), development agreement | WCAG 2.2 AA target, keyboard/focus, contrast, responsive and non-color-only status; test representative devices and assistive technology before claiming coverage. |

The first profile's storage, network, TLS, identity, native AMD64 application,
backup and recovery gates remain in [architecture](architecture.md) and
[bootstrap](bootstrap.md#acceptance-gates); they are profile-specific, not
universal requirements. Stable 1.0 means a complete usable ownership lifecycle
for claimed capabilities, not a count of supported applications (discovery §27).


## Individual ownership and contracts

Class C, 2026-12-18. [Appendix I](product-specification.md#appendix-i--individual-ownership-and-contracts)
refines existing IDs. The checks below describe evidence to seek within the
relevant scope. They are separate from the unchanged minimum #70 journey.
No implementation, participant result or interoperability is claimed.

| Decision | Existing IDs | Acceptance evidence and backlog |
|---|---|---|
| [Individual ownership across households](decisions/adr-individual-sovereignty.md) | F-PEOPLE, R-EXIT-001, R-PORTABILITY-001 | Remove one membership without advance notice. Verify the contributor retains originals and other memberships without the former operator. [#38](https://github.com/baldbandit01/oikela/issues/38), [#45](https://github.com/baldbandit01/oikela/issues/45), [#131](https://github.com/baldbandit01/oikela/issues/131). |
| [Identity independent of sign-in and placement](decisions/adr-identity-independence.md) | F-PEOPLE, F-ADMIN, R-PORTABILITY-001 | Replace a verified login while retaining rights. Reject linking by matching address alone. [#37](https://github.com/baldbandit01/oikela/issues/37), [#62](https://github.com/baldbandit01/oikela/issues/62). |
| [Separate administration, access and delegated recovery](decisions/adr-separate-authority.md) | F-PEOPLE, F-ADMIN, R-SUCCESSION-001, N-SEC | Check member, operator, successor and delegate independently. Exercise refusal, assistance, explicit full recovery and withdrawal. [#38](https://github.com/baldbandit01/oikela/issues/38), [#39](https://github.com/baldbandit01/oikela/issues/39), [#62](https://github.com/baldbandit01/oikela/issues/62). |
| [Personal resources, sharing and copies](decisions/adr-personal-resource-lifecycle.md) | F-APPS, F-PEOPLE, R-EXIT-001 | Contrast revocable sharing and an independent copy. Removing an app or member alone cannot authorize deletion. [#42](https://github.com/baldbandit01/oikela/issues/42), [#45](https://github.com/baldbandit01/oikela/issues/45), [#131](https://github.com/baldbandit01/oikela/issues/131). |
| [Disclose application and storage trust](decisions/adr-integration-trust.md) | F-APPS, N-SEC, R-SECRETS-001, R-EXIT-001 | Document actual host visibility and key custody. Test incompatible privacy capabilities and stop silent downgrades. [#41](https://github.com/baldbandit01/oikela/issues/41), [#42](https://github.com/baldbandit01/oikela/issues/42), [#132](https://github.com/baldbandit01/oikela/issues/132). |
| [Recovery with current authorization](decisions/adr-recovery-authority.md) | R-BACKUP-001, R-BACKUP-002, R-CONFIGREC-001, F-PEOPLE, N-SEC | Restore stale and uncertain history without reviving revoked grants. Confirm independently authorized access and recovery. [#35](https://github.com/baldbandit01/oikela/issues/35), [#63](https://github.com/baldbandit01/oikela/issues/63), [#131](https://github.com/baldbandit01/oikela/issues/131). |
| [Replaceable infrastructure and application bindings](decisions/adr-integration-independence.md) | R-PROVIDER-001, R-PORTABILITY-001, F-APPS, F-MANAGE | Rebind a workload and report unsupported mappings. Check optional failure preserves core operation. [#42](https://github.com/baldbandit01/oikela/issues/42), [#51](https://github.com/baldbandit01/oikela/issues/51). |
| [Versioned contracts for independent implementation](decisions/adr-versioned-contracts.md) | F-APPS, F-MANAGE, R-CONFIGREC-001, R-UPGRADE-001, R-EXIT-001 | Read a fixture without controller internals. Report omissions and reject incompatible semantics. Track contract and app revisions separately. [#42](https://github.com/baldbandit01/oikela/issues/42), [#53](https://github.com/baldbandit01/oikela/issues/53), [#132](https://github.com/baldbandit01/oikela/issues/132). |

## Ownership without routine administration (2026-12-17)

Acceptance refinements for existing requirements. See [Appendix H](product-specification.md#appendix-h--the-six-month-test),
the [Six-Month Test](decisions/adr-six-month-test.md) and the
[ownership decision](decisions/adr-household-independence.md). Evidence is open.

| Existing scope | What a household must be able to do |
|---|---|
| R-NONTECH-001, F-UX, N-ACCESS | Both owners unfamiliar with administration and capable owners unwilling to maintain a stack use the same guided defaults. Verify comprehension and unaided completion separately. Elective expert controls remain available. |
| N-OPS, F-ADMIN, R-UPGRADE-001 | Go six months without required technical chores or hidden rescues. Check actual operation and coverage, time lost, prompts and help under the [protocol](six-month-test.md). Necessary choices remain visible. |
| R-BACKUP-001, R-BACKUP-002, R-CONFIGREC-001 | With the controller offline, find the latest verifiable point without per-backup manual upkeep. Explain exclusions, dates, costs and space. Preserve survivors. Restore working services, denial and fresh protection independently. |
| F-APPS, F-MANAGE, R-PROVIDER-001 | Recreate settings, identities, relationships and app state independently of placement. Bound protection downtime and staging. Preserve core recovery when an optional app fails. |
| R-PORTABILITY-001, R-EXIT-001, R-SUCCESSION-001 | Qualify planned departure, loss of an operator and authorized succession separately. Retain independent recovery without founder or mandatory project services. Voluntary hosting remains a future option. |

[#129](https://github.com/baldbandit01/oikela/issues/129) is separate from #70.
No additional requirement ID, provider, release timing or qualification claim.

## Owner-approved onboarding refinement acceptance gates (2026-12-09)

See the [living specification](product-specification.md#appendix-d--approved-onboarding-refinement-2026-12-09)
and [decision record](decisions/adr-onboarding-refinement.md).

| Gate | Required evidence |
|---|---|
| F-SETUP-STATE | Claim, session expiry/recovery, reauthorization, browser close/restart, saved stage/choices, selective invalidation, duplicate submission, interrupted owner activation, actionable errors. No polling activity renewal. |
| F-SETUP-CORE | Complete a protected home with no optional apps; actual owner auth/authorization, connectivity, storage, backup restore and independent recovery; temporary access retired/restricted; no premature Welcome. |
| F-SETUP-NET | Managed/adopted/independently managed paths; evidence-based discovery and recommendations; explicit ownership, authorized modifications, rollback and effective isolation checks. |
| F-SETUP-ACCESS | Separate opt-in public installer access from local, private away and signed-in public household access after setup. Support custom domains; trusted browser/native app access on supported systems, renewal/deployment, failure detection and recovery, private DNS, no unnecessary public exposure; external outage behavior. |
| F-SETUP-PROTECT | Guided online/internal/USB/NAS/existing service destination paths; accurate distinct loss scenarios, actual write/restore, first protected household capture, outage and restart recovery. |
| F-SETUP-APPS | Photos install after completed core, SSO and protected data, failure/retry without impairing core, preserve legacy regression and recoverability. |
| F-SETUP-UX | Five-stage Direction D, outcome-oriented language, progressive disclosure, accessibility and real owner walkthrough, branded failure states; engineering and usability acceptance separate. |
| F-SETUP-LAKE | Binding owner decision 2026-12-12: discard all original-client state at every significant enrollment checkpoint, immediately after onboarding and during routine use; a fresh authorized phone resumes the same server-owned operation without duplicate/orphan resources or weakened ownership. Both console and workstation/hosted-server scenarios, every provider. See [The Lake Test](decisions/adr-lake-test.md) and [qualification matrix](controller-enrollment-lab.md#the-lake-test). |
| N-DEV-LIFECYCLE | Reproduce scenarios from preserved evidence/configuration, scoped disposable environment reset and teardown including operation-owned resources, no orphans, no unrelated changes. |

## Minimum ownership qualification sequence (owner approved 2026-12-12)

The [accepted decision](decisions/adr-minimum-household-ownership.md) sequences
existing requirements without replacing their full acceptance intent. Actual
continuous evidence remains open in
[#70](https://github.com/baldbandit01/oikela/issues/70), separate from decision
[#71](https://github.com/baldbandit01/oikela/issues/71). Use the
[qualification protocol](household-ownership-qualification.md).

| Existing IDs | Required observation in this earlier journey |
|---|---|
| F-SETUP-CORE | Protected zero-app completion, independent recovery and trusted clean-device management after installer/tunnel closure; retain next-day return. |
| F-SETUP-APPS | Install Photos afterward, keeping the completed core independent of optional application failure. |
| F-PEOPLE | Grant ordinary member access, deny administration, revoke existing session/new sign-in/old share-link server access, and repeat denial after restore. |
| R-CONFIGREC-001, R-BACKUP-002 | Independently recover a working home on clean replacement resources from a verified post-revocation point; make a new change and verify a new backup. Distinguish capture and verification times. |
| R-EXIT-001 | Export the known original from the restored system, open it outside Oikela and match its independently held digest; document omissions. Full exit remains separate. |
| F-IMPORT | Require this demonstration before household-scale #44 qualification; retain M4/#43 and matching qualified external app/runner/processor revisions. Disposable synthetic experiments remain independently available under existing authority, with sources read-only. |

**R-WORKSTATION-001 — Non-negotiable, owner decision 2026-12-12:** no essential
operational state, credential or recovery material may exist exclusively on
the installation workstation, even before the controller exists. Verified owners
use guided server-authorized recovery and ordinary supported mobile browsers.
Guide private HTTPS and explicit private remote connectivity without manual
tunnels/routes; preserve service identities, independent loopback rescue and
admin/household separation. Acceptance is F-SETUP-LAKE, across every provider.
The current native installer is noncompliant before the resident exists;
research checkpoint evidence is scoped separately.
