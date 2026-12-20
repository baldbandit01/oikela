# Protection, recovery and portability

## Check the copy you can recover

Open **Check protection** from Welcome, Photos or Access away from home
when a warning appears. Look under **Most recent verified backup**.
The daily schedule shows what Oikela plans to back up. The saved copy
may be older than your Photos installation. If Photos is missing or
its coverage is uncertain, keep earlier receipts and your originals.
Finish Photos setup if needed. Choose **Back up now** when available,
then check that the new copy includes Photos before saving its receipt.

If the selected receipt is incomplete, the page hides its downloads.
Keep the recovery material you already have. If the check date is in
the future, confirm the home clock before trusting the displayed dates.
An archive check alone cannot confirm that a restored app works.

## If Photos stays off after a backup

**Backup current** describes the last checked copy. Photos can still be
offline. Open **Household protection** as the owner. If Photos is paused
for a backup, wait for the backup to finish and reload the page.

If Photos stays off and you want it back on, choose **Confirm stop** when
offered. This keeps Photos off for everyone until you choose **Start Photos**.
If someone stopped Photos on purpose, check with them first. If the controls
change, reload and check the current status before acting.

Open a photo after restarting. Then return to **Household protection** and
choose **Back up now**. Keep your earlier receipt until a new verified copy
includes Photos. Restarting Photos alone does not update your backup.

## Choose and verify protection

Choose a backup location that covers the failure you care about.
A second folder or snapshot on the same storage pool disappears if the
pool fails. It cannot be your only [qualifying backup](decisions/adr-storage-protection.md).
Keep the recovery instructions and keys somewhere you can reach without
the original home. A separate
copy on the same machine may help with an application failure. Recovering
after loss of the machine requires a destination and recovery material
outside it. Check [the current protection profile](status.md) before
depending on a particular service or placement.

A recovery receipt identifies a copy. It cannot bring back a deleted
backup. Keep a separate version that your everyday backup account cannot
erase. Check that you can restore it before relying on it. See the
[storage comparison](engineering/storage-comparison.md) for what has been tested.

Before sending a backup, Oikela reads the sign-in database dump and any
included Photos database dump through to the table data. If a dump is cut
short and cannot be read, backup stops. Keep your last verified copy and
retry. Reading the data can extend the Photos pause on large databases.

During backup verification, Oikela rejects duplicate paths and files that
would also have to be directories during recovery. Keep the previous receipt
and check the source layout before retrying. A successful archive check
still requires a separate application restore test.

If Photos storage disappears during a backup, Photos may stay stopped.
Check the original library and database before attempting a restart.
Do not create empty directories in their place. A setup retry checks for
missing directories and credentials after Compose preparation. A backup
also compares the directory device and inode numbers during capture.
These local checks cannot authenticate an external mount, detect a swap
that predates the check or prevent every concurrent change. Keep the last
verified point until storage and a new backup have been checked.

After the first successful backup and restore check, open **Household
protection** from the household or **Manage Home**. Check **Most recent
verified backup** and **Next automatic backup**. Select **Back up now** to
request a fresh backup when none is running. If the latest attempt was
interrupted, read its activity details and confirm which older verified
copy is still available before making changes to the destination.

Welcome and the saved guide describe the same verified copy. Installing
Photos does not add it to an earlier backup. If coverage is unknown or
Photos is excluded, keep the originals. Check protection and wait for a
verified backup that explicitly includes Photos before relying on it.
The time shown for a successful check cannot establish what was included.

Select **Save the guide, receipt and backup tool** on the Welcome screen
or in **Household protection**. Keep the ZIP on another device alongside
the matching Oikela software. Open **Read me first.txt** there while your
home is still available. Check for a tools folder and the separate receipt.

If you receive **Oikela-guide-only.txt**, the backup tool could not be
verified or was missing. Keep any previous ZIP. Try again after a successful
backup check. The tool is a private copy of the verified Linux AMD64 Kopia
executable already on your controller. It can help a technician retrieve
your backup if the tool publisher goes offline. You still need Oikela,
the backup destination, separate credentials and help rebuilding your home.

After each verified backup, choose **Save just the guide and receipt**.
Save a fresh ZIP when the tool version in your guide changes. The instructions and receipt should be readable without
signing in. Keep earlier versions. **Download recovery receipt** saves just
the JSON for recovery tools. The receipt
identifies the snapshot, its archive checksum, and the verification time.
Keep the backup connection and delegated credential, and the owner recovery
password, in independently accessible protected storage. The receipt alone
does not grant access to the backup repository.

**Each receipt verifies one backup.** A newer entry in the backup service
may contain later changes. An older receipt cannot verify that entry.
Keep your previous receipt until you have safely saved the new one. If a
recent receipt is missing, preserve the backup history before starting
over. Restoring an older copy can also bring back access you removed later.
Review membership before reconnecting a recovered home.

For a connected drive, keep the drive and backup password. The drive
receipt includes the repository ID. For a service, keep the server address,
trusted certificate fingerprint, account name, device name and password
separately. If setup found the fingerprint automatically, obtain a trusted
copy from your service administrator while the service is available.
The independent recovery password is for access to the controller.

## If the home computer won’t start

**Stop before reinstalling.** Your files may still be on the drives.
Leave the machine off. On another device, open `Oikela-recovery-guide.txt`
and look for the capture dates and what the backup included. A later check
date does not extend the capture. A missing password, an unfinished backup
or an unreachable drive leaves questions open about what you can recover.

Keep every original drive and unrelated volume safe. Ask a trusted data
recovery specialist to preserve the drives first if you cannot identify
them or check their contents safely. Keep newer originals separate until
you can compare them with the restore. Do not overwrite either copy.

Have a trusted technician verify the backup against the saved receipt
before rebuilding on a clean, separate system drive. This version still
needs help to restore a working home. Review who should have access before
reconnecting, check familiar files and make a new verified backup.

## Recover after an outage or loss

- If ordinary sign-in is unavailable and the controller is reachable, use the previously verified independent recovery path.
- If the household is lost, start from a clean recovery system. Retrieve the snapshot identified by the receipt, verify the archive, and extract it to a new private directory. The [engineering recovery procedure](resident-controller.md#replacement-recovery-drill) documents the Linux AMD64 recovery command, input format, and prerequisites.
- Reconstruct or rebind provider access, DNS and networking, identity and application state on the replacement environment. Verify sign-in, restored data, and a fresh backup before relying on it. Treat old provider credentials and identifiers as things to review and rebind.

The [recovery drill](resident-controller.md#remaining-acceptance-gates)
demonstrated retrieval and database replay after simulated source loss.
A complete replacement home, native-device trust, and owner acceptance have
separate qualification gates.

## Move or leave

Independent data and configuration recovery are separate tasks. Identify
application exports, protected user-data backups, and the configuration and
credentials needed to use them. Validate the exported or restored data on
the destination before removing the old home. The [portability and exit
requirements](product-specification.md#r-portability-001--infrastructure-portability)
describe the product commitment. [Current status](status.md) records which
replacement and detachment flows have been exercised.
