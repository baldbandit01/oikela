# The Six-Month Test

**Question** · Can people go about their lives while the household stays
usable, protected and recoverable, even when no one checks an admin page?

**Evidence status** · Proposed measurement protocol for the
[owner-directed outcome](decisions/adr-six-month-test.md).
[Backlog #129](https://github.com/baldbandit01/oikela/issues/129) remains open.
No study has been run under this protocol. Use only separately authorized
participants, data and environments. Never manufacture a household outage.

## Start with people and a baseline

1. Observe the same ordinary tasks with an owner unfamiliar with administration
   and a capable owner who declines it. Record skill, willingness, role and
   actual helper separately. Include member and authorized successor tasks.
   An enthusiast can reveal defects but cannot stand in for either group.
2. Ask what happened the last time a device, subscription or backup failed.
   Record who fixed it, time, cost, convenience they would miss and what would
   make them leave. Compare similar tasks with their current service. Keep
   disconfirming cases and people who decide to stay with it.
3. Record the uncoached first attempt, abandoned steps, accessibility needs,
   site preparation, outside help and who paid. Keep assisted setup visible.
   Record versions, provider, app set, storage, access, declared maintenance
   policy, expected protection frequency and independently checkable evidence.
   Declare the observation window and failure criteria before starting.
   Set context-specific limits for repeated prompts, effort and lost access
   against the baseline and household expectations. Publish how they were
   chosen. Do not choose limits after seeing results.
4. Start six consecutive calendar months at verified usable handoff. Keep setup
   results separate. Track normal use, changes of version and configuration,
   departures and gaps. Do not reset the clock to erase a failed attempt.
   Report household count and time observed per profile, including withdrawals.

## What to observe

Use ordinary activity and consented evidence. For events that do not occur,
run separate, labeled synthetic drills when authorized. Report missing coverage.
Use safe test content and keep the source intact.

| Event | What the household experiences | What the verifier checks |
|---|---|---|
| App update or certificate renewal | Keep using the service without scheduling a job. | Verify version, trusted sign-in and useful reads. On failure verify safe rollback or a specific next action. |
| Backup destination disappears and returns | Learn which changes are at risk when action is needed. No manual receipt refresh. | Preserve the last good point, retry, confirm coverage and distinguish capture time from later verification. |
| Storage grows or fills | Understand what still fits, cost, alternatives and consequences before spending. | Preserve core headroom and last usable backups. Check that warnings arrive in time to act. |
| Internet, private access or name service fails | Know what still works locally and how to reconnect. | Test local access, restored remote access and unchanged authorization without exposing new services. |
| Phone replaced or password forgotten | Use another authorized device and normal recovery instructions. | Verify restored access and denial to a revoked device or session. Record reliance on the old phone. |
| Photos breaks or a backup worker disappears | Sign in, use the core and see accurate coverage per service. | Check fresh core protection, preserved originals, safe resumption and respect for an intentional stop. |
| Accidental deletion or a changed sharing decision | Recover a known item without undoing unrelated changes. | Compare contents and metadata. Check current access, revoked links and any omissions. |
| Owner unavailable or another person helps | A member stays a member. Only an authorized successor takes over. | Verify scope, privacy, independent access and all work done by the helper. |

## Record work wherever it happens

For each event record time, trigger, symptoms, automatic attempts, action
requested, actor, minutes of effort, repeated prompts, help, cost, lost use,
exposure window and independently observed outcome. Preserve the first failure
and later repair separately. Keep raw evidence private. Use redacted counts
and durations per household and per observed month. No centralized telemetry
is required.

| Classification | Example | Treatment |
|---|---|---|
| Ordinary use or elective inspection | Share an album or voluntarily inspect logs. | Count separately from required work. |
| Necessary choice or physical action | Authorize sharing, buy capacity, replace a failed drive or reconnect a cable. | Count effort and repeated prompts. Check comprehension and whether the person can safely decline. |
| Avoidable technical work | Refresh receipts, edit DNS or restart a daemon to restore normal use. | A required intervention fails the independent path even if the owner fixes it in seconds. |
| Hidden support | A family member, vendor or engineer repairs the service off-screen. | Record who did what. A supported managed result cannot certify unaided operation. |

For example, buying a larger drive is a legitimate decision. Having to discover
the correct mount point and edit a configuration file afterward is a product
failure. A reminder loop after the owner already acted counts as wasted effort.

## End with proof

Use one known synthetic change within claimed coverage, one later change and
an access revocation. Hold the expected results independently. On a clean device
use only the access and materials the household was told to retain, including
any normally guided rotation. No engineer-supplied receipt, old workstation,
hidden credential or last-minute export. Ask what is protected, what might be
missing and what to do next. Check the answer against the independent record.

On isolated replacement resources, verify a usable restored service, original
read, metadata, retained denials and a new verified backup containing another
change. If newer authorization history is uncertain, restrict affected access
pending review. Record elapsed time to core use, content availability and
renewed protection. Link matching recovery evidence by version and profile.

## Report per household, then compare profiles

- **Pass proposed** when six months are observed, services and protection are
  independently accounted for, routine technical chores and required technical
  rescues are both zero, no loss of coverage went silently undetected, and the
  final check succeeds within the declared effort and availability limits.
  Report legitimate decisions and burden even on a pass.
- **Fail** when a required outcome fails, repeated decisions or downtime
  exceed those limits, technical work is necessary or the
  household receives false reassurance. A later fix does not erase that result.
- **Inconclusive** when observation is incomplete, an essential check is missing,
  comparison limits were never set or an apparent success depends on unobserved
  help. Retain known failures.
  Silence, synthetic time, inactivity and a short pilot cannot earn a pass.

Publish limitations with any claim. A result for a core-only home cannot qualify
Photos. Distinguish elapsed experience from drills, and report both profiles
without averaging away a failure. This does not replace the [Lake Test](decisions/adr-lake-test.md),
[minimum ownership journey](household-ownership-qualification.md), physical
loss, succession, accessibility, scale or independent exit evidence.

## Check a redacted record locally

Use the [offline reviewer](../engineering/six_month.py) to find missing
evidence and keep failures visible. It does not collect observations or
award a pass. Try the [invented exercise](engineering/six-month-drill.json)
from the repository root.

```sh
python3 -B engineering/six_month.py < docs/engineering/six-month-drill.json
```

The exercise records 15 minutes of owner effort, 8 minutes of engineering
help, 4 repeated prompts and a silent protection lapse. The later inspection
doesn't erase the earlier failure. The drill contributes zero observed days.
These numbers and limits are examples only.

### Preparing a record

Use one input per household and mode. Keep real files and reports private,
outside the repository. No names, addresses, account IDs, free text or raw
logs belong here. The checker takes only the fields in the example. Keep
the approved study plan, consent, independent evidence, actual devices,
versions, changes and reasons for judgments separately. No new participant
check-ins are needed to run this tool.

- Use `unfamiliar` or `declines-admin` for the owner profile and `core` or
  `photos` for app coverage. Keep `independent`, `managed` and `drill` records
  separate. Record setup as `unassisted`, `assisted` or `unknown`. Mark
  `baseline` true only if the separate comparison is available. Preserve
  withdrawals and never restart the record after a failure.
- Use local calendar dates. This proposed convention starts each month on
  the handoff day, or the last day of a shorter month. January 31 leads
  to February 28 or 29, then March 31. Periods include the start and
  exclude the end. Split periods at any change of evidence. A day counts
  only after it ends on the review computer. Check its date and time zone.
  The limits date must precede handoff at this precision. Supply `null` for
  absent limits. The checker cannot authenticate when a decision was made.
- Periods must not overlap. Use `observed`, `inactive` or `unknown` for use
  and `checked`, `silent-lapse` or `unknown` for protection. Mark
  `help_known` only when outside assistance is accounted for. A confirmed
  silent lapse is an observed failure even if the household was inactive.
- Use one event per action. Keep the first failure and subsequent repair.
  Use the [listed categories](../engineering/six_month.py) for actors,
  work and triggers. Record outcomes as `checked`, `failed`,
  `false-assurance`, `abandoned` or `unknown`. A required technical chore
  or rescue counts regardless of who did it. Attribute effort to each
  person, but count each repeat prompt, expense, minute of lost service
  or exposure only once. Split overlapping intervals before entry. Use
  one currency in minor units. Use `null` for an unknown count.
- For the final checks use `checked`, `failed` or `unknown`. Only mark a
  check verified with independent evidence. The checklist covers clean
  device, retained access, latest defensible point, known change, loss
  window, exclusions, revocation, usable service, original, metadata and
  renewed backup. Record timing and the tested version separately.

### Reading the result

Read failures, gaps, triggers without checked outcomes and monthly coverage
together. Unknown counts leave lower bounds. Known totals above a declared
limit remain failures. Incomplete periods and missing final checks stay
visible. Review missing trigger coverage against the profile and report
drills separately. A managed observation cannot qualify independent use.
A successful command means the input was readable. Even a complete record
needs a human verifier to check the underlying evidence and any omissions.
