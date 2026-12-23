# Incus managed network preparation (#193)

**Status:** Read-only native inventory and plan for the fresh dedicated Debian
13 compute host. Creating the bridge, attaching workloads and household access
remain separate qualification steps.

`oikela-host network-observe` reads the local Incus daemon, existing networks,
host interfaces, IPv4 addresses and main routes. It ignores a changed Incus
default remote. `network-review --observation FILE` requires the selected
compute host, one verified upstream interface and no existing Incus-managed
network. It refuses unknown inventory, duplicate names, an existing Oikela
name, ambiguous default routes and an upstream interface without a usable
address. The private digest binds the complete observation.

The plan proposes one separate Oikela-owned bridge. Incus will choose the internal IPv4
range, provide DHCP, and keep NAT and IPv6 disabled in this first network
stage. The operator does not supply a household subnet. The plan warns that
the chosen range, effective route and unchanged upstream connection must be
verified before any home workload is attached. This preview does not create a
network, reserve an address or prove access and isolation. A later apply must
obtain exact approval, persist intent, identify only Oikela-owned effects,
verify effective configuration and support interruption and safe retry.

Raw observations contain private host addressing and device identities; keep
them outside public issues and commits. This helper is an internal product
component, not a household terminal step. Managed ingress, storage transport,
core-only household setup and independent recovery remain open under
#193/#194/#70.
