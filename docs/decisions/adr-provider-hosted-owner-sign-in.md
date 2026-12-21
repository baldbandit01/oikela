# ADR — Provider-hosted owner sign-in from first activation

**ID** ADR-provider-hosted-owner-sign-in

**Status** Accepted by the owner, December 20, 2026 · [Class C record](https://github.com/baldbandit01/oikela/pull/135#issuecomment-7902489535)

**Scope** F-SETUP-ACCESS, F-ADMIN, F-PEOPLE, N-SEC, R-SECRETS-001, R-DOMAIN-001

## Context and alternatives

A setup device could reach the controller while failing to resolve or trust the
household identity provider. A redirect alone leaves that failure unresolved.
The [draft experiment](https://github.com/baldbandit01/oikela/pull/135)
moved password handling into the controller. Limiting that approach to the
first visit still gives a second component custody of the everyday password
and leaves the next device dependent on solving provider access.

## Decision and rationale

Use Option C from the first owner credential. Establish trusted private browser
access to the intended household and its identity provider before credential
creation. Household-hosted ZITADEL serves the fully Oikela-branded enrollment
and sign-in pages and enforces authentication policy. The owner submits any
everyday password directly to the provider. Neither installer nor controller
may collect, proxy, store or replay it, even once. Keep the provider login
service credential out of the controller's owner sign-in flow.

Return to the saved operation and verify the intended owner's identity and
authority. Sign-in alone never consents to a Photos installation. This keeps
one experience across setup and later visits without adding a password
handler. Preserve separate [local recovery](adr-administrator-access-and-recovery.md)
during provider outages and [independent identity](adr-identity-independence.md)
when a sign-in binding changes.

## Consequences and supersession

This resolves the password-handling part of Q3 and rules out the proposed
controller flow in #135. It preserves the five stages, optional Photos, existing
backup gates and provider replaceability. Bootstrap authority (#59), namespace
and service selection (#60) remain open. Require neither a purchased domain
nor a mandatory hosted service. No live operation or qualification is implied.

If trust fails, explain the next action and preserve progress. For an installer
exception, bring a reproducible blocker, versions, alternatives tried, impact,
minimum scope, risk and retirement test to the owner. A new Class C decision
is required before implementation. There is no automatic fallback.

## Validation

Track the [engineering assignment](https://github.com/baldbandit01/oikela/issues/175).
Check branding and native enrollment on the pinned provider version. Verify
credential destinations without recording secrets. Interrupt before and after
first activation, lose the original device and resume once on a clean phone.
Prove return after restart, separate recovery during an outage, and explicit
Photos consent after reauthentication. Record synthetic checks separately
from observed household results. The [continuous journey](https://github.com/baldbandit01/oikela/issues/70)
remains open.
