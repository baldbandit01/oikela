# Dispatch proposal and demonstrated boundary

**Paused.** [Implementation gate #58](https://github.com/baldbandit01/oikela/issues/58)
and [activation decision #67](https://github.com/baldbandit01/oikela/issues/67)
retain the owner’s authority. The model in
[dispatch_model.py](../../engineering/dispatch_model.py) cannot launch a
process, call an AI service, modify GitHub or operate on product work.

## Capability evidence, December 12, 2026

| Option | Verified capability and limit | Disposition |
|---|---|---|
| Native Codex Cloud | Official [Codex README](https://github.com/openai/codex/blob/main/README.md) distinguishes Codex Web from CLI and documents ChatGPT-plan sign-in. This session exposes no callable `create_remote_task`, `start_task_turn`, task read/list or executor cancellation API. The Codex Tasks skill describes them, but tool discovery found none. | Preferred if a supported managed start/read/reconcile/cancel interface becomes available. A skill description is not a callable capability. |
| GitHub Issue assignment | GitHub supports issue assignment, but assigning an ordinary account is not evidence that a Codex Cloud implementation task starts. No supported Codex agent assignee/start contract is exposed here. | Do not substitute labels, @mentions or an invented bot for verified execution. |
| Codex GitHub Action | Official [action README](https://github.com/openai/codex-action/blob/main/README.md), reviewed blob `639e7ee9e3fe282ef87df86a77d2fd76025a47bf`, documents an API key or GitHub OIDC mapped to an OpenAI service account and a Responses API proxy. | This does not establish subscription-backed execution. API authentication/billing is separate. No API key, federation or paid consumption activated. |
| Issue status / label events | REST returns #58's native Issue status as Backlog (ID 2). GraphQL exposes `status`, `viewerCanSetStatus` and seven `planningStatuses`. Official GitHub docs describe `issues: status_changed` in preview and established `labeled` / `unlabeled` events. | Projects access is unnecessary for an Issue-based trigger. No status was changed or trigger installed during this investigation. See the alternatives below. |
| Projects GraphQL / webhooks | Current GitHub identity can manage Issues and source, but Projects queries remain forbidden. A Project status is not proof of who authorized it. | Optional board configuration remains blocked; it is not a prerequisite for Issue-based dispatch. Do not request broader credentials merely to display a board. |
| Scheduled reconciliation | Native ChatGPT automations support managed reporting schedules; the private JSONL ref can restore evidence into a fresh workspace. Current schema provides no verified Project event or atomic two-worker execution/cancel contract. | Reporting may reconcile source metadata and return a scorecard; it cannot authorize or start engineering. Actual saved reporting status is recorded in PR #87. |
| Managed scheduled worker | The saved reporting task demonstrates schedule configuration with a managed environment; its first scheduled execution has not been observed. A separate worker could read Issues and perform authorized work directly within its scheduled turn. | Research this route without assuming a separate remote-task launch API is necessary. Qualify actual execution, retained claims, interruption, withdrawal, run identity and entitlement before activation. Start with one worker if only one can be demonstrated safely. The reporting task remains reporting-only. |
| Authenticated CLI on Actions | ChatGPT sign-in can use plan entitlement in supported CLI use. That does not establish permission to copy a browser/session credential into unattended Actions, nor a managed Cloud execution API. | Do not export personal session credentials or assume available quota, noninteractive execution or billing limits. |

Direct retrieval of the current OpenAI Cloud/auth/pricing/integration documentation
was blocked by the selected computer’s outbound policy (proxy 403). GitHub-hosted
official sources were accessible. Exact current account quotas, rates and native
Cloud trigger support remain unverified. These are limits of the available
integration and evidence, not a claim that the platform universally lacks them.
Do not create a financial commitment to work around them.

## Issue-based alternatives, December 12 follow-up

Use connectors, APIs and CLI only, as required by the owner across this project.
No browser fallback, browser-session export or new credential is authorized.
The earlier profile Projects link was an access destination, not evidence of a
configured or accessible Project. Rechecking GraphQL still returns FORBIDDEN.

Read-only repository probes establish these narrower facts:

- `GET /repos/baldbandit01/oikela/issues/58` returns
  `status: {id: 2, name: "Backlog", category: "backlog"}`. GraphQL lists
  Backlog, Todo, In progress, In review, Done, Not planned and Duplicate.
  No native Ready status was found. GraphQL advertises permission to set status;
  that is not a tested mutation or owner authorization.
- Existing label event `39111969669` names owner account ID `361666911` as actor
  **and** `performed_via_github_app.id: 1144995` (the Codex connector). This is
  concrete evidence that owner-login checks would admit agent changes. Reject
  engineering-app events. A missing app field alone does not prove human action;
  an owner-controlled source still needs qualification.
- Existing source workflows can be listed, but the Actions administration
  permissions endpoint returns 403. No administrative change is needed to
  research or propose an ordinary repository workflow. No new workflow was run.
- Native automation tools here expose schedules, but no callable webhook-schema
  discovery or trigger configuration. Do not claim that a GitHub webhook can
  directly wake a native managed task through this session's tools.

GitHub's official [Issue status guide](https://github.com/github/docs/blob/9fb65586695730468eb620cc391d312f00094793/content/issues/tracking-your-work-with-issues/using-issues/issue-status-webhooks-and-workflows.md)
and [Actions event reference](https://github.com/github/docs/blob/9fb65586695730468eb620cc391d312f00094793/content/actions/reference/workflows-and-actions/events-that-trigger-workflows.md)
describe native status events. Match the configured status **ID**, not its name.
Statuses also change automatically on assignment, closure and linked PR changes;
Todo is not automatically equivalent to owner Ready. For a status event,
`status` and `changes.status.from` describe the saved transition, while
`issue.status` can already describe a later state. Deliveries can be duplicated,
stale, missed or out of order. Re-fetch current state and preserve source history;
never invent transition time from a poll or use current status alone as authority.

| Route | Useful action and remaining qualification |
|---|---|
| Issue event → GitHub Actions | `issues: types: [labeled, unlabeled, edited, closed, reopened]`, or preview `status_changed`, can wake a least-privilege preflight/measurement workflow. A qualified explicit owner `stage:ready` transition could supply intent without adding another tracking field. Existing labels remain informational until a trusted adapter and separate activation are approved. An Action wake-up does not itself provide subscription-backed Codex execution. |
| Scheduled managed worker → Issue API | A separately configured managed turn can poll event history plus current state and do work itself after a durable claim. This avoids assuming an unavailable remote task creation API. Polling adds latency and must record gaps, not synthesize authorization. Prove run identity, crash/withdrawal handling and retained exclusion before activation. This is an unqualified alternative, not an enabled worker. |
| Authenticated external webhook → executor | A supported receiver could validate delivery authentication, retain transitions and launch a supported executor. It adds a service/credential boundary and is unnecessary if the simpler routes qualify. No service, GitHub App or paid API was provisioned. |

Prefer the smallest qualified Issue-based route; keep Projects for optional
sequencing views. First demonstrate a controlled **non-authorizing** event and
retained observation, then trusted owner intent, duplicate/stale delivery,
scope edit, withdrawal and worker interruption. Keep capture before claims and
claims before effects. Fixture flags are not production authentication. No
trigger, worker or real Ready transition is activated by this proposal.

## Proposed live protocol

This section describes the future unattended human Ready route. The separate
[in-turn standing assignment](../decisions/adr-bounded-delegation.md) permits
eligible A/B selection inside an already authorized execution context; it is
not a live dispatch adapter. Any future unattended delegated route needs a
distinct authenticated mandate and work record at step 1. Steps 2–6 still
apply. Keep both unattended routes paused. Never feed a delegated record into
the human verifier.

Use a retained private transactional ledger and a supported managed executor.
Authenticate the human owner separately from the engineering principal.
The current GitHub connector acts under the owner’s login; checking that login
or repository permission alone cannot distinguish an agent API call from a human.
The live adapter must prove event provenance and prevent the engineering
credential from authorizing its own Ready transition. Ambiguous attribution
fails closed. Broadening credentials is not an acceptable substitute.

1. Authenticate the source event; verify repository/issue identities (and Project
   identity only when that source is selected),
   human-owner eligibility, actual Ready transition, scope snapshot and status.
   Preserve occurrence/observation timestamps and any polling uncertainty.
2. Verify dependencies are accepted, scope still matches, required C/D decisions
   cover this action and retained measurement capture is operational. Record the
   authorization before a durable atomic claim. Default to two assignments per
   repository. Lock overlapping paths/components conservatively; unknown scope
   takes a repository-wide lock.
3. Persist the unique repository/issue/authorization-cycle claim and execution
   idempotency key before task start or in-turn implementation. Update the chosen
   Issue workflow mirror using the engineering identity, without granting Ready.
   If a workflow mutation or task launch is ambiguous, retain
   the claim and reconcile by exact key. Do not repeat a blind task creation.
4. Start a current isolated task branch/checkout, bind the original criteria and
   governance, implement, verify and open/maintain the PR. Honor the repository’s
   full exact-candidate review/check requirements and C/D boundaries. A model or
   successful CI badge does not waive them.
5. Revalidate authorization and scope before consequential effects, integration
   and distribution. Withdrawal stops new work and requests cancellation; retain
   evidence and locks until the executor is proven stopped. A timeout alone never
   proves abandonment. Confirmed absence permits a recorded failed start and a
   deliberate new attempt; it does not silently renew owner authority.
6. Record review, merge, publication, verified downloads, deployment and validation
   separately. Existing private-alpha automation governs eligible experimental
   distribution. Acceptance against original criteria determines completion.
   Reopen/rework preserves original elapsed time and creates explicit history.

Use one kill switch in retained trusted configuration. Default paused on an
unknown configuration, identity, authorization event, scope, measurement store or
executor outcome. Reporter/replayer permissions must not include task start.

## Qualification and smallest activation dependencies

The isolated model demonstrates duplicate prevention, dependency and C/D gates,
component overlap, two concurrent process claims, paused operation, measurement
gate, unverified/agent Ready rejection, withdrawal and recovery of an unknown
launch without creating another assignment. See [verification](verification.md).
The [disposable process replay](../../tests/test_dispatch_process_replay.py)
hard-stops a local child after a claim, with and without a synthetic effect.
Fresh processes reuse the retained SQLite claim, suppress duplicate effects,
hold an overlapping assignment, and deny replay after withdrawal. A bound
execution requires confirmed stop; an unbound failed start requires exact-key
absence. This tests local process interruption only. It does not authenticate
an owner, cancel a managed Cloud run, prove durable off-workspace retention,
or authorize unattended dispatch.
An additional local gate pauses an effect-capable child immediately after
claim. Withdrawal before executor binding makes the resumed child skip its
first effect; the control path writes once. This covers that specific ordering,
not an external effect already in progress. A separate replay now hard-stops a
child after a bound synthetic effect, then uses fresh processes to withdraw,
reject replay and competing claims, refuse an unknown, mismatched, absent or
accepted outcome, and release the slot only on the matching `stopped` fixture
observation. The effect counter stays at one. The fixture supplies that stop
observation; it does not read a managed executor or prove cancellation of an
external effect. Live cancellation, authenticated readback and off-workspace
claim recovery remain unqualified under #58/#104.

Before live activation, qualify the selected Issue or Project event source, a supported
managed subscription execution route with exact-key reconciliation and safe interruption, a
separate human-owner authorization signal, complete live measurement adapters,
independent backup retention and observed scheduled reconciliation. The retained
private data ref and clean-store recovery are demonstrated. Verify current entitlement,
usage limits and incremental billing. A scheduled in-turn worker needs demonstrated
run/claim reconciliation and withdrawal boundaries; do not assume a separate task
launch interface is required or that unobserved runs succeeded. Demonstrate the complete live adapters on
controlled issues, including failed start and withdrawal, then obtain the owner’s
separate activation. If no such subscription route exists, deliver the limitation
for decision; a budgeted API alternative would need separate authorization.

No unattended product assignment was started, no paid API consumed, no real Ready
transition created and no implementation authority inferred from issue contents.
