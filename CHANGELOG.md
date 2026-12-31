# Changelog

## Unreleased

### For households

- Setup stops if a Debian image checksum list is empty or does not name the expected image, so you can retry when the publisher's list is complete.
- If setup cannot read a Debian image checksum list, it stops so you can retry; it no longer silently selects an older image.
- Setup checks the compute machine again after checking the private network. It stops if a workload appeared or the machine’s capacity changed during the check.
- After an interruption during engineering setup, Oikela can check its saved compute packages, compute workload pool and private-bridge routing-disabled steps together; it stops if the host or any step has changed.
- After an interruption during engineering setup, Oikela checks that routing is still disabled on the private bridge and stops if the saved records disagree with the current network.
- Oikela can now check the saved compute package and workload pool steps together after an interruption during engineering setup; it stops if either step or the host has changed.
- Oikela can check whether its reviewed compute-host package step actually finished after an interruption during engineering setup; it stops if the saved record or installed packages disagree.
- Oikela can review Incus, workload storage tools and the private-network helper together as one compute-host package step during engineering setup; a complete home installation remains in progress.
- Oikela can read the CPU and memory totals of an empty, prepared compute host during engineering setup; assigning room to a home remains a later step.
- Oikela can prepare Incus to recognize workload storage tools on a fresh, empty compute host without an operator restarting the service by hand.
- Oikela can now read space on an empty, Oikela-managed storage mirror during engineering setup; assigning space to a home remains a later step.
- Oikela is testing removal of unused private bridges with separate review and safe retry; this engineering step does not change an existing household network.
- Oikela can preview whether its unused private bridge is eligible for later removal. This check never removes a network and stops when a home or device may still be using it.
- Oikela's host preparation can review and apply a private bridge routing setting; access tests remain required before a home is attached.
- On Connect, you can show or hide the Proxmox administrator password and each token while entering them; Oikela hides them again when you switch access methods, submit or leave the page.
- If a claim code is invalid or expired, setup returns focus to its field; other Claim errors focus a message with a next step.
- If Claim succeeds but setup sign-in fails, the message comes before the one-time recovery password so you can save it before reconnecting.
- On the storage and protection step, you can show or hide each backup password while entering it. Oikela hides it again when you submit the form or leave the page.
- If Oikela cannot save Photos setup progress, it pauses and asks the person who manages your home to check storage and restart Oikela. It does not claim Photos or its new backup is ready until that result is saved.
- After verified recovery extraction, Oikela reminds you to review access from an older backup before reconnecting the restored home.
- If Photos cannot read your home's access settings, setup now explains the problem and shows how to try again.
- Photos setup stops and keeps existing data when it cannot read the home's access routes; check that saved access configuration before retrying.
- If an experimental upload is interrupted, the next download may skip a version number. Use the newest published experimental build for a fresh installation.
- The experimental download skips alpha.13 because its upload was interrupted. A new download won’t upgrade an existing test home.
- **Manage access** from Welcome now opens a household owner and recovery overview. An expired controller session returns there after sign-in through your home's identity service.
- After **Keep working**, keyboard focus follows the session result or the sign-in link without discarding what you typed on the setup form.
- You can show or hide each recovery password while entering it during setup, sign-in and password changes.
- Setup explains which Proxmox password to use and shows the connected server so you can switch before approving changes.
- Replacement recovery checks the room needed to unpack a verified backup before publishing it, and can keep its temporary archive on a separate private drive.
- Household protection keeps the last verified receipt available when Photos is off or paused, and waits to offer another combined backup until Photos is available.
- The recovery guide explains that an older receipt verifies only its saved
  backup, even when the backup service lists newer copies.

