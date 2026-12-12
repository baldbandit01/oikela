# Oikela product brief

Oikela helps ordinary people own and control their digital lives with the convenience of mainstream consumer ecosystems. It brings independent open-source applications together across setup, everyday use, protection, maintenance, recovery, migration and exit. Capabilities such as Photos can outlive the application or infrastructure that provides them.

## Who it serves

| Audience | What they need |
|---|---|
| Household member | Get to photos, files and other everyday services with familiar language, predictable access and little maintenance. This is the primary design test. |
| Household organizer | Invite people and understand who can access what. Delegation and the final permissions model are planned. |
| Installer or administrator | Set up and inspect the system, review consequential changes, manage access and protection, and recover from failures. A technically capable administrator can inspect details and keep legitimate customizations. |
| Authorized successor | Take over and recover the environment without sharing the previous administrator's personal password. The succession mechanism is open. |

## Product philosophy

- **It just works.** Safe routine maintenance is the platform's responsibility. Ask for attention when someone can act.
- **It is protected.** Built-in secrets and tested updates matter. Managed production needs a stable domain, managed DNS and at least one valid backup destination. Recovery requires demonstrated restore. Explain limits and residual risk.
- **It is yours.** Preserve source data, respect owner-managed changes and make inspection, export, migration, detachment and exit possible. Keep safe ownership capabilities available without a paid tier.
- **Independent apps work together.** The managed lifecycle is the product. Keep underlying applications and providers replaceable where feasible.
- **Convenience and control coexist.** Everyday use should require little administrator attention. Separate daily household access from privileged administration, keep recovery independent and speak honestly about readiness.

## Current development capabilities

This is a summary of the Oikela implementation status available on December 7, 2026. The evidence is scoped to development, fixtures or specific rehearsals.

| Area | Demonstrated scope |
|---|---|
| Foundation | Offline inventory, planning and preflight. Guided enrollment on the first infrastructure provider has demonstrated controller creation, identity verification and browser handoff on a prepared site. Interrupted and unconfigured-site qualification remains open. |
| Administrator access and site setup | Trials exercised browser claim, independent local recovery sign-in, sign-out and reviewed scoped site identities. Isolated evidence covers linked administrator sign-in and denial of household-only identity. Broader administrator lifecycle qualification remains open. |
| Fresh workloads | A prepared-site run demonstrated a scoped VM plan, fresh VM staging, creation and verified access. Earlier rehearsals cover VM and container paths in narrower scopes. Full workload lifecycle, repeatability and cleanup/revocation qualification remain open. |
| Resident management | Local experiments demonstrated durable ownership, managed drift review and independent reconstruction of managed configuration. An isolated updater rehearsal exercised review, restart, rollback and recovery sign-in. Operator UI evidence includes an experimental synthetic preview. |
| Photos and import | Separate upstream/integration development has exercised a guided photo import workflow and isolated workers. Oikela's end-to-end managed Photos and integrated import are roadmap work. |

Production readiness and nontechnical household operation remain unqualified.

## Roadmap capabilities

| Gate | Intended outcome |
|---|---|
| M1–M2 | Qualify trusted controller handoff, prepared and unconfigured site journeys, and fresh VM and unprivileged container lifecycle with verified access, denial, retry, cleanup and revocation. M2 is the active qualification milestone. |
| M3a–M3b | Mature durable resident management, administrator identity and recovery, and an integrated operator experience with guided plans, real progress and recovery. |
| M4 Managed Photos | Deploy and protect Photos, verify local and remote phone uploads, access boundaries, clean restore and export/detach. M4 is on hold pending prioritization after M3. |
| M5 Photo Import | Guided, resumable imports with source kept intact, reviewed duplicate handling, album and metadata verification, and an outcome report. |
| M6 Household use | Invitations, groups, device onboarding and proven service access away from home. |
| M7 Ownership lifecycle | Verified protection and recovery, managed upgrade and rollback, drift decisions, portable export and authorized successor recovery. |

Files, calendars, notes, recipes, media, broader provider support and hosted offerings are future candidates or vision. Delivery dates, hosted pricing and broad profile support remain open.

## Source authority

Oikela's product constitution and requirements register govern commitments. The roadmap supplies dependency gates. The implementation status supplies scoped evidence. The architecture and accepted decision register govern trust boundaries, resident state, scoped provider access and independent administrator recovery.
