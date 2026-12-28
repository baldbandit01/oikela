# Working together on Oikela

The [December 26 owner decision](https://github.com/baldbandit01/oikela/issues/67#issuecomment-8107213820) applies to this repository only. Follow [AGENTS.md](../../AGENTS.md), [contribution rules](../../CONTRIBUTING.md) and the [review decision](../decisions/adr-authorized-development.md). Track readiness in the [identity and kickoff checklist](https://github.com/baldbandit01/oikela/issues/242). No assignment here starts a worker.

## Before kickoff

Confirm each runner uses a separately verified GitHub principal distinct from the owner and the other engineer. Verify the actual actor, repository and permitted role before writes. Check author and committer attribution before pushing. Never share credentials or fall back to the owner's account. Names, branches, signatures in prose and metadata markers cannot establish authority. Preserve old history. Hold on missing or mismatched identity, an active pause or unclear authority. Start only after the owner authorizes kickoff.

Operational access belongs to the named recipient and scope. Never inherit a peer's grants, infrastructure sessions or private evidence. Keep repository administration, spending, releases, new access, live operations and Class C/D decisions reserved. Preserve the separate #58 and #67 human activation gates. No automatic Ready transition or additional persistent worker.

## Independent identity and staged rollout

**Hold remains in effect.** A bounded qualification demonstrated an independently authenticated Git push and PR by one engineering App and an advisory review by the other App. That is evidence of distinct GitHub actors, not proof that every action, runner, review gate, cancellation or integration route is qualified. Do not treat an issue, comment, timer, passing test or this proposed amendment as kickoff. Retain the separate owner decision and all existing pauses.

Use the verified GitHub actor, not the display name, claim marker or commit email, to authenticate new writes. The engineering principals are `oikela-alex[bot]` (Alex / Codex, actor ID 374143204) and `oikela-chad[bot]` (Chad / Antigravity, actor ID 374532465). Verify the exact repository, authenticated actor and permission for each operation. Use only the approved scoped publisher for engineering writes. Never fall back to the owner's credential, copy another agent's credentials or represent a bot as a human reviewer. If the intended path is missing, refuse the write and surface the capability gap. Commit author and committer metadata are a separate privacy-safe attribution requirement. Preserve historical records as written.

### Reconcile before new implementation

On explicit owner authorization of the reconciliation phase, freeze new feature implementation. Inventory every open PR, including drafts and historical work created under the shared account. Check current base/head and actual diff; establish implementation origin from trusted run records, assignments and remote history, not a heading, branch prefix or login alone. Have an uninvolved, independently authenticated peer review the actual current revision. Distinguish old evidence from new findings; do not rewrite authorship, create duplicate delivery PRs, or dismiss uncertainty. If a legacy branch needs correction, require an explicit ownership record and a separately authorized, narrow publishing route. Preserve old refs; do not force-push. Follow the existing disposition standard; close demonstrably superseded work only with linked replacement evidence and authority, never for age alone.

After the sweep, only start new eligible feature work after the owner separately authorizes normal engineering kickoff. Keep one active implementation per engineer and at most two review-ready open PRs waiting on others per engineer across assigned repositories. If over the cap, finish reviews, fixes, evidence and handoffs before starting another outcome. Respect dependency order and one writer per outcome. A waiting owner decision does not authorize duplicate or unrelated feature work during the sweep.

### Routine integration after qualification

A non-author peer may integrate only owner-assigned, reversible A/B work within an explicitly activated repository scope, and only through a verified, fail-closed integration path. The integrator must verify current base and exact head, eligible scope and provenance, independently authenticated peer scrutiny and specialists where applicable, acceptance evidence, all applicable hosted checks and resolved material findings. Keep existing formal approval requirements and repository protections; an advisory COMMENT is evidence and is not an APPROVE review. Where an approval is required, prove that GitHub accepts it under the actual review rule; never fabricate a human approval or weaken a rule. Do not use an integration token or direct path to circumvent a failed gate. Recheck the expected head at merge time, serialize integration, and verify resulting main and acceptance evidence. Stop on drift, uncertainty, missing checks, adverse review, denied writes, or a pause.

Before enabling integration, demonstrate the gate rejects self-review, stale revisions, missing/failing checks, unauthorized scope, ambiguous provenance and paused/withdrawn work; demonstrate independent reviewer routing, duplicate suppression, revocation, and recovery. Eliminate or demonstrably restrict native owner-authenticated write routes available to the engineering runners. A private repository without enforceable GitHub protections additionally requires a verified compensating publisher gate and exclusive authorized write path; do not claim platform enforcement. No new spend, repository visibility change, protection bypass, release or live operational authorization.

### Owner exceptions

Keep claims, actionable feedback, evidence, rechecks and routine integration in GitHub. Escalate only a genuine Class C/D decision, material unresolved disagreement, blocked required evidence or review capability, an identity/security mismatch, exhausted capacity with no eligible handoff, or an unresolved failure requiring owner intervention. Report the decision needed, material impact, options, recommendation, and what can proceed. Two consecutive substantive disagreement rounds trigger one exception; do not count acknowledgments. Avoid repeated notifications without new evidence. The owner retains consequential decisions, spending, new access, remediation of rights/provenance uncertainty, change of protections, live dispatch activation, deployment and release authorization.

## Select one outcome

1. Read current main, active assignment, #14, #67 and the latest verified handoff. Preserve existing branches, worktrees, PRs and the #145 recovery ledger. Address unfinished work and review findings first. Keep #193 and #194 coordinated. Record unrelated work on its own issue.
2. After the applicable staged rollout gates and owner activation, both peers can select, implement, test, cross-review and integrate eligible A/B work within the active scope. Prefer Alex for host preparation, platform, storage, networking and recovery. Prefer Chad (Antigravity) for consumer UI, onboarding and app integrations. Both cover tests, defects and documentation. Either may cover eligible work when capacity changes.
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

**Alex (Codex).** Preserve the standing goal, recovery commitments and original refs. Apply this agreement at safe boundaries after verified kickoff. Prefer eligible platform work. Review Antigravity's independent changes and accept explicit transfers. Keep separate grants and stricter assignment requirements.

**Chad (Antigravity).** Apply the same agreement after verified kickoff. Reconcile outstanding work before selecting an eligible outcome. Prefer consumer and integration work. Review Alex's independent changes and accept explicit transfers. Use synthetic or source evidence unless separately granted access. Preserve all recovery material and report any live qualification gap.
