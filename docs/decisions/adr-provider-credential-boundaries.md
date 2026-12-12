# Provider credential boundaries

**Status:** Accepted by the product owner in the M3 decision walkthrough, 2026-12-04.
**Scope:** Provider identity separation, host enrollment and credential
recovery portions of Q2.

Use separate provider identities for read-only inspection and scoped workload
management. Treat privileged host enrollment as a separate activity. Revoke
enrollment-specific authority and remove temporary enrollment credentials when
enrollment ends. The resident controller continues with its scoped identities.

Enrollment verifies both identities before enabling workload management. An
administrator can supply both identities or authorize Oikela to create them
through the provider API. Automatic creation uses temporary administrator
authority and verifies the effective permissions of each resulting identity.
Partial enrollment must be recoverable without duplicating identities or grants.

The Proxmox integration runs from the controller. Use native Proxmox API and
storage interfaces for infrastructure operations and initialize workloads
inside their guests. Oikela requires no installation or root SSH access on
the hypervisor. During onboarding, show eligible image staging datastores
and require the administrator to select one. Block enrollment when none
supports the required content types and access.

Portable configuration exports carry credential references. Recover credentials
through a separately protected copy or through re-enrollment. Demonstrate that
reconstructed configuration can regain scoped provider access through an
approved recovery path.

**Open decision:** Choose between a persistent scoped workload credential and
per-job issuance after M2 establishes whether workload provisioning and its
recovery can run without operator intervention on the host. Record any host-side
steps, the authority they require, and denial and revocation results. Exact
provider grants, rotation and the protection backend remain open.

## Qualification sequence

First use administrator-supplied identities against a disposable VM. Check
that the inspection identity can read the intended inventory and storage and
that Proxmox denies writes. Check that the workload identity can stage a
verified artifact and create, start, and reconcile the approved VM through
native interfaces. Verify that access outside the approved scope, including
permission delegation, is denied. Establish the guest's identity through a
trusted first-boot mechanism before using its management connection.

Then qualify automatic creation of both identities through the Proxmox API,
recovery from partial enrollment, and revocation of enrollment authority.
Verify the no-eligible-storage case and qualify unprivileged LXC guest
initialization separately. The v0.2.10 host-helper path does not qualify the
controller-only design.

**Traceability:** F-ENROLL, N-SEC, R-SECRETS-001, R-CONFIGREC-001.
