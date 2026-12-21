# Engineering measurement and metric dictionary

## Public projection pilot (December 2026)

The owner approved sanitized telemetry in the existing public Oikela repository
under [#69](https://github.com/baldbandit01/oikela/issues/69). The historical
private retained-store description below records the earlier pilot; its writer
still refuses public repositories. Do not send its raw batches to the public
data ref.

[`public_evidence.py`](../../engineering/public_evidence.py) is a separate,
read-only version 1 projection. It pins repository ID `1473505382`, rejects a
fork or private destination, checks public issue/PR numbers and revision IDs
through the pinned repository API, and constructs a record only from fixed
fields. Private details, source IDs and proof are discarded. Unknown, mixed-scope
and malformed input fail the entire replay. The fixed record has UTC event and
observation times, cohort/event/result codes, public references, a bounded count
and an explicit unknown duration. Identical projected rows deduplicate
deterministically. This deliberately does not count multiple indistinguishable
private attempts as separate public events. A later persistence unit must define
stable public identities before making per-attempt or completeness claims.

To rehearse from a **locally held** private JSONL export:

```sh
python3 -m engineering.public_evidence --repository baldbandit01/oikela \
  --input /private/pilot/events.jsonl --output /private/pilot/public-preview.jsonl
```

The command only reads the GitHub API. Inspect the new preview before sharing;
the output is local and no Git ref is changed. Inputs containing historical
fixture/import events fail closed. Replay only a separately selected, verified
`github_rest` cohort, and record coverage gaps. The event schema and source
identifier format must match its event kind and public references before any projection;
the only silently excluded capture
row is the recognized private open-work snapshot. Timestamps are bounded UTC
with canonical whole-second or microsecond serialization. A `success` result
describes only the observed checks in that source event, not the required set,
first-pass CI or a complete run. The public projection grants no
authorization, locking or execution capability. The subsequent adapter and
[one-record controlled append](https://github.com/baldbandit01/oikela/issues/69#issuecomment-7901935509)
qualified a narrow public write/readback and local independent restore.
Off-workspace retention, scheduled observation and live capture remain open.

## Controlled public store adapter (implementation only)

[`public_store.py`](../../engineering/public_store.py) adds a separate
fast-forward-only adapter for the existing data-only ref. Its read-only preflight
requires public non-fork repository ID `1473505382` and the historical
`events.jsonl` and `metadata.json` blob IDs at the owner-approved ref. It does
not parse or rewrite those historical files. New sanitized records use
`public-v1.jsonl` and a versioned marker while the old tree is retained.
Only a selected local `github_rest` source export can be projected for append;
raw private rows are never written. The adapter validates every public row,
rejects unknown paths and duplicate fields, deduplicates canonical records,
retries competing fast-forward writes after readback, and confirms the resulting
ref and records. Identical projected rows remain one observation, so coverage
and attempt counts are not complete measurement claims.

`python3 -m engineering.public_store --repository baldbandit01/oikela inspect`
reads the ref without writing. For a local, sanitized checkpoint, use
`snapshot --output /path/to/new-public-v1.jsonl`; the output path must not
exist. Later, `replay --input /path/to/new-public-v1.jsonl` checks that the
saved canonical LF-terminated JSONL bytes and their public references still
match the current data-only ref, and prints only the ref, count and SHA-256 of
those JSONL bytes. Both the saved file and the ref are rejected if line
framing changes. A difference is
reported as drift; this check never updates the ref, reconciles a concurrent
append or establishes an independent off-workspace backup. Keep the saved
file as data, never execute it. `append --input /private/selected.jsonl` is a
separate controlled operation after exact-head review and qualification plan;
this implementation did not run it against GitHub. Synthetic fixtures cover
ambiguous success, racing writers, wrong scope, preservation of historical
blob identities and restore/readback in an independent in-memory clone. A
separate local Git backup/restore was demonstrated for the controlled append;
durable off-workspace retention and observed scheduled capture remain open #69 gates.

## Read-only weekly public fallback

[`public_weekly.py`](../../engineering/public_weekly.py) reads the pinned public
repository's current Issue and PR lists. It never reads raw historical files on
the data ref, writes a Git ref, infers a Ready mandate, or starts work. For a
completed UTC week, run:

```sh
python3 -m engineering.public_weekly --repository baldbandit01/oikela \
  --start 2026-12-14T00:00:00Z --end 2026-12-21T00:00:00Z \
  --format markdown
```

The same command supports `json`, `jsonl` and `csv`, with `--output` creating
a new local file. It reports issue intake, each issue's *current* closure time,
merged PRs and current open counts. The window end is exclusive. Its observed
denominator is the number of current public items returned by paginated reads;
those reads are not atomic and concurrent changes may be missed. Reopened and
transient states are not reconstructed. Open counts are near observation, not a
historical end-of-window inventory. The output marks original Ready cycles,
unfinished age from Ready, accepted outcomes, first-pass checks, execution
attempts and all four engineering cohorts unknown. It is a fallback scorecard,
not verified continuous measurement. CSV carries these coverage and cohort
markers alongside its numeric counts so a separate export does not imply more
than the source proves. Scheduling, durable checkpoints, authenticated live
events and independent off-workspace recovery still require separate evidence.

The December 12 measurement addendum applies before the first live dispatch.
The implementation uses Python’s standard library, JSONL and SQLite; optional
provider metadata is not required. GitHub is one read-only source adapter.
The same event contract can be populated from another enterprise engineering
system. Provider quotas and estimated engineering weeks are not outcomes or costs.

## One private source of evidence

[evidence.py](../../engineering/evidence.py) validates version 1 events and commits
batches transactionally. Stable event IDs deduplicate delivery; a conflicting
payload under an existing ID fails. UPDATE and DELETE are rejected by triggers.
Corrections append a link and replacement while retaining the original. A material
Ready scope change requires a new cycle. Local filesystem access remains a trust
boundary: these protections are not cryptographic immutability against a database
administrator. Back up the append-only records and restrict writer credentials.

Every event contains schema version, event/issue/cycle/attempt IDs, type, actual
occurrence time or null, first observation time, actor kind, source kind/ID and
verification, cohort, related PR/revision/run/release references and structured
details. Times use UTC ending in Z. Null timing is unknown; it is never issue
creation or observation disguised as Ready. Polling may carry prior-poll and
first-observed bounds. `historical`, `in_flight`, `dry_run` and `live` are separate
cohorts. Live reports do not include synthetic or historical outcomes.

The immutable Ready scope includes requirement IDs, original work type, size,
risk and acceptance criteria; its canonical JSON SHA-256 detects changes. Keep
the full private snapshot, source authorization event and owner principal proof.
An issue body or a source’s claimed `verified` boolean is not an authentication
mechanism. Only the trusted live adapter may supply verified owner authorization;
that adapter remains an activation dependency.

The retained source is the data-only private Git ref
[`ops/engineering-evidence`](https://github.com/baldbandit01/oikela/tree/ops/engineering-evidence),
using existing repository permissions. [retained_store.py](../../engineering/retained_store.py)
stores only versioned JSONL and a marker, never executes that ref, verifies Git
blob identities and refuses a public/fork repository or unexpected contents.
Batched fast-forward commits preserve competing writers; uncertain responses
require readback. No per-event commits touch product branches. SQLite is the
local projection/cache, not the sole record. Restoring all 106 initial events into
a new database from retained commit `dcae1528fc16177a81e7f558d92662b11d9d3cca`
passed. Collision, replay, ambiguous success and a racing sibling update are tested.

Retain the entire pilot/review history without automatic deletion. Privately
archive this ref and its history before **any repository visibility change**;
the private guard cannot undo exposure after an owner changes visibility.
This is tracked under public-clearance #75. GitHub availability is a reporting
dependency, not a durability SLA. Keep a separately held private export/backup
and test restoration before live activation. SQLite `backup` creates a consistent
0600 file and verifies integrity; JSONL can rebuild a clean store. Current local
backups are demonstrated but have no Cloud-retention guarantee. No new standing
credential, service, paid API or infrastructure was introduced.

This retains source metadata across Cloud replacement, but **full live capture
is not yet qualified**. [Gate #69](https://github.com/baldbandit01/oikela/issues/69)
still requires authenticated owner transitions, complete executor/release adapters,
independent backup retention and an observed scheduled run before dispatch.

## Capture and generate reports

From a private source checkout, use a private directory on the selected retained
store. These commands are engineering examples, not an instruction to use an
ephemeral path as the only live record:

```sh
python3 -m engineering.retained_store --db /private/pilot/events.sqlite --repository baldbandit01/oikela pull
python3 -m engineering.capture --db /private/pilot/events.sqlite --repository baldbandit01/oikela --mode historical
python3 -m engineering.evidence --db /private/pilot/events.sqlite ingest /private/pilot/authenticated-events.jsonl
python3 -m engineering.retained_store --db /private/pilot/events.sqlite --repository baldbandit01/oikela push
python3 -m engineering.evidence --db /private/pilot/events.sqlite report --start 2026-12-07T00:00:00Z --end 2026-12-14T00:00:00Z --mode live --output /private/pilot/week-1
python3 -m engineering.evidence --db /private/pilot/events.sqlite export /private/pilot/events.jsonl
python3 -m engineering.evidence --db /private/pilot/events.sqlite backup /private/pilot/backup-new.sqlite
```

Choose the actual UTC window at execution; the dates above illustrate the weekly
format. The same report command is on demand or weekly. A native private reporting
task can restore this ref into a fresh managed workspace, capture read-only source
metadata, retain a batch and return a private scorecard. Its actual saved schedule,
URL and first-run qualification are recorded in PR #87. This grants no engineering
assignment authority. Persist successful poll checkpoints and report missed/partial
captures and gaps. Reporting and replay contain no dispatch calls. A reporting
outage cannot free a claim or retry a task launch. An independent durable
authorization/claim record remains a live-dispatch prerequisite.

The GitHub adapter automatically captures source snapshots, issue intake/closure,
PR opening/merge and retrievable check evidence. It never treats closure as
acceptance or labels as Ready authorization. Check-run metadata alone does not
identify the original submitted revision, Actions attempt or required check set;
those require exact-revision source registries. Missing ones create gaps. New
revisions cannot erase earlier failures. Current owner-attributed API activity is
ambiguous unless the source proves human action. The selected Issue authorization
transitions (or Project transitions if that route is chosen), actual
executor intervals, intervention/defect classifications, release download proof
and acceptance need their respective supported adapters or verified input events.
Correlations and first-revision/attempt registries must be present when canonical
events are first imported; conflicting enrichment is rejected rather than
rewriting an earlier observation. Keep unlinked historical records as gaps until
a separately evidenced correlation adapter is available. Successful poll
checkpoints are appended atomically; failed capture retains the prior checkpoint.
REST snapshots cannot recover every transient event between polls, so retained
authorization-event history, timeline, executor and release adapters remain
mandatory activation work. Native Issue status and labels are potential wake-ups,
not authorization inferred from a snapshot; see [dispatch alternatives](dispatch.md#issue-based-alternatives-december-12-follow-up).

Automatic output consists of `scorecard.md`, `scorecard.json`, `issues.csv` and
JSONL export from the same ledger. Internal evidence links stay in the private
export. Use a separate empty output directory with `--sanitized` for an allowlisted
Markdown view using opaque outcome numbers and aggregates; it emits no private
JSON/CSV or evidence links. Review before any external sharing, which is not
authorized by this assignment. The committed [sample](sample-scorecard.md),
[CSV](sample-issues.csv) and [export](sample-events.jsonl) contain synthetic data.

## Dictionary

All weekly windows are `[start, end)` UTC. Reports include issues entering Ready
in that window, outcomes merged/accepted in it regardless of intake, unfinished
age and per-issue lifetime history through the cutoff. Medians, nearest-rank p90,
sample sizes and individual values for fewer than ten observations expose small
samples. Implementation, research, documentation and qualification counts remain
separate. Reauthorization never resets first authorized Ready or deletes attempts.

| Measure | Rule and missingness |
|---|---|
| Refinement | Verified intake → Refined; Refined → owner Ready is separately labeled owner prioritization. Missing event time is unknown. |
| Start | First actual execution minus original Ready. Claimed, queued, failed start, blocked and actual execution remain distinct. |
| Delivery | Original Ready → final required verified PR merge, verified candidate download and valid acceptance, separately. Candidate publication is not deployment or download. All required PRs must be linked; incomplete linkage is a gap. |
| Throughput | Distinct issue outcomes merged and accepted in the window, not PR/check/attempt count. Reopening remains visible. |
| Concurrency | Peak overlapping actual execution intervals clipped to the window, ending on actual stop/block/final merge. Queue and blocked intervals do not count. Unknown interval endpoints limit the claim. |
| Blocks | Explicit block → resume/withdraw/abandon/accept intervals, including still blocked time through cutoff; causes alongside elapsed delivery. |
| Human intervention | Distinct request IDs for decision/access/clarification/rescue, deduplicated reminders; confirmed human interventions separately. Planned prioritization/acceptance is distinct from unplanned interruptions. Ambiguous account attribution is reported. |
| Effort | Only human-reported known minutes; category identifies refinement/review/troubleshooting/acceptance/rework. Setup/admin is separate. Confirmed zero is valid; no report is null, never zero. Coverage is shown; a report may cover only some categories. |
| First-pass CI | Eligible PRs whose first submitted revision/attempt satisfies every required check divided by eligible PRs with observed first attempt. Earlier failures remain; pending→success on the same attempt is distinguished from a retry. Missing/cancelled/skipped/pending/unknown required sets are shown separately. |
| Eventual CI | PRs with any complete passing observed attempt divided by PRs with observed attempts. Its denominator can differ when first-attempt evidence is missing. |
| Quality | Distinct confirmed defect IDs, classified product/test/infrastructure/changed requirement and before merge/acceptance/after acceptance. Failed checks alone are not defects. |
| Rework | First rejected validation / completed first validations in the window, plus retries, attempts, confirmed fixes, reopens after acceptance and rollbacks in per-issue history. Explicit correction events preserve original observations. |
| Requirements | Unique approved in-scope IDs with backlog, full implementation evidence and accepted evidence over one versioned inventory. Partial implementation is separate. Multiple links are flagged, never counted as multiple requirements; an orphan is an ID with no linked backlog. |
| Cost | Fixed subscription, separately billed usage, Actions, storage and infrastructure by unit and actual/allocated basis. Incremental cost per accepted outcome requires complete explicit window coverage for all five categories, a common currency and at least one accepted issue. Otherwise unavailable; allocated estimates are never added to actual spend. |
| Autonomy | Accepted issues with complete intervention records and no unplanned human intervention / accepted issues with complete records. Show stalled, failed, queued and rescued work too; absent comments do not prove autonomy. |

Acceptance requires verified original scope/criteria and an identified human or
an explicitly permitted engineering-only automated verifier. Participant tests
cannot be accepted automatically. Human effort can be supplied once at validation
or in a private daily batch; no timesheet or additional engineer status report is
required. Unknown actual spend and human effort remain visible from day one.

Before activation, inventory open work and approved requirement IDs with immutable
source revision, measurement UTC start, backlog coverage and original acceptance
rules. Backfill only verifiable events; preserve timing and attribution gaps. The
current baseline capture is pre-pilot evidence. The first reliable **live**
measurement date is the recorded start of a retained, demonstrated capture system,
before the first separately authorized live assignment—not issue creation.

Use the [matched comparison template](comparison-template.md) before claiming
comparative performance. No enterprise savings or provider superiority is inferred
from this Oikela pilot.
