# ADR photos-owner-stop — The owner controls restart after backup

Accepted by direct Class C owner decision on 2026-12-13 for #91 and PR #108.
Applies to managed Photos and R-BACKUP-002. No prior ADR is superseded.

## Decision and rationale

Explicit owner intent overrides automatic recovery. An authenticated owner
must be able to stop Photos even during a backup pause. Record that choice
durably on the guest, where the backup guard can honor it after losing the
controller, worker or browser. Only an explicit owner start for the current
stop and managed service can release it. An interrupted backup must never
advance protection merely because Photos is available again.

A Docker stop issued against an already stopped container left no change in
inspection or observed events in an isolated drill. Polling, a process trap
or a controller-only flag cannot establish current intent. Use the managed
control for a durable stop. Direct Docker commands are outside that guarantee.
Preserve pre-existing stops and refuse ambiguous or replaced targets.

## Consequences and verification

Serialize restart with owner commands. Disable automatic container restart
for a managed stop. Report uncertainty on lost acknowledgments. Check
service access and backup coverage separately. Verify worker loss, stale
start requests, restart policy, service replacement and fresh owner release
with isolated fixtures. This decision grants no infrastructure access and
sets no outage guarantee or storage policy.
