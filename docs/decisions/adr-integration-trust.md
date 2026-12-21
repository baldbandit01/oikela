# ADR — Disclose application and storage trust

**ID** integration-trust · **Accepted** 2026-12-18 · **Class C**
Direct project owner approval of the eight architecture decisions.
Applies to F-APPS, N-SEC, R-SECRETS-001, R-EXIT-001 in the [requirements register](../requirements.md)
and [product specification, Appendix I](../product-specification.md#appendix-i--individual-ownership-and-contracts).

## Context and alternatives

A successful encrypted backup says little about who can read the running application. A single privacy label can conceal a change in operator access.

## Decision

Each integration must describe who can see content, who controls keys, the client and operator trust required, delegate capabilities, dependencies of specific features and the consequence of losing all recovery methods. Explain material differences before use, migration or feature changes. Never silently weaken a guarantee.

## Consequences and scope

An unsupported guarantee must be reported. Stop the affected transition if it cannot preserve the promised protection. A person can explicitly choose a different supported trust model. No universal encryption mechanism or confidentiality from a host is assumed.

## Validation

Compare incompatible application and storage capabilities. Demonstrate the warning and safe refusal, verify each claimed protection and record limits, including unrecoverable loss where applicable. See [#41](https://github.com/baldbandit01/oikela/issues/41), [#42](https://github.com/baldbandit01/oikela/issues/42), [#45](https://github.com/baldbandit01/oikela/issues/45), [#132](https://github.com/baldbandit01/oikela/issues/132).

This refines existing decisions and supersedes none. Evidence remains open.
The examples add no step to [minimum qualification](../household-ownership-qualification.md).
