# Which computer will change?

Review inventory for [#127](https://github.com/baldbandit01/oikela/issues/127).
These actions have different consequences. A visible name alone cannot
establish ownership. Keep selection, permission checks and confirmation
of the result separate.

| Action and implementation | What can change and who depends on it | How to stop or recover |
| --- | --- | --- |
| [Connect hardware](../../internal/resident/provider.go) | Automatic enrollment creates scoped identities and permissions at the selected Proxmox site. These can outlive this setup session. | Change server before enrollment. After a partial write, reconcile the journal before creating more identities. Discarding a guest plan leaves these grants intact. |
| [Create a guest](../../internal/proxmox/native_vm.go) | Uploads a setup image and creates a new virtual machine. Other workloads share host CPU, memory and storage. A reused network address could affect another device. | Cancel before submission. After an uncertain write, inspect tasks and the reserved VM number. Setup files may remain. Do not assume automatic cleanup. |
| [Dedicated network trial](../../internal/resident/managed_setup.go) | The separately enrolled host component can activate a network and attach a trial guest. Removing a trial can disconnect users and delete guest-only data. | Check status after interruption. Keep only after the independent device check. Confirm removal from the host record before reusing resources. |
| [Prepare the household](../../internal/resident/home_prepare.go) | Configures services in the selected guest. Household sign-in and access depend on the registered address, trust and credentials. | Review before preparing. A failed operation needs reconciliation. Keep existing credentials and receipts available. |
| [Install Photos](../../internal/resident/home_photos.go) and [control the service](../../internal/resident/photos_owner.go) | Changes the guest application and may update shared certificate routes. Stopping Photos interrupts access for everyone and prevents a combined backup finishing. | Leave before authorizing installation. After a stop, explicitly restart, check access and verify a new backup. Restarting alone proves no coverage. |
| [Back up](../../internal/resident/home_backup.go) or [recover](../../internal/resident/replacement_linux.go) | A combined backup may pause Photos and consume shared space. Recovery publishes files to a new destination. | Keep the last verified receipt. Preserve the original disks and check the restored copy separately before deciding whether to switch systems. |
| [Update the controller](../../internal/resident/controller_update.go) | Replaces controller software and can interrupt household administration. | Review before installing. If completion is uncertain, use the [interrupted update procedure](../troubleshooting.md#recover-an-interrupted-controller-update). |

Provider-console edits, direct bootloader and operating system file changes,
physical disks and upstream router changes remain outside these routine
household controls. A managed trial is a distinct capability with its own
host authorization.

## Verification limits

The controller checks the submitted guest review against current enrollment,
the guest management key and applicable network checks before starting a
worker. A dedicated trial also requires a matching review for status,
confirmation and removal through setup. The provider still has to confirm
scope, storage, vacancy, address and guest state. These checks do not prove
physical host identity after replacement behind an unchanged endpoint.

Use the synthetic cases in [guest review tests](../../internal/resident/guest_review_test.go)
with similar names, cancellation, changed placement and an interrupted
preflight. [Native VM tests](../../internal/proxmox/enrollment_test.go)
exercise a separate provider fixture. Keep live guest creation, independent
inspection of unrelated workloads and protection, and uncoached recognition
under [#52](https://github.com/baldbandit01/oikela/issues/52) open.
