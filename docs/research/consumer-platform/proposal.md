# Draft ADR R3 — Dedicated household infrastructure and provider boundaries

**Status** Proposed for discussion only, 2026-12-12. Class C. No owner approval or approval date. Supersedes nothing. The [decision register](../../decisions/README.md) remains authoritative. [Research](README.md) and [Issue #3](https://github.com/baldbandit01/oikela/issues/3) provide context.

## Context

The existing technical path assumes an installed provider and a person able to authorize network, storage and credential changes. An ordinary household with a blank machine needs a protected home and a way out even if the original operator disappears. Both assessed providers can host the workloads. Neither supplies the whole recovery and ownership journey.

## Proposed decision

1. Prioritize a single-node, dedicated Proxmox VE profile for qualification. Keep existing Proxmox enrollment as the secondary technical path within its proven limits. Defer Incus product support pending paired evidence. No forced migration, second-provider commitment or production designation.
2. On new dedicated installations offer explicit, revocable household delegation of host installation, maintenance, health checks and recovery. Retain independent local household administration. On existing infrastructure leave those functions with the site owner. Permit only preauthorized, narrowly scoped and auditable host operations. Never make host administrator authority a standing controller credential.
3. Keep a separately recoverable Go controller, provider-specific adapters behind common workflows, local intent and portable configuration, separate protected secrets, fresh verified images and a data restore independent of the original platform. Prepare the initial network before handoff. Require confirmed target-local recovery for subsequent disruptive changes. Refuse unsupported changes.
4. Require owner review of the dedicated staging choice, host executor trust, update channel, image provenance, coverage, support costs and handoff design before implementation commitments. Keep existing explicit storage selection and controller-only Proxmox workload rules in force.

## Alternatives and rationale

Enrollment alone excludes many blank-machine households. Debian with Incus unifies instance requests but requires separate inspection authorization, network ownership and equivalent recovery validation. IncusOS may reduce maintenance at a hardware and recovery cost. Shipping both now expands the upgrade and recovery matrix before household acceptance. Prepared Proxmox reuses directly relevant denial, guest and recovery evidence while testing whether dedicated installation removes the need for routine SDN transactions.

## Consequences and validation

Oikela would assume real host support, rescue-media and compatibility obligations. The household must be able to revoke delegation and retain working applications, credentials, backups and native updates. No guarantee of ongoing enterprise repository access can be implied. Scope excludes clusters, automatic cross-provider conversion, changes to distribution, release rights and live infrastructure authorization.

Apply the [qualification gates](qualification.md) before any support decision. Reopen if Proxmox servicing is unsustainable, household administration remains technical, safe recovery fails or Incus provides better measured outcomes at equivalent safety. On failure stop new rollout and preserve existing homes and their supported recovery paths.

**Traceability** [Requirements](../../requirements.md) R-NONTECH-001, R-SECRETS-001, R-DOMAIN-001, R-DNS-001, R-BACKUP-001/002, R-UPGRADE-001, R-CONFIGREC-001, R-REMOTE-001, R-PROVIDER-001, R-PORTABILITY-001, R-SUCCESSION-001, R-EXIT-001, F-BOOT, F-ENROLL, F-IMAGE, F-MANAGE, F-SETUP family, N-SEC and N-ROLLBACK.

**Owner disposition requested** Decide whether to prioritize this paired qualification and accept the proposed dedicated-host responsibility in principle. If adopted, record approval source and date, exact scope and any supersession in the authoritative register and affected specification together. Separate operational authority remains required for destructive hardware trials.
