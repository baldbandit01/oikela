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

## What remains unresolved

- **Fairness.** One person arriving first can take all ten slots and
  leave 19 people waiting. Test per-person limits against a rotating queue
  before choosing a policy. Include a large item that cannot fit in one turn.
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
