# ADR — Personal resources, sharing and copies

**ID** personal-resource-lifecycle · **Accepted** 2026-12-18 · **Class C**
Direct project owner approval of the eight architecture decisions.
Applies to F-APPS, F-PEOPLE, R-EXIT-001 in the [requirements register](../requirements.md)
and [product specification, Appendix I](../product-specification.md#appendix-i--individual-ownership-and-contracts).

## Context and alternatives

Removing an app or membership can have irreversible consequences if ownership, location and access are collapsed into one record.

## Decision

Preserve the distinction between the owner, resource, app, placement, custodian, access grants, protection and recovery authority. Separate app removal, departure, revocation, giving a copy, ownership transfer and deletion. Revocation ends future authorized service access. A recipient's independent copy can survive.

## Consequences and scope

An application may keep the resource records. Its integration must describe how it maps, preserves or loses these meanings. Explain irreversible effects before action. Do not promise recall of downloads or screenshots. No central per-file catalog is required.

## Validation

Share one synthetic original and give a separate copy. Revoke access, confirm denial through the service and verify the original and copy survive. Check removal separately from deletion. See [#38](https://github.com/baldbandit01/oikela/issues/38), [#42](https://github.com/baldbandit01/oikela/issues/42), [#45](https://github.com/baldbandit01/oikela/issues/45), [#131](https://github.com/baldbandit01/oikela/issues/131).

This refines existing decisions and supersedes none. Evidence remains open.
The examples add no step to [minimum qualification](../household-ownership-qualification.md).
