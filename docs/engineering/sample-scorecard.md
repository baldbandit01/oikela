# Engineering pilot scorecard

Cohort: **dry_run**. UTC window: 2026-12-12T09:00:00Z to 2026-12-12T11:00:00Z (exclusive).

Fixture results are demonstrations, not live throughput, savings or household acceptance.

Authorized entering window: 2; merged outcomes: 1; accepted outcomes: 1; unfinished: 1; peak actual execution: 1.

First-pass CI: 0/1; eventual CI: 1/1. Missing/check states: {"failure":1}.

Known reported human minutes: 12; reporting coverage: 1/2. Missing effort remains unknown.

Autonomy: 1/1; first-validation rejection: 0/1.

| Outcome | Type | State | Start min | Merge min | Accept min | Unfinished age min | Blocked min | Reported human min |
|---|---|---|---:|---:|---:|---:|---:|---:|
| Outcome 1 | implementation | accepted | 5.0 | 60.0 | 90.0 | inapplicable | 0.0 | 12 |
| Outcome 2 | implementation | queued | unknown | unknown | unknown | 120.0 | 0.0 | unknown |

Timing distributions (all recorded authorized outcomes, including blocked time):

- intake_to_refined_minutes: n=0, median=unavailable, p90=unavailable, small-sample values=[].
- owner_prioritization_minutes: n=0, median=unavailable, p90=unavailable, small-sample values=[].
- start_minutes: n=1, median=5.0, p90=5.0, small-sample values=[5.0].
- merge_minutes: n=1, median=60.0, p90=60.0, small-sample values=[60.0].
- download_minutes: n=1, median=67.0, p90=67.0, small-sample values=[67.0].
- acceptance_minutes: n=1, median=90.0, p90=90.0, small-sample values=[90.0].

Work types (kept separate): {"implementation":{"accepted":1,"authorized":2,"merged":1}}

Distinct confirmed defects: 0. Failed checks alone are not defects.

Requirements inventory: 0; backlog/implementation/accepted: 0/0/0.

Costs: unavailable; cost per accepted outcome unavailable. Fixed subscriptions, incremental usage and allocation estimates remain separate.

Internal evidence IDs/links remain in the private event export. This view omits identities, prompts and internal URLs.

Missing events and uncertain attribution limit conclusions. No absence of feedback, merge or issue closure is acceptance.
