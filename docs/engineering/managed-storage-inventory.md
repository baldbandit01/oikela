# Read-only OpenZFS capacity screen (#194)

**Status:** Internal Go product component with synthetic growth review and a
native, read-only observation for an empty, already prepared OpenZFS mirror.
It is not connected to the household browser or a quota-changing command.
It does not establish a storage grant, reserve policy or usable allocation.

`oikela-host storage-capacity-observe --mirror-plan FILE` requires the original
private mirror plan and completed private operation record. It rechecks the
selected Debian storage host, protected disk identities, sole pool, ONLINE
mirror, ownership marker and both members. After reading capacity, it checks
mirror health, ownership and membership again. If that check fails, inspect
the mirror before retrying with the original plan. These separate reads
cannot detect changes that reverse between checks.

Numeric `zpool` and `zfs` readback
reports pool size, allocated and free separately from root dataset used and
available. It reports assigned and reserved bytes as zero only when the root
filesystem is the **only** ZFS object; any child dataset, volume or snapshot
stops this empty-mirror observation. A missing or changed journal also stops
without creating a directory. The completed mirror journal must have no
allocation, and root quota, reservation, reference quota and reference
reservation must all be unset or zero. Root used may include ZFS metadata. Neither
pool free nor root available is an approved usable amount. Native readback
can change after observation and must be repeated at the allocation boundary.

`internal/managedhome/zfs_inventory.go` accepts numeric, headerless observations shaped like `zpool list -Hp -o name,size,alloc,free` and `zfs list -Hp -o name,used,available,quota,reservation`. It does not run these commands or choose how a prepared pair is reached. An exact pool name, exact dataset names and an independently supplied list of Oikela-owned assignments are required. Missing, duplicate, malformed and unlimited home quotas stop the review. Bytes are checked for overflow. A missing safety-reserve value stops the review; this component does not select one.

The fixture illustrates a 500 GiB limit with 100 GiB used and a request for 250 GiB more. Another home has 300 GiB assigned with 50 GiB used. The pool reports 1,200 GiB free. With a **caller-supplied** 100 GiB safety reserve, the two homes have 650 GiB of unused limits and 450 GiB remains uncommitted under this conservative screen. The proposed limit is 750 GiB, inside that observed headroom. A request for 500 GiB more is outside it. The result separately reports dataset used and available bytes, total assigned limits, OpenZFS reservations, the supplied safety reserve and pool free bytes. Dataset `used` can include snapshots; it is not a measurement of only household files.

This calculation is an early refusal screen, not approval to allocate. A pool may contain untracked users, slop space or concurrent writers, and observations can become stale. Before a real #193/#194 creation or growth action, Oikela must verify the authorized compute/storage pair and grant, reconcile every owned allocation, apply an owner-approved reserve policy, recheck capacity at the write boundary, enforce the limit and read back the result. Storage transport and privilege scope remain open. The named disposable pair now has separate owner authorization for live read-only qualification; no household allocation is authorized by this component. Core-only provisioning can proceed independently of #42; application placement will consume #42 declarations later.

Run `go test -count=1 ./internal/managedhome` for synthetic success and negative cases. The full repository verification remains required before integration. Raw host and capacity observations are private operational evidence; no household data is used.
