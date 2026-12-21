# Incus compute observation (#193)

**Status:** Internal read-only product component. `internal/managedhome/incus_inventory.go` parses supplied Incus `GET /1.0` and `GET /1.0/resources` response bodies. It requires a successful response without an explicit error, unambiguous JSON keys, an exact selected server name and positive physical CPU-thread and memory totals. It does not contact a host or change one.

These totals are **not available capacity**. Existing guests, Oikela-owned assignments, system reserve, concurrent work and overcommit policy must be reconciled before Oikela can promise a home's resources. A server name is not cryptographic identity: an authorized transport, endpoint fingerprint, scoped grant and fresh readback must bind the responses to the selected host. This parser supplies no such trust or freshness assertion. Its CPU figure counts threads, not a household performance entitlement.

The next #193 step is to read and reconcile existing instance allocations and reservations from an authorized prepared host, then compare an approved core-only request with an observed available capacity. #194's separate storage observations must be bound to their own verified host and approved reserve policy before any creation. A durable operation record and readback after interruption remain outstanding. #42 precedes application-specific placement, not this core-only inventory work. Live qualification still needs a separately authorized disposable Incus compute and OpenZFS storage pair.

Run `go test -count=1 ./internal/managedhome` for the synthetic positive and rejection cases. No live resource or household data was used.
