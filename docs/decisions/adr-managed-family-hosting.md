# Managed family hosting on a dedicated compute and storage pair

**Accepted direction · Class C · December 21, 2026.** Direct owner approval of infrastructure Option C with managed provisioning, networking and plain-language storage allocation. [Decision and delivery record](https://github.com/baldbandit01/oikela/issues/191). Implementation and qualification remain open. The separate branded activation decision in #175 still applies.

## Problem and alternatives

A family member can want control of a digital home while delegating the machines that run it. Making every owner install a server burdens the wrong person. Requiring a skilled operator to prepare each network, mount and workload simply transfers that job. A universal installer expands the compatibility matrix before we know one family can use and leave the product. Starting with a bare-metal appliance also puts hardware discovery and rescue ahead of everyday use.

## Decision

### Fresh hosts first · Class C amendment, December 23, 2026

The owner amended [#191](https://github.com/baldbandit01/oikela/issues/191) to move host preparation into the first delivery. Requiring preinstalled services makes the operator assemble the platform and hides steps a second operator must reproduce. One clean starting point lets us test the complete journey before supporting variations.

The operator supplies two dedicated machines with fresh Debian 13, upstream connectivity, explicit access and resource boundaries, and an independent protection destination. Oikela previews changes, obtains approval, installs and configures Incus on compute and OpenZFS on storage, verifies both and manages their ongoing health and maintenance. It bootstraps persistent management and provisions each home through the browser.

Identify hosts and disks again before applying changes. Exclude boot and system devices regardless of enumeration order. Stop on unexpected data, uncertain ownership or changed targets. Discovery confers no permission to erase. Resume only verified work from the same authorized operation. Defer adoption of existing installations, OS installation on blank hardware and appliance packaging. This replaces the December 21 prepared-host prerequisite only.

### Household operation

One installation represents one household. A trusted operator can host multiple independent installations on shared hardware in v1. Qualify one before adding the second. Keep identity, applications, capacity, backup, authorized recovery and departure distinct. An operator can assign resources without automatically becoming a household member. Explain privileged operator visibility and common hardware failures. Do not promise confidentiality from the host administrator. Allow household owners to delegate day-to-day work, choose a successor and leave independently.

The platform owns internal networks, address allocation, workload connectivity and recovery inside its grant. Preserve unrelated workloads, upstream routing and independent operator access. It creates, attaches, verifies and grows allocations on the storage host. Operators choose outcomes such as adding 250 GB. Present actual availability, reserves, impact and success in ordinary language. No per-home terminal work, provider console, hand-built mounts or manual repair in a supported routine journey. Unknown ownership or potentially destructive changes require review before proceeding.

## Consequences and limits

Share physical resources first. Measure overhead before sharing application services. Defer general-purpose infrastructure adoption, other provider matrices, community hosting, federation, resource trading and a hosting marketplace. Existing Proxmox releases remain historical and regression evidence. Preserve recoverable legacy material and verified distribution. Code removal, forced conversion and destructive migration are outside this decision.

Separate household recovery from the old host's authority. Rebind on replacement with fresh authorization. Keep verified independent off-pool recovery, portability, individual rights, optional applications, branded activation, workstation independence and the minimum ownership gate before household-scale import. Preserve open decisions on credential custody, archive compatibility, reserve values, storage transport, guest placement, trust and support. No new access, deployment, support claim, deadline or automated dispatch follows.

## Validation and supersession

[Acceptance criteria](../requirements.md#managed-family-hosting) and [gate order](../roadmap.md#managed-family-delivery) govern #192 through #196. Distinguish simulation, authorized disposable infrastructure and observed household use. The last two require their own authority. Measure operator steps, resource overhead, downtime, recovery space and failure behavior.

Supersedes Proxmox-first sequencing, mandatory dual guest qualification and universal site preparation as prerequisites for this profile. Retain the [fresh-image rules](adr-fresh-image-infrastructure-provisioning.md), [storage safeguards](adr-storage-protection.md), [Lake Test](adr-lake-test.md) and [ownership gate](adr-minimum-household-ownership.md). Earlier alpha guides continue to describe the software they shipped with.
