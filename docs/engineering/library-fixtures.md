# Checking a recovered library against an independent inventory

This Linux research fixture for [#98](https://github.com/baldbandit01/oikela/issues/98)
uses the [development toolchain](../development.md). Set
`OIKELA_TEST_KOPIA` to the pinned executable for repository tests. Check
for a skipped test if it is missing. These commands do not schedule jobs.

| Run | What it measures |
| --- | --- |
| `go test -count=1 -v ./internal/resident -run '^TestLibrary'` | Planning arithmetic, 13 generated revisions, two 100-file backups and clean recoveries when Kopia is available |
| `OIKELA_TEST_LIBRARY_SCALE=45000 OIKELA_TEST_LIBRARY_VIDEO=1 go test -count=1 -timeout=8m -v ./internal/resident -run '^TestLibraryRecovery$'` | Two 45,000-file points with one generated MP4 using FFmpeg. Run alone in disposable space with at least 45,000 free file entries plus room for tools, repository, cache, archive and extraction. |

The source fixture writes an in-memory tar stream to a disposable Kopia
service. It includes a 4096 × 3072 JPEG, small JPEGs with deterministic
comments, duplicates, sidecars and optionally a five-frame test clip.
Each revision models owners, albums and relationships. A new upload replaces
a deleted item. One filename changes without changing the contents.
Selected JPEG comments change at fixed size. Earlier sharing flags clear.
The mock catalog has a format marker and synthetic records. It cannot run in
PostgreSQL or establish actual access denial. Use the
[access rehearsal](../ownership-rehearsal.md) separately.

The second attempt must fail while the destination is offline and succeed
on retry. The writer shuts down before recovery. The harness retains both
receipts, service access, expected relative paths and digests, and a separate
digest of each relationship catalog. Each point goes to a new directory.
Verify all files, reject extra or missing files and check that the other
revision fails comparison. Test cleanup removes each extraction before the
next. This does not simulate physical separation.

## Choosing a workload

Vary file count, JPEG padding, catalog padding, participants and the edit
interval independently in the bounded fixture. Repeating pixels and padding
compress well. File count results cannot predict realistic upload sizes.
The production capture path includes more work than this fixture, which
starts timing after archive generation. Recovery timing starts before
retrieval and stops at private publication, then records the additional
inventory check. It does not measure working applications.

The model uses decimal units and reproduces the planning scenarios from
100 GB to 40 TB. At 400 GB, compare 16,000 large files, 166,667 medium
files and 1,600,000 small files. The same byte formula estimates 625 GB
of live capacity, 675 GB of backup space and 960 GB during recovery for
each. The arithmetic assumes 20% derivatives, 5% working space, 20% free
space on live and backup storage and 30 days of 0.5% unique daily change.
Recovery counts archive and extraction of originals plus derivatives.
Add filesystem overhead, database, indexes and simultaneous load on each
device separately. These figures are scenarios only.

## Remaining qualification

Use the small run per change and consider the 45,000-file run for bounded
nightly work (#84). On approved equipment, populate an eight-person 400 GB
tier, then 15–20 active people. Measure sustained ingest, queued changes,
maintenance, outage catch-up, expansion, clean replacement and independent
export. Record revision, hardware and backend, actual bytes, counts, rates,
memory, peak usage by device, queue delay, core availability, protection age
and time to usable services. Include failed runs. Separate shared storage
pressure (#33), retention (#34), native application consistency (#43),
writer pause (#96) and restore overhead (#97). None of the modeled sizes
establishes a supported limit.
