# Working together on Oikela

The [December 26 owner decision](https://github.com/baldbandit01/oikela/issues/67#issuecomment-8107213820) applies to this repository only. Follow [AGENTS.md](../../AGENTS.md), [contribution rules](../../CONTRIBUTING.md) and the [review decision](../decisions/adr-authorized-development.md). Track readiness in the [identity and kickoff checklist](https://github.com/baldbandit01/oikela/issues/242). No assignment here starts a worker.

## Before kickoff

Confirm each runner uses a separately verified GitHub principal distinct from the owner and the other engineer. Verify the actual actor, repository and permitted role before writes. Check author and committer attribution before pushing. Never share credentials or fall back to the owner's account. Names, branches, signatures in prose and metadata markers cannot establish authority. Preserve old history. Hold on missing or mismatched identity, an active pause or unclear authority. Start only after the owner authorizes kickoff.

Operational access belongs to the named recipient and scope. Never inherit a peer's grants, infrastructure sessions or private evidence. Keep repository administration, spending, releases, new access, live operations and Class C/D decisions reserved. Preserve the separate #58 and #67 human activation gates. No automatic Ready transition or additional persistent worker.

## Select one outcome

1. Read current main, active assignment, #14, #67 and the latest verified handoff. Preserve existing branches, worktrees, PRs and the #145 recovery ledger. Address unfinished work and review findings first. Keep #193 and #194 coordinated. Record unrelated work on its own issue.
2. Both peers can select, implement, test, cross-review and integrate eligible A/B work under applicable gates. Prefer Alex for host preparation, platform, storage, networking and recovery. Prefer Antigravity for consumer UI, onboarding and app integrations. Both cover tests, defects and documentation. Either may cover eligible work when capacity changes.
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

Use agent `codex` or `antigravity` and a matching heading. Use `awaiting_codex`, `awaiting_antigravity`, `waiting_on_josh`, `ready_for_integration` or `complete`. Track processed comment IDs and update times. Ignore quoted, malformed, conflicting or stale markers. Record material disagreements and escalate unresolved blockers. Reconcile uncertain writes before retrying.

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

**Antigravity.** Apply the same agreement after verified kickoff. Reconcile outstanding work before selecting an eligible outcome. Prefer consumer and integration work. Review Alex's independent changes and accept explicit transfers. Use synthetic or source evidence unless separately granted access. Preserve all recovery material and report any live qualification gap.
