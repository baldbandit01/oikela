# Empty compute inventory

`oikela-host compute-capacity-observe --pool-plan FILE` reads an existing,
completed Oikela compute-pool record and the forced-local Incus socket. The
plan file is the original private reviewed pool plan. The default operation
directory is `/var/lib/oikela/compute-pool`; `--pool-state-dir` selects an
existing private record for qualification. The command never creates a pool,
instance, journal, or allocation.

The readback requires the same host and disk identity, the owned Btrfs pool,
and zero instances across all Incus projects. It returns physical CPU threads
and memory bytes. Declared allocations are zero; reserve policy and usable
capacity remain unknown. A changed or incomplete operation, resource, or
instance inventory stops the observation for reconciliation.

Keep the plan and raw host output private. This engineering observation is
not a household setup screen or permission to provision a home.
