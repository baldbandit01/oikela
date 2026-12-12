# Contributing

Use [development guidance](docs/development.md) for checks. Report sensitive concerns through [SECURITY.md](SECURITY.md). Keep credentials, personal details and private operational evidence out of shared records.

## Decide at the right level

| Class | Authority |
|---|---|
| A · Routine, reversible | Implement and test independently. |
| B · Significant, reversible | Proceed. Explain alternatives, choice and limits in the PR. |
| C · Consequential | Obtain the owner’s decision for durable contracts, trust, ownership, licensing, irreversible changes, support promises or changes to accepted product, design, architecture or documentation authority. Record durable rationale once. |
| D · Operational | Require explicit scope for production, named infrastructure, sensitive data, destructive actions, repository administration, automation activation, visibility, publication and out-of-scope work. |

Apply both C and D when relevant. Reuse an existing decision within its scope. Reassess material changes. Approval of an experiment settles neither architecture nor infrastructure access.

## Integrate through pull requests

Authorized maintainers and assigned agents may manage relevant Issues and Project items, push task branches and open PRs within granted permissions. Search first. Track work that survives a PR in Issues with outcome, acceptance criteria and evidence. Small fixes need only a PR. Use Projects for sequencing or cross-repository work and milestones for planned releases.

Branch from current main, isolate concurrent writers and preserve unrelated changes. Include tests, affected docs and user-visible changelog updates. Target main through a PR. No direct or forced updates. Link issues and close only completed work.

## Before merging

Review the final diff against current main, including agent-written source and evidence. Resolve findings. Run full repository verification and all applicable integration, regression, platform, security, recovery and documentation checks. Revalidate after head or base changes. Reuse evidence only for matching revisions, scope and environment. Link exact results, including required external evidence. Explain genuine non-applicability. Any missing, skipped, pending, cancelled or failed required check blocks integration. Never weaken checks to pass.

Honor repository protections and independent review requirements. Eligible assigned agents may merge A/B work autonomously. For C/D satisfy the applicable decisions first. Never impersonate a reviewer. Squash by default, preserving attribution and sign-offs. Retain separate commits when independently valuable. Verify main and linked Issues, then remove the task branch when safe.

## Contributions and sign-off

Follow [component licenses](docs/licensing.md). Contributors retain copyright. No copyright assignment or proprietary relicensing grant. Disclose material AI assistance, review correctness, provenance and license compatibility, preserve notices and escalate uncertain rights to the owner.

### External contributions

External submissions, including AI-assisted work, require human [DCO 1.1](https://developercertificate.org/) certification. Review identity and email visibility. Use `git commit -s` under your own identity only if you can certify.

### Owner-authorized project development

Only direct agent work covered by an explicit owner-authorized assignment is exempt from human DCO sign-off. Cite the assignment and covered changes without private details. No self-authorization, reclassification of external work or fabricated identities, signatures, certifications or reviews. Preserve external sign-offs in mixed changes. Resolve uncertain origin before merging. All verification rules still apply.

See the [assignment decision](docs/decisions/adr-authorized-development.md) and [release policy](docs/release-policy.md). Stable publication and Latest require separate authorization.
