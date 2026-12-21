# ADR — Versioned contracts for independent implementation

**ID** versioned-contracts · **Accepted** 2026-12-18 · **Class C**
Direct project owner approval of the eight architecture decisions.
Applies to F-APPS, F-MANAGE, R-CONFIGREC-001, R-UPGRADE-001, R-EXIT-001 in the [requirements register](../requirements.md)
and [product specification, Appendix I](../product-specification.md#appendix-i--individual-ownership-and-contracts).

## Context and alternatives

Publishing internal structs as an API would tie implementers to the controller. Waiting for an ecosystem-wide standard would delay the consumer journey without evidence that the design works.

## Decision

For persistent formats intended for external reliance and public integration boundaries, define a version, meanings, required and optional capabilities, compatibility and migration, safe failures, representative examples, verification evidence and possible losses. Distinguish configuration recovery from personal export and portable contracts from private implementation state.

## Consequences and scope

Track application and contract versions separately. Preserve [resident state and independent export](adr-resident-state-and-recovery.md) and [existing component terms](../licensing.md). Internal code may evolve. No protocol, schema, SDK, separate repository or release is approved by this decision.

## Validation

Start with the Photos lifecycle under [#42](https://github.com/baldbandit01/oikela/issues/42). Test a synthetic portable example and unsupported versions with an independent reader under [#132](https://github.com/baldbandit01/oikela/issues/132). Record revisions, omissions and evidence before recommending stability. Keep product qualification under [#65](https://github.com/baldbandit01/oikela/issues/65) separate.

This refines existing decisions and supersedes none. Evidence remains open.
The examples add no step to [minimum qualification](../household-ownership-qualification.md).

## Experiment decision · December 19, 2026

The owner approved [one photograph, P1–P3](../one-photograph-experiment.md)
under #132 (Class C). An independent offline implementation must understand
the transfer without relying on the source service. A caption edit on the
return trip distinguishes interpretation from replay. A conflicting destination
must demonstrate safe refusal. Peergos supplies one experimental implementation.
Keep #70 independent. Evidence is pending and no provider or format is adopted.
