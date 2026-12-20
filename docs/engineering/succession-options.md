# Who can take over if the administrator is unavailable?

**Proposal for [#62](https://github.com/baldbandit01/oikela/issues/62).**
No policy or implementation approval. Start with one optional, named
successor who practices independent recovery. This works in a two-person
household. Choose it only if the owner accepts that the successor could take
over early. If that is unacceptable, leave succession off and explain the
risk of permanent lockout. Never infer consent from inactivity.

The accepted decisions already require [individual accounts](../decisions/adr-administrator-access-and-recovery.md),
[separate grants](../decisions/adr-separate-authority.md),
[stable identities](../decisions/adr-identity-independence.md) and
[current authorization](../decisions/adr-recovery-authority.md).

## What changes the risk?

Assume the original administrator is unavailable, the designation is current
and all needed household records survived. N is the named successor.
A, B and C are separate trusted approvers. E holds an independent escrow
approval. Each letter represents full control of that party's required factors.
All three options require N to act under their own identity.

| Option | Smallest coalitions able to take over early | Smallest losses that prevent transfer |
| --- | --- | --- |
| Named successor | N alone | N |
| N plus two of three approvers | N with AB, AC or BC | N alone or any two approvers |
| N plus escrow approval | N with E | Either N or E |

The [synthetic comparison](../../tests/test_succession_comparison.py)
enumerates every subset of five parties for takeover and loss. It assumes
independent parties. A tablet holding the only factors for A and B can
remove both approvals at once. Someone controlling that tablet and N can
also meet the quorum. Escrow creates another veto and requires a credible
replacement path if its custodian disappears. Do not require a vendor.

These are logical conditions. They measure neither probability nor actual
factor independence. They exclude stolen host access, forged evidence and
protocol failures. A host operator may be able to read plaintext databases,
backups and keys. Disclose that exposure before anyone entrusts data.

## Proposed household controls

- **Owner** manages administrators and succession for the household. An
  **administrator** maintains services and invites ordinary members.
  **Members** receive only the groups and resources explicitly shared with
  them. An invitation does not make someone an administrator. No role takes
  ownership of a person's originals.
- Use a short-lived, single-use invitation bound to the intended household
  and scope. Let the recipient inspect the offer. Verify the person through
  a separate trusted interaction before enabling access. Require proof of
  both accounts when linking a login. Reject replay, withdrawal, expiration
  and a matching email address alone.
- Require fresh multifactor verification for changing administrators,
  factors, succession and transfer. Enroll an independent offline method
  and rehearse it with the sign-in service unavailable. If a factor is
  lost, use the pre-enrolled alternative, retire the lost method and review
  recent activity. Without sufficient proof, keep the change pending.
  Support cannot override this.
- Refuse removal or demotion of the last independently recoverable
  administrator. Serialize concurrent changes and recheck at commit.
  A pending invitation or untested successor cannot fill the vacancy.
  For suspected compromise, suspend the suspect sessions immediately,
  restrict affected actions and use independent verified recovery.
- Offer personal recovery separately. Default to no delegate. Explain
  which assistance permits no reading and when full recovery exposes
  content. Allow refusal and withdrawal. A person cannot delegate someone
  else's rights. Copies already received cannot be recalled.

## Proposed transfer and failure checks

1. The owner and nominee verify each other. The nominee accepts a
   household-specific designation, enrolls independent factors and passes
   a practice recovery. Record no new active administrator until transfer.
2. On a transfer request, notify existing administrators and the nominee
   through independently established channels. Show the rights changing.
   Notifications cannot establish consent. If the nominee is compromised,
   withdraw the designation, invalidate pending requests and review prior
   activity. A completed takeover requires independent recovery and review.
3. Recheck the designation, proofs and withdrawal history immediately before
   committing. Record the change and its unique request together. After an
   interruption inspect the committed result before retrying. Retire old
   administrative authority, invalidate affected sessions and verify the
   successor can sign in locally. Report incomplete app revocations.
   Other memberships and personal ownership survive.
4. Record actor, subject, household, method, prior and resulting scope,
   time and outcome for requests, denials, cancellation and completion.
   Exclude secrets and private content. Keep a reviewable record outside
   the failed controller. An old backup alone cannot prove designation.
   Missing or contradictory history restricts affected grants pending
   verified review. Preserve independently verified readers and recovery.

Before implementation the owner must decide the role mapping, invitation
proof, factors, last-admin safeguard, who qualifies, early takeover risk
and transfer procedure. Coordinate durable evidence and revocation with
[#63](https://github.com/baldbandit01/oikela/issues/63). The simulation
checks only the comparison table, correlated losses and changed availability
between request and commit. Runtime interruption, attribution, access denial,
withdrawal and recovery still require separate qualification under #37–39
and #131. This proposal adds no prerequisite to #70.
