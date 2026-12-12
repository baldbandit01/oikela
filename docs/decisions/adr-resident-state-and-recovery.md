# Resident controller state and independent recovery

**Status:** Accepted by the product owner in the M3 decision walkthrough, 2026-12-04.
**Scope:** First integrated resident controller. Addresses the state and restart
portion of Q3 and the independent recovery portion of Q4.

Keep one modular Go controller. Use a local transactional store as the
authority for inventory, workload ownership and operation history. Persist
intent before changing a workload. On restart, compare unfinished intent with
observed state and require review when the outcome remains ambiguous.

Provide a separate versioned export that can reconstruct managed configuration
without the original controller disk or access to Git. Verify this by restoring
to a clean controller with Git unavailable. Git may hold an optional backup
copy of operational history. The decision leaves replication, retention and
history recovery guarantees open.

A Git-authoritative workflow would offer version history and familiar review
tools. A local store and independent export avoid making Git availability part
of controller recovery. The store engine, export format, administrator trust,
secret handling and configuration ownership rules remain open.

**Traceability:** F-MANAGE, N-REPRO, R-CONFIGREC-001. The disposable file
prototype is experimental evidence. Integrated provider reconciliation and
independent configuration restore still require validation.
