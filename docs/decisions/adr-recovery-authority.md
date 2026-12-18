# ADR — Recovery with current authorization

**ID** recovery-authority · **Accepted** 2026-12-18 · **Class C**
Direct project owner approval of the eight architecture decisions.
Applies to R-BACKUP-001, R-BACKUP-002, R-CONFIGREC-001, F-PEOPLE, N-SEC in the [requirements register](../requirements.md)
and [product specification, Appendix I](../product-specification.md#appendix-i--individual-ownership-and-contracts).

## Context and alternatives

Restoring a faithful old backup may also restore obsolete permissions. Storage outside a physical pool can still depend entirely on its administrator.

## Decision

Distinguish infrastructure, configuration, application, personal content, identity and authorization recovery. Never silently reinstate revoked authority. When current grants cannot be established, keep affected access restricted pending verified review. Preserve independent authorized recovery and unrelated verified access.

## Consequences and scope

Retain [off-pool protection](adr-storage-protection.md). Evaluate who can withhold copies, keys or access separately. The history mechanism, custody, compatibility and credential lifetimes remain open under [#62](https://github.com/baldbandit01/oikela/issues/62) and [#63](https://github.com/baldbandit01/oikela/issues/63).

## Validation

Use the required post-revocation backup in [#70](../household-ownership-qualification.md). Separately test an older point with and without later authorization history, including a positive reader and denied old sessions, sign-in and links. See [#35](https://github.com/baldbandit01/oikela/issues/35) and [#131](https://github.com/baldbandit01/oikela/issues/131).

This refines existing decisions and supersedes none. Evidence remains open.
The examples add no step to [minimum qualification](../household-ownership-qualification.md).
