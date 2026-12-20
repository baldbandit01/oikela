# Can a burst of uploads spend the same free space twice?

Yes. In the [#94 experiment](../../tests/test_upload_pressure.py),
20 writers each see 60 available blocks and independently approve six.
That promises 120 blocks. A second trial records each request and its
costs in one serialized transaction. Tracked work stays within the
budget. A writer outside that boundary can still consume the core reserve.

**Recommendation for qualification** — Trace every writing path to its
enforced limit before admitting any real library. Include native phone
uploads, application imports, database logs, delayed writes, derivatives,
temporary files and snapshot growth. A check in the portal alone cannot
cover those paths. If any path can bypass the limits, withhold the
concurrent upload claim for that profile.

## Repeat the synthetic exercise

```sh
python3 -B -m unittest discover -s tests -p test_upload_pressure.py -v
```

Each run uses a private temporary SQLite file. Independent connections
represent competing workers. The test assigns synthetic costs after
subtracting hypothetical core headroom. There is no selected database,
reserve size, device, quota or scheduling policy.

| People | Unique upload requests | Uploads holding space | Queued uploads |
| ---: | ---: | ---: | ---: |
| 8 | 19 | 8 | 11 |
| 15 | 26 | 8 | 18 |
| 20 | 31 | 8 | 23 |

One person requests 12 items. Everyone else requests one. Each request
is repeated once. A transcode and a log write already hold two work slots.
An item key is unique within a member. A changed kind under the same key
is a conflict. A reservation never counts as a stored original. A stored
item remains unprotected in this exercise because there is no backup proof.

## Comparing turns after a storage reservation

The [queue exercise](../../tests/test_upload_turns.py) assumes storage has
already been reserved. One window admits eight equal units of work. Compare
a strict limit of two units per person per window in arrival order with
a queue that gives each active person one unit before cycling back.
A unit represents a scheduling opportunity. It does not release disk space.

Run `python3 -B -m unittest discover -s tests -p 'test_upload*.py'`
to include both experiments.

| Same offered work | Fixed limit | Rotating queue |
| --- | --- | --- |
| Burst above, varying the heavy uploader's position | 7 or 8 people in the first window | 8 people in every first window |
| One person with 12 small photos | 2 in the first window | 8 in the first window |
| One 12-unit video first, then seven small photos, all resumable | 6 photos finished in the first window, video complete in the sixth | 7 photos finished in the first window, video complete in the third |

All 43 burst orderings vary the position of a single large batch relative
to the other people. Retries do not add queue positions. In the model a
video is incomplete until its last unit finishes. If a video must be
submitted whole, neither an eight-unit window nor a two-unit cap can admit
a 12-unit request. Splitting work requires a supported resume path and a
way to keep partial content private. No such capability is assumed for
real phones.

## What remains unresolved

- **Fairness.** One person arriving first can take all ten slots and
  leave 19 people waiting. Favor testing rotating turns on a
  resumable path. A large upload that claims all the storage before the
  queue runs can still exclude others. Compare storage allocation as
  well as scheduling before choosing any policy.
- **Interrupted work.** Closing and reopening the record preserves held
  costs. An unknown outcome keeps its allocation. A confirmed failure
  releases it. Eight concurrent retries of one queued request after space
  returns consume one allocation. The fixture supplies the evidence of
  failure and storage identity. A real worker must establish both before
  reusing the space. No cleanup timer or automated retry loop is tested.
- **Isolation.** Each budget can block work independently. The experiment
  models one pool, filesystem, file count, quota and set of worker slots.
  It writes no original files and proves no real CPU, memory, I/O or
  storage guarantees. Actual user isolation, safe reads, export, restart
  after process loss, and protection of the last good copy remain open.

Follow the [storage decision](../decisions/adr-storage-protection.md)
and keep physical trials under #33 and #66 separate. This exercise changes
no admission behavior and does not authorize migration.
