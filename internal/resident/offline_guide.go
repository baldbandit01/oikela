package resident

import (
	"fmt"
	"io"
	"time"

	"oikela/internal/backup"
)

// Only return instructions. Never pass the saved connection, account or
// credential fields through to a recovery download or Welcome.
func (s providerState) recoveryChecklist() []string {
	const drive = "For a backup drive, keep the drive and its backup password. You need both to unlock the files."
	const service = "For a backup service, save the backup server address, account name, device name and backup account password."
	const trust = "Keep the trusted certificate fingerprint that identifies the server. If you don’t have it, ask your backup provider."
	if d := s.HomeBackup; d != nil && d.Phase == "verified" && d.ID != "" {
		if d.Mount != nil {
			return []string{drive, "The receipt includes the repository ID so you can identify this backup if the drive location changes."}
		}
		if d.Destination != "" {
			return []string{service, trust}
		}
	}
	return []string{"Oikela couldn’t confirm the backup destination. Check your setup records to see which of these applies.", drive, service, trust}
}

// The existing JSON receipt follows the guide in the same response.
func writeOfflineGuide(w io.Writer, profile householdArchiveProfile, window captureWindow, verified time.Time, incomplete bool, checklist []string) {
	fmt.Fprintln(w, `Oikela recovery guide

If your home computer won't start

1. Protect the originals
Stop before reinstalling, formatting or accepting a disk repair prompt.
Your files may still be there. Leave the computer off. Keep every original
drive, including drives for other purposes, separate from any new system.
If you cannot identify a drive or preserve its contents, stop. Ask a
trusted data recovery specialist to copy the drives without changing them.
Keep newer files separately and check the copies before reusing any disk.

2. What this backup covers`)
	const layout = "2 Jan 2006, 15:04:05 UTC"
	if window.known(verified) {
		fmt.Fprintln(w, "Capture began", window.Start.UTC().Format(layout))
		fmt.Fprintln(w, "Capture ended", window.End.UTC().Format(layout))
		fmt.Fprintln(w, "Changes during capture may be missing. Later changes are excluded.")
	} else {
		fmt.Fprintln(w, "Capture time unknown. Keep all surviving files. The check date cannot tell you how old the files are.")
	}
	fmt.Fprintln(w, "Archive checked", verified.UTC().Format(layout))
	switch profile {
	case coreOnlyArchive:
		fmt.Fprintln(w, "Home settings and sign-in data only. Photos were excluded.")
	case coreWithPhotosArchive, legacyPhotosArchive:
		fmt.Fprintln(w, "Home settings, sign-in data and the Photos library were included.")
	default:
		fmt.Fprintln(w, "Coverage unknown. Check the archive before relying on home settings or Photos.")
	}
	if incomplete {
		fmt.Fprintln(w, "A later attempt was unfinished when you saved this guide. This receipt covers the earlier checked copy.")
	}
	fmt.Fprintln(w, `Other drives and unrelated files are outside this backup.
The check cannot confirm that the backup is still available or that
your apps will start. A newer backup may exist. Keep all saved receipts.

3. Check who could get back in
An older backup can restore access for someone you removed.
Check who should still have access before reconnecting the restored home.
If you're unsure, keep the restored home offline and ask a trusted
technician to help you review the accounts.`)
	if profile == coreWithPhotosArchive || profile == legacyPhotosArchive {
		fmt.Fprintln(w, "In Photos, review who can see shared albums before letting anyone sign in.")
	}
	fmt.Fprintln(w, `
4. Gather what you saved
You need your independent Oikela recovery password and backup access.`)
	for _, item := range checklist {
		fmt.Fprintln(w, item)
	}
	fmt.Fprintln(w, `The receipt alone cannot open the backup. If you lack credentials or
cannot reach the backup, stop. Its condition is unknown. Your data may
still be safe. Ask your backup provider or a trusted technician for help.
Keep passwords private. Never send them with this guide.

5. Keep your recovery tools
If you saved a ZIP, keep all its files together. The tools folder holds
your copy of Kopia for Linux AMD64. If you saved only this text file,
keep a separate copy of the tool. You also need the matching Oikela
software. This guide and the ZIP contain no home files or passwords.

For a technician
Use a trusted matching Oikela build. On a private Linux filesystem,
give only the owner read, write and execute access to tools/kopia-`+backup.Version+`
(mode 0700). Pass the absolute tools folder to recover-household with
--tool-cache. Oikela verifies the executable before use. If verification
fails, stop. Do not run an unchecked program.

6. Recover separately
Ask for the saved backup to be checked against the receipt below before
restoring anything. Use a clean, separate system disk with the originals
preserved. This version needs technical help to rebuild a working home.
If interrupted, keep the originals and any finished recovery folder.
Check before retrying. Never overwrite a previous recovery.
Before reconnecting anyone, review removals since the backup. Check
sign-in and familiar files, compare newer originals separately, then
make and verify a fresh backup.

Recovery receipt (JSON)`)
}
