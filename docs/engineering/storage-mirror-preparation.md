# Storage mirror preparation review (#194)

**Status:** Read-only checkpoint toward the December 23 fresh-host direction
in [#191](https://github.com/baldbandit01/oikela/issues/191). No pool is created
by this change.

After OpenZFS packages are installed, `oikela-host storage-observe` reads the
local Debian host, disk tree, stable device links, disk signatures and existing
pool names. `oikela-host mirror-review --observation FILE --disk-one ID
--disk-two ID` requires two explicitly selected blank data disks. It refuses
any existing pool, an unidentified or selected system disk, changed or repeated
identities, partitions, mounts and signatures. The preview names the system
disk exclusion and explains that creating the mirror will erase the two
selected data disks. Its digest binds the observation and selection; it is not
authorization to erase.

Keep raw observations and plans private because they contain machine and
device identities. The helper is an internal product component, not a
household terminal step. The next bounded work must reobserve immediately
before applying, require exact scoped approval, create the mirror only on the
selected disks, durably reconcile an interruption and verify pool membership.
The core-only household, capacity policy, transport to compute and independent
backup remain open under #193/#194/#70.
