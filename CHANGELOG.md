# Changelog

## Unreleased

### For households

- Welcome, Household protection and the offline guide explain which
  passwords and backup details to keep where you can reach them if
  your home computer stops working.

- The saved recovery guide explains how an older backup can restore
  access for someone you removed and what to check before reconnecting.

- Household protection warns you when Photos is running but its restart
  setting prevents a combined backup. Checking the page leaves Photos
  running and keeps your last verified receipt available.

- Before preparing a virtual machine, setup shows which computer will change
  and who could be affected. You can cancel before creation. If the target
  changed, setup asks you to check it again.

- If a new backup finishes before you save the receipt shown on screen,
  Oikela shows you the updated date and coverage before you download.
  Household protection also shows how long ago the checked copy began.

- Oikela now rejects backups labeled as core-only if they also contain
  Photos connection settings or administrator files. Setup stops before
  copying those entries, checks the saved backup and checks it again
  before publishing the recovery folder.

- When saving the Proxmox connection, setup keeps only public certificates
  from the supplied certificate file.

- If setup stops while connecting to Proxmox, new installations remember the
  approved server and its certificate settings for recovery, even when your
  saved setup preferences change.

- Setup checks storage again before sending the installer and creating the
  virtual machine. It stops if a location goes offline, runs short of space
  or no longer allows the files you selected.

- When adding Photos changes your home’s certificate, Oikela checks
  both your home page and sign-in service before continuing. If it can’t
  confirm recovery after a failed change, it tells you what to check.

- A Photos backup now reads from the library folder it opened at the
  start of the backup, even if another folder briefly takes its place.

- If sign-in is unavailable after a restart, the home page explains how
  to try again. Oikela also tells you when the sign-in service couldn’t
  check your password.

- If the Photos setup page expires or your home changes, choose **Review
  Photos again** to see progress without repeating your last request.

- After changing your recovery password from Manage access, you can sign
  back in there with your usual owner password.

- You can show or hide each domain key and the one-time password on the
  older activation screen. Closing connection details hides the key again.

- “Backup current” refers to your last checked copy. If Photos stays off
  after a backup, Household protection guides you through restarting it
  and keeps your previous recovery receipt available.

- Photos and Access away from home now show the same backup warnings
  as Welcome and link to the details.

- Check protection now separates what the next backup should include
  from what the saved copy actually covers. If its receipt is incomplete,
  the page warns you and hides unavailable downloads.

- Welcome and the saved recovery guide now use the same backup record to
  show whether Photos was included. If the records disagree, Oikela tells
  you coverage is uncertain.

- Setup points you to the error after a failed submission. If you use
  **Keep working** with a keyboard, focus follows the result or the link
  to resume. Form controls have clearer outlines in both color themes.

- If **Keep working** stops responding, setup warns you and checks your
  connection again. Your form stays open without submitting your changes.

- If Photos setup takes a while to respond, choose **Check Photos
  progress** to see what happened before trying again.

- Setup hides revealed passwords when it detects an expired session.
  Tabbing into a replacement token field no longer shows its contents.

- If you need to sign in again from Manage access, Oikela remembers
  whether you were changing your recovery password or opening controller
  administration. An expired password change requires a fresh submission.

- Use **Show** to check what you typed when resuming setup, connecting
  Proxmox, choosing backup storage or changing your recovery password.
  Each field has its own control.

- Backups now stop if Oikela can read the list of database tables but
  cannot read the data in them.

- You can now follow a shorter Windows or Linux download guide. You don’t need a GitHub account for the public alpha.
- If you retry Photos setup, Oikela keeps your working sign-in connection. It stops if it can’t find your existing photos where it expects them.
- If a backup contains conflicting files that would prevent recovery, Oikela keeps the previous recovery point.
- Oikela checks that you’re still signed in to the same administrator account when you finish linking your sign-in.

### Other changes
- In the private HTTPS research build, let the signed-in owner review access
  after setup and return to that page after signing in again.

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

- Show the current installer connection limit in Welcome and the portal.
  The isolated research build tests private HTTPS claim, owner proof,
  guided continuation, protection, Photos review, sign-in and rescue.
  Default builds have no new management listener.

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
