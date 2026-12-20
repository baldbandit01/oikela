# What a successful copy can miss

In the [#95 rehearsal](../../tests/test_storage_copy.py), a worker listed
three files and copied the first photo. While it waited, another writer
added a photo to the source. The worker finished successfully. The copy
matched the entire inventory recorded before work began and still missed
the new photo. Rechecking the source detected the difference.

For a household, the useful message at this point would be “Your library
changed during the move. Your originals are still in their current location.
We need to check the changes before switching storage.” Use this only
when the source location and continued access have been confirmed.

## Evidence to require before switching

- Identify both storage locations independently of their paths. Even an
  identical copy in a new directory at the same path needs review.
- Preserve the current writer. Account for additions, edits, removals,
  ownership and sharing changes during the copy. Compare the source and
  candidate at a common, stable point. A final scan while writes continue
  can itself miss a change.
- A lost reply can mean a partial file, a partial set or a complete copy.
  Read back before deciding what to retry. Keep unknown files intact.
- Matching file contents alone cannot establish who can read them. Verify
  sign-in, current grants and denials, and a new independently recoverable
  backup. Keep the previous copy until separately authorized cleanup.

## Scope

Run `python3 -B -m unittest discover -s tests -p test_storage_copy.py`.
The isolated fixture uses a tiny grayscale image and synthetic ownership
and sharing records. It compares digests and file names, including edits
with identical lengths and modification times. A device and inode pair
detects the particular directory substitution tested here. It does not
authenticate storage or prevent a concurrent path change.

All writes go to temporary directories. Worker exit simulates loss of a
process, without proving crash durability or power-loss recovery. The
fixture never switches writers. It measures no additional capacity or
cost and uses no live guest, user account or storage backend. The current
[guest preparation code](../../internal/proxmox/home_resources.go) still
recognizes only its reviewed disk sizes. Creating, growing, replacing and
detaching real volumes, retrying from another device, and qualifying a
storage profile under the [storage decision](../decisions/adr-storage-protection.md)
remain open. No storage operation or policy is approved by this exercise.
