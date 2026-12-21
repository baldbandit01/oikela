# ADR — Replaceable infrastructure and application bindings

**ID** integration-independence · **Accepted** 2026-12-18 · **Class C**
Direct project owner approval of the eight architecture decisions.
Applies to R-PROVIDER-001, R-PORTABILITY-001, F-APPS, F-MANAGE in the [requirements register](../requirements.md)
and [product specification, Appendix I](../product-specification.md#appendix-i--individual-ownership-and-contracts).

## Context and alternatives

Making a hypervisor task, guest address or app-specific account the meaning of an operation ties recovery to the original vendor. A universal adapter designed before a second example can freeze the wrong assumptions.

## Decision

Keep intent, resource identity and observable outcomes separable from provider-specific provisioning, placement, authentication, protection, export and revocation. Isolate bindings and describe rebind behavior, unsupported mappings and failures. Extract boundaries from exercised workflows.

## Consequences and scope

Retain the modular controller, current provider and optional Photos. Provider-specific state can remain internal. No new infrastructure provider, guest agent, mandatory relay, application fork or general framework is selected.

## Validation

Check existing Photos retry and failure isolation under [#42](https://github.com/baldbandit01/oikela/issues/42). Compare a conflicting capability or replacement binding before generalizing under [#51](https://github.com/baldbandit01/oikela/issues/51) or [#132](https://github.com/baldbandit01/oikela/issues/132). [#3](https://github.com/baldbandit01/oikela/issues/3) remains research. No second provider is needed for [#70](https://github.com/baldbandit01/oikela/issues/70).

This refines existing decisions and supersedes none. Evidence remains open.
The examples add no step to [minimum qualification](../household-ownership-qualification.md).
