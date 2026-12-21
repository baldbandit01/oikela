# Protection, recovery and portability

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

A recovery receipt identifies a backup, but cannot bring back one that has
been deleted. Ask whoever manages your backup destination to keep an older
copy protected from everyday deletion, and test restoring it. The
[storage comparison](engineering/storage-comparison.md) explains the remaining checks.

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

If Photos is off, paused or its status cannot be confirmed, the owner’s
**Household protection** page still shows the last verified backup and lets you download its
receipt. It waits to offer another backup that includes Photos until Photos
is available again. Follow the on-page service guidance, open a photo after
restarting, and request a new backup. The older receipt does not cover changes
made after that backup.

After the first successful backup and restore check, open **Household
protection** from the household or **Manage Home**. Check **Most recent
verified backup** and **Next automatic backup**. Select **Back up now** to
request a fresh backup when none is running. If the latest attempt was
interrupted, read its activity details and confirm which older verified
copy is still available before making changes to the destination.

Select **Download recovery receipt** after a verified backup and save it
off the controller. Refresh it after later verified backups. The receipt
identifies the snapshot, its archive checksum, and the verification time.
When available, the capture interval tells you when Oikela collected the
data. To check that a backup can include an access change, look for a
capture that **started after** the change. A later verification time alone
cannot establish that. If the interval is unknown or overlaps the change,
make a fresh backup and check the new receipt before relying on it.
Confirm access again after recovery.

If the controller cannot save progress, keep the previous receipt. Check
controller storage, restart the controller and compare the downloaded
receipt with the saved copy before using a recovery point.

Keep the backup connection and delegated credential, and the owner recovery
password, in independently accessible protected storage. The receipt alone
does not grant access to the backup repository.

Each receipt identifies and verifies one saved backup. A backup service may
list newer copies, but an older receipt cannot verify them. Keep the previous
receipt until a new one has been saved safely. If the newest receipt is
missing, preserve the backup history before attempting recovery; restoring
an older verified copy can lose later settings, Photos and access changes.
Review household access before reconnecting a recovered home. A successful
archive check does not show that its applications or sign-in will work.

## Recover after an outage or loss

- If ordinary sign-in is unavailable and the controller is reachable, use the previously verified independent recovery path.
- If the household is lost, start from a clean recovery system. Retrieve the snapshot identified by the receipt, verify the archive, and extract it to a new private directory. Recovery checks estimated space and, where the filesystem reports a fixed limit, free file entries before publishing anything. If the destination is too small, an operator can choose a larger destination or place the temporary archive on a separate private drive. This check does not establish that applications, rebuilt indexes or a fresh backup will fit. The [engineering recovery procedure](resident-controller.md#replacement-recovery-drill) documents the Linux AMD64 recovery command, input format, and prerequisites.
- Before reconnecting restored services, review who should still have access. An older backup may contain settings for someone you removed later. The extraction command warns about this, but it does not change permissions or make the recovered home safe to reconnect. Keep it offline until access has been reviewed.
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
