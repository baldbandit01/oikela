# Product strategy and capability portfolio

The first provider is Proxmox and the first reference profile uses one public
IP. Photos and Photo Import are the first household capabilities. The consumer
experience should be developed vertically and validated through actual journeys.
See the [constitution](product-constitution.md) and [architecture](architecture.md).

## Who sets the default

Design for people who want ownership without an administration job. Observe
both an owner unfamiliar with systems administration and a capable owner
who declines routine upkeep. Self-hosters can teach us about topology and
advanced control. Their workarounds cannot establish ordinary usability.

A household can rent resources or delegate operations without giving an
operator control over its departure. The product must succeed even if
Oikela never runs a hosted service. See [household independence](decisions/adr-household-independence.md),
the [Lake Test](decisions/adr-lake-test.md) and the [Six-Month Test](six-month-test.md).

## Household outcomes

- Establish a controller, understand the available environment and provision only the resources needed. Make review, cancellation and recovery understandable without infrastructure expertise.
- Let a household finish core setup with no optional apps. Offer Photos afterward. Keep migration of an existing library separate from installation. Preserve originals, metadata, review decisions and retry options when evaluating Immich-Bridge.
- Make protection routine. Verify restoration independently and keep recovery possible when ordinary identity or remote services are unavailable.
- Support individual access at home and away. Preserve household authorization and revocation. Test private access separately from invitations, shared access and native device behavior.
- Support updates, configuration changes, succession, portability and exit. Assess additional providers and capabilities such as Files against those commitments.

The product owner confirms strategic changes. A reference provider or experimental result does not create a support commitment. See [current evidence](status.md) for the tested scope of optional Photos and private access, [roadmap](roadmap.md) for dependencies, and the [requirements register](requirements.md) for acceptance criteria.
