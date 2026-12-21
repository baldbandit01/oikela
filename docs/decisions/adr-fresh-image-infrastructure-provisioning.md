# ADR — Fresh-Image Infrastructure Provisioning

**Status:** Accepted

## Decision

Oikela provisions virtual machines and LXC containers from fresh, supported upstream operating system images rather than cloning preconfigured, persistent infrastructure templates.

## Application to managed family hosting

Under [the December 21 decision](adr-managed-family-hosting.md), apply the same provenance, first-boot and retry requirements to the chosen Incus workload path. One qualified path suffices for the initial profile. Appliance packaging does not permit preconfigured household clones.

## Rationale

- Avoid dependence on outdated, locally maintained templates.
- Reduce configuration drift.
- Ensure new workloads originate from supported upstream distributions.
- Maintain reproducible, automated provisioning.
- Avoid requiring administrators to manually prepare and maintain templates.
- Establish consistent provisioning behavior across supported infrastructure providers.

## Implementation requirements

- Resolve appropriate upstream images for the requested operating system, release, and architecture.
- Validate image integrity and authenticity using available upstream verification mechanisms.
- Record the exact image version and checksum used for each provisioning operation.
- Apply required configuration through automated provisioning.
- Validate first-boot readiness and required security configuration.
- Support repeatable provisioning and failure recovery.
- Distinguish upstream LXC distribution archives from locally maintained, preconfigured workload templates.

Resolve a supported upstream release and architecture to an exact dated
artifact. Verify publisher authenticity and artifact integrity, preserve
provenance, and bind the reviewed plan, execution and retries to that artifact
and checksum. A different selection requires a fresh review.

Verified upstream artifact caching is permissible when freshness and integrity
are checked. Managed production selections come from compatibility-tested
promotions, with recovery evidence. Evaluate newly published candidates before
promotion. Publisher trust mechanics, selection policy and promotion tooling
remain open where the [decision register](README.md) identifies them.

## Architectural constraint

Do not introduce persistent, preconfigured VM templates, golden images, or clone-based workload provisioning as an implementation shortcut.

Changes to this decision require explicit architectural approval.