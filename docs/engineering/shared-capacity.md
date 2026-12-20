# Will the library fit when storage paths overlap?

This is [#93](https://github.com/baldbandit01/oikela/issues/93) arithmetic
research on synthetic data. It changes no setup or import behavior. The
[storage decision](../decisions/adr-storage-protection.md) requires a
separately recoverable copy outside the primary physical pool. A different
directory, filesystem label or server name cannot establish that.

## Example for a household

A 100 GB library cannot fit on an 8 GiB guest disk. The household could
finish setting up the home without Photos, add space, or select fewer
photos and check again. Anything left out still needs protection.

Even if the home has room, a backup and the replacement library may have
to exist at the same time. Suppose the primary has 250 GB free. A separate
pool holds both the backup and the replacement. The example budgets 102 GB
for originals and backup changes, 108 GB to recover, and 10 GB to keep
available on that pool. All figures use decimal GB.

| Free on the second pool | Finding |
| --- | --- |
| 200 GB | Short by 20 GB even though each job fits on its own. |
| 220 GB | Fits exactly with no growth. At 2 GB per day the reserve is already at risk. |
| 236 GB | Eight days before the reserve is reached at that rate. The example uses a seven-day lead time. |
| 236 GB with a 101 GB backup quota | Still short by 1 GB on the backup destination. |

These inputs illustrate the calculation. Actual reserve sizes, growth
rates, timing, space for temporary files and supported storage arrangements
still need measurement. A passing estimate promises no redundancy or
recovery, and says nothing about whether a host failure affects both pools.

## Engineering checks

Run the two [estimate](../../internal/proxmox/capacity_research_test.go)
and [alias](../../internal/proxmox/capacity_alias_test.go) tests together.

```sh
go test -count=1 ./internal/proxmox -run '^TestLibrary'
```

The fixture supplies reviewed backing identifiers. It aggregates uses of
one physical pool before spending its free bytes, reserve and growth
budget. Logical limits still apply individually. An additional view of the
same write needs an explicit matching allocation identifier. A second
distinct write in the same role on one pool exceeds this model's scope.
Return uncertainty instead of silently accounting for just one copy.

Each scenario varies input order. The results cover missing identity,
stale or inconsistent readings, absent growth history and corrected
capacity. Do not derive identifiers from paths. Real discovery, overlapping
or partially shared devices, redundant capacity, concurrent enforcement
and independent restore checks remain open under #32, #33, #35, #61 and
#94. These calculations neither reserve storage nor authorize an import.
