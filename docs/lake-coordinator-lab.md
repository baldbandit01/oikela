# Installation walkthrough rehearsal before claim

From the repository root after [development setup](development.md), run
`bash tests/cloud-development.sh verify`. For a narrated trace with the
pinned Go toolchain and module cache on the development path, run
`go test -v -count=1 ./internal/proxmox -run TestLakeCoordinator`.

1. Start with an empty synthetic provider. A single test coordinator saves a
   reviewed plan for VM 9913 and retains the connection key. Read the approved
   operation over fixture TLS. No guest or household exists yet.
2. Watch ten separate runs discard the initiating session at approval, image
   verification, upload intent and task, create intent, accepted create before
   response, create task, start, host key capture and guest verification.
   A second request with independent fixture authority discovers the same
   operation and phase. A helper without that authority is denied.
3. In the lost create response case, the first worker exits. A fresh reader checks
   the observed task and stopped VM before starting it once. A foreign resource
   blocks continuation. The old callback must refresh and a second retry must
   leave the running guest alone. Expect one upload, create and start per run.
4. In an eleventh run, keep the original session and hold the successful
   create response until a second client has advanced to guest verification.
   The original worker receives the task through the normal provider response
   path. Both the late callback and a retry from the stale revision must ask
   for a refresh. Check that the journal stays byte-for-byte identical, the
   retry makes no provider request or image download, and both clients see
   the same revision after refreshing.
5. In the twelfth case the provider accepts the start and the initiating
   device disappears before receiving its task ID. Leave the checkpoint at
   start intent if the caller lacks authority, the operation has zero or
   multiple start receipts, the task belongs to another VM, task status is
   unavailable or the running guest no longer matches the plan. After
   reliable evidence returns, verify the task and running guest against
   the approved operation before recording the independently supplied host
   key. A stale callback or retry must cause no further provider requests.

This tests the native provisioning sequence with an in-memory provider, empty
image fixture, supplied host key and temporary server files. The fake provider
supplies the association between operation and task. A real provider needs
independent evidence of that association. A running VM alone is insufficient.
Both lost-response cases stop the provisioning call before reconciliation. The TLS clients use
prepared trust and a synthetic bearer principal. All provider requests must use the original
fixture grant. The test does not issue real grants or exercise a user-facing
refresh prompt. No phone, actual provider discovery, SSH login,
server power loss, multi-writer locking or household claim is qualified.
Temporary directories and the loopback server are cleaned up by Go tests.

For #59 and #88, a minimal coordinator can retain intent before a guest exists
and observe tasks while devices disconnect. It adds a privileged component
requiring updates, recovery and eventual credential retirement. Provider
metadata avoids that component only where the provider can bind approval,
key custody and exclusive operation identity **before** upload. A guest
description appears too late. Neither design is adopted. The shipping
installer still needs its original workstation files. Continue with the
[ownership protocol](household-ownership-qualification.md) only when the
real installation and independent trust gates are satisfied.
