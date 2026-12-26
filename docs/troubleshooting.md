# Troubleshoot an installation or household

## Where did you get stuck?

| What happened | What to do first |
| --- | --- |
| I’m unsure which download to use | [Choose the file for your computer](prerelease.md#download-once). You only need one. |
| Setup says there’s no stable release | [Start again](prerelease.md#start-setup) and choose **2** for **Experimental**. |
| The download stopped | Check your connection and free space. Retry the same version. If a file check fails, stop and ask your helper. |
| I closed the window after setup started | Keep your files. [Resume on the same computer](prerelease-details.md#resume-an-installation) with your helper before approving any more changes. |
| My home opens but Photos won’t start | [Check your home and backup first](household.md#add-photos). Keep your original photos where they are. |

When asking for help, share the version and the last step you saw.
Leave out codes, passwords, addresses and personal files.

## The installer cannot download an archive

For helpers using a script or an offline kit, check that the installer was obtained through the approved channel and
matches the expected version and digest. Use the generated release
launcher. A source template has no archive pin. If GitHub returns 403 or
404, verify the permanent tag and intended access on a trusted workstation.
For private or unavailable assets, use the
[staged-artifact path](install-controller.md#verify-and-stage-the-release).
Never enter a GitHub credential on the controller. After an interrupted
download, rerun the same verified launcher with the original enrollment
directory if enrollment already started.
Stop at a checksum mismatch and obtain the expected digest and archive
through independent, trusted channels.

## Debian image selection cannot verify a checksum list

If setup cannot read a dated Debian image checksum list, or the list is empty
or does not name the expected image, preserve any previously reviewed plan and
staged file. Retry initial selection when the publisher's list is complete.
These failures do not justify silently selecting an older image. For an
offline retry, only a complete staged workload image can
be verified against its [original approved plan](controller-enrollment-lab.md#go-led-workload-installer-local-development).
A fresh download still needs online confirmation; resolving latest again starts
a new review.
Publisher authentication and managed image promotion are still tracked in
[#50](https://github.com/baldbandit01/oikela/issues/50) and
[#65](https://github.com/baldbandit01/oikela/issues/65).

## Claim or setup was interrupted

Use the original workstation or host enrollment context and trusted
connection. Resume from its private enrollment directory and check the
reported operation state. If a guest was created, reconcile its identity
and task history before submitting any further create request. A browser
session can expire while a separate operation is still running.

Open the printed claim URL through the intended local connection. Check
that the trusted forward is still running, that you are using the exact
address printed by the installer, and that the host key agrees with a
trusted console or enrollment record. For the resume entry points see
[install and configuration](install-controller.md#resume-an-existing-enrollment).

## Household sign-in or an application fails

Check local portal access first, including DNS, the expected HTTPS
hostname, and the certificate. Use the previously verified independent
recovery sign-in if the ordinary identity service is unavailable. If one
optional application failed, confirm the core home and protection status
before retrying it from its own operation view. See
[networking](networking.md#verify-household-https) and
[Photos setup](household.md#add-photos).

## Photos setup paused during a secure connection check

Open your usual home page and check that you can sign in. If both work,
return to **Photos** and choose **Resume Photos setup**. Check protection
after setup. Your last backup might cover only the home you had before
adding Photos.

If your home or sign-in is unavailable, leave Photos paused. Open Oikela
on your setup computer and use **Use recovery password** if offered.
Keep the recovery receipt you already saved. If you see a certificate
warning, stop and ask for help before entering a password.

## Backup or away access cannot be verified

Check the last verified backup and its receipt, then verify that the
destination is still available. Follow [protection and recovery](protection-and-recovery.md)
before replacing a destination or starting over. For private access, first
confirm a working local sign-in, then check from an enrolled device on a
different network. A working tunnel by itself does not verify household
access. See [the away-access check](networking.md#check-access-from-away).

When reporting a problem, include the version and platform, the last
completed stage, the exact symptom, and what you already checked. Use a
synthetic example and omit keys, tokens, private addresses, recovery
material, and household data. See [contribution guidance](contributing.md).

## Recover an interrupted controller update

If the download failed before replacement, inspect **Account → Controller
updates**, check again and approve the reviewed version again. After a
failed restart confirm the old version responds and sign in again. If the
journal remains queued or installing, the service is unhealthy, or a
rollback copy remains, avoid another install or guest creation.

Use independent console or pinned SSH access as the enrolled non-root
service account. Inspect both user units with `systemctl --user status
oikela-controller.service oikela-controller-update.service` and their journal.
Wait for active work to finish. Reconcile any interrupted provider work
against the provider's own records. Back up the private controller directory
and recovery material securely. Confirm the chosen exact version (including any prerelease suffix) can read
the current data. Do not use this procedure for a schema downgrade, an
unclaimed guest, an uncertain service account or a compromised installation.

Stage the verified known-good Linux kit privately on the controller. From
the extracted kit, after reviewing the stop and recovery, run

```bash
systemctl --user stop oikela-controller.service
bash ./recover-controller.sh ./oikela-linux-amd64 \
  "${TRUSTED_BINARY_SHA256:?Use the independent binary digest}" \
  "${TRUSTED_VERSION:?Use the matching unprefixed version}"
```

The helper refuses an active service or updater. It checks the staged
binary before execution, retains prior files and update records in a new
private recovery directory, installs the verified executable and checks
the running version. It requires no GitHub connection. A failed daily
check while offline does not block local sign-in. If interrupted again,
inspect both units and all recovery directories before repeating with the
same verified kit. Preserve the records until you have verified local
recovery sign-in, household state and backup access. Do not delete or
replace administrator or provider credentials to clear an update.
