# Storage and protection across failure domains · #61

**Accepted outcomes.** The owner approved the storage and protection
recommendation, explicitly including the same-pool exclusion, in the
December 13, 2026 Mountain time storage decision review. This records
[#61](https://github.com/baldbandit01/oikela/issues/61) for R-BACKUP-001,
R-BACKUP-002, R-CONFIGREC-001, F-SETUP-PROTECT and N-ISOLATE.
It supersedes any interpretation that a copy on the primary pool alone
meets minimum protection. Earlier onboarding, owner-stop, succession,
portability and [ownership qualification](adr-minimum-household-ownership.md)
requirements continue to apply.

## Why placement alone cannot decide protection

Separate guests help contain process failures and cost more memory. A full
shared pool can still stop both guests. A shared guest costs less but needs
enforced storage and workload limits. A separate storage server can let the
household replace compute without moving its library. It introduces network,
permission and reconnect failures. A cloud backend adds cost, connectivity,
custody and exit questions. None of these choices alone establishes which
failures a copy survives.

Plan compute, primary storage and recovery destinations separately. Preserve
local, additional-server, NAS and cloud capacity options subject to the
application's storage semantics and qualification. A single host remains
possible. Neither a specific topology nor a household's library size defines
a minimum. Permit growth and movement without rebuilding the household.
Require explicit ownership and approval before destructive storage changes.

## Household outcomes within qualified conditions

- Establish at least one separately addressable, encrypted backup off the
  primary physical pool. Verify recovery and keep instructions, credentials
  and recovery material independently accessible. Recommend off-host storage.
  A verified external local disk can be an informed weaker choice. Explain
  shared host, location and administrative exposure. A snapshot, mirror or
  second directory on the same pool can help rollback but cannot qualify
  alone. Routine app and backup access must not be able to erase every point.
- Show usable, provisioned, redundant and independently protected capacity
  separately. Account for shared backing, concurrent writes, bounded staging,
  indexes, derivatives, churn, destination space, replacement and scratch.
  Treat stale or unknown backing as unknown. Warn in time to act. Restrict
  optional work before it consumes enforced core storage, CPU, memory and
  I/O reserves. Preserve data, safe reads, export and recovery where possible.
  Resume safely when space or the verified mount returns. Never redirect
  writes to an unverified replacement or underlying directory.
- When core dependencies and the destination remain healthy, optional app
  failure must preserve sign-in, administration, diagnosis and creation of a
  new recoverable core point. Preserve the last verified point on failure.
  Distinguish service availability, capture interval, verification time,
  exclusions and actual coverage. Check compatibility and later revocations
  before combining points. Uncertain access requires review.
- Routine interruption must not grow in proportion to the accumulated
  library. Demonstrate recovery within a realistic replacement budget and
  continued use after recovery. Compare consistent snapshots with bounded
  staging before selecting a mechanism.

## Evidence still needed

[#109](https://github.com/baldbandit01/oikela/pull/109) models byte costs.
A fit supplies no proof of physical independence. The current combined
capture and co-located profile do not demonstrate these outcomes. Track
backing and isolation in #32 and #33, retention and replacement in #34 and
#35, availability and fresh core recovery in #66 and #90–92, capacity,
expansion, bounded capture and replacement budgets in #93–98. Test missing,
full and changed storage, mapped ownership, competing writers, authenticated
reads, interrupted recovery and protection after restart.

[Managed family hosting](adr-managed-family-hosting.md) selects separate OpenZFS storage as the initial engineering target. Oikela creates, connects, enforces and grows the allocation from the UI. Storage transport, placement details, deletion controls, retention periods, reserve sizes, warning lead times, performance targets, format and qualified limits remain open. This decision grants no operational access.
