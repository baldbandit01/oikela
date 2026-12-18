# ADR — Identity independent of sign-in and placement

**ID** identity-independence · **Accepted** 2026-12-18 · **Class C**
Direct project owner approval of the eight architecture decisions.
Applies to F-PEOPLE, F-ADMIN, R-PORTABILITY-001 in the [requirements register](../requirements.md)
and [product specification, Appendix I](../product-specification.md#appendix-i--individual-ownership-and-contracts).

## Context and alternatives

An issuer, account name, email address or application subject can change or disappear. Using any of these alone as a permanent owner identifier makes a move or account replacement dangerous.

## Decision

Refer to a person separately from verified sign-in bindings, memberships and provider accounts. Preserve ownership when a binding changes. Verify control when linking identities. Matching an email address is insufficient.

## Consequences and scope

Keep the existing bootstrap owner check scoped to its configured issuer and client. A local opaque reference can suffice. No universal registry, global identifier or federation protocol is selected. Preserve the [administrator recovery decision](adr-administrator-access-and-recovery.md).

## Validation

Replace a binding through an authorized path. Confirm the same resources remain accessible, the retired binding fails and a matching address alone acquires nothing. See [#37](https://github.com/baldbandit01/oikela/issues/37), [#38](https://github.com/baldbandit01/oikela/issues/38), [#62](https://github.com/baldbandit01/oikela/issues/62).

This refines existing decisions and supersedes none. Evidence remains open.
The examples add no step to [minimum qualification](../household-ownership-qualification.md).
