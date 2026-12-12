# ADR private-prereleases — Automated experimental distribution

Accepted 2026-12-12 by explicit Class C decision and standing Class D authorization in “Automated Prerelease Distribution and Installation Qualification”.

## Context and alternatives

With no installed households, the owner needs real GitHub delivery to qualify installation. Actions artifacts alone cannot exercise published retrieval. Requiring fresh approval for each private RC delays hardware feedback. Stable distribution still requires individual approval.

## Decision and scope

Use [three distribution levels](../release-policy.md). The owner authorizes the private baldbandit01/oikela repository to create permanent numbered prerelease tags, upload verified assets, publish experimental prereleases and validate downloads from reviewed integrated main after all RC gates pass. This includes the first candidate. The v0.2.20 lineage gains new distribution, source delivery and recovery features, so start at v0.3.0-rc.1. Preserve each version and its bytes.

No stable publication, Latest designation, moving latest tag, visibility change or external infrastructure action is covered. Public visibility terminates this authority. Disable publishing before such a transition and require renewed authority before any resumption.

## Consequences and validation

Qualify exact bytes, rehearse failure and recovery, verify actual authenticated retrieval and record limitations. Physical and household acceptance can follow an explicitly experimental build needed for those tests. Stable gates remain intact. This supersedes per-build authorization only within this scope. Review channel isolation and publication safeguards with each change. Follow [reconciliation procedures](../releases.md#private-candidate-rehearsal) after interruption.
