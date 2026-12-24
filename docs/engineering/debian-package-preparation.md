# Debian package preparation (#193 and #194)

**Status:** Internal host package step under the December 23 fresh-host
decision in [#191](https://github.com/baldbandit01/oikela/issues/191).
It does not initialize disks or configure services.

`oikela-packages preview --role compute-platform` reads the fresh compute
machine's Debian 13 identity and simulates one configured transaction for
Incus, Btrfs tools and `dnsmasq-base` with
`apt-get -s --no-install-recommends`. One digest approves that exact package
transaction, and one private journal at
`/var/lib/oikela/compute-platform-packages` tracks interruption and retry.
The package manager may still start Incus before it notices Btrfs tools;
the separately reviewed driver refresh stage remains available when the
native driver readback requires it. This combined package stage has source
tests but has not been run from a clean Debian baseline.

The older `compute`, `compute-storage` and `compute-network` roles retain
their separate journals for already prepared engineering hosts. They are not
replayed as a substitute for the combined fresh-host record. The individual
roles request Incus, Btrfs tools and `dnsmasq-base` respectively.
Storage requests OpenZFS tools, DKMS, the current
kernel headers and ZED. The reviewer rejects
removals, upgrades, malformed or repeated package lines and any missing
required package. The preview binds role, machine identity, kernel and planned
package versions in a digest. It does not establish repository authenticity
or permission to install. The explicit `apply --plan-file FILE --approve DIGEST`
operation rechecks the local host and transaction before requesting root-owned
package installation. It pins reviewed versions, refuses unreviewed install or
configuration actions and records `applying` and `done` phases in a private, durable directory
on that host. A repeated completed request verifies versions without installing
again. A failed install can be retried with the same plan if the package manager
can still simulate its remaining work. A damaged or locked dpkg database requires
diagnosis and is not automatically repaired. Repository authenticity requires
separate qualification.

`oikela-packages status --plan-file FILE` is a read-only completion check for
the original reviewed plan. It locks an existing private journal without
creating one, requires scoped administrator access and the original root-owned
directory, lock and record, and accepts only canonical, unambiguous journal
fields. It requires a `done` record with the same digest and no unrelated
allocation, verifies the host identity and installed versions, and returns a
completed status. Missing, incomplete, changed or exposed records stop the
check. The helper never simulates or installs during this readback. Later
installer orchestration can use this result before moving to another stage.

Keep raw machine observations and transaction records private. This helper is
an engineering step for later product integration, not a household terminal
step. Btrfs package availability does not select or initialize a disk. Incus
pool creation, managed network setup, browser
authorization and a core-only home remain separate qualifications.
