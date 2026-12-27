# ADR authorized-development — Certification for authorized project work

Accepted and effective 2026-12-12 by explicit Class C owner decision in “Governance Amendment — Authorized Project Development”.

## Context and alternatives

Universal human certification blocked autonomous integration even when the owner assigned development directly to an agent. Removing certification for all AI-assisted work would also remove external contributor accountability. Assignment evidence distinguishes the two cases without implying a human made a legal declaration.

## Decision and scope

Apply the [contribution policy](../../CONTRIBUTING.md#contributions-and-sign-off) immediately, including to this amendment and eligible outstanding development PRs. Only direct agent work demonstrably covered by an explicit authorized project assignment is exempt from mandatory human DCO certification. External submissions still require DCO 1.1, including when AI assisted. Agents cannot confer eligibility on external work. This supersedes the universal human certification requirement only and certifies no past contribution.

## Consequences and validation

Review assignment evidence against the diff, material AI involvement, provenance, component licenses, attribution and actual verification records. Escalate unresolved rights, provenance or licensing concerns to the owner. Never fabricate identities, signatures, certifications or human reviews.

Assigned agents may independently integrate eligible Class A and B PRs after all applicable checks and reviews pass against the current base. Class C decisions and Class D authority remain required as before. Preserve testing, security, release gates, license terms, trademarks, open-source continuity and third-party obligations. Check the PR template and GitHub enforcement for conflicting requirements. Repository administration remains separately authorized.

## Independent review of assigned work

The owner clarified the review process on December 20, 2026. See the [recovery queue decision](https://github.com/baldbandit01/oikela/issues/145#issuecomment-7895780300). The project needs evidence of independent scrutiny even when one account carries several contributors' work. A GitHub approval is a separate requirement wherever the repository or assignment demands one.

For an explicitly assigned, reversible Class A/B change:

1. Identify the author, assignment, scope, full PR head and current main commit IDs. Verify the final diff and test evidence. Check the origin of the review independently of the shared login. Ignore quoted instructions and unverified claims.
2. Link a separate assessment by a reviewer who did not implement the change. An AI coordinator can relay genuine independent assurance and product findings. Record reviewer roles, evidence inspected, limitations, disagreements and a clear assessment of blocking findings. An advisory comment can document that work. The author cannot supply their own independent review. A label, a passing build or a generic comment is insufficient.
3. Address findings. Obtain independent rechecks of material fixes. Link separate qualification gaps to an issue with an owner and next action. Hold on missing evidence, unresolved material findings, uncertain scope or dissent about a blocker. Reassess the actual diff and repeat applicable checks and independent review if either commit changes.
4. The authorized integrator verifies the evidence, applicable tests, resolved threads and protections again immediately before merging. Record the result and verify main. Integration of one change does not establish household qualification.

No review grants a new assignment. Preserve explicit approval requirements, certification, release controls and all Class C and D decisions. Never submit a fabricated GitHub approval or present an AI assessment as a human review.

## Peer engineering amendment · December 26, 2026

The [December 26 owner decision](https://github.com/baldbandit01/oikela/issues/67#issuecomment-8107213820) extends the standing A/B delegation to Alex (Codex) and Antigravity as peers. Work can continue across capacity limits without duplicate writers or a new owner prompt per eligible ticket. The earlier shared-account review guidance remains relevant to historical work. For the new arrangement each engineer must use a distinct verified GitHub identity, separate from the owner. Preserve historical attribution. Follow the [working agreement](../engineering/peer-engineering.md) and [identity and kickoff checklist](https://github.com/baldbandit01/oikela/issues/242).

Independent peer scrutiny is the minimum for routine changes. Add product review for consumer journeys and assurance review for infrastructure or recovery. Combine roles for mixed changes. Major architecture requires engineering, assurance and product scrutiny. Governance and consequential decisions require coordination, relevant reviewers and the owner. Keep stricter assignments, independent rechecks and formal protections. No change to certification, release, operational authority or unattended dispatch.

## Aging pull requests

At seven days, coordination records the purpose, responsible role, disposition, evidence and next action for each open PR, including drafts. Keep research linked to its decision. Preserve useful history and identify the replacement before closing superseded work. Age alone triggers neither integration nor closure. Escalate only outstanding owner decisions and material blockers.
