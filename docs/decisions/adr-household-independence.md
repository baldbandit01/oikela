# ADR — Household ownership without a required operator

**ID** household-independence · **Date** 2026-12-17 · **Status** Owner-directed
clarification of existing product commitments. Implementation and qualification
remain open. No hosting business, provider, format, trust model or service
guarantee is selected.

**Source** Direct owner direction on household ownership, routine operation and
recovery. Applies the [constitution](../product-constitution.md) and
[specification §§9–12, 14, 23–24 and Appendix E](../product-specification.md).
Supersedes no decisions. Covers R-CONFIGREC-001, R-BACKUP-001/002, R-PROVIDER-001,
R-PORTABILITY-001, R-EXIT-001, R-SUCCESSION-001, F-MANAGE and F-APPS.
R-HOSTED-001 remains a future principle.

## Decision and alternatives

People should get the convenience of a managed service without depending on
Oikela operating a company. A household may own hardware, rent it or delegate
operations. The operator must have no veto over recovery or departure. The
complete self-managed path must work without a paid tier or a mandatory project
account, control service, key service, support desk or relay.

A central operator could absorb maintenance and account recovery but would
become a common dependency. Requiring each owner to run the stack by hand
would exclude both primary profiles. Put normal operations in the product.
Permit replaceable services with explicit responsibility, price, access and exit
terms. No pricing, hosted launch or ongoing founder support is planned here.
Free software does not make hardware, bandwidth, storage or assistance free.

## What has to survive

| Responsibility | Preserve across loss or replacement | Rebuild, check or replace |
|---|---|---|
| Household experience | Stable people and service identities, relationships, sharing intent, revocations, owner settings and original content with metadata | Sessions, caches, thumbnails and indexes where demonstrably reproducible |
| Household services | Versioned managed intent, app compatibility, protection policy, recovery history and independently usable authority | Controller, applications and databases from compatible artifacts and protected state |
| Infrastructure management | Placement needs, data ownership, dependencies, network intent and approved boundaries | Provider bindings, machine IDs, scoped grants, endpoints, certificates and routes after review |
| Physical resources | Explicitly identify every surviving original, external volume and newer change | Replace failed compute, OS, guests and provider as supported. Never infer that a data disk is disposable. |

Treat the controller as replaceable. Keep local transactional authority and
intent before effects per the [state ADR](adr-resident-state-and-recovery.md).
Keep an independent versioned configuration export and protected application
data. Bind compatible generations together. Archived credentials and provider
IDs cannot automatically authorize a new environment. Preserve unknown owner
changes. A whole-machine snapshot is useful for rollback but cannot be the
only recovery plan.

## Failure cases that drive the design

