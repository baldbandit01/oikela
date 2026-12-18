# ADR — Individual ownership across households

**ID** individual-sovereignty · **Accepted** 2026-12-18 · **Class C**
Direct project owner approval of the eight architecture decisions.
Applies to F-PEOPLE, R-EXIT-001, R-PORTABILITY-001 in the [requirements register](../requirements.md)
and [product specification, Appendix I](../product-specification.md#appendix-i--individual-ownership-and-contracts).

## Context and alternatives

A household can manage a shared installation while a member owns the originals it holds. Treating household control as ownership leaves a departing person dependent on the former operator.

## Decision

People retain ownership of their personal resources across changes of household. Model each membership as a separate relationship. A person can have multiple concurrent memberships. A household determines participation and use of its resources. Removal alone cannot transfer or destroy a person's content.

## Consequences and scope

A single household remains sufficient for the current profile. Decide quotas, retention and joint resources separately. Make recovery dependencies visible before a person entrusts the only copy to someone else. An independence claim requires a usable path already under the person's control.

## Validation

Remove a contributor from one of two homes without a final export. Check the original and the other membership without the former operator. See [#38](https://github.com/baldbandit01/oikela/issues/38), [#45](https://github.com/baldbandit01/oikela/issues/45), [#131](https://github.com/baldbandit01/oikela/issues/131).

This refines existing decisions and supersedes none. Evidence remains open.
The examples add no step to [minimum qualification](../household-ownership-qualification.md).
