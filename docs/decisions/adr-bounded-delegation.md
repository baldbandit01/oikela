# ADR — Bounded delegation of engineering outcomes

**Status** Accepted direction, with in-turn A/B selection active under the
[owner's standing amendment](https://github.com/baldbandit01/oikela/issues/67#issuecomment-7900613236)
of 2026-12-20. Direct Class C decision by Josh Chapman, 2026-12-12
(Mountain time), following the advisory pilots on #90 and #91. Scope is Oikela
only. Unattended dispatch, automatic Ready, new credentials and Class D
activation remain unapproved.

## Context and decision

The current [owner workflow](../engineering/operating-guide.md#owner-workflow)
requires a human Ready transition. A shared login cannot establish who acted.
Reviewing each reversible ticket would also make one person essential to
routine delivery. An unrestricted agent queue would lose the owner's control
over purpose, cost and consequential decisions.

Within an existing authorized engineering turn, qualified delegates may now
prioritize, refine, advance and execute eligible A/B work within approved
objectives and the owner's standing assignment. No per-ticket founder relay is
required. Starting a new unattended worker or changing live Ready controls
still requires separate qualification and activation under #58/#67. Josh
retains Class C choices and approval of new Class D grants. Reuse decisions
only within their recorded limits. Escalate the uncovered part while
independent authorized work continues.

## Required controls before use

1. Authenticate the owner independently of engineering. Record a revocable,
   versioned mandate with repository identity, outcome, eligible work and
   exclusions, boundaries on paths and effects, acceptance rules, qualified
   principals and alternates, start, expiry, concurrency and resource limits.
   Missing limits confer no authority. Nobody issues or enlarges their own grant.
2. A qualified planner may derive a work record within those bounds.
   Bind the issue, criteria, classification, dependencies, affected components,
   base revision and decision evidence to a fingerprint. Check accepted
   prerequisites, earlier claims, active changes, review capacity and remaining
   budget. Reuse unchanged evidence. Request specialists only for a new risk.
   A planner's absence must not block an already authorized record.
3. Under the future delegated route, record the mandate and work record together
   before reflecting readiness. Ready is a signal, never a bearer credential.
   Do not repurpose labels, infer a grant from a login or fabricate a human event.
   Keep human authorization available as a distinct route.
4. Apply the [dispatch protocol](../engineering/dispatch.md#proposed-live-protocol)
   for measurement, atomic claims, overlap, cancellation and reconciliation.
   Recheck scope, identity, expiry, limits and revocation before each effect.
   Reject stale or ambiguous records. Reassess changes against the mandate.
   Changed scope outside it requires renewed authority. On withdrawal prevent
   new effects and retain locks until the previous execution is reconciled.
5. Preserve [contribution rules](../../CONTRIBUTING.md), independent review,
   attribution, exact-revision checks and separate release and acceptance gates.
   Neither selecting nor completing work is self-certification. Report measured
   consumption where available and leave unavailable cost unknown.

## Validation and supersession

The [shadow tests](../../tests/test_delegation_evidence.py) exercise both a
standing in-turn A/B candidate and the older per-ticket fixture with synthetic
facts only. They cannot authenticate a real mandate, authorize a task, retain
an execution claim or cancel a Cloud worker. Before unattended activation,
#69 must retain real authorization and execution evidence, #58 must demonstrate
distinct principals, bounded execution, concurrency, interruption and recovery,
and #67 must record separate owner activation after review. Update the live
protocol, event schema and enforcement together before enabling either adapter.
No existing gate is superseded by this decision alone.

Proposed first drill: one reversible #57 historical annotation in
`design-handoff/stitch/SCREENS.md`, with a link to current status. Preserve
original dates and approved scope. Exclude `docs/status.md` while #89 edits it.
Recheck the base and all open changes, verify links and unchanged claims,
exercise withdrawal, then independently review the result. Keep #57 open for
remaining criteria. #90 is the next proposed technical exercise. Separate
#91 if it overlaps the same protection state. No product requirements change.
