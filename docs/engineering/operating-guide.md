# Product backlog and engineering pilot

[Backlog and coverage index](https://github.com/baldbandit01/oikela/issues/14) · [Owner decisions](https://github.com/baldbandit01/oikela/issues?q=is%3Aopen+label%3Akind%3Adecision) · [Private alpha qualification](https://github.com/baldbandit01/oikela/milestone/1)

The December 20 [standing owner amendment](https://github.com/baldbandit01/oikela/issues/67#issuecomment-7900613236)
authorizes eligible Class A/B engineering selection and integration in the
current authorized execution context, including the wider backlog. It does
not activate unattended dispatch or automatic Ready transitions. The dispatch
pilot remains paused.

## Owner workflow

[Bounded A/B delegation](../decisions/adr-bounded-delegation.md) is active for
in-turn selection under the standing owner assignment. Step 3 describes a
separate future unattended dispatch route; no issue is grandfathered into
delegated Ready. An agent's issue comment or status edit does not become an
owner Ready event.

1. Review the outcome, original acceptance criteria, dependencies, complexity
   and any Class C/D decisions. Recommended priority is advice, not authority.
2. Let engineering refine independently. Resolve only the affected consequential
   decision; unrelated refinement can continue. Keep durable decisions in ADRs.
3. After activation prerequisites pass and activation is separately authorized,
   an authenticated human-owner transition into **Ready** authorizes only the
   recorded scope. A label, assignee, issue comment or current status alone is
   insufficient. Material scope changes require renewed authorization.
4. At validation, acceptance must identify the verifier and original criteria.
   Merge, publication, issue closure and silence do not imply acceptance.
   Human walkthroughs need actual human evidence.
5. Optionally report effort in one private response or a daily batch, for
   example: “#24 accepted, 6 min review, 12 min testing, 0 rescues.” The agent
   translates confirmed observations into events. Missing entries stay unknown;
   a timesheet is never required to dispatch. Corrections append linked events.

Pause must stop new claims and reconcile already running work. Withdrawal
requires cancellation/readback and prevents integration or new external effects;
never discard an uncertain claim to make room. Existing experimental release
policy remains independent of Ready, merge and acceptance.

## Issue workflow and optional Project configuration

Use supported connectors, APIs or CLI only throughout this project; no browser
fallback. Issue status can be read independently of Projects. The follow-up
[capability investigation](dispatch.md#issue-based-alternatives-december-12-follow-up)
demonstrates native Issue statuses and documents status-event and label-event
routes plus managed polling. Projects are optional for dispatch. No trigger or
worker is activated, and existing workflow labels remain informational.

The existing Project is linked to the repository. Both user and repository
Projects v2 queries returned `Resource not accessible by integration`. Its name,
exact URL, fields, views and automatic status
rules could not be inspected. No replacement Project was created and no view
or field change is claimed. The repository uses native parent and blocking
relationships plus informational `stage:*`, `kind:*` and `priority:*` labels
for current tracking. Labels grant no execution authority. This board-access
gap must not block an independently qualified Issue-based dispatch route.

After access is available, inventory and preserve existing items, field IDs,
views and automations. Reuse the existing **Status** field and add only missing
options: Backlog, Refinement, Awaiting Decision, Refined, Ready, In Progress,
In Review, Ready for Validation, Done, Blocked. Preserve assignments and current
values; never migrate an item automatically into Ready. Disable or adjust any
automation that would move work to Ready without verified owner action or mark
Done on merge. Test a controlled fixture before real items.

Use existing labels for type and recommended priority, existing milestones for
release progress, and issue relationships for dependencies. Add no redundant
tracking fields. Configure these views using actual field IDs/options:

| View | Selection and arrangement |
|---|---|
| Owner priorities | Open non-parent issues; group Status; sort recommended priority; show milestone and blockers |
| Engineering | Refined/Ready/In Progress/In Review; show dependencies and assigned execution |
| Decisions | Awaiting Decision or `kind:decision`; distinguish immediate and future decisions |
| Dependencies | Blocked items and native blocking relationships; show missing operational allocations |
| Milestone progress | Group existing milestone, then Status; no due dates invented |
| Research and qualification | `kind:research` or `kind:qualification`; preserve evidence limits |
| Household acceptance | Qualification and Ready for Validation; expose verifier, original criteria and linked acceptance evidence in the issue |

View/filter availability and preservation must be checked in the actual Project;
this table is a configuration plan, not an assertion that views exist.

## Keep it maintainable

Search all Issues and PRs before creating work. Use parent issues for outcomes,
independent children for deliverables and explicit blocker links. Reuse Incus
#3 / draft #5 and independent Oikela Connect research. Proposals remain proposals.
Do not turn trivial implementation details or completed historical work into
new assignments. Keep requirement IDs, evidence and acceptance in each scope.
Update the index and requirement inventory when scope or requirements change.
Never merge the research draft merely because it appears in the backlog.

[Coverage assessment](coverage.md) is a dated reconciliation, not a second task
tracker. Current assignments and recommended sequence live in GitHub. New
strategy, public-readiness and nightly-qualification issues created during the
reconciliation are linked to their owning parents without duplicating them.

Use [measurement](measurement.md), [dispatch capability evidence](dispatch.md)
and [verification](verification.md) before proposing activation.
