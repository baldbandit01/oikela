# ADR — Minimum household ownership before household-scale Photo Import

**ID:** minimum-household-ownership

**Status:** Accepted sequencing; demonstration open.

**Approval:** Josh Chapman, direct Class C approval and reconciliation assignment,
2026-12-12, confirming the decision conveyed in Sebastian's Alex / Oikela #71
handoff. The assignment covers documentation, roadmap, dependencies, backlog,
PR validation and eligible integration. It excludes live infrastructure
operations, migration and automated dispatch activation.

## Context and alternatives

The prior roadmap placed M5 Photo Import before full M6 household use and M7
ownership lifecycle. The owner selected an earlier minimum ownership journey:
"Let's get the minimum household ownership qualification established before we
start trying to migrate everyone's digital life into this thing."

Retaining the prior order would let a household entrust a library before proving
it can recover or leave. Moving all of M6/M7 ahead of M5 would unnecessarily
couple importer development to the complete later milestones. A narrow earlier
demonstration addresses the immediate risk while preserving those obligations.

## Decision and rationale

Before qualifying household-scale Photo Import or entrusting a real collection
to Oikela, demonstrate minimum ownership in one continuous household journey.
An administrator must independently manage the home, grant and revoke another
person's access, restore a working household with the revocation intact,
retrieve and independently open an exported original, then create and verify a
fresh backup. Discovering that a household cannot recover or leave becomes more
costly after migration. Isolated importer experiments with disposable synthetic
data may continue under existing authority. All other M4–M7 requirements remain
in force.

Preserve protected zero-app onboarding and install Photos afterward under the
[onboarding decision](adr-onboarding-refinement.md). M4 and the external
importer's matching qualified app, runner and processor revisions remain M5
prerequisites. This decision selects no provider, identity model, storage
design, revocation mechanism or new operating permission.

## December 16, 2026 qualification refinement

Josh Chapman approved installation first for #70. Begin with the distributed,
verified Linux AMD64 kit on a clean, preinstalled Proxmox provider. Give the
first live run to protected zero-app setup and prove the owner can return from a
clean device with normal HTTPS trust after closing the installer, including after
a restart and the next day. Then use Photos and one synthetic original to prove
sharing and revocation. Restore onto a second clean provider while the source is
offline and intact. Verify working ownership, revocation, independent original
export and a fresh backup on the replacement.

The lab uses a management workstation and two independent nested Proxmox hosts
on an isolated development network. Reserve the second host for replacement.
This setup lets the rehearsal expose installation friction and exercise recovery
without altering the source or physical host. Preparing the nested provider hosts
from a lab template is test setup. Oikela-created guests still follow the
[fresh upstream image decision](adr-fresh-image-infrastructure-provisioning.md).
Store and verify encrypted recovery off the primary physical pool under the
[storage decision](adr-storage-protection.md). Keep recovery material independently
accessible. Record lab preparation and report evidence only for the exercised
profile. Physical installation, physical host loss and intended household
participant acceptance require their own evidence.

The [qualification protocol](../household-ownership-qualification.md) defines
the run and evidence. The approval refines qualification order and test
conditions. Existing acceptance criteria, dependency gates and operational
authorization limits apply.

## Requirements, consequences and supersession

This sequences evidence for F-SETUP-CORE, F-SETUP-APPS, F-PEOPLE, F-IMPORT,
R-BACKUP-002, R-CONFIGREC-001 and R-EXIT-001 without reducing their scope.
It supersedes only the implication that household-scale M5 qualification can
precede this minimum ownership demonstration. Full M6/M7, physical host loss,
accessibility, intended-participant acceptance, succession, complete exit,
capacity/protection work and [The Lake Test #88](https://github.com/baldbandit01/oikela/issues/88)
remain separate obligations. Historical evidence and decisions remain valid
within their original scopes.

## Validation and tracking

[Decision #71](https://github.com/baldbandit01/oikela/issues/71) can finish when
its comparison, decision record and reconciliation criteria are verified.
The actual demonstration remains open in the existing
[qualification #70](https://github.com/baldbandit01/oikela/issues/70), retaining
its zero-app, clean-device and next-day criteria and reusing the relevant
replacement #35, member #38, Photos #43 and export #45 work. Use the
[qualification protocol](../household-ownership-qualification.md).

[#44](https://github.com/baldbandit01/oikela/issues/44) retains #43 (including
#38) and adds #70 for household-scale qualification. The qualification uses
synthetic content, not the importer itself or completion of all of #45/M6/M7;
it therefore does not depend on #44. Parser, metadata, duplicate, cancellation
and resume experiments remain independent, with read-only sources.

The handoff's proposed older-backup failure rehearsal is a safety review case,
not owner selection of an authorization mechanism. Keep uncertain access
restricted; route consequential authorization-history and restore policy to
[#62](https://github.com/baldbandit01/oikela/issues/62) and
[#63](https://github.com/baldbandit01/oikela/issues/63). A missing or failed
required observation leaves #70 open. A passed demonstration alone never
authorizes live migration.
