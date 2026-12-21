# Engineering pilot verification evidence

This is a synthetic/local tooling demonstration under the December 12 backlog
assignment and measurement addendum. It does not establish a live executor,
live owner-event authentication, retained Cloud capture or household acceptance.
No product backlog item was implemented or moved into Ready.

## Reproduce

From the repository root, with Python 3.11+ and the standard library:

```sh
python3 -B -m unittest discover -s tests -p 'test_*evidence.py' -v
python3 -B -m engineering.demo /tmp/oikela-engineering-demo-new
python3 -B -m engineering.evidence --db /tmp/oikela-engineering-demo-new/arithmetic.sqlite report --start 2026-12-12T09:00:00Z --end 2026-12-12T11:00:00Z --mode dry_run --output /tmp/oikela-engineering-report-new
```

Use new disposable output paths. [Source checks](../development.md) additionally
run all Go tests/vet, Python tests and shell syntax checks. The new engineering
fixtures run in that existing suite; no extra workflow or engineer report is
required. Product native, privileged lab, publication and distribution checks
are not applicable to these unshipped engineering tools and documentation.
The existing source workflow runs on the PR. No release input or runtime code
is changed by this assignment.

## Demonstrated scenarios

| Scenario | Evidence and result |
|---|---|
| Required arithmetic | [Sample scorecard](sample-scorecard.md), [per-issue CSV](sample-issues.csv), [JSONL](sample-events.jsonl): two authorized implementation outcomes, one accepted, one queued 120 minutes. Started outcome: 5 minutes to start, 60 to merge, 90 to acceptance, first-pass 0/1, eventual 1/1, 12 known human minutes; queued effort unknown. |
| Failure/rework | [Extended scorecard](sample-rework-scorecard.md), [trace](sample-rework-events.jsonl): failed start, blocked/resumed execution, two required PRs with final merge at 10:15, rejected first validation, deduplicated rescue reminders, confirmed defect, rework, acceptance, reopening and rollback. These are deliberately synthetic cases, not invented real incidents. |
| Immutable evidence | Stable-ID deduplication and collision denial, atomic invalid-batch rollback, UPDATE/DELETE denial, linked corrections, original events retained, observation-time cutoff and restart. |
| Backup/recovery and replay | SQLite integrity-checked private backup, reopen/readback, JSONL round trip, and two imports producing identical totals. Reports/replays contain no dispatch API. |
| Retained private store | Five fixtures cover a data-only ref, unchanged replay without another commit, ambiguous successful update, competing writer merge without force, collision denial and public/wrong-content refusal. All 106 initial records were restored from the actual private Git data ref into a clean database. |
| Measurement correctness | Missing effort versus confirmed zero, cohort separation, requirement denominator/orphans/multiple links, unknown costs versus complete incremental spend, pending→success versus failed CI retry, original Ready retained through renewed authorization, merge/closure never acceptance. |
| Capture/reconciliation | Read-only GitHub fixture replay creates no duplicate event; a source update appends a snapshot without rewriting intake. Real pre-pilot capture records source metadata with explicit Project/check attribution gaps. |
| Authorization boundary | Paused default, missing measurement gate, unverified/agent Ready, wrong scope and Blocked status rejected. Dependency must be accepted; Class C/D decision gate checked. |
| Duplicate/concurrent execution | Exact cycle claim reused, overlapping component rejected, four independent processes competing for a two-assignment repository limit produce exactly two claims. |
| Interrupted/withdrawn execution | Unknown launch retains claim across restart; exact executor identity checked; withdrawal requests cancellation and retains slot until confirmed stopped. A released cycle cannot relaunch. A disposable local child is hard-stopped after a claim with and without a synthetic effect; fresh processes suppress duplicates and refuse withdrawn replay. A paused child denied before executor binding writes nothing after withdrawal, versus one control write without withdrawal. After a bound fake effect and process stop, fresh processes retain the claim through withdrawal and reject a stop for another execution ID, an absent result and an accepted result; only a matching fixture stop releases the slot, without a second effect. The test supplies its own stop observation and cannot establish freshness for a same-ID report, so Cloud cancellation and retained-run readback remain unqualified. Run `python3 -B -m unittest tests.test_dispatch_process_replay` for these process fixtures. |
| Sanitization | Allowlisted scorecard omits internal identities, prompts and URLs; sanitized output uses a separate directory and emits no private JSON/CSV. No external dashboard/sharing was activated. |

The committed fixtures contain only opaque synthetic identities, source IDs and
revisions. They have no personal emails, real infrastructure, prompts or private
URLs. Internal operational evidence is retained outside the source checkout.

## Pre-pilot baseline

Local requirement/open-work baseline: **2026-12-12T09:37:06.222532Z**. Initial
reconciliation used `3346226d1b02b913e23bc581b2d08711711e2b2d`; the subsequent
baseline includes standalone setup integration
`dc7c7ea13eaab178137403b02444603a3d177308`. The read-only source capture and
requirement inventory yielded 106 events, plus a local consistent backup and
JSONL export. The JSONL was retained in the private data-only ref at commit
`dcae1528fc16177a81e7f558d92662b11d9d3cca` and restored into a clean database.
This qualifies that storage/recovery path, not complete live event capture or
a live throughput observation window. Local copies alone remain unretained.

Twenty-three focused fixtures passed during implementation. Final exact-head source
results and the current integration base are recorded in the associated PR and
its checks. If that head/base changes, revalidate before integration. The source
suite includes the focused tests, so final CI is the revision-bound result.

The earliest reliable live measurement date remains the UTC start of demonstrated,
retained capture before the first live assignment. [Capture #69](https://github.com/baldbandit01/oikela/issues/69)
and [activation #67](https://github.com/baldbandit01/oikela/issues/67) remain open:
independently authenticated owner authorization from the selected Issue/Project
source, a qualified managed execution route with run/claim reconciliation and safe
interruption, complete event adapters, independent backup retention
and observed scheduled private reconciliation remain. The owner must then
separately activate engineering dispatch.
