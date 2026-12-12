# Contributing

Start with [local setup and testing](docs/contributing.md) and [engineering boundaries](docs/development.md). Use GitHub as the source of record for work and review. Keep durable instructions in versioned Markdown alongside the code. A reviewer should be able to understand the change from the PR and its links.

## Track useful work

Search Issues first. Open an Issue for a reproducible defect, requested capability, research question, unresolved dependency or follow-up that survives the current PR. Include the user outcome, acceptance criteria and relevant evidence. A small self-contained fix can go straight to a PR. Keep sensitive reports out of Issues. See [security reporting](SECURITY.md).

Use sub-issues for work that can close independently. Link blockers. Add work to the shared Oikela Project when it spans repositories, needs sequencing or belongs to a coordinated milestone. Use milestones for a planned release. Keep the roadmap focused on outcomes. Avoid duplicate task lists in Markdown.

## Decide at the right level

| Scope | Action |
|---|---|
| A · Routine and reversible | Implement and test independently. |
| B · Significant and reversible | Proceed within scope. Explain the choice, alternatives and limitations in the PR. |
| C · Consequential | Obtain the project owner's decision for durable contracts, trust, data ownership, licensing, irreversible changes, support promises, and changes to approved product, design, architecture or documentation authority. Record durable rationale in a decision record. |
| D · Operational | Require applicable authority for production, live infrastructure, sensitive data, destructive operations, repository administration, publication and changes outside the assigned scope. |

An approved experiment may inform a decision without committing the product to it. Record consequential decisions where future contributors can find them. Product approval alone grants no infrastructure access.

## Integrate through pull requests

1. Start a short-lived branch from current `main`. Use a descriptive name such as `fix/retry-enrollment` or `docs/restore-guide`. Preserve unrelated edits. Use separate checkouts for simultaneous writers.
2. Commit coherent changes. Include tests, affected guidance and user-visible changes under [Unreleased](CHANGELOG.md). Once this policy is adopted for an authorized GitHub development assignment, maintainers and their assigned agents may open and update relevant Issues, maintain assigned Project items, push their own task branch and open or update its PR without repeated approval. Respect actual account permissions, scoped instructions and external communication limits. The initial import, enabling automation and visibility changes remain separately authorized.
3. Target `main`. Link the Issue with `Closes #123` only if fully resolved. Use a qualified repository reference for cross-repository work. Explain validation, omissions and any rollout or recovery impact.
4. Classify the actual impact. For A and B changes, the assigned agent may merge independently within authorized GitHub development once all applicable tests and review requirements pass. For C obtain the owner's decision on the consequential change. For D confirm explicit authority for the specific operation. Apply both when relevant. An existing approval covers its stated scope without a second merge request. Reassess material changes. Never approve your own PR on someone else's behalf.
5. Squash merge by default. Preserve separate commits through a merge commit when they have enduring independent value. Verify the resulting branch and linked Issue status. Remove a merged task branch when safe.

## Before merging

Review the final diff against current main. Record the decision class, resolve review findings and satisfy repository review requirements. Run the full repository verification suite and all applicable integration, regression, platform, security, recovery and documentation checks. Include results for the exact candidate, including any authorized external test evidence. Revalidate after changes to the head or integration base. A missing, failed, skipped, pending or cancelled required test blocks the merge. Fix failures and rerun. Document genuine non-applicability. Do not downgrade a required test to get a green result. A CI badge alone does not cover checks outside CI. A solo maintainer can record their own review where repository rules permit it. Honor any configured independent review or branch protection.

After initial repository setup, all integration goes through PRs. No direct or forced updates to `main`. A failed or missing required check blocks merge. Merging never publishes a [release](docs/release-policy.md).

## Contributions and sign-off

Contributions use the license of the material being changed. Read the [component terms](docs/licensing.md) before contributing. If scope is unclear, ask before submitting. You retain your copyright. No assignment or special proprietary relicensing grant is required.

### External contributions

Every external contribution, including AI-assisted work, requires human [Developer Certificate of Origin 1.1](https://developercertificate.org/) certification before integration. The human submitter must disclose material AI assistance in the PR and review provenance, correctness and license compatibility. Check your Git author and committer details. Use `git commit -s` with your own identity only if you can make the certification. Your name and email may become public. Use a verified privacy-preserving address where appropriate. Preserve attribution and sign-offs when merging.

### Owner-authorized project development

Work performed directly by an AI agent under an explicit owner-authorized project assignment is exempt from mandatory human DCO certification. In the PR, identify the assignment and show how the work falls within its scope using a traceable reference or a non-sensitive record of the owner's direction. An agent cannot reclassify external work on its own. External portions of a mixed PR still require sign-off. If authority is unclear, resolve it before relying on the exemption.

Document material AI involvement, review provenance and correctness, verify license compatibility and preserve attribution. Refer unresolved intellectual property, provenance or licensing concerns to the owner as Class C before integration. Agents must never fabricate identities, signatures, legal certifications or human review records.

The [owner decision](docs/decisions/adr-authorized-project-development.md) applies immediately to eligible pending work and certifies nothing retroactively. All engineering and integration requirements above still apply, including independent A and B merge authority after verification and review and the existing C and D requirements.
