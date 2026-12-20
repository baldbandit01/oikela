# Verify a download and resume setup

[Return to the short guide](prerelease.md). Use this reference if you are
preparing a test computer or helping someone with a download.

## What you need

Use a normal account on Windows or Linux AMD64. Enrollment requires a
browser, OpenSSH Client, a [prepared test site](install-controller.md)
and a separate way to reach the server if the connection fails. Setup
checks for OpenSSH and explains how to add it. Verification alone needs
no OpenSSH, development tools or GitHub login.

## Check your download

Open the [candidate runs](https://github.com/baldbandit01/oikela/actions/workflows/candidate.yml).
Match the release tag, commit and successful **Delivered** job. Compare
the full SHA-256 of the installer with the independently reviewed build
record for that version. The person preparing the site can provide the
expected value through a trusted channel. A checksum next to a download
alone cannot authenticate the publisher. If the value is missing or
different, stop.

On Windows, open PowerShell in your Downloads folder and run this command.

```powershell
Get-FileHash .\Oikela-Setup.exe -Algorithm SHA256
```

On Linux, open a terminal in your Downloads folder and run this command.

```sh
sha256sum ./oikela-setup-linux-amd64
```

Setup has no operating system publisher signature. Keep your normal
execution policy, certificate checks and security software enabled.

## Open Setup on Linux

In your Downloads folder, after checking the file, run the following as
your normal user.

```sh
chmod u+x ./oikela-setup-linux-amd64
./oikela-setup-linux-amd64
```

[Continue at the version prompt](prerelease.md#start-setup).

## Verify without installing

To check the current experimental kit without contacting a test server,
run the command for your computer. The version and commit appear before
download. For an exact release, replace `experimental` with its full tag.
Use the exact tag when repeating a test or resuming after interruption.

```powershell
.\Oikela-Setup.exe -channel experimental -public -verify-only
```

```sh
./oikela-setup-linux-amd64 -channel experimental -public -verify-only
```

The Experimental channel chooses the highest published numeric alpha in
the 0.4.0 line. Stable stops if there is no stable release. Exact selection
also supports historical releases. The command-line alias `prerelease`
still works. Public downloads ignore workstation credentials.

## Resume an installation

Setup reports the selected release, download size, retries, verification and
saved folders. It checks GitHub's SHA-256 before unpacking, checks every
internal manifest entry, and starts the existing enrollment program. It
rejects incomplete, ambiguous, unsafe or mismatched assets. It keeps verified
archives, source, notices and installation files in your private account cache
(`Oikela/setup-…`) and prints their full paths. Preserve these with an
independent copy of the trusted digests for offline recovery. Do not share
private enrollment state or credentials.

For a network failure, retry the same selection, adding `-kit "SAVED SETUP
FOLDER"` to reuse a verified download. An incomplete transfer restarts, with
up to three attempts. Check disk space, connection, selected version and
the release page if it still fails. Ctrl+C stops Setup. No
server changes occur during download and verification. If a file fails verification, Setup stops before running it. Check with the publisher before trying again.

At enrollment, enter the reviewed site details and approve only the proposed
test installation. Keep the printed private **enrollment folder** separately
from the download folder. Open the printed local browser address and complete
[household setup](household.md#finish-household-setup).

After enrollment is interrupted, inspect the recorded guest and last server
operation before resuming. Use the exact version and original account. For
example, replacing the quoted paths and VERSION-TAG with your records.

```powershell
.\Oikela-Setup.exe -channel VERSION-TAG -public -- --resume 'C:\Users\you\enrollment'
```

```sh
./oikela-setup-linux-amd64 -channel VERSION-TAG -public -- --resume '/home/you/enrollment'
```

Other existing enrollment options follow `--`, for example
`-- --provider-ca '/path/to/trusted-site-ca.pem'`. Obtain that CA independently;
never bypass certificate or SSH identity checks.

For fully offline use, open the printed **verified installation files** folder
and run `./oikela-linux-amd64 enroll` on Linux, or
`& .\oikela-enroll.exe enroll --binary .\oikela-linux-amd64` on Windows.
Append `--resume` with the recorded enrollment folder when recovering.
These paths never need GitHub access. Existing pinned script launchers and
[host staging](install-controller.md#fresh-proxmox-host) remain available.
Never transfer GitHub credentials to a server. Keep the kit until independent
backup and recovery are proven. Follow the site guide to remove only verified
disposable resources after evaluation.

## Private development access

Only use `-private` for a separately authorized private build. Setup can
use an existing GitHub CLI session or prompt for a hidden read-only token
with Contents access. A browser login alone does not grant access. Keep
tokens out of commands, configuration files and the server. Revoke
temporary tokens after use. Public alpha testers can skip this entirely.
