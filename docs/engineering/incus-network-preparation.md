# Incus managed network preparation (#193)

**Status:** Native inventory, plan and approval-bound bridge creation for the
fresh dedicated Debian 13 compute host. Attaching workloads and household
access remain separate qualification steps.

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
It requires the separately reviewed `compute-network` package stage so Incus
has its DHCP helper; the CLI refuses a missing helper before journaling. A failed create leaves `applying` intent and requires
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

Raw observations contain private host addressing and device identities; keep
them outside public issues and commits. This helper is an internal product
component, not a household terminal step. Effective allowed and denied paths,
rollback, managed ingress, storage transport, core-only household setup and
independent recovery remain open under
#193/#194/#70.
