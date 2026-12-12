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
| Projects GraphQL / webhooks | Current GitHub identity can manage Issues and source, but Projects queries are forbidden. A Project status is not proof of who authorized it. No supported Project-event webhook schema is callable in this session. | Obtain scoped existing-Project access and authenticated event evidence; do not relax owner checks. |
| Scheduled reconciliation | Native ChatGPT automations support managed reporting schedules; the private JSONL ref can restore evidence into a fresh workspace. Current schema provides no verified Project event or atomic two-worker execution/cancel contract. | Reporting may reconcile source metadata and return a scorecard; it cannot authorize or start engineering. Actual saved reporting status is recorded in PR #87. |
| Authenticated CLI on Actions | ChatGPT sign-in can use plan entitlement in supported CLI use. That does not establish permission to copy a browser/session credential into unattended Actions, nor a managed Cloud execution API. | Do not export personal session credentials or assume available quota, noninteractive execution or billing limits. |

Direct retrieval of the current OpenAI Cloud/auth/pricing/integration documentation
was blocked by the selected computer’s outbound policy (proxy 403). GitHub-hosted
official sources were accessible. Exact current account quotas, rates and native
Cloud trigger support remain unverified. These are limits of the available
integration and evidence, not a claim that the platform universally lacks them.
Do not create a financial commitment to work around them.

## Proposed live protocol

Use a retained private transactional ledger and a supported managed executor.
Authenticate the human owner separately from the engineering principal.
The current GitHub connector acts under the owner’s login; checking that login
or repository permission alone cannot distinguish an agent API call from a human.
The live adapter must prove event provenance and prevent the engineering
credential from authorizing its own Ready transition. Ambiguous attribution
fails closed. Broadening credentials is not an acceptable substitute.

1. Authenticate the source event; verify repository/Project/issue identities,
   human-owner eligibility, actual Ready transition, scope snapshot and status.
   Preserve occurrence/observation timestamps and any polling uncertainty.
2. Verify dependencies are accepted, scope still matches, required C/D decisions
   cover this action and retained measurement capture is operational. Record the
   authorization before a durable atomic claim. Default to two assignments per
   repository. Lock overlapping paths/components conservatively; unknown scope
   takes a repository-wide lock.
3. Persist the unique repository/issue/authorization-cycle claim and execution
   idempotency key before task start. Move the Project to In Progress using the
   engineering identity. If Project mutation or task launch is ambiguous, retain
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
unknown configuration, identity, Project event, scope, measurement store or
executor outcome. Reporter/replayer permissions must not include task start.

## Qualification and smallest activation dependencies

The isolated model demonstrates duplicate prevention, dependency and C/D gates,
component overlap, two concurrent process claims, paused operation, measurement
gate, unverified/agent Ready rejection, withdrawal and recovery of an unknown
launch without creating another assignment. See [verification](verification.md).

Before live activation, provide scoped access to the existing Project, a supported
managed subscription executor with exact-key reconciliation and cancellation, a
separate human-owner authorization signal, complete live measurement adapters,
independent backup retention and observed scheduled reconciliation. The retained
private data ref and clean-store recovery are demonstrated. Verify current entitlement,
usage limits and incremental billing. Demonstrate the complete live adapters on
controlled issues, including failed start and withdrawal, then obtain the owner’s
separate activation. If no such subscription route exists, deliver the limitation
for decision; a budgeted API alternative would need separate authorization.

No unattended product assignment was started, no paid API consumed, no real Ready
transition created and no implementation authority inferred from issue contents.
