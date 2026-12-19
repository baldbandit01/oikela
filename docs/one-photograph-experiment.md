# One photograph across two applications

**Class C approved for P1–P3 on December 19, 2026. Evidence pending.** [#132](https://github.com/baldbandit01/oikela/issues/132) tracks the experiment under the [versioned contracts decision](decisions/adr-versioned-contracts.md). The question is whether someone can keep a photograph, change its caption elsewhere and come back with the same original and an honest account of what carried over.

## Protect the household work

Use a separate synthetic JPEG, fictional people, disposable workspaces and separate run records. No real libraries, household credentials, shared signing material, production paths or public services. Reserve no #70 people, machines, runners, replacement capacity, backups or interruption windows. If capacity conflicts, pause this experiment. Alex has no #132 deliverable.

[#70](https://github.com/baldbandit01/oikela/issues/70) keeps its existing candidate, order, deadlines, blockers and [qualification protocol](household-ownership-qualification.md). Later, compare the existing export, independently held digest and omissions if available. Neither run depends on the other. Map lifecycle assumptions to [#42](https://github.com/baldbandit01/oikela/issues/42) and export limits to [#45](https://github.com/baldbandit01/oikela/issues/45).

## Independent work

1. **Product and architecture.** Write the short consumer journey, expected warnings and versioned transfer draft. Document what users can keep, what remains unknown and when import stops. Supply public-to-the-experiment examples with valid, incomplete and incompatible cases. Pin one draft revision for both builders and record every clarification against it.
2. **Peergos builder A.** Establish a supported build and test path in isolation. With scoped folder access, read an original, show the caption, export, reimport into a fresh destination and verify the edited caption. Report manual steps, supported clients and actual operator visibility. First prove folder selection, byte-preserving read/write and export feasibility. If any is unavailable, document the first missing capability before considering an upstream change.
3. **Offline builder B.** Give a fresh implementer only the draft, examples and the independent brief. Use a separate workspace with no product checkout, other builder's code, shared transfer library, SDK, controller, private database or required service. From a cold start offline, verify, display, edit the caption, export and independently originate a second package of the same photo. Document assumptions before seeing A's results.
4. **Independent assurance.** Before exchanging packages, retain the original bytes, digest, synthetic ownership and custody facts, expected captions and outcomes separately. Keep unseen cases private until both builds are recorded. Verify both directions from fresh state. Report defects against the contract, each implementation or the environment. Recheck both builds after changes.
5. **Coordination.** Keep briefs and outputs separate. Deliver any necessary draft clarification to both builders together. Track revisions, missing evidence, intervention and resource conflicts. Return proposed changes for a decision before adopting a durable format or trust policy.

## Minimum contract for this trial

Define the payload and media type, resource identifier, creator and declared owner references, custody, transfer purpose, original integrity check, capture time with offset, editable caption, privacy requirements, omissions and unsupported features. Describe version compatibility, required versus optional meanings, safe rejection and migration. Separate grant, given copy and ownership transfer. Never infer current authority from a file or a matching account name. Keep provider identifiers, credentials, internal state and recovery material out of the portable representation.

Evaluate existing packaging before adding conventions. [BagIt](https://www.rfc-editor.org/rfc/rfc8493.html) plus a small descriptive file is a candidate. The packaging, fields, programming languages and provider are open. Checksums flag byte changes against a known reference. They cannot authenticate an owner. Use independent synthetic facts and treat unverified claims as such. A readable local export changes the custody boundary. Disclose that change and keep the test package on an approved private device. No claim of encrypted transport or verified real-world identity follows.

## Evidence required

| Stage | Exercise | Pass condition |
| --- | --- | --- |
| P1 · Original | A exports. B opens offline without A or Oikela. Repeat from B to A. | Both decode the JPEG and independently match the original bytes and external digest. A preview alone fails. |
| P2 · Meaning | B changes the caption and exports. A opens the result in a fresh destination. Reverse roles with a new caption. | Each destination shows the new caption. Original bytes, resource and owner references, custody, timestamp and intended treatment survive. The report identifies any loss. No permissions activate. |
| P3 · Compatibility | Supply incomplete or damaged packages, unknown required versions or capabilities, conflicting ownership facts, unsupported privacy, inconsistent embedded metadata, interrupted imports and retries. | Refuse unsafe changes before committing data or rights. Explain the problem, preserve the source and existing destination, report optional losses, and show safe retry. A supported control must still succeed. |

Include a destination that cannot preserve the required privacy and a representation that would turn revocable access into a copy. A synthetic capability conflict tests the decision logic only. It proves no actual provider's protection. Reject or defer unverifiable claims without granting authority. Compare each finding against [integration trust](decisions/adr-integration-trust.md) and [sharing and copies](decisions/adr-personal-resource-lifecycle.md).

Retain the contract revision, fixtures, tool and build revisions, verifier, device state, permissions, export path, expected and observed facts, interventions, first failures, cleanup and retest results. Mark each observation passed, failed, assisted or untested. Keep raw records private. A manual handoff can prove file compatibility while leaving unattended transfer and consumer usability untested.

## Limits

This approval covers the bounded experiment only. It grants no operational access, dispatch, publication, funding, upstream submissions, provider adoption, schema freeze, product change or release. Follow [the contribution rules](../CONTRIBUTING.md) for operational scope. No live sharing, abrupt household removal or historical permission restoration (P4–P6), Solid deployment, federation or general interoperability claim. Keep [#131](https://github.com/baldbandit01/oikela/issues/131) separate. Report findings and the smallest next decision before expanding scope.
