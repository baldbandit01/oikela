# A curated application catalog and versioned lifecycle contract

**Proposed · Class C · December 21, 2026 · [Owner decision #199](https://github.com/baldbandit01/oikela/issues/199)**

## Decision requested

Make [#42](https://github.com/baldbandit01/oikela/issues/42) foundational for application integrations. Separate the household capability (Photos), the provider (Immich) and the integration that manages it. Present a curated first-party catalog. Each entry supplies a machine-readable manifest and implements a narrow versioned lifecycle API. Keep core-only setup complete and useful.

[Discovery §§8 and 18](../../brand/reference/Product-discovery-draft-original.md#18-integration-and-provider-contract) established the intent. The [Photos review](../engineering/photos-lifecycle.md) describes one implementation. Hard-coded provider fields spread changes into setup, identity, the portal and recovery. An exhaustive universal schema would freeze untested guesses. Define a small contract now and test a contrasting case before stabilizing it.

## Manifest responsibilities

| Area | What an integration declares |
|---|---|
| Catalog | Stable ID, capability, category, name, description, upstream project, documentation, license, maintainer, support scope and limitations. |
| Compatibility | Separate application, integration and API versions, supported platforms, architecture, dependencies, artifact provenance and compatibility ranges. |
| Installation | Deployment type such as Compose, container or VM, verified installation definition, prerequisites, CPU and memory, health and readiness probes. |
| Data | Per-volume purpose, minimum space, growth, performance, persistence and access semantics. Distinguish originals, databases, caches and regenerable files. Declare database engine, versions, extensions, provisioning responsibility and migration constraints. |
| Access | Sign-in, groups, privileges, network exposure, DNS and TLS needs, secret references, operator visibility, key custody, branding and navigation. |
| Protection and exit | Supported capture and restore methods, consistency needs, exclusions, verification, version compatibility, upgrade and rollback limits, export, detach, ownership and possible losses. |

Oikela maps needs to approved resources. An integration can request low-latency database storage and expandable media capacity. It cannot assume host paths or grant itself privileges. Present cost, required space, trust, availability and recovery limits in ordinary language before approval.

## Lifecycle API

Support discovery, validation, planning, install, configuration, health, protection preparation and cleanup, restore and verification, upgrade, rollback, export, detach and removal. Declare supported operations and reject unavailable guarantees before changes. Use scoped authorization, stable operation IDs, progress, actionable failures, safe retries, interruption reconciliation and observed outcomes. Keep secrets outside manifests. Separate removal from data deletion.

Core enforces policy, placement, identity boundaries, operation state, protection and catalog trust. Integrations translate operations into provider behavior. Validate provenance, permissions and compatibility before activation. Manifest data cannot authorize arbitrary host commands. Keep [trust disclosures](adr-integration-trust.md) and [contract compatibility](adr-versioned-contracts.md) binding.

## Test and limits

Using the same core binary, add a qualified Immich integration and a contrasting synthetic application with no database. Demonstrate discovery, installation, sign-in where applicable, interrupted retry, health, backup, clean restore, export and removal with data retained. Compare core build identities. Reject incompatible versions, missing permissions and unsupported placement without changing the home. Failure of an optional app must preserve core readiness. A new integration using supported capabilities must require no core modification or rebuild.

If accepted, refine F-APPS and [integration independence](adr-integration-independence.md). Keep #132 focused on independent personal export. No approved decision is revoked. Exact wire format, execution isolation, permanent schema and distribution mechanism remain open. No public marketplace, unreviewed third-party code, stable SDK, second production application or changes to #70 are required. Native-operation selection is a separate decision in #198.