- Setup checks storage again before sending the installer and creating the virtual machine. It stops if a selected location goes offline, runs short of space or no longer allows the selected files.
- When Photos expands the certificate, Oikela checks home health and sign-in discovery, reports uncertain rollback, and keeps core renewal available after a confirmed rollback.
- If a new automatic Proxmox enrollment stops, recovery remembers the approved server and public certificate even if saved setup preferences change.
- If a Photos request comes from an expired page, Oikela explains that nothing started and offers a fresh progress review.
- A Photos backup reads the library folder it opened at the start, even if another folder briefly takes its place.
- Before preparing a virtual machine, setup shows the selected computer and asks you to review again if it changes.
- If saving backup progress fails, Oikela keeps the previous recovery receipt selected and asks you to check controller storage before trying again.
- When saving a Proxmox connection, setup keeps only valid public certificates from a supplied certificate file. It refuses a file with no usable certificate.
- If publisher image lists conflict or repeat a candidate, setup stops before choosing an image. After you review a valid image, a retry keeps that choice.
- A backup marked core-only now rejects files reserved for Photos during capture and before recovery publication, so it cannot silently include Photos settings.
- If a connected backup drive fills up, Household protection explains how
  to retry. You can still download the previous recovery receipt. Oikela
  checks for an existing copy before starting another backup.
- Household protection shows that attention is needed while a backup is
  interrupted or overdue, and shows a checking status during a new backup.
- If a connected backup drive reports no usable space, setup asks you to
  free space and try again before creating the backup folder.
- Setup shows connected backup storage first and explains how to check
  again if a drive is missing. You can still connect a Kopia service under
  Advanced. Setup shows when a test restore succeeds and what remains
  before your first household backup.
- The recovery guide explains why a receipt cannot restore a deleted backup and why an older protected copy matters.
- Choose **Keep working** before setup expires to stay on the form; reconnect to review saved choices if the hardware check has expired.
- If **Keep working** stops responding, setup warns you and checks the connection again. Your form stays open without submitting your changes.
- Setup explains how to get a separate address for home apps and rejects visible Proxmox host addresses.
- If you stop recovery before Oikela finishes checking a backup, it leaves the recovery folder unpublished.
- If Oikela can’t read the sign-in or Photos database dump, it stops before sending the new backup.
- If your Proxmox connection expires while choosing where your home will run, Oikela keeps your saved choices and asks you to sign in again before checking the hardware.
- If Photos stays off after a backup, Household protection now explains
  how to restart it and check access before backing up again.
- You can now follow a shorter Windows or Linux download guide. You don’t need a GitHub account for the public alpha.
- Retrying Photos setup keeps household sign-in in place. Oikela stops if required access records or existing storage are missing.
- If a backup contains conflicting files that would prevent recovery, Oikela keeps the previous recovery point.
- Oikela checks that you’re still signed in to the same administrator account when you finish linking your sign-in.

### Other changes

- Add a separate, reviewed Debian package stage for the DHCP helper required by managed Incus networking, and retain native Incus create diagnostics after a failed bridge attempt.

- Add approval-bound, journaled creation and readback of an Oikela-owned Incus bridge on a dedicated compute host. Workload access, isolation and rollback remain open.

- Add a read-only plan for a separate Incus network on a dedicated compute host, with automatic internal addressing and no household subnet entry. Network creation and household access remain open.

- Add a reviewed Incus workload pool operation for the selected blank compute disk, with durable intent, ownership readback and safe identical retry. Household setup and fresh-baseline qualification remain open.

- Add a separately reviewed Debian package stage for the Btrfs tools used by managed Incus workload storage. It does not initialize a disk or pool.
- Add an OpenZFS mirror preparation step for two explicitly selected data disks, with host-bound approval and durable retry checks. A failed create that leaves partitions stops without further disk writes. A saved observation can bridge total-memory drift on a journal-bound retry only when all disk and host evidence still matches. One disposable mirror and identical replay were verified; broader recovery and household qualification remain outstanding.
- Add reviewed Debian package preparation for fresh managed compute and storage hosts, with host-bound approval, a durable operation record and safe retry checks; live service and interruption recovery qualification remain outstanding.
- Add a native, read-only preview of fresh Debian compute and storage preparation; that preview makes no disk changes.
- Add a read-only local replay check for saved sanitized public evidence, reporting drift without writing to the data branch.
- Rehearse legacy and before/after recovery receipts against disposable Kopia and PostgreSQL, including exact retry and mismatched-point rejection.
- Add a read-only weekly public GitHub metadata report with explicit missing
  Ready, acceptance and execution evidence; it does not schedule or dispatch work.
