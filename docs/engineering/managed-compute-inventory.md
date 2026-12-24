# Incus compute observation (#193)

**Status:** Internal read-only product component. `internal/managedhome/incus_inventory.go` parses supplied Incus `GET /1.0` and `GET /1.0/resources` response bodies. It requires a successful response without an explicit error, unambiguous JSON keys, an exact selected server name and positive physical CPU-thread and memory totals. It does not contact a host or change one.

These totals are **not available capacity**. Existing guests, Oikela-owned assignments, system reserve, concurrent work and overcommit policy must be reconciled before Oikela can promise a home's resources. A server name is not cryptographic identity: an authorized transport, endpoint fingerprint, scoped grant and fresh readback must bind the responses to the selected host. This parser supplies no such trust or freshness assertion. Its CPU figure counts threads, not a household performance entitlement.

The next #193 step is to reconcile existing instance allocations and reservations, then compare an approved core-only request with observed available capacity. #194's separate storage observations must be bound to their own verified host and approved reserve policy before any creation. A durable allocation record and readback after interruption remain outstanding. #42 precedes application-specific placement, not this core-only inventory work.

Run `go test -count=1 ./internal/managedhome` for the synthetic positive and rejection cases.

## Native empty-host observation

`oikela-host compute-capacity-observe --pool-plan FILE` reads an existing,
completed Oikela compute-pool record and the forced-local Incus socket. The
plan file is the original private reviewed pool plan. The default operation
directory is `/var/lib/oikela/compute-pool`; `--pool-state-dir` selects an
existing private record for qualification. The command never creates a pool,
instance, journal or allocation.

The readback requires the same host and disk identity, the owned Btrfs pool,
and zero instances across all Incus projects. It returns physical CPU threads
and memory bytes. Declared allocations are zero; reserve policy and usable
capacity remain unknown. A changed or incomplete operation, resource, or
instance inventory stops the observation for reconciliation.

The bounded native observation passed on an authorized, already prepared
disposable compute VM. The plan and raw host output remain private. This
engineering observation is not a household setup screen or permission to
provision a home.
