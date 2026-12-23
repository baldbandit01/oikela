# Debian package preparation preview (#193 and #194)

**Status:** Read-only internal component under the December 23 fresh-host
decision in [#191](https://github.com/baldbandit01/oikela/issues/191).
It does not install software or configure a host.

`oikela-packages preview --role compute|storage` reads the local machine and
Debian 13 identity and simulates the configured package transaction with
`apt-get -s --no-install-recommends`. Compute requests Incus. Storage requests
OpenZFS tools, DKMS, the current kernel headers and ZED. The reviewer rejects
removals, upgrades, malformed or repeated package lines and any missing
required package. The preview binds role, machine identity, kernel and planned
package versions in a digest. It does not establish repository authenticity
or permission to install.

Keep raw machine observations and transaction records private. This helper is
an engineering step for later product integration, not a household terminal
step. The next implementation must reobserve before applying, preserve a
durable operation record, install only a matching transaction, verify packages
and services, and safely reconcile interrupted installation. It must then
join the host/disk preview with an authorized browser flow. No core-only home,
managed network or mirrored storage is qualified by this package preview.
