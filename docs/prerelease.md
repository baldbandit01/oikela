# Install an experimental controller on a disposable Proxmox site

**Alpha.** Prefer the [fictional preview](operator-preview.md). Technical evaluation only on disposable infrastructure with synthetic data, separate backups and independent node access. Physical enrollment, real service recovery and household acceptance remain unqualified. No production use, automatic experimental updates or guaranteed migration.

## Prepare a workstation

Use your normal account, a private folder, Git, current GitHub CLI, OpenSSH client including ssh-keygen, and a browser. On Linux AMD64 install Bash, jq, GNU coreutils and tar. On Windows AMD64 use 64-bit PowerShell 7 and the Windows OpenSSH Client. Honor local script policy. Authenticate on the workstation with the account that can read the private repository. Skip login if already authenticated.

Have the Proxmox HTTPS URL including port 8006, a certificate matching the hostname, the site's trusted CA PEM if needed, and temporary administrative access ready. Confirm the node, bridge, free static IPv4 and gateway, image and guest storage, VM capacity and console access. Allow the workstation to reach GitHub, Debian images, the provider API and guest SSH. Keep loopback port 18794 free.

## Verify the current alpha

On the workstation, authenticate with `gh auth login`. Clone `baldbandit01/oikela` with GitHub CLI and enter the checkout. Verify `git rev-parse HEAD` against the reviewed main revision before running scripts. In a clean directory at that revision choose your platform.

- Linux — `bash bootstrap/select.sh prerelease --verify-only`
- Windows — `.\bootstrap\select.ps1 -Channel prerelease -VerifyOnly`

Compare the selected tag and asset digests with the [successful run](https://github.com/baldbandit01/oikela/actions/workflows/candidate.yml) and release. Keep the staged files. For enrollment use the offline commands below with the **selected version** substituted for every occurrence of the historical version. No GitHub access is needed on the host.

## Pin the first candidate

This exact path remains available for historical RC1 only.

Open [the release](https://github.com/baldbandit01/oikela/releases/tag/v0.3.0-rc.1). Check the green [main qualification run](https://github.com/baldbandit01/oikela/actions/workflows/candidate.yml), full commit and SHA256SUMS digest against the release record. Stop on mismatch. The commands below use the **full 40-character commit from that successful run** to verify the checkout before executing either selector. Use a new directory name for each checkout.

### Linux

```bash
gh auth login --hostname github.com --web
gh auth status --hostname github.com
gh repo clone baldbandit01/oikela oikela-rc1 -- --depth 1 --branch v0.3.0-rc.1 &&
cd oikela-rc1 &&
read -r -p 'Reviewed main commit: ' expected &&
[[ $expected =~ ^[0-9a-f]{40}$ ]] && test "$(git rev-parse HEAD)" = "$expected" &&
bash bootstrap/select.sh v0.3.0-rc.1 --verify-only
```

After verification, use the retained kit without another download. Run in the checkout with exactly one matching kit. For a publicly trusted provider certificate omit the CA option. Otherwise replace the path with your independently verified CA.

```bash
kit=(./oikela-v0.3.0-rc.1.*/)
test "${#kit[@]}" = 1 &&
env -u GH_TOKEN -u GITHUB_TOKEN sh "${kit[0]}get-oikela.sh" --archive "${kit[0]}oikela-0.3.0-rc.1-linux-amd64.tar.gz" --provider-ca "$HOME/proxmox-ca.pem"
```

### Windows PowerShell

```powershell
gh auth login --hostname github.com --web
gh auth status --hostname github.com
gh repo clone baldbandit01/oikela oikela-rc1 -- --depth 1 --branch v0.3.0-rc.1
if ($LASTEXITCODE) { throw 'Check GitHub access' }
Set-Location oikela-rc1
$expected = Read-Host 'Reviewed main commit'
if ($expected -cnotmatch '^[0-9a-f]{40}$' -or (git rev-parse HEAD) -cne $expected) { throw 'Wrong revision' }
.\bootstrap\select.ps1 -Channel v0.3.0-rc.1 -VerifyOnly
```

After verification use the saved files. Use a normal shell without token environment variables. Replace the CA path or omit the option for a publicly trusted certificate.

```powershell
$kits = @(Get-ChildItem -Directory -Filter 'oikela-v0.3.0-rc.1-*')
if ($kits.Count -ne 1) { throw 'Select the verified kit' }
$kit = $kits[0].FullName
& "$kit\get-oikela.ps1" -ArchivePath "$kit\oikela-0.3.0-rc.1-windows-amd64.zip" -ProviderCA "$HOME\proxmox-ca.pem"
```

## Choose a channel

The trusted workstation selector defaults to stable via GitHub Latest. If none exists, it stops. Pass `prerelease` for the highest published numeric alpha on the active 0.4.0 line, or an exact tag such as `v0.3.0-rc.1`. Linux takes the selection first, Windows uses `-Channel`. Use `--verify-only` or `-VerifyOnly` to stop before enrollment. Otherwise enrollment begins after verification. For anonymous future public access set `OIKELA_PUBLIC=1` on Linux or pass `-Public` on Windows. No private fallback to a different channel.

The selectors verify GitHub's SHA-256 digests for both files before running the version-pinned launcher. GitHub and the reviewed checkout are trusted inputs. Keep an independent copy of the reviewed digests. If access fails, check the exact tag and GitHub CLI account, organization access and rate limits. Discard incomplete downloads and retry in a fresh folder. For [host or offline installation](install-controller.md#fresh-proxmox-host), choose the channel on the workstation, transfer only the verified Linux kit and use its staged launcher with the same archive option. Never copy CLI configuration or tokens to the node. The host's own Latest prompt remains stable-only.

## Enroll, resume and clean up

Enter the Proxmox URL and credentials at the prompts. Review the proposed VM ID, placement, address and storage against live allocations. Decline if uncertain. Only typing `yes` at the create prompt authorizes VM creation. Keep the printed private enrollment directory and terminal open. The installer checks the image, creates the VM and verifies SSH identity. Open the printed loopback URL, normally `http://127.0.0.1:18794/claim`, and enter the single-use code within 15 minutes. Set the administrator password, store recovery material separately and follow [guided setup](household.md#finish-household-setup). Keep the tunnel open while using it.

On interruption check the recorded VM and last provider task first. Repeat the staged command with the CA option replaced by `--resume "/absolute/enrollment/directory"` or `-Resume 'C:\path\to\enrollment'`. Do not create a second VM or bypass host-key checks. For a stopped claimed service use [offline repair](troubleshooting.md) with the exact verified binary. Keep independent backups, recovery credentials, kit and source until recovery is proven.

For teardown close the tunnel, verify VM identity against the saved receipt, stop and remove only the disposable guest and its confirmed test volumes through Proxmox. Reconcile temporary uploads, access grants and allocations. Revoke temporary credentials, remove test-only keys, then securely retire local test state. Sign out of GitHub CLI if the workstation was temporary.
