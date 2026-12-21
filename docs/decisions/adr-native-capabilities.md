# Use supported application capabilities first

**Proposed · Class C · December 21, 2026 · [Owner decision #198](https://github.com/baldbandit01/oikela/issues/198)**

## Decision requested

For each lifecycle operation, prefer a supported upstream mechanism that meets the household's requirements. Oikela owns orchestration, understandable status, verification and recovery. The integration owns application-specific behavior. A working upstream feature should be usable without changing the upstream application or sending a household to its administration console.

## Why this matters

[Discovery §18](../../brand/reference/Product-discovery-draft-original.md#18-integration-and-provider-contract) calls for reuse. Reimplementing database formats and maintenance behavior in the controller ties each upstream update to a core release. Blindly accepting an application's success message can leave an owner with a database dump and no usable files. Evaluate each operation against the required outcome.

## Selection and exceptions

1. Identify the supported upstream API, job, utility or artifact for the pinned version. Check permissions, completion, failures, compatibility, availability and independent use.
2. Coordinate that mechanism with platform storage, identity and protection services. Use a supported platform primitive where the application supplies no suitable operation.
3. Fill only the demonstrated gap. Before replacing native behavior, record the failed requirement, reproduction, alternatives, maintenance owner, compatibility tests and conditions for retiring the exception. Revisit on relevant upgrades. Escalate changes to trust, durable formats or guarantees under existing governance.
4. If safe operation cannot be demonstrated, report the unsupported outcome and preserve the last verified state. Apply this rule to installation, identity, backup, restore, export, upgrades and health checks.

## First qualification with Photos

[Current capture](../../internal/resident/home_capture.sh) stops the Immich application server, invokes PostgreSQL tools directly and streams the library. [Archive validation](../../internal/resident/home_backup.go) expects a custom database dump. Preserve old restore paths. A compressed native SQL export cannot simply replace that file.

Evaluate [Immich's supported backup and restore](https://docs.immich.app/administration/backup-and-restore/) first. Correlate a successful, fresh export with the media, configuration, versions and recovery instructions needed for that point. Reject partial, stale or mismatched sets. Test uploads, moves, deletion and background writers during capture. If online capture cannot preserve consistency, document why and bound any necessary interruption to establishing the recovery point. Resume prior activity before bulk transfer and verification. Honor intentional owner stops.

Under #66, #91 and #96, measure usable read and write interruption separately from total job time, source reads, upload, readback and scratch space. Include a slow destination, interrupted worker and failed restart. Under #43 and #195, prove a clean off-pool restore with matching originals, access and revocations, then verify fresh protection. Keep core protection available under #92. A local snapshot or database dump alone cannot satisfy [storage and protection](adr-storage-protection.md).

## Scope and effect

Refines F-APPS, R-BACKUP-001/002 and [integration independence](adr-integration-independence.md) if accepted. Supersedes no existing recovery guarantee. No particular tool, zero-downtime claim, archive migration, verification reduction or live trial is approved. This decision can stand independently of the catalog proposal.
