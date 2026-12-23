# Storage mirror preparation (#194)

**Status:** Internal preparation helper under the December 23 fresh-host direction
in [#191](https://github.com/baldbandit01/oikela/issues/191). Live mirror creation
and recovery qualification remain pending.

After OpenZFS packages are installed, `oikela-host storage-observe` reads the
local Debian host, disk tree, stable device links, disk signatures and existing
pool names. `oikela-host mirror-review --observation FILE --disk-one ID
--disk-two ID` requires two explicitly selected blank data disks. It refuses
any existing pool, an unidentified or selected system disk, changed or repeated
identities, partitions, mounts and signatures. The preview names the system
disk exclusion and explains that creating the mirror will erase the two
selected data disks. Its digest binds the observation and selection; it is not
authorization to erase. `oikela-host mirror-apply --plan-file FILE --approve DIGEST`
requires the exact private plan and approval on the storage host. It locks a
root-owned durable operation record bound to the full reviewed plan,
reobserves immediately before effect,
creates only the selected mirror without a force flag, and verifies the pool's
creation marker, health and both members before marking the operation complete.
An identical retry can recognize a pool created before a lost response. Unknown
pool ownership, membership or health stops without deleting anything.

Keep raw observations and plans private because they contain machine and
device identities. The helper is an internal product component, not a
household terminal step. The current source path needs independent review and
live qualification before it can count as an installed mirror. No automatic
pool destruction or repair is implied by the retry behavior.
The core-only household, capacity policy, transport to compute and independent
backup remain open under #193/#194/#70.
