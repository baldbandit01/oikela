# Working together on Oikela

The [December 26 owner decision](https://github.com/baldbandit01/oikela/issues/67#issuecomment-8107213820) applies to this repository only. Follow [AGENTS.md](../../AGENTS.md), [contribution rules](../../CONTRIBUTING.md) and the [review decision](../decisions/adr-authorized-development.md). Track readiness in the [identity and kickoff checklist](https://github.com/baldbandit01/oikela/issues/242). No assignment here starts a worker.

## Scope and operating boundary

Use the owner's standing delegation in an active authorized engineering session. Verify the specific action's actor and authority; block only an unsupported operation. Preserve actual owner pauses and stop instructions. The owner can adopt this agreement and resume the affected sessions together, without separate approval for backlog reconciliation.

Operational access belongs to the named recipient and scope. Never inherit a peer's grants, infrastructure sessions or private evidence. Keep repository administration, spending, releases, new access, live operations and Class C/D decisions reserved. Preserve #58 and #67 owner gates for unattended dispatch and consequential operational activation; these do not require a second decision for ordinary authorized A/B work in an active session. No automatic Ready transition or additional persistent worker.

## Independent identities and standing delegation

When the owner adopts this agreement, Alex (Codex) and Chad (Antigravity) have standing authority for eligible, reversible Class A/B reconciliation, implementation, cross-review and integration in their authorized active sessions, subject to the applicable controls. Routine work does not require another owner decision per phase, ticket or PR. Honor explicit pauses and withdrawals; resuming paused sessions or activating unattended dispatch is an operational action, not something this document, a timer or a comment can do on its own.

Use `oikela-alex[bot]` (actor ID 374143204) or `oikela-chad[bot]` (actor ID 374532465), as appropriate, through the approved scoped publisher. A bounded rehearsal demonstrated an independently attributed PR and advisory peer review. Verify the actor, repository, permitted operation and privacy-safe commit metadata before each write. Never use the owner's credential as fallback or claim that a marker proves identity. If one operation or capability is unavailable, hold that action and continue independent eligible work. No additional global approval is needed for a supported, authorized action.

### Reconcile the existing queue

Make a one-time disposition sweep of every open PR, including historical shared-account work: merge-ready, needs correction or re-review, superseded, or blocked with a clear next action. Recover implementation provenance from trusted assignments, remote history and separate run records; do not rewrite historical authorship or infer independence from a branch or heading. Obtain fresh independent App-attributed review of the current diff. Use applicable specialist scrutiny. Preserve useful evidence and existing refs. Close superseded work only when the replacement and authorization are established; age alone is not a reason.

Prioritize the sweep before new features. Once dispositions are recorded, continue eligible work without waiting for every PR to merge or every blocker to clear. Keep one active implementation and at most two review-ready waiting PRs per engineer across assigned repositories; separately recorded blocked work does not consume a review-ready slot. Do not create duplicate PRs or claims. Explicitly authorize a narrowly scoped legacy branch correction route rather than letting agents write one another's old branches.

### Integrate without a founder handoff

The independent non-author peer may integrate eligible A/B work under the same standing delegation once the scoped integration operation is qualified for the repository. Recheck exact head, current base, real review provenance, applicable specialists, required tests/hosted checks, resolved findings and existing protections; serialize integration and confirm resulting main. A COMMENT is advisory evidence, not an APPROVE review; preserve any actual formal approval requirement. Hold the individual merge on missing evidence, drift or an unavailable integration route, not the whole queue.

Before unattended integration, qualify denial of self-review, stale revisions, missing or failed checks, unauthorized scope and pauses; establish a working withdrawal and reconciliation mechanism. Restrict native owner-credential write access so engineers cannot bypass the scoped path. Private repositories without enforceable rulesets require a verified compensating integration gate before enabling autonomous merges. This does not authorize repository visibility changes, new subscriptions, protection bypass, deployment or live operations.

### Owner exceptions

Keep routine coordination on GitHub. Notify the owner only for an actual consequential Class C or operational Class D decision, material unresolved disagreement after two substantive rounds, missing capability or required evidence that cannot be obtained within scope, credential/identity mismatch, or exhausted capacity with no eligible handoff. State the decision, impact, recommendation and what can continue. No repetitive progress notices or requirement to obtain approval simply because a routine PR is ready.

## Select one outcome

1. Read current main, active assignment, #14, #67 and the latest verified handoff. Preserve existing branches, worktrees, PRs and the #145 recovery ledger. Address unfinished work and review findings first. Keep #193 and #194 coordinated. Record unrelated work on its own issue.
2. Both peers can select, implement, test, cross-review and integrate eligible A/B work within the standing active scope, subject to the specific action's gate. Prefer Alex for host preparation, platform, storage, networking and recovery. Prefer Chad (Antigravity) for consumer UI, onboarding and app integrations. Both cover tests, defects and documentation. Either may cover eligible work when capacity changes.
3. Confirm dependencies, available authority and an independent review path. Claim the issue with scope, acceptance evidence sought, owned files or components, base SHA and reviewer. Recheck GitHub before writing and pushing. One implementation per engineer and one writer per outcome. Concurrent outcomes require disjoint ownership and agreed interfaces, examples and failure behavior. Serialize incompatible changes.
4. Earliest eligible GitHub claim wins. Break equal timestamps by sole domain lead, then lower comment ID. Preserve competing work separately. Reconcile ambiguous claims before proceeding. A peer may review independent work while awaiting feedback.

## Hand off without losing work

Use the issue before a PR exists and the PR thereafter. Record the outgoing and incoming roles, full head and current main SHAs, verified remote branch, PR, scope, evidence, gaps, unresolved reviews and next action. Distinguish local tests, hosted checks, simulation and live observations. Keep sensitive evidence private.

Use a short heading and one final machine-readable comment marker, compatible with the website convention. Replace example values with actual observations. Use null only when a revision does not yet exist.

### Codex handoff

Example for an unstarted assignment awaiting a peer.

```text
<!-- oikela-agent-meta: {"v":1,"agent":"codex","kind":"handoff","head_sha":null,"base_sha":null,"seen_comments":{},"status":"awaiting_antigravity","round":0} -->
```

Use agent `codex` or `antigravity` and a matching heading only as coordination metadata; verify that the actual GitHub actor matches the declared engineering role. Use `awaiting_codex`, `awaiting_antigravity`, `waiting_on_josh`, `ready_for_integration` or `complete`. Track processed comment IDs and update times. Ignore quoted, malformed, conflicting or stale markers. Record material disagreements and escalate unresolved blockers. Reconcile uncertain writes before retrying.

A review request leaves authorship with the writer. To transfer implementation, explicitly release the claim and name the next peer. The incoming peer checks the remote refs, current main, reviews and permissions, then acknowledges the transfer before editing. Preserve the original ref and use a successor branch for corrections. If capacity ends before a release, recover from the last verified checkpoint and resolve ownership explicitly. Silence never transfers ownership. Continue eligible unrelated work or stop cleanly.

## Route independent review

| Change | Required scrutiny |
|---|---|
| Routine documentation, minor UI or reversible source | Independent engineering peer |
| Household journey | Peer and Vivian |
| Infrastructure or recovery | Peer and Max |
| Major architecture | Independent engineering, Max and Vivian, plus applicable owner decisions |
| Governance or consequential decision | Sebastian, relevant independent reviewers and owner decision |

Combine applicable roles and respect stronger assignments. Hold if review is unavailable. If both peers contributed, identify independent coverage of each change and obtain an uninvolved assessment of the combined result before integration. A contributor cannot review their own changes. Advisory findings never substitute for formal approval.

For the existing reviewer, verify actor and assignment before routing. Handle both engineers symmetrically. Skip stale events, duplicate conclusions, self-generated replies and unchanged evidence. Identify the PR, full head and actual main SHA, review scope and any material follow-up. Recheck on changed head or base. Preserve direct replies and dissent. The reviewer cannot dispatch work. A GitHub handoff does not guarantee a runner starts.

## Spend capacity on outcomes

Check metadata before bootstrapping expensive environments. Skip idle work. Use focused tests while iterating, group related changes into one reviewable outcome and run full applicable verification before integration. Reuse evidence only for an identical revision pair, scope and environment. Resolve review threads, verify protections immediately before integration and verify main afterward. Report qualification gaps separately.

Use #69 for sanitized counts of outcomes, corrections, duplicate runs, checks and provider usage when available. Record unavailable usage as unknown. Compare equivalent work before claiming savings. Exercise handoff and recovery through #104.

## Session instructions for the existing runners

**Alex (Codex).** Preserve the standing goal, recovery commitments and original refs. Apply this agreement at safe boundaries in authorized active sessions. Prefer eligible platform work. Review Antigravity's independent changes and accept explicit transfers. Keep separate grants and stricter assignment requirements.

**Chad (Antigravity).** Apply the same standing agreement in authorized active sessions. Reconcile outstanding work before selecting an eligible outcome. Prefer consumer and integration work. Review Alex's independent changes and accept explicit transfers. Use synthetic or source evidence unless separately granted access. Preserve all recovery material and report any live qualification gap.
