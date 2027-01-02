# Roadmap

The binding [Lake Test](decisions/adr-lake-test.md), owner decision 2026-12-12,
is a cross-provider acceptance gate from enrollment onward, not a later
convenience feature. [Issue #88](https://github.com/baldbandit01/oikela/issues/88)
links early server-owned enrollment recovery to #23 (private management),
#24 (continuation qualification), #13 (physical/mobile usability), #40
(credentials) and #59/#63 (remaining trust/state contracts). This requirement
does not activate dispatch or authorize live resources. Follow the
[loss matrix](controller-enrollment-lab.md#the-lake-test) before claiming
workstation-independent installation.

Adopted 2026-12-02. [Strategy](product-strategy.md) owns capability
priorities; [status](status.md) owns current evidence. These dependency gates leave schedules, releases and support commitments open.
Use narrow vertical journeys without treating a partial demo as production.

Use this roadmap for development sequencing and milestone acceptance gates.
See [implementation status](status.md) for the latest capability and
qualification evidence.

## Managed family delivery

The [December 21 decision](decisions/adr-managed-family-hosting.md), amended December 23, governs sequencing. [#191](https://github.com/baldbandit01/oikela/issues/191) tracks [acceptance](requirements.md#managed-family-hosting). These gates carry no release date.

1. **Rehearse creation (#192).** Follow [Alex's return assignment](https://github.com/baldbandit01/oikela/issues/192). Prove safe retry with synthetic resources and re-estimate remaining work. Simulation cannot qualify a provider.
2. **Operate one home (#193 and #194 together).** Start from fresh Debian 13 on both dedicated machines. Prove Oikela can prepare Incus and OpenZFS, resume interrupted preparation and bootstrap once. Create a core home, establish managed networking and grow storage through a browser on separate hosts. Verify effective limits and restart without manual repair.
3. **Protect and recover (#195).** Complete branded activation #175, add optional Photos, exercise independent protection and restore under a successor. Keep #70 open until the continuous ownership journey passes.
4. **Prove trusted family hosting (#196).** Create a second independent home, demonstrate isolation, delegation and departure, and measure resource cost. A single-home demo cannot establish v1 family readiness.
5. **Package later.** Reproduce the deployment with another operator. Defer appliance packaging, OS installation and adoption of existing systems. Expand compatibility only against demonstrated needs.

## Capability readiness

The [storage and protection outcomes](decisions/adr-storage-protection.md)
apply across milestones. Verify actual backing, isolation and core survival
before treating a placement as qualified. Measure expansion and recovery on
realistic replacement capacity. The decision does not qualify a backend.

The roadmap tracks dependency gates. If a downstream outcome needs a shared
capability whose requirements, implementation, or evidence are missing, record
the gap in the foundational milestone that owns it. Update its acceptance
criteria and exercise the shared capability before advancing downstream.
Application-specific workarounds do not qualify shared capabilities. Record
the exact environment, scope, failure and recovery evidence for each gate.

| Gate | Outcome and dependencies | Exit evidence |
|---|---|---|
| M0 Foundation | Offline inventory, reference profile, Go controller and recovery artifacts | Deterministic plans, conflict/retry fixtures and reviewed artifact integrity; historical evidence exists. |
| M1 Managed bootstrap | Fresh Debian 13 pair, authorized resources and verified release | F-HOME-PREP, F-HOME-BOOT and F-HOME-NET. Prove fresh claim, denial of replay, recovery and handoff without workstation dependence. |
| M2 Fresh workloads | M1, authenticated upstream images and managed storage | Qualify one Incus workload path with provenance, verified first boot, bounded authority, retry, cleanup and revocation. Prove F-HOME-SPACE. |
| M3a Resident controller foundation | M2 evidence; evaluate existing Go controller before adding components. Start with a simple modular controller. | Minimum durable inventory and operation lifecycle, administrator OIDC linking after local authentication, independent local recovery, denied household identity and attributed sign-in audit. Qualify distinct administrator accounts, credential rotation and revocation, shared guest management identity, secret handling, and restart reconciliation before handing those capabilities to dependent applications. Evaluate embedded persistence and independent configuration recovery. Database, Git-backed desired state and permanent guest agent remain open. |
| M3b Integrated operator experience | Overlaps M3a as controller evidence and actions become available. Extend the experimental operator preview. | Walk through setup as an operator with no provider CLI experience. Show discovered choices, plain-language guidance for unavailable prerequisites, actual progress, failure, retry and recovery. Use a lightweight disposable reference workload for the full lifecycle. Surface technical details where useful and keep the primary journey focused on household ownership and management. |
| M4 Managed Photos | M3a and M3b demonstrated; qualified workload/config update path, selected integration/storage/identity/DNS/secrets/protection | Native AMD64 Immich database extension, service deployment, local and remote phone upload, identity/access denial, responsive health, backup and clean restore, detach/export. No production-ready result before protection. |
| M5 Photo Import | M4 and qualified Immich-Bridge app/runner/processor images from same revision; minimum ownership demonstration #70 before household-scale qualification | Synthetic Takeout, scoped destination and read-only source, bounded staging, interruption/resume, duplicate/album/metadata and report checks. Source remains intact. Isolated disposable experiments may proceed under existing authority before #70; household-scale qualification may not. |
| M6 Household use | Core onboarding and identity for membership. M4 for Photos-specific use. M5 is optional. Require stable identity, managed DNS, protected remote access | Invitations, groups, endpoint onboarding, service use away from home, certificate renewal, tenant separation and denied access; nontechnical usability. |
| M7 Ownership lifecycle | Applicable earlier capabilities including #70, independent of optional import. Require version promotion, desired state, independent configuration recovery, succession trust | Backups monitored and restored, upgrade/rollback, storage interruption, drift/adopt/restore/detach, portable export and successor recovery. Qualify specific supported profile before release approval. |

Site preparation, workload provisioning, and the controller lifecycle
supply capabilities needed by the core household journey. The following
approved refinement governs the sequencing of core and optional application
work. The engineering gates above and operational authorization remain
separate.

## Onboarding refinement sequence (owner approved 2026-12-09)

The [accepted decision](decisions/adr-onboarding-refinement.md) supersedes
application-required onboarding. Preserve the existing qualified private
Photos scenario, then correct persistent setup state and completion; separate
core platform provisioning/protection from optional app operations; refine
owner identity and independent recovery; qualify network modes, addressing/TLS
and backup options; consolidate consumer interactions and exercise the complete
core and independent application lifecycle. The M4 Photos gate now follows
completed core onboarding; its failure must not compromise core. Existing
qualification gates remain in force within their scope.

## Minimum ownership before household-scale import (owner approved 2026-12-12)

The [accepted sequencing decision](decisions/adr-minimum-household-ownership.md)
adds a continuous minimum ownership demonstration before household-scale M5
qualification or entrusting a real collection to Oikela. The
[qualification protocol](household-ownership-qualification.md) connects protected
zero-app setup and clean-device management, post-setup Photos, member sharing
and revocation, working replacement restore with denial intact, independently
readable original export, and a fresh verified backup.

Reuse [#70](https://github.com/baldbandit01/oikela/issues/70), retaining its
next-day return criteria. Relevant replacement #35, member #38 and Photos #43
capabilities precede #70; #44 retains #43 and adds #70 for household-scale
qualification. Reuse the narrow original-export evidence from #45 without
requiring all of #45 or M6/M7 first. #70 does not depend on #44, avoiding a cycle.
Synthetic parser, metadata, duplicate, cancellation and resume experiments may
continue independently under existing authority with read-only sources.
M4, qualified matching importer revisions, full M6/M7, physical host loss,
#88, capacity/protection, accessibility, participant acceptance, succession
and complete exit remain in force. This gate grants no migration authority.

## Application and specification

Apply the [eight decisions](product-specification.md#appendix-i--individual-ownership-and-contracts)
to new choices within the assigned scope. Track product builds and contract
versions independently. The sequence below proposes how to collect evidence.

| Work | Application evidence | Specification evidence |
|---|---|---|
| Current #70 | Follow the [approved journey](household-ownership-qualification.md) on one candidate. | Reuse the existing original, digest and omissions where useful. No new artifact, gate or implementation required. |
| People and recovery | Respect #62 before #37/#38 and #63 before #35. Preserve other dependencies. | Describe identity, grants and recovery meanings. Exercise abrupt departure separately in [#131](https://github.com/baldbandit01/oikela/issues/131). |
| First application | Use #42 with its existing #61/#63 boundaries and #43 with its prerequisites. | Derive a narrow draft, examples and compatibility tests. Challenge it with an [independent reader](https://github.com/baldbandit01/oikela/issues/132) outside #70. |
| Stability | Assess supported lifecycle and intended users under #65. | Review each contract against independent evidence, failures and migration limits before recommending a stable version. |

### Application integration sequencing

Apply [native capability reuse](decisions/adr-native-capabilities.md) and [the catalog and lifecycle contract](decisions/adr-application-catalog.md). Keep #192 first and preserve #175, #70 and the independent export exercise below.

- Under #199, use #42 to define the smallest testable boundary before extending application-specific deployment in #193. Feed storage declarations into #194 and exercise two independent installations in #196. Continue infrastructure-only work independently.
- Under #198, use #66 and #91 to inform #96. Require the selected Photos consistency method and availability evidence before accepting the Photos portion of #195. Keep legacy restore and independent protection requirements intact.

The [one photograph experiment](one-photograph-experiment.md) under #132
has Class C approval for P1–P3 only (December 19, 2026). Use separate
synthetic inputs, a Peergos app and an independent offline reader and writer.
Record the original, edited caption and safe incompatibility results. No
#70 work, evidence, deadline or capacity depends on the experiment.

Application 1.0 need not wait for specification 1.0. A draft still needs a safe
migration path where users rely on it. Neither release implies the other.
No new repository, SDK, provider, federation work, publication or date follows.

## Household independence and long-term use

Keep the [installation-first #70 sequence](household-ownership-qualification.md)
intact, including its clean-device and next-day return, revocation, working
replacement, export and renewed protection. Do not wait for long-term observation,
a second provider, blank hardware, a hosting service or a participant study.

Recommended work within existing dependencies and authority:

1. Prove installer-independent management (#23, #88). Preserve #70's narrower
   return check. Define portable state, recovery access and credential rebinding
   (#63, #56) without prescribing a store or adding a prerequisite to #70.
2. Prove working replacement (#35) and interrupted same-machine recovery (#128).
   Bound core and Photos protection and restore space (#92, #96, #97, #98)
   before relying on household-scale imports. Keep physical loss (#36) distinct.
3. Reuse application lifecycle, upgrade and exit evidence (#42, #53, #45)
   before expanding integrations. Test provider loss (#51, #60) separately
   from planned migration. Keep voluntary hosting research in #46.
4. Compare uncoached first attempts (#52) and record [six-month evidence](six-month-test.md)
   ([#129](https://github.com/baldbandit01/oikela/issues/129)) independently
   when authorized. Early synthetic drills can expose defects immediately.
   Participant work does not have to wait for more applications.

## M1 site preparation

**Legacy Proxmox qualification only.** Retain these scenarios for regression. They do not gate the Incus profile.

Qualify two starting points on a supported, already-installed Proxmox node.
The prepared-site path discovers and reuses eligible storage, networking and
access. The unconfigured-site path identifies missing prerequisites and
offers a reviewed plan to fill them. Installing Proxmox itself remains
outside this gate.

- Storage discovery identifies compatible disk storage and a separate image
  staging location. When no eligible datastore exists, propose native
  storage on a reviewed location with enough room, or explain the exact
  dependency that prevents safe setup. Verify that the same setup can be
  run again and that cleanup affects only resources it created.
- Network planning identifies a usable existing network or proposes the
  missing network, routing, address allocation and firewall policy. Verify
  management reachability, guest access, static address persistence,
  denied unintended access and safe recovery without locking out the
  administrator. Preserve existing site policy on the reuse path.
- Address allocation uses a trusted source for the network prefix, gateway,
  reserved ranges, DHCP pools and existing assignments. Read native SDN/IPAM
  data where available and use a configured authority for external DHCP/IPAM.
  Reserve and revalidate a static address safely across concurrent requests
  and retries. Surface incomplete authority before approval. A quiet address
  and a scan of guest configuration alone do not establish that it is free.
- The disposable workload validation builds its reviewed plan from the
  enrolled site, available storage, a generated name and a reserved address.
  Ask for the non-root operator name and Ed25519 public key. Put optional
  overrides behind the review. Verify the discoverable path without manual
  subnet, gateway, DHCP range, storage or VM ID entry.
- Both paths must reach a trusted browser claim from a nontechnical
  operator's workstation. Verify the temporary authorization, host-key
  trust and browser transport alongside missing-prerequisite feedback.
  A successful prepared-site run does not qualify unconfigured-site
  provisioning.
- Qualify a direct controller HTTPS origin behind an administrator-selected
  reverse proxy. Define trusted proxy and listener boundaries, carry the
  external origin through cookie, same-origin and OIDC checks, and retain
  an independent local recovery route. The current loopback browser tunnel
  qualifies enrollment only.

## Explicitly later / candidate work

- Appliance packaging, alternative providers, general NAS compatibility and arbitrary topology adoption follow the managed pair. Separate storage is required in the first profile.
- Broader carrier NAT, dynamic IP, IPv6 and blocked-inbound profiles remain
  candidates. The isolated outbound relay evidence is recorded in
  [implementation status](status.md). Preserve a stable household namespace
  under the [approved addressing refinement](decisions/adr-onboarding-refinement.md).
  The initial one-public-IP architecture remains a reference profile.
- Files/Nextcloud and separate Collabora after storage/restore qualification;
  other capabilities (passwords, documents, calendar, etc.) are candidates,
  not the first release backlog. Tenant service roadmaps govern their own deployments.
- Agent only if supported APIs/declarative configuration prove insufficient;
  final adapter schema, Git-backed desired state, secrets backend and
  release-promotion mechanism are open.
- Hosted service and pricing, optional encrypted configuration-recovery service,
  final licensing, broad support/customization policy and universal migration
  semantics are unresolved. Kopia is reference default; Restic alternative is
  contingent on backend/append-only qualification.
- Nested Proxmox qualification requires a separately authorized testbed and
  reviewed device and network capacity. Synthetic and software-emulated
  tests cover narrow local behaviors. Compare native qualification results
  and remaining provider gates in [implementation status](status.md).
  Production host firewall and external TLS changes remain separate work.
- Retirement of historical controllers, migration of the historical tenant and
  infrastructure changes require separate permission and verification.

See [decision register](decisions/README.md) for review questions, and original
discovery §§28–29 for deliberately unselected OS/container/cluster technologies,
final provider choices, legal liability and MVP scope.
