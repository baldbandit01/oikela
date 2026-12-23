# Storage mirror preparation (#194)

**Status:** Internal preparation helper under the December 23 fresh-host direction
in [#191](https://github.com/baldbandit01/oikela/issues/191). One disposable
mirror was created and verified; broader recovery qualification remains open.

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
If OpenZFS wrote partitions before refusing creation, the journal proves only
that Oikela intended to create the mirror. It cannot prove that those partitions
belong to that attempt. An identical retry stops without writing, even if the
partitions resemble OpenZFS's layout. After an owner-controlled clean baseline
restoration, the helper can retry only with the original private plan,
approval, and applying journal. A changed total-memory reading can be bridged
with `--approved-observation FILE`: the file must reproduce the original plan,
and the new observation must match it in every other host, disk, mount,
signature and pool field. The helper checks this again immediately before
creation. Changed capacities, disk identities or partitions still stop. The
helper does not wipe, restore or repair the partial state.

Keep raw observations and plans private because they contain machine and
device identities. The helper is an internal product component, not a
household terminal step. The first live attempt exposed OpenZFS's 32-character
pool comment limit and left the two approved data disks partitioned without a
pool. After owner-controlled restoration of only the two data volumes, the
corrected, journal-bound retry created one healthy mirror. Readback verified
both selected members, the ownership marker, the unchanged operating-system
disk and a completed journal. An identical retry from a new SSH session kept
the same pool identity and journal. This does not demonstrate a fresh-baseline
installation, replacement-workstation recovery or unattended household setup.
No automatic pool destruction or general repair is implied by retry behavior.
The core-only household, capacity policy, transport to compute and independent
backup remain open under #193/#194/#70.
