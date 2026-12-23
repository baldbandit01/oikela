# Fresh Debian host preparation preview (#193 and #194)

**Status:** Read-only internal component. The December 23 amendment to
[#191](https://github.com/baldbandit01/oikela/issues/191) makes Oikela responsible
for preparing Incus and OpenZFS on two fresh, dedicated Debian 13 machines.
The eventual household workflow must perform that preparation; this helper
does not qualify it.

`internal/managedhome` observes the local OS, CPU, memory, block-device tree,
stable `/dev/disk/by-id` links and read-only disk signatures. The Linux native
`oikela-host observe` action returns a private machine observation. The
`review` action accepts one compute and one storage observation plus an
explicit workload disk and two mirror-disk identities. It refuses unsupported
or preinstalled hosts, an unidentified root disk, a missing or repeated root-disk
identity, additional data, missing
signature checks, unstable or repeated identities and changed disk selections.
The preview describes the proposed Incus, workload-disk and OpenZFS mirror
steps and says which selected disks would be erased. Its digest binds the two
observations and selection; it is **not approval to erase or execute**.
The operating system disks will receive software during preparation, but must
never be assigned to workload or mirror storage or be erased for that purpose.

Keep raw observations private: machine IDs, device links and host inventory are
operational evidence. Do not paste them into public issues or PRs. The helper
is for engineering validation and later product integration, not a household
terminal step. No packages, services, pools, filesystems, networks, guests or
households are changed by either action.

Before apply exists, the product still needs an authenticated and pinned host
transport, a fresh readback bound to the approved operation, explicit
operator review and disk selection, durable operation state, safe package and
service installation, per-host restart reconciliation, and a browser flow.
The current preview does not establish available capacity, storage reserve,
independent backup or a functional core-only home. Keep #193, #194 and #70
open. Documentation PR #217 records the approved first-installation direction.
