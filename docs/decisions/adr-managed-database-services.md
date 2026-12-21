# Centrally managed database services

**Accepted · Class C · December 21, 2026.** Direct owner decision [#201](https://github.com/baldbandit01/oikela/issues/201) for managed family hosting [#191](https://github.com/baldbandit01/oikela/issues/191). Applies to F-APPS, F-MANAGE, N-ISOLATE, R-UPGRADE-001 and R-BACKUP-002. Qualification remains open.

## Context and alternatives

An operator should be able to update Photos without also upgrading sign-in or risking another home's recovery. Leaving every bundled engine to the operator creates recurring administration. A single engine for all clients ties unrelated applications to the same extensions, restart window, resource pressure and physical restore. Centralize the work while keeping those failure boundaries explicit.

## Decision

Oikela provisions and inventories database and cache services, places their storage, manages scoped credentials, monitors health and upstream support, coordinates maintenance, verifies protection and recovery, and retires resources. Show affected homes, impact, progress and recovery choices through the browser. Routine work must require no database console or manual host changes. A central management experience does not require a new global runtime dependency.

| Boundary | Placement rule |
|---|---|
| Households | In v1 never share an engine instance across homes, including when physical compute is shared. Do not transfer other homes' grants or data on exit. |
| Identity and platform management | Isolate Identity's database from optional apps. Keep Oikela management state independent of both. Do not require a new database for management or make recovery depend on working household sign-in. |
| Application SQL | Begin dedicated, including Photos. Consider shared PostgreSQL or MariaDB only for compatible apps within one home after qualification. Require separate logical databases and restricted roles. |
| Redis and Valkey | Manage centrally. Give each application in each home its own instance. Numbered databases and key prefixes do not provide this isolation. Declare cache, queue or durable-state behavior and test restart and loss accordingly. |

Under [#199](https://github.com/baldbandit01/oikela/issues/199), the integration declares engine and version ranges, extensions, required privileges, storage semantics and performance, retention, memory limits, persistence, migration order and restore constraints. The application owns its schema migrations. Oikela coordinates and verifies supported upstream operations under [#198](https://github.com/baldbandit01/oikela/issues/198). A bundled service may satisfy this contract. Do not rewrite it solely to standardize packaging.

## When SQL sharing is acceptable

Before consolidating a pair, show measurable benefit over dedicated instances and a compatible upgrade window. Verify extension and privilege compatibility, bounded contention, denied cross-application access, and a safe response to restart, disk pressure and failed migration. Recover or detach one application without rewinding the other, transferring unrelated data or losing independent protection. Explain the remaining common outage risk. Keep the instances separate if evidence is missing or the guarantees conflict. Do not build generalized pooling as a prerequisite.

## Evidence and scope

- [#53](https://github.com/baldbandit01/oikela/issues/53) compares fresh Immich v4 and PostgreSQL 19 with migration from the pinned Photos stack. Prove failure recovery, independent sign-in, correct permissions, matched originals and renewed protection. Track upstream changes separately from compatibility approval.
- #42 and #194 verify declared placement and limits. #96 and #195 verify application-consistent recovery and preserve earlier formats. #196 checks the second home during maintenance and recovery. Exercise backup loss, replacement and departure under the [existing storage decision](adr-storage-protection.md).
- Report idle and peak resource costs per home, service interruption, temporary recovery space and manual interventions. Separate synthetic evidence from authorized infrastructure results.

This refines placement for the managed profile. It supersedes no existing protection, readiness or ownership gate. It selects no shared pair, stable schema, production version, schedule activation, migration or deployment. Existing alpha evidence remains scoped to its tested versions.
