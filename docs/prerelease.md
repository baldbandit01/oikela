# Download and set up Oikela

Use a Windows or Linux AMD64 computer and your normal account. No source
checkout, Git, Go, Python, jq, GitHub CLI or archive utility is needed.
A browser and OpenSSH Client are needed for enrollment; Setup checks for
OpenSSH and explains how to add it. Download verification works without it.

**Experimental builds are for disposable test sites and synthetic data.**

Current setup still depends on files kept on the computer used to start it.
Do not rely on this candidate to recover from losing that computer during
installation. Workstation-independent setup and phone administration are
required by [The Lake Test](decisions/adr-lake-test.md) and remain under
development and qualification.
Physical installation, power-loss recovery and intended household-member
walkthroughs still require qualification. Current enrollment requires a
prepared server and reviewed settings; ask the person preparing your test
site for these. See [the site guide](install-controller.md). Setup does not
install or configure a server until the existing enrollment approval.

## Download once

For the current alpha, open [Releases](https://github.com/baldbandit01/oikela/releases)
and choose the highest numbered published `v0.4.0-alpha.N`. Check its
**Delivered** job in the linked run before testing. Choose **Experimental**
and answer **No** when asked about private download. Record the version
and commit shown by Setup with your feedback. Never post credentials or
private diagnostics.

For a reproducible example, open [v0.4.0-alpha.2](https://github.com/baldbandit01/oikela/releases/tag/v0.4.0-alpha.2).
This is a fixed example. For another version use its own assets and hashes.


1. Open [Releases](https://github.com/baldbandit01/oikela/releases) in your
   browser. Sign in if the project is private. Open the exact permanent
   release associated with a successful [Candidate qualification run](https://github.com/baldbandit01/oikela/actions/workflows/candidate.yml).
2. Download **Oikela-Setup.exe** for Windows or **oikela-setup-linux-amd64**
   for Linux. These standalone assets start with the consumer setup release;
   older releases retain their original verified launchers.
3. Before running, compare its SHA-256 with the independently trusted
   release/run record for that exact version. A checksum beside a download
   cannot independently authenticate its publisher. Stop on mismatch.

On Windows, in PowerShell in Downloads:

```powershell
Get-FileHash .\Oikela-Setup.exe -Algorithm SHA256
```

On Linux, in Downloads:

```sh
sha256sum ./oikela-setup-linux-amd64
```

Compare the full output against the reviewed v0.4.0-alpha.2 Setup digests.

| File | SHA-256 |
| --- | --- |
| `Oikela-Setup.exe` | `1a30b825e83bcc81d2dfc1f91cba993ca5455788ffbab1654a8c4120f0418b2b` |
| `oikela-setup-linux-amd64` | `a7958c5a3157cf6dea0007d0b25b94869c57601fec9e46c9722631b6f487cc13` |

Follow your organization's execution policy. Setup currently has no OS
publisher signature; do not disable policy, TLS validation or security
software to launch it. Signing and public package-catalog distribution are
separate future qualification work.

## Start setup

On Windows, open **Oikela-Setup.exe**. On Linux:

```sh
chmod u+x ./oikela-setup-linux-amd64
./oikela-setup-linux-amd64
```

Choose **Exact version** and enter `v0.4.0-alpha.2` for this example.
Choose **Experimental** for the newest alpha. No stable release exists yet.
Stable is the default and stops if no stable release exists. Experimental
selects the highest published numeric alpha on the active 0.4.0 line;
`prerelease` remains a command-line alias. Exact selection also supports
historical releases such as `v0.3.0-rc.1`. Review the selected version before
continuing. A verified setup program can retrieve an older kit.

For private development builds, answer **y** to private download. Setup
reuses an existing GitHub CLI login if available, or asks for a hidden token
with read-only **Contents** permission for `baldbandit01/oikela` (and any
required organization approval). A browser login alone is not shared with
Setup. Obtain the token through GitHub's token settings; never put it in a
command, URL or file. Existing `GH_TOKEN`/`GITHUB_TOKEN` workstation
environments are also supported. Tokens are neither saved nor forwarded
to enrollment. Revoke temporary tokens afterward. Following public
publication, answer **n** for anonymous downloads. No repository visibility
change is required or performed by Setup.

For repeatable commands, choose one below. Add `-private` for private access,
`-public` to force anonymous access, or `-verify-only` to save and check the
kit without enrollment. The equivalent Linux program accepts the same flags.

```powershell
.\Oikela-Setup.exe -channel v0.4.0-alpha.2 -private -verify-only
```

```sh
./oikela-setup-linux-amd64 -channel v0.4.0-alpha.2 -private -verify-only
```

## Continue and recover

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
private repository permissions if it still fails. Ctrl+C stops Setup. No
server changes occur during download and verification. A digest failure
never runs the damaged files; check with the publisher if a fresh retry fails.

At enrollment, enter the reviewed site details and approve only the proposed
test installation. Keep the printed private **enrollment folder** separately
from the download folder. Open the printed local browser address and complete
[household setup](household.md#finish-household-setup).

After enrollment is interrupted, inspect the recorded guest and last server
operation before resuming. Use the exact version and original account. For
example, replacing the quoted paths and version with your records:

```powershell
.\Oikela-Setup.exe -channel v0.4.0-alpha.2 -private -- --resume 'C:\Users\you\enrollment'
```

```sh
./oikela-setup-linux-amd64 -channel v0.4.0-alpha.2 -private -- --resume '/home/you/enrollment'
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
