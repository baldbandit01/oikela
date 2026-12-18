# ADR — Separate administration, access and delegated recovery

**ID** separate-authority · **Accepted** 2026-12-18 · **Class C**
Direct project owner approval of the eight architecture decisions.
Applies to F-PEOPLE, F-ADMIN, R-SUCCESSION-001, N-SEC in the [requirements register](../requirements.md)
and [product specification, Appendix I](../product-specification.md#appendix-i--individual-ownership-and-contracts).

## Context and alternatives

A single all-powerful household role makes it impossible to help a person regain access without also taking control of private content.

## Decision

Represent ownership, administration, custody, reading, sharing, recovery assistance, delegated recovery and succession separately. Require explicit grants for additional authority. The person can choose no delegate, scoped help or full personal recovery within their own rights. Explain whether a grant permits reading. Preserve revocation and attribution.

## Consequences and scope

Keep independent local administrator recovery. Restoring a service or succeeding an administrator grants no automatic personal access. Actual operator visibility must be disclosed. Eligibility, factors, last-admin protection, compromise handling and transfer procedure remain open in [#62](https://github.com/baldbandit01/oikela/issues/62).

## Validation

Exercise allowed and denied actions for an ordinary member, operator, successor and delegate. Revoke a grant and recheck. Verify a person cannot delegate another person's rights. See [#37](https://github.com/baldbandit01/oikela/issues/37)–[#39](https://github.com/baldbandit01/oikela/issues/39) and [#131](https://github.com/baldbandit01/oikela/issues/131).

This refines existing decisions and supersedes none. Evidence remains open.
The examples add no step to [minimum qualification](../household-ownership-qualification.md).
