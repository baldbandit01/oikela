# How much of the Photos pause comes from transfer?

Isolated research for [#96](https://github.com/baldbandit01/oikela/issues/96).
The shipping guest script still holds Photos stopped through tar output.
This study changes neither the backup format nor the production writer
lifecycle. Keep the existing [storage decision](../decisions/adr-storage-protection.md).

## Guest experiment

From the repository root, run the standard Python suite for a short
backpressure, staging, exhaustion and retry check. To repeat the longer
Linux comparison with only synthetic data, run

```sh
(cd tests && OIKELA_TEST_PAUSE_TRIAL=1 python3 -B -m unittest \
  test_capture_continuity.CaptureContinuity.test_transfer_trials)
```

The fixture runs the actual guest shell script with redirected paths,
synthetic Docker responses, a mock database dump and local authenticated
HTTP probes. The first failed read starts the clock. A successful read,
write and read of the changed value stop it. Sampling can miss the start
of the pause. The core read must succeed while the Photos write is denied.

- Direct transfer holds the output pipe after 1 KiB for 200 ms before
  draining it. The staged variant first drains the same stream to a private
  temporary file, waits for guest success and tests service return. Only
  then does it sync, introduce the delay and read the file back in full.
  The guard may resume the service before the last local writes complete.
- The stage admits at most the selected payload plus 1 MiB in this trial.
  It is an anonymous single-use file on the development filesystem.
  Exhausting a smaller allowance closes the producer pipe and releases the
  file. The smoke test checks restart, cleanup and a full retry. A later
  same-size write must not change the original in the saved archive.
- Alternate order within pairs. Report median, nearest-rank p95 and worst
  for 30 pairs at 16 MiB. Three pairs at 64 and 128 MiB are exploratory.
  There is no real database pause, guest network, native app or throughput
  guarantee in these measurements.

## Repository experiment

Use the pinned Kopia binary in `OIKELA_TEST_KOPIA` as described in the
[access rehearsal](../ownership-rehearsal.md). Allow at least 1 GiB of
free temporary space and check that the test actually ran.

```sh
OIKELA_TEST_CAPTURE_COST=1 go test -count=1 -v ./internal/resident \
  -run '^TestCaptureTransferCost$'
```

The fixture feeds a deterministic 128 MiB tar workload directly to the
Go capture client. Each operation reads back and compares the full tar
digest. Half the payload is 512 small files. The other half is one large
file. Keep the writer directory for an unchanged run, five same-size
small edits, a change to 1% of all bytes in the large file, then a rename
and a separate deletion. Repeat that final content with a new client directory.

Count producer payload, logical tar readback, upstream and downstream
encrypted stream bytes and repository object file growth separately.
Transport includes connection and inventory overhead. Downstream bytes
include responses in addition to verification. Cache hits can satisfy
logical reads. The fresh client still uses the same server and operating
system caches. Source data is in memory. This does not measure physical
source reads, directory traversal, maintenance or a restorable household.

## Implications

A full temporary copy moves the network wait but still reads and writes
the library during the pause. It requires space proportional to the
library. Do not rely on that approach for bounded routine interruption.
Compare it with a consistent read view on a qualified backend, accounting
for every writer, database consistency, changed blocks retained during
outages and failure when the backend cannot support the view. Preserve
owner stops and keep [core protection](../ownership-rehearsal.md) available.
Prove independent recovery with current access and actual app versions
before changing production. No 45-minute outage, crash persistence,
storage backend selection, retention guarantee or native database
consistency is established by these fixtures.

## What the synthetic runs showed

With the guest script from `93c5111` and the 200 ms delay, the 16 MiB
median unavailable interval fell from 292 ms to 103 ms across 30 pairs.
The p95 fell from 376 ms to 161 ms. Median total time rose from 292 ms
to 322 ms. In three exploratory 128 MiB pairs, median unavailability was
435 ms direct and 627 ms staged. A temporary copy did not consistently
shorten the pause. These are observations from one Linux overlay workspace.

The first repository trial stopped at an unconfirmed write under low disk
space. Repeating with more room and Kopia 0.23.1 showed a warm unchanged
capture consumed the entire 128 MiB source but sent just 28 kB. A fresh
client received about 135 MB for an unchanged revision. A rename sent
2.1 MB, then deleting a single early 128 KiB file sent 73.6 MB. That
deletion changed the positions of subsequent tar records. Repeat with
different file ordering and native file-tree capture before attributing
the amplification to a particular backend mechanism. The count of edited
files alone cannot predict transfer or pause time.

## Files on disk and independent recovery reads

Allow 1.5 GiB of temporary space. Run the entire sequence together with
the same disposable Kopia setup as above.

```sh
OIKELA_TEST_DISK_COST=1 go test -count=1 -v -timeout=8m ./internal/resident \
  -run '^TestDiskCaptureCost$'
```

Seed a directory with 999 files of 70,000 bytes and one file of 70,070,000
bytes from a deterministic pseudorandom stream. After an unchanged pass,
rewrite ten scattered small files in place (1% of files, 0.5% of bytes).
Then overwrite a contiguous 1,400,000-byte range of the large file (1% of
the original bytes). Rename a small file without changing its sort position,
then remove a different small file near the start of the stream.

Time directory enumeration with file metadata separately from opening and
reading files. These are logical reads. The operating system may serve them
from memory. Record capture traffic including normal verification, then
retrieve the exact snapshot with a new configuration and empty client cache
and compare its entire stream against the receipt digest. The server and OS
caches remain available. Only this additional recovery read has isolated
traffic counters. The experiment excludes application writers, the database,
remote link latency and recovery into a running Photos instance.

### Results on Linux AMD64 with Kopia 0.23.1

Two consecutive sequences on separate disposable repositories produced
identical object growth. Traffic includes TLS and inventory overhead. MB
uses decimal units. Growth is relative to the original 140 MB source.

| Change | Sent, run 1 (bytes) | Sent, run 2 (bytes) | Object growth (bytes) | Growth |
| --- | ---: | ---: | ---: | ---: |
| Seed | 140,986,024 | 140,982,794 | 140,686,470 | 100.49% |
| Unchanged | 27,728 | 27,375 | 4,523 | <0.01% |
| Ten small edits | 21,272,286 | 21,271,345 | 21,202,291 | 15.14% |
| One large file edited | 7,983,254 | 7,982,512 | 7,942,936 | 5.67% |
| Rename | 2,152,620 | 2,152,612 | 2,126,616 | 1.52% |
| Delete | 74,041,840 | 74,040,429 | 73,875,053 | 52.77% |

Both edit cases exceeded the proposed 3% comparison threshold. Even the
unchanged pass read every source file. Each of the 12 fresh recoveries
received 141.07–141.15 MB and matched the receipt digest. The warm client's
unchanged capture received about 32 kB while verifying 140,657,152 logical
archive bytes. A successful readback through that client alone cannot
establish how much a replacement will download.

Keep full verification. Compare a stable file layout against this tar
baseline before relying on a small edit or deletion to bound transfer.
These observations cover a single deterministic file distribution and
operation order. They do not predict household recovery times.

## Comparing individual files with the archive

Run both sequences from the repository root. Use the same Kopia binary and
space allowance as above. Check that neither test skipped.

```sh
OIKELA_TEST_DISK_COST=1 OIKELA_TEST_FILE_COST=1 \
  go test -count=1 -timeout=8m -v ./internal/resident \
  -run '^Test(DiskCaptureCost|FileCaptureCost)$'
```

The two fixtures generate identical payloads in separate temporary directories
and use independent loopback repositories. Before each capture, read the
stable source and record each filename and SHA-256 digest outside Kopia. This
extra read warms the OS cache and is excluded from the measured intervals.
The archive path checks each entry on readback and checks the full archive
digest again from a fresh client. The file experiment asks Kopia to hash
every file, then restores the returned root object to a new directory using
a fresh client. It checks all restored filenames and contents against the
independent inventory. File capture timing excludes that separate restore.
Compare bytes and coverage across layouts. The timing intervals cover
different work.

After deletion, overwrite a remaining file with different bytes and restore
its modification time. Confirm the size and time stayed equal. For this
one edit also try the default directory snapshot before forcing all hashes.
Only this control may report a rejected stale result. The recovered inventory
must then match the precise previous inventory. Missing, duplicate, extra or
incorrect entries fail verification. The experiment covers flat regular
files with no concurrent writes. It does not check owner, mode, timestamps,
database consistency, application access or the guest pause.

### Paired run on the same 140 MB workload

Encrypted bytes sent over loopback for capture, including connection and
inventory traffic, rounded to the nearest 0.001 MB. The archive column
includes its built-in readback. The files column uses full hashing.
Fresh recovery traffic is separate in both cases.

| Change | Archive sent (MB) | Files sent (MB) | Archive object growth (MB) | Files object growth (MB) |
| --- | ---: | ---: | ---: | ---: |
| Seed | 140.982 | 140.556 | 140.686 | 140.141 |
| Unchanged | 0.028 | 0.094 | 0.005 | 0.004 |
| Ten small edits | 21.270 | 0.955 | 21.202 | 0.726 |
| One large file edited | 7.983 | 8.206 | 7.943 | 7.963 |
| Rename | 2.153 | 0.254 | 2.127 | 0.025 |
| Delete | 74.039 | 0.252 | 73.875 | 0.025 |
| Same size and time | 2.153 | 0.322 | 2.127 | 0.099 |

All seven archive checks and seven forced file checks matched. In the
additional default file snapshot, the newly restored inventory matched
the previous contents exactly. The edited file was stale. The fixture
rejected that result. Repeating with full hashing recovered the changed
file. Never infer protection from a successful snapshot command alone.

Individual files reduced the cost of scattered edits, rename and deletion.
One contiguous edit of 1% of the bytes still grew the repository by about
5.7% of the original source in both layouts. Both fresh recoveries still
downloaded about 141 MB per point. These results support further trials
with a consistent file view and independent verification. No format,
retention or verification policy changes follow from this comparison.
