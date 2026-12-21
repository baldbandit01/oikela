# ADR — The Six-Month Test

**ID** six-month-test · **Date** 2026-12-17 · **Status** Owner-directed product
outcome. The [protocol](../six-month-test.md) proposes how to measure it.
No qualification result, release deadline or authorization to run a study.

**Source** Direct owner request to document the Six-Month Test alongside the
Lake Test, distinguish two consumer experiences and preserve #70. Refines
R-NONTECH-001, F-UX and N-OPS under [specification §§4–5, 9–10, 31–32 and
Appendix H](../product-specification.md). Supersedes no existing gate.

## Decision

Make ordinary operation possible without a standing household administrator
doing technical chores. Test the same guided defaults with owners who lack
administration experience and with owners who could administer but decline.
Keep advanced control available. Measure six calendar months of ordinary use
including the work done by helpers and the consequences of automation failures.

A competent owner who quietly renews a credential after every update can make
an unusable product look reliable. An owner who receives no warnings while
backups have stopped can make an unreliable product look effortless. Measure
both effort and verified outcomes. Require independent evidence of recovery.

## Alternatives and consequences

- A successful installation and next-day return show immediate usability.
  They miss renewals, storage growth, forgotten tasks and recurring costs.
- Accelerated drills make failures reproducible early. They cannot demonstrate
  elapsed use, abandonment or the burden of living with repeated prompts.
- A managed team can hide maintenance from participants. Record that labor
  and test the self-managed path separately. No household needs to hire the
  project team to get safe defaults.

The platform needs bounded retries, recovery after interruption, independent
checks of actual service and protection, and clear prompts when a person must
decide. Avoid an operator dashboard as a daily obligation. Keep optional
technical detail and history. No mandatory analytics or periodic user check-in.

## Validation and boundaries

[Issue #129](https://github.com/baldbandit01/oikela/issues/129) tracks longitudinal
evidence. [#52](https://github.com/baldbandit01/oikela/issues/52) owns uncoached
journeys. Report each profile separately. See the [ownership boundary](adr-household-independence.md)
for recovery when a provider vanishes.

The [Lake Test](adr-lake-test.md) still covers permanent client loss at every
stage. The [minimum ownership sequence](adr-minimum-household-ownership.md)
still starts with installation on prepared infrastructure. Neither #70 nor
#44 waits on six months, new participants or a new provider.