- Add a controlled public evidence store adapter that appends only validated
  sanitized records and preserves the older evidence tree. Live capture is still gated.

- Add a read-only, allowlisted public engineering evidence preview with pinned
  repository checks and synthetic privacy fixtures. Public writing remains gated.

- Private network lab teardown checks recorded namespace identities and reports uncertain allocations, mismatches or failed cleanup; synthetic tests cover interruption and collisions.
- Reject ambiguous Debian VM image choices and check the dated SHA-512 list before presenting a build for review.

- Rehearse losing the VM start response during installation. The synthetic
  coordinator verifies the original task and guest without starting it twice.

- Test that a delayed creation response and a stale retry preserve the
  second device’s progress in the synthetic enrollment coordinator.

- Document the Six-Month Test and how households should recover if an operator disappears. These goals still need qualification.

- Keep the working sign-in proxy running when retrying an already connected Photos setup. Stop for review if the saved routes no longer match.

- Require the same active local administrator session to finish linking a sign-in account.

- Stop Photos setup retries when established data paths are missing. Refuse an automatic restart if the storage directories change during backup.

- Check that the linked administrator still matches when sign-in completes and whenever a single sign-on session is used.

- Keep the previous recovery point when a backup contains duplicate files or conflicting paths that would prevent restoration.

- Separate the developer preview from experimental setup and document exact Setup checksums. Retire the completed design handoff and superseded logo studies.

- Clarify that a same-pool copy alone cannot meet managed production backup requirements. The capacity experiment now treats unknown physical backing separately from available space.

- Keep engineering integrations off the browser and document Issue-based dispatch alternatives that do not require Projects access. Live dispatch remains paused.

- Show when a backup was captured separately from when its archive was checked. Delayed checks no longer postpone a fresh backup. Keep the previous receipt on interruption.

- Require a continuous minimum household ownership demonstration before household-scale Photo Import qualification, while preserving protected zero-app setup and independent synthetic importer experiments.

- Keep Photos stopped across backup interruptions and restarts when the owner chooses Stop Photos in Household protection. Recover the original running service after capture worker loss and report unconfirmed recovery.

- Establish a traced GitHub backlog and a paused engineering pilot with private, provider-independent evidence tools and reproducible scorecards.

- Adopt The Lake Test as a binding, provider-independent requirement from
  enrollment onward. Reconcile specification, requirements, backlog and loss
  qualification; record the current workstation-only enrollment gap.

- Document the installer connection currently needed for manual management
  and reproduce loss of the enrollment files and loopback connection.

- Download a standalone Windows or Linux setup program without cloning source or installing development tools. Choose stable, experimental or an exact version, verify release files, retry interrupted transfers and retain an offline recovery kit.

- Select the current experimental alpha on Linux and Windows. Exact RC1 pins still work. Stable remains the default.

## v0.3.0-rc.1

- Select stable, an explicit experimental candidate or a pinned tag from the workstation. Publish qualified private RCs automatically.

- Stage verified private packages on both workstations and restore a stopped controller from the same candidate.
- Remove the Git guest requirement from the development planner. Regenerate one-IP plans.

External contributions still require DCO 1.1 sign-off. [Direct agent work under an authorized assignment](CONTRIBUTING.md#owner-authorized-project-development) is exempt from mandatory human certification.

The first GitHub development baseline follows the v0.2.20 workstation installer candidate. See the [development history](docs/baseline-transition.md) for earlier milestones. No previous tag is assigned to this snapshot.

- Build Linux, Windows and host installation kits from a reviewed commit
  for GitHub Releases. Include checksums, notices and rebuildable source.
- Review GitHub Latest controller updates before installation. Verify the
  exact version and archive, restore after failed restart and recover a
  stopped controller from trusted staged files.
