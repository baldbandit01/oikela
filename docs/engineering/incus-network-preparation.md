# Incus managed network preparation (#193)

**Status:** Native inventory, plan, approval-bound bridge creation and a
separate routing-isolation operation for the fresh dedicated Debian 13 compute
host. Attaching workloads and household access remain separate qualification
steps.

`oikela-host network-observe` reads the local Incus daemon, existing networks,
host interfaces, IPv4 addresses, main routes and instances. It ignores a changed Incus
default remote. `network-review --observation FILE` requires the selected
compute host, an empty instance inventory, one verified upstream interface and no existing Incus-managed
network. It refuses unknown inventory, duplicate names, an existing Oikela
name, ambiguous default routes and an upstream interface without a usable
address. The private digest binds the complete observation.

The plan proposes one separate Oikela-owned bridge. Incus will choose the internal IPv4
range, provide DHCP, and keep NAT and IPv6 disabled in this first network
stage. The operator does not supply a household subnet. The plan warns that
the chosen range, effective route and unchanged upstream connection must be
verified before any home workload is attached. The preview does not create a
network, reserve an address or prove access and isolation.

`network-apply --plan-file FILE --approve DIGEST` is an effectful operation.
On a fresh host, the reviewed `compute-platform` package stage supplies the
DHCP helper; the earlier `compute-network` stage supplies it on an already
prepared host. The network CLI checks helper presence before journaling, but
does not itself verify either package journal. Later installation orchestration
must bind these stages. A failed create leaves `applying` intent and requires
read-only reconciliation before any retry; the native error includes Incus's
diagnostic detail for private investigation.
It requires the exact reviewed observation digest, rechecks the selected host,
existing links, networks and routes, and records durable intent before using
the local Incus daemon to create one bridge. The bridge carries an operation
marker. Readback checks ownership, automatic private addressing, DHCP, NAT
and IPv6 settings, exactly one global-scope bridge IPv4 address, no overlap with any
reviewed link address or host route, unchanged unrelated links and networks,
and the upstream path. It records the verified allocation so
renumbering cannot pass a completed retry. An identical retry verifies an
owned bridge without creating another. A
partial or conflicting state stops for reconciliation; this step does not
automatically remove any network. The internal plan and journal are private
host evidence. This helper still needs a consumer-facing approval flow.

Bridge creation alone is **not isolated**. On the disposable compute host, a
DHCP client obtained an address and reached its bridge gateway, but a marked
packet also appeared on the upstream interface with NAT disabled. Incus
documents `ipv4.routing` as controlling traffic in and out of a bridge; it
defaults to true. An otherwise comparable disposable bridge with
`ipv4.routing=false` kept DHCP and gateway access, and the marked upstream
packet was not observed during a bounded capture. That test bridge was deleted.

`network-isolation-review --network-plan FILE` reads the original reviewed
network plan, its completed creation journal, current host/network inventory
and verified allocation. It proposes setting `ipv4.routing=false` without
changing the address or DHCP. `network-isolation-apply --plan-file FILE
--approve DIGEST` uses a **separate** durable operation directory. It refuses
missing or changed creation evidence, attached instances, altered upstream or
allocation, and unjournaled policy changes. It records intent before the native
Incus update, verifies ownership, address, upstream and explicit policy, then
marks the operation done. Identical replay checks those conditions without
another update. A failed update retains intent for reconciliation. The original
bridge journal and approved plan stay intact. Both private plans and journals
must survive interruption and replacement.

`oikela-host network-isolation-status --plan-file FILE` reads the original
private reviewed isolation plan and both existing operation records without
creating them. It requires scoped administrator access, distinct private
root-owned journals, completed creation and isolation records, the original
bridge allocation, unchanged host and upstream inventory, zero instances and
an owned bridge whose routing is explicitly disabled. It returns a private
completion status without exposing the address in its result. Missing or
changed evidence stops without updating Incus or rewriting either journal.
The default directories are `/var/lib/oikela/managed-network` and
`/var/lib/oikela/network-isolation`; `--network-state-dir` and
`--isolation-state-dir` select existing private records for qualification.
This read-only progress check is not authorization to attach a workload and
does not prove effective household access or isolation.

The routing setting and readback are necessary but do not alone prove
effective isolation on a particular host. Repeat client DHCP, bridge access
and upstream denial after applying, and separately qualify allowed household
paths, rollback, reboot, workload attachment and replacement before claiming
a usable home network.

`network-rollback-review --network-plan FILE` is a read-only preview of a
possible later bridge removal. It requires both completed private operation
records, the original plan, unchanged host and upstream inventory, the exact
bridge allocation and isolation setting, an empty Incus instance and `used_by`
inventory, and no active DHCP leases. Missing or malformed evidence stops the
review. Its plan explains that only the Oikela bridge and its DHCP service
would be removed; the upstream link, other networks and storage would remain.
`network-rollback-apply --plan-file FILE --approve DIGEST` is a separate,
effectful operation with its own private journal. It requires the exact
reviewed rollback plan and both completed origin records. Before deleting,
it rechecks the host, upstream, bridge ownership, isolation, allocation,
Incus use and DHCP leases, then records intent. The native adapter repeats
the unused-bridge check immediately before asking local Incus to remove the
bridge. A missing bridge after an interrupted delete is accepted only with
the matching `applying` record, unchanged baseline host/network inventory,
and absence of the Incus object, host bridge link and target routes;
otherwise the operation stops for reconciliation. An identical completed
retry verifies absence without deleting again. The original creation and
isolation records remain intact. A lease, attached workload, uncertain
record or changed upstream prevents removal. This remains an internal
product operation, not a household terminal step. Synthetic interruption
and replay tests do not yet qualify live rollback or a fresh home.

Raw observations contain private host addressing and device identities; keep
them outside public issues and commits. This helper is an internal product
component, not a household terminal step. Full effective allowed and denied paths,
rollback, managed ingress, storage transport, core-only household setup and
independent recovery remain open under
#193/#194/#70.
