# Incus workload pool preparation (#193)

**Status:** Internal host preparation for the December 23 dedicated Debian 13
compute machine. The household setup flow and core-only home remain open.

After Oikela installs and verifies Incus and Btrfs tools, `oikela-host
compute-pool-observe` reads the local host's disk tree, stable device links,
signatures, Incus identity and drivers, all-project instance count and pool
list from the local daemon, even if a different default remote is configured.
An unavailable or `null` inventory is never treated as empty.
If Incus was already running before Btrfs tools were installed, its driver
inventory can remain stale. Before pool creation, `oikela-host
compute-driver-refresh-review` previews a local Incus service restart only on
the dedicated Debian 13 host with no pools or instances, one verified blank
workload disk and no Btrfs driver. `compute-driver-refresh-apply --plan-file
FILE --approve DIGEST` checks the exact target, installed tools and empty
network baseline before saving private durable intent. It records a separate
`restart-requested` phase before restarting only the local Incus service,
then reads back the Btrfs driver and unchanged empty inventory and network.
An interrupted reply can be reconciled from the matching journal and
readback. If the driver remains unavailable after a possible restart, replay
stops for investigation and never repeats the service interruption. An
automated file-backed journal test reopens the record after a lost reply,
missing driver, or failed readiness check and verifies the same retry rules.
This is a synthetic interruption test, not a new live-host restart. An
identical completed replay verifies the host and installed tools without
restarting, including after later stages create resources on that same host.
The empty-network condition applies when entering `done`, not to later
read-only checks of an already completed stage. If the
driver is already present without a matching restart request, review the
host again. The plan
is bound to stable system and workload disk identities so device enumeration
can change across a reboot without reassigning the target. This internal
preparation stage runs before any workload pool or managed bridge is
created; it does not install packages or change a disk.
`compute-pool-review --observation FILE --disk ID` requires one
explicitly selected blank data disk, zero instances and no existing pool. The
plan names the selected disk and operating system disk separately and says the
selected disk will be erased. A digest binds the full observation and
selection; a preview alone does not authorize a change.

`compute-pool-apply --plan-file FILE --approve DIGEST` requires the exact
reviewed plan and approval on the same host. It locks and saves a private
durable `applying` record before invoking Incus. It reobserves the host and
refuses a changed disk, server, driver, instance or pool state. Incus creates
the `oikela` Btrfs pool from the selected stable disk link without a force
option, with a creation marker in its description. Incus reports the resulting
pool source as a Btrfs filesystem UUID, so readback compares that UUID with a
fresh read from the selected stable disk link. Readback also checks the pool's
name, driver, marker, created state and consistent Btrfs filesystem
and signature evidence on the selected backing disk before saving `done`. For
a single Btrfs partition, the observer skips the parent signature probe and
checks the child filesystem separately. A lost
response can be reconciled only when the matching journal and owned pool are
both present. An identical replay verifies the pool without creating it again.
A partial disk with no pool, an unowned pool or a changed operation stops for
reconciliation. The helper does not wipe or repair a partial disk. The first
disposable-host creation reached `Created` but retained an `applying` journal
because the earlier readback expected the input link rather than Incus's UUID.
It did not issue a second create. The corrected helper verified that pool and
completed the original journal. An identical replay from a new SSH session
left the journal and pool unchanged. After a guest reboot, both remained
available and another replay again made no changes. Linux reassigned the
`/dev/sd*` names at reboot; stable device identities and the operating-system
disk relationship still matched. This qualifies one disposable-host pool
preparation and retry, not a fresh-baseline household installation or
independent replacement recovery.

Raw observations and plans contain private machine and device identities;
keep them outside public issues and commits. This is an internal product
component, not a household terminal step. Storage allocation, managed
networking, core-only household provisioning, interruption/replacement
recovery and #70 acceptance remain separate qualifications.
