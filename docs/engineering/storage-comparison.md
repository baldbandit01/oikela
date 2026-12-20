# Which failures can a household recover from?

Engineering comparison for [#61](https://github.com/baldbandit01/oikela/issues/61)
and [#33](https://github.com/baldbandit01/oikela/issues/33). The
[accepted storage outcomes](../decisions/adr-storage-protection.md) apply.
This proposal leaves placement, provider, retention periods, reserves and
support claims open.

## First profile to test

Measure a separate Photos guest with its database on local storage, a
limited media volume and a backup destination on another machine with
independent disks. Keep sign-in and controller state outside the Photos
guest. Start with an existing empty destination the owner identifies.
Require separate approval before formatting, overwriting, moving existing
data or deleting a recovery point. If ownership or backing is unknown,
leave storage unchanged.

This choice tests the extra memory and recovery cost of guest isolation
against the shared workload in use today. It also removes network storage
from the first database recovery test. A second guest by itself cannot
reserve shared pool space or keep a stalled backup from blocking the next
one.

| Arrangement | Failure and quota checks | Who can reach what | Replacement work |
| --- | --- | --- | --- |
| Current shared guest, local Compose services | Fill media, logs, database and pool metadata separately. A common guest and backup lock can affect core work. | Demonstrate app and worker denial for identity secrets, other app files and backup credentials. Guest administration remains shared. | Rebuild one guest, recover compatible databases and files, verify owner access and recent revocations. |
| Separate guests, local volumes | Enforce space and I/O limits below each guest as well as inside it. Count shared physical reserves once. | Separate guest credentials. Keep repository administration outside both guests. Check the hypervisor as a shared dependency. | Budget guest memory, database writes, extraction and index rebuild. Match retained versions before reconnecting. |
| Separate media server or NAS, local databases | Test root-squashed IDs, quotas, interrupted writes and the wrong export at the same path. Refuse fallback writes. | Limit exports to the application and verify restored ownership and denied reads from a second principal. | Reconnect verified media if intact. Otherwise budget a full transfer plus reconciliation with the matching database. |
| Cloud backup with local services | Measure interrupted uploads, retrieval limits, transfer time, egress cost and account loss. | Verify household custody of recovery material and distinguish upload, restore and deletion rights. | Demonstrate recovery and export after loss of the home controller. Record any provider or network dependency. |

## Evidence behind the choice

The current [capture interruption fixture](../../tests/test_capture_continuity.py)
swaps the Photos library directory while capture is paused, then checks
that Photos stays stopped. Separate cases show a fresh core capture after
the failed Photos capture has exited. The full-output-device case in the
preserved research history is absent from current main and was not rerun
for this change. These tests do not establish that a fresh core point can
be captured while an earlier Photos writer remains stalled. That
concurrent protection requirement stays open under #92 even with separate
guests.

Run `go test -count=1 -v ./internal/resident -run '^TestDisposableRetentionBoundary$'`
on Linux with the [disposable Kopia prerequisite](../ownership-rehearsal.md).
Check for a pass rather than a skip. The test creates its own loopback
service and two synthetic Photos archives. It never accepts a repository
address or a receipt from the operator.

| Observation | What it establishes |
| --- | --- |
| Both receipts restored the expected file versions and recovery verifier before deletion. | Two points were recoverable under the supplied test credentials. |
| The routine account removed the first point while the second remained readable, then removed the second. Both exact restores failed after restart. | The default delegated test account fails the deletion requirement. Passing this characterization test records that gap. It provides no evidence of secure physical erasure. |
| The stopped repository's object tree was copied before deletion. After restoring that tree with a cold server cache, both original receipts worked. | A copy beyond the routine client's reach can preserve both versions. The test reused the server configuration and credentials on the same disk. It cannot establish hardware independence or recovery after key loss. |

The preserved research note also reported a separate disposable trial with
the pinned Kopia 0.23.1 server's read-only option: a routine client write
still succeeded and an earlier point became unavailable after deletion.
This separate trial was not rerun for this change. Do not count that
setting as proof of retention. Recheck effective permissions for each
candidate. Neither trial tested a household repository, physical pool loss
or a running application restore.

## What to prove before recommending a destination

1. Trace both copies to actual physical storage. Reject a second path on
   the primary pool as sole protection. A verified external disk on the
   same machine still shares host and location risks.
2. Test a destination that keeps a prior generation outside routine write
   and deletion authority. Allow a new upload, deny removal of all retained
   history, then recover a protected version after a restart with fresh
   credentials. Check that routine maintenance cannot remove the last
   independent copy. Measure growth and what happens when retention fills
   the destination before choosing a retention period.
3. With Photos stalled, verify fresh sign-in, administration, safe reads
   and a new independently recoverable core point under concurrent load.
   Record bytes, inodes, pool metadata, memory, elapsed time and scratch
   demand. Preserve older coverage separately.
4. With the source unavailable, retrieve the receipt, keys and instructions
   independently. Restore to empty replacement storage. Validate current
   access and removal history before allowing access, then verify file
   contents, application health and another backup. Stop on uncertain
   authorization. Do not combine older permissions with newer data.

The owner decides the supported profile and retention trade-offs after
measurement. Live infrastructure work and household acceptance remain
separate gates.
