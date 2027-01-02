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

## Combined compute preparation checkpoint

`oikela-host compute-preparation-status --package-plan FILE --pool-plan FILE`
checks two original, private reviewed plans after process restart. It requires
the combined `compute-platform` package role, a completed root-owned package
journal, matching installed package versions, a completed root-owned Btrfs pool
journal, the owned pool and an empty all-projects Incus instance inventory.
Both stages must name the same machine. The command checks packages again
after pool readback and returns verified physical CPU and memory totals. The
default operation directories are
`/var/lib/oikela/compute-platform-packages` and `/var/lib/oikela/compute-pool`;
`--package-state-dir` and `--pool-state-dir` select existing private records
for qualification. Run it with scoped administrator access. Missing or changed
evidence stops without creating a journal, installing packages or creating a
resource.

This is an engineering continuation check, not approval for another effect.
It has synthetic source verification only: the current prepared compute host
was created with older separate package stages, so it cannot prove the new
combined package record. Capacity reserve, available household allocation,
private network, browser installation and a core-only home remain open.
Keep raw machine identifiers and operation records private.

## Empty platform continuation checkpoint

`oikela-host empty-platform-status --package-plan FILE --pool-plan FILE
--isolation-plan FILE` reads the three original private reviewed plans and the
four existing operation records for combined compute packages, the Btrfs
workload pool, bridge creation and routing isolation. It requires all stages
to be complete and to name the same dedicated compute machine. Fresh local
readback checks installed packages, the owned pool and empty all-projects
instance inventory, physical CPU and memory, the original bridge and upstream,
and `ipv4.routing=false`. The command needs scoped administrator access to
the root-owned records. Its default record directories are under
`/var/lib/oikela`; `--package-state-dir`, `--pool-state-dir`,
`--network-state-dir` and `--isolation-state-dir` select existing private
records for qualification. Missing, changed or mismatched evidence stops
without creating a record or changing the host. After the network check,
setup repeats the compute checks. If a workload appeared or physical capacity
changed, inspect the host and retry with the original plans. Changes that
reverse between reads may go undetected.

This point-in-time engineering checkpoint is not an allocation, an effective
access test or permission for a later effect. It does not prove browser setup,
core-only home operation or replacement recovery. The [clean installation and restart rehearsal](https://github.com/baldbandit01/oikela/issues/193#issuecomment-8239731155)
covered the earlier checkpoint. The added compute recheck has synthetic
coverage only.
Keep plans, returned host identity and raw operational evidence private.
