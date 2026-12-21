# ADR — Core household readiness and five-stage onboarding refinement

**Status:** Accepted product direction; implementation and qualification open.
**Approval:** Owner assignment dated 2026-12-09, subsequently explicitly confirmed
in chat, including documentation reconciliation, environment lifecycle, household
addressing and trusted certificates, and incremental Forgejo checkpoints.

## Context and decision history

The first private household walkthrough demonstrated native Proxmox provisioning,
identity, delegated DNS, external Kopia, Photos, actual backup restore and
independent recovery. The owner observed that the journey required infrastructure
knowledge and redundant authentication and navigation. See
[walkthrough observations](../controller-enrollment-lab.md#owner-walkthrough-observations).
The original five-stage walkthrough remains a regression case,
not the default consumer experience. The prior starting-application dependency
and public-domain-ownership implication are superseded; existing independent
recovery, stable namespace, DNS management, actual backup/protection and scoped
infrastructure authority commitments remain in force.

## Accepted direction

The five-stage Direction D model stays in place. A completed home consists of
verified core infrastructure, identity, connectivity/security, storage,
protection/restoration, recovery and usable household access. Optional apps are
independent post-onboarding operations; their installation failure must not
prevent household creation. Preserve historical Photos-positive recovery
compatibility and qualify both zero-app and post-app capture/restore.

Household identity and personal account, service address, access intent and
domain ownership are separate. Private access does not require public exposure
or household ownership of a public domain. The default supported configuration
requires trusted HTTPS without manual CA installation or disabled verification.
Managed and adopted networking and additional guided backup destinations must
be implemented incrementally, without weakening isolation, authorization or
protection. Keep technical overrides behind disclosure.

The authoritative server persists setup and operations independently of browser
navigation and transient credentials; reverify only affected dependencies and
resume safely. Explicit user approval applies to meaningful changes. Keep
verification evidence distinct from inference and confirmations. Maintain
approved design in normal, recovery and failure states.

## Alternatives and implementation boundaries

Retaining Photos as required, a manual CA as default, or a delegated DNS key
and existing backup server as the only normal choices does not satisfy the
approved outcome. They remain legitimate regression/advanced configurations.
Provider and trust decisions remain scoped by the existing development
agreement. Compare user-domain DNS validation, delegated subdomains and private
connectivity naming/certificates against local and remote use, trust, provider
failure, privacy/CT, compatibility, cost, portability and recovery before a
consequential provider commitment. No public exposure merely to obtain certificates.

Do not weaken existing backup requirements. Local drive, external drive,
same-location NAS and off-site backup have different failure domains, and
storage discovery must distinguish physical and logical relationships.

## First owner activation · December 20, 2026

Follow the [owner sign-in decision](adr-provider-hosted-owner-sign-in.md) during Prepare.
Establish trusted access before the household provider creates the everyday
credential. Return to the saved step and keep independent recovery and the
first verified backup ahead of Welcome.

## Qualification and continuity

See the [requirements register](../requirements.md#owner-approved-onboarding-refinement-acceptance-gates-2026-12-09)
and [sequenced lab follow-up](../controller-enrollment-lab.md#onboarding-refinement-follow-up).
Prove the existing scenario, core-only completion, subsequent independent Photos
install/failure/recovery, session and identity interruption, device trust,
backup restore, restart, cleanup and real participant usability. The owner
authorizes routine reuse/teardown of identified disposable resources within the
nested lab, with evidence/configuration retained and operation-owned resources
cleaned. No outer host or unrelated service changes. This decision is not a
claim of implementation or qualification.