| Risk | Required evidence and open design work | Backlog |
|---|---|---|
| Configuration describes only yesterday's machine | Reconstruct a household from versioned intent without Git, map placement anew, reconcile interruptions, review drift and rotate grants. Preserve identity across provider changes. | [#26](https://github.com/baldbandit01/oikela/issues/26), [#63](https://github.com/baldbandit01/oikela/issues/63), [#51](https://github.com/baldbandit01/oikela/issues/51) |
| Backup depends on a vigilant owner | Discover the newest authenticated usable point with independently held access. Distinguish capture, verification, exclusions, current availability and proven restoration. Preserve the last good copy. | [#34](https://github.com/baldbandit01/oikela/issues/34), [#56](https://github.com/baldbandit01/oikela/issues/56), [#90](https://github.com/baldbandit01/oikela/issues/90) |
| An optional app blocks the home or makes restore too large | Keep core protection current through Photos failure. Bound pause, transfer, temporary storage and retries. Test a replacement with room for the service but no second full archive. Retain an intentional owner stop. | [#92](https://github.com/baldbandit01/oikela/issues/92), [#96](https://github.com/baldbandit01/oikela/issues/96), [#97](https://github.com/baldbandit01/oikela/issues/97), [#98](https://github.com/baldbandit01/oikela/issues/98) |
| App churn traps content | Each integration identifies originals, derived state, dependencies, writers, schema and compatible versions, permissions, capture, restoration, migration, rollback and independently readable export with known losses. | [#42](https://github.com/baldbandit01/oikela/issues/42), [#43](https://github.com/baldbandit01/oikela/issues/43), [#53](https://github.com/baldbandit01/oikela/issues/53), [#45](https://github.com/baldbandit01/oikela/issues/45) |
| Recovery depends on the failed identity system | Distinguish a surviving controller's independent login from total loss. Recover without the old issuer or founder. Reestablish trust, lock out stale grants and restrict uncertain access pending verified review. Test authorized succession separately. | [#39](https://github.com/baldbandit01/oikela/issues/39), [#40](https://github.com/baldbandit01/oikela/issues/40), [#62](https://github.com/baldbandit01/oikela/issues/62), [#63](https://github.com/baldbandit01/oikela/issues/63) |
| Setup becomes an infrastructure console | Keep guided defaults, explain consequences in household terms and preserve elective expert control. Block ambiguous managed changes. Support recovery even after a deliberate direct edit outside Oikela. | [#23](https://github.com/baldbandit01/oikela/issues/23), [#52](https://github.com/baldbandit01/oikela/issues/52), [#127](https://github.com/baldbandit01/oikela/issues/127), [#128](https://github.com/baldbandit01/oikela/issues/128) |

## Prove independence in separate exercises

1. **Planned departure.** While the source is available, use the ordinary
   migration path. Explain transfer time, costs, omissions, copies left behind
   and who can read data. Verify sign-in, originals, relationships, denied
   access, independent export and renewed protection before removing grants.
   Keep the source intact for comparison.
2. **Abrupt loss.** With no final export, staff, old login, billing portal,
   namespace, relay or key service, use an independently held verified kit,
   access and current copy outside the lost operator's control. Separately
   simulate loss of Oikela downloads and hosted services. Check continued
   local use on a surviving home and recovery on clean infrastructure.
   Rebind names and trust, retire obsolete access where possible and disclose
   anything outside household control. Verify the same outcomes. If an
   independent prerequisite is missing, explain the limit before enrollment
   and refuse to claim protection against that loss.
3. **Same computer, dead OS.** Preserve surviving volumes and newer originals
   before rebuilding. Stop on uncertain disk identity. Exercise cancellation,
   a clean system disk and safe retry. Verify working services and a fresh
   backup. Keep this separate from [physical loss #36](https://github.com/baldbandit01/oikela/issues/36).

Separate portability, confidentiality and availability. Recovery does not
prove that a former provider could never read a copy, that an outage never
occurred, or that future updates will exist. Document what remains available,
what degrades, which dependencies need replacement and who can perform it.

## Evidence and limits

At [77c4a74](https://github.com/baldbandit01/oikela/commit/77c4a74),
[setup and Photos](../controller-enrollment-lab.md#real-core-only-private-household-qualification)
have scoped live evidence. The [drill](../resident-controller.md#replacement-recovery-drill)
retrieved archives and replayed databases. [Recovery code](https://github.com/baldbandit01/oikela/blob/77c4a74/internal/resident/replacement_linux.go#L22-L109)
stages private files. [Configuration export](https://github.com/baldbandit01/oikela/blob/77c4a74/internal/resident/state.go#L257-L266)
is a reference fixture. The [scheduled capture](https://github.com/baldbandit01/oikela/blob/77c4a74/internal/resident/home_schedule.go#L107-L118)
has a 45-minute timeout and a combined Photos profile. The [capture script](https://github.com/baldbandit01/oikela/blob/77c4a74/internal/resident/home_capture.sh#L121-L166)
pauses Photos and streams the library. A recovered archive alone cannot pass
[working replacement #35](https://github.com/baldbandit01/oikela/issues/35).

For scale planning, 400 GB at a sustained 1 Gbit/s takes at least 53 minutes
for one full transfer. An archive and extracted tree of similar size would
occupy about 800 GB together before other overhead. These are illustrative
decimal estimates, not measured throughput, a universal minimum or a prediction
of incremental traffic. Measure bytes actually transferred, file count,
change rate, outage, peak space and time to useful access.

Follow the [storage decision](adr-storage-protection.md) and the
[Six-Month Test](adr-six-month-test.md). Trust, key custody, namespace,
credential lifecycle, storage mechanisms and new provider support retain their
existing decision paths. No implementation, physical operation or additional
dependency for #70 follows from this record.
