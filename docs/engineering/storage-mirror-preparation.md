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
If OpenZFS wrote its standard two-partition layout before refusing creation,
retry can continue on the already prepared data partitions only when the same
full-plan journal exists, both disk identities and partition layouts still
match, no signatures or importable pool are present, and exact approval is
repeated. It does not wipe disks or use force. An unexpected artifact stops.

Keep raw observations and plans private because they contain machine and
device identities. The helper is an internal product component, not a
household terminal step. The current source path needs independent review and
live qualification before it can count as an installed mirror. The first live
attempt exposed OpenZFS's 32-character pool comment limit and left the two
approved data disks partitioned without a pool. The marker-length correction
and partial-state continuation are source work pending independent review;
live storage testing is paused by the owner. No automatic pool destruction or
general repair is implied by the retry behavior.
The core-only household, capacity policy, transport to compute and independent
backup remain open under #193/#194/#70.
