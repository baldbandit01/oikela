# How long does Photos stay unavailable during a backup?

Synthetic Linux comparison for [#66](https://github.com/baldbandit01/oikela/issues/66)
and [#96](https://github.com/baldbandit01/oikela/issues/96). The guest script
comes from local revision `e68b636` with the open-directory fix for #33.
The tests change no household settings or production capture behavior.

## Reproduce the comparison

Run the quick check first. For the full trial allow at least 1 GiB of
free temporary space and several minutes. Keep the individual results
private. Check that the optional trial ran.

```sh
cd tests
python3 -B -m unittest test_capture_continuity.CaptureContinuity.test_timed_capture_recovery
OIKELA_TEST_PAUSE_TRIAL=1 python3 -B -m unittest \
  test_capture_continuity.CaptureContinuity.test_transfer_trials
```

The test runs the actual capture guard and tar process with a Docker
stand-in and a loopback service that checks a synthetic access token.
The stand-in copies a fixed dump payload. It does no database query,
checkpoint, real indexing or image processing. No data goes to a live
repository. The fixture uses one Linux overlay filesystem and allows
caches to warm. The modes rotate within each of 30 rounds per workload.

- **Normal** drains the guest stream into a digest without pacing.
- **Slow** caps the average drain rate at 128 MiB/s from the start of
  reading. This is a local speed limit, with no network or provider delays.
- **Staged** writes and hashes a private temporary file. After guest
  completion it checks access, flushes the file to disk and reads it again
  at the same 128 MiB/s limit. The second digest must match the first.
  The pause excludes that flush. This leaves a durability gap and requires
  space for the whole archive. The temporary file is disposable.

The fixture checks that a Photos write is refused while paused and a
core read works. It waits for successful guest completion and checks
an authenticated read, a same-size edit and a read of the new bytes.
The stop-to-read estimate uses the filesystem timestamp of a marker
created just after simulated stop. It includes scheduling and polling
error. The primary pause uses a monotonic clock from the first observed
failed authenticated read through confirmation of the edit. It can miss
the beginning of the outage. Total time starts at that same failed read
and includes any second pass. The dump interval covers only the fixture
copy and header check between filesystem markers.

## Observations

All 450 timed trials completed. No failures were dropped. The temporary
filesystem reported about 2.7 GiB available before the experiment. That
figure describes the development machine only. The largest staging file
used 268,462,080 bytes. Matching cases produced the same archive size
across all three modes.

Times are milliseconds. Each row covers 30 trials. Read is median stop to
first good read. Pause includes the confirmed write. P95 is the 29th
ordered pause. Worst is the longest observed pause. Total and Dump are
medians. Media excludes the small fixture files. The default mock dump
is a six-byte header. The larger one adds 32 MiB of payload.

| Media MiB | Files | Added dump MiB | Transfer | Read | Pause | P95 | Worst | Total | Dump |
| ---: | ---: | ---: | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 16 | 1 | 0 | normal | 109 | 93 | 154 | 276 | 93 | 6 |
| 16 | 1 | 0 | slow | 197 | 179 | 224 | 246 | 179 | 6 |
| 16 | 1 | 0 | staged | 132 | 119 | 157 | 160 | 249 | 4 |
| 64 | 1 | 0 | normal | 171 | 159 | 267 | 381 | 159 | 6 |
| 64 | 1 | 0 | slow | 578 | 562 | 765 | 803 | 562 | 7 |
| 64 | 1 | 0 | staged | 390 | 376 | 471 | 540 | 894 | 7 |
| 256 | 1 | 0 | normal | 438 | 431 | 683 | 751 | 431 | 7 |
| 256 | 1 | 0 | slow | 2112 | 2098 | 2185 | 2458 | 2098 | 8 |
| 256 | 1 | 0 | staged | 1164 | 1150 | 1774 | 1877 | 3248 | 4 |
| 16 | 1 | 32 | normal | 195 | 182 | 318 | 577 | 182 | 22 |
| 16 | 1 | 32 | slow | 452 | 438 | 457 | 458 | 438 | 30 |
| 16 | 1 | 32 | staged | 195 | 182 | 345 | 444 | 581 | 20 |
| 16 | 4096 | 0 | normal | 141 | 125 | 380 | 439 | 125 | 4 |
| 16 | 4096 | 0 | slow | 218 | 201 | 293 | 379 | 201 | 7 |
| 16 | 4096 | 0 | staged | 158 | 149 | 278 | 423 | 298 | 4 |

Staging shortened the observed pause in 147 of 150 paired comparisons
with the slower drain. At 256 MiB it saved about 0.95 seconds of median
pause but added 1.15 seconds to median total time. At every media size the
unpaced drain had the lowest median pause in the single-file, small-dump
trials. Staging still copies the whole library before Photos can return.

At fixed 16 MiB, changing from one payload file to 4,096 increased the
unpaced median pause from 93 to 125 ms and its P95 from 154 to 380 ms.
Adding a 32 MiB simulated dump instead raised that median to 182 ms.
These comparisons include filesystem and tar overhead. They cannot
predict how long a PostgreSQL export or an Immich restart will take.

## What this leaves open

The short test also forces a staging budget failure, checks that service
returns and temporary files are gone, and retries. It does not simulate a
reboot. See the [separate storage interruption checks](../ownership-rehearsal.md#photos-storage-interruption)
for byte restoration after a library path switch and a full output device.

These measurements do not establish a safe household pause, minimum
drive size, a consistent snapshot, database availability, independent
storage or a verified recovery point. An actual storage comparison still
needs a matched view of all writers, readback after a cold restart,
bounded retained changes, measured scratch and metadata space, and
recovery from a stalled destination while core work continues. Keep
the [approved storage outcomes](../decisions/adr-storage-protection.md).
