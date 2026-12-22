# Build and qualify GitHub Releases

GitHub is the source of record and GitHub Releases is the distribution channel.
A local build creates no tag, release, upload or promotion. Follow the
[release policy](release-policy.md) for approval, immutable version tags,
publication, verification, promotion and recovery. Preserve the
[historical version lineage](baseline-transition.md).

## Build a versioned release

Use a clean Linux AMD64 checkout of the reviewed commit. Install the
[development prerequisites](cloud-development.md), Python 3.11 or later,
`file` and util-linux. Prepare the pinned toolchain and verify both source
and product behavior. Run as an ordinary user with loopback port 18794 free.
The qualifier builds disposable versions in private temporary storage.

```bash
bash tests/cloud-development.sh setup
bash tests/cloud-development.sh verify
bash tests/cloud-development.sh qualify
```

Select a new SemVer version without the tag's leading v. The packaging profile
accepts three numeric components of up to nine digits without leading zeroes,
optionally followed by a numbered prerelease such as `-alpha.1`. It rejects
build suffixes and other forms. Never strip a suffix to enable promotion.
Prereleases have pinned launchers and no stable channel or controller manifest.
Keep them out of Latest.

Supply reviewed public notes including compatibility, upgrade and recovery
instructions (1–12,000 UTF-8 bytes after trimming). Use a new directory
outside the checkout. From the repository root, after setup, run

```bash
cache=${OIKELA_CLOUD_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/oikela-cloud}
export PATH="$cache/go-1.27.5/bin:$PATH" GOCACHE="$cache/go-build" GOMODCACHE="$cache/go-mod"
version=${OIKELA_NEXT_RELEASE_VERSION:?Set the approved version}
notes=${OIKELA_RELEASE_NOTES:?Set the path to the reviewed notes}
out=$(mktemp -d)/release
bash bootstrap/package-release.sh --version "$version" --revision "$(git rev-parse HEAD)" \
  --notes "$notes" --output-dir "$out"
(cd "$out" && sha256sum -c SHA256SUMS)
```

The builder checks the exact commit and clean tree, exports selected tracked
paths, verifies cached modules, vendors dependencies, constructs source and
compiles both product executables and both standalone setup programs with CGO disabled. It checks file formats and runs
the Linux version command. A failed build leaves no partially populated
destination. Keep the complete output together and immutable. Record the
reviewed commit and independently authenticated digests outside the download
channel. Never rebuild to replace published bytes.

| Asset | Acceptance |
|---|---|
| `oikela-V-linux-amd64.tar.gz` | Static executable, host tools including serial key capture and recovery, example, installation guide, metadata, source, terms, notes and internal checksums |
| `oikela-V-windows-amd64.zip` | AMD64 PE enrollment program and matching Linux payload, platform metadata, source, terms, notes and checksums |
| `oikela-setup-linux-amd64`, `Oikela-Setup.exe` | Standalone workstation setup programs, pinned build version, source included in the matching source archive; compare API digests before execution |
| `get-oikela.sh`, `get-oikela.ps1`, `setup-controller.sh` | Compare each generated pin with the corresponding finished archive. The host launcher inside the tar is for custom or staged use. |
| `oikela-V-source.tar.gz` | Same source bytes delivered in each kit and by the running release. Verify an offline rebuild. |
| `RELEASE`, `RELEASE-NOTES.md`, stable-only `controller-release.json` | Compare Linux revision, version, binary and source hashes, notes and archive hash with the approved record. |
| `SHA256SUMS` and per-asset `.sha256` files | Check every asset against the recorded inventory. Sidecars alone cannot authenticate the publisher. |

### Corresponding source and notices

Review the [licensing boundaries](licensing.md) and source inventory before
distribution. Both kits include LICENSE, LICENSES, TRADEMARKS.md, the
component record, both font notices and THIRD-PARTY.txt. The latter includes
Go runtime and vendored module terms and notices. The source contains
editable embedded artwork inputs, generation tools, Go code and embedded
files, installation and build scripts, the vendored module tree, notices
and BUILD.json. Inspect new dependencies, generated files and nested licenses
manually. Exclude unapproved art, private records, site inputs and secrets.
No seed image or unrelated site or design exports belong in the kit.

Extract the verified source alone in a new directory. Use the Go version in
BUILD.json and the same Python and compression toolchain. No Git remote or
module download is needed. Run from that directory

```bash
python3 -I bootstrap/package_release.py --rebuild --output-dir ../rebuilt
```

Compare the two product executables with the extracted Windows kit and both
standalone setup programs with the release assets byte for byte. Keep source available alongside each
version, including withdrawn versions. For a packaged build, signed-in
users can download the source and licenses in the home portal and under
**Account → Controller updates** even when GitHub is unavailable. Retain
equivalent access when distributing modifications.

## Distribution transition

There is no legacy bridge. Archive earlier packages separately. Repository
visibility and publisher credentials stay outside the installed product.
Use [standalone Setup](prerelease.md) with anonymous public downloads,
or [staged artifacts](install-controller.md#verify-and-stage-the-release). A trusted maintainer may obtain the
exact assets through their existing authenticated GitHub session. Setup accepts a hidden token or an existing workstation session, without
saving it or passing it to enrollment. Do not embed credentials into a
launcher, URL, configuration, controller or binary.

GitHub Latest selects the stable version. Do not sort versions or use the
moving Git tag to authorize a download. Obtain a launcher from the resolved
permanent release and independently verify it before executing. The pinned
launcher uses `https://github.com/baldbandit01/oikela/releases/download/vV/ASSET`.
Launchers ignore curl configuration and follow at most three HTTPS redirects.
The host's custom Latest path reads the public
[Latest API](https://api.github.com/repos/baldbandit01/oikela/releases/latest)
and asks for a separately trusted archive digest.

Stable controllers query that API on startup if due and daily thereafter.
The client rejects a draft, prerelease or malformed tag. It requires uploaded
assets with GitHub SHA-256 digests, fetches the versioned controller manifest,
and matches the manifest digest, version and archive hash. Only versioned
asset downloads can follow redirects to `release-assets.githubusercontent.com`
over HTTPS. Signed redirect query strings stay out of persisted errors.
The trust root is GitHub HTTPS and repository control. These checks provide
no independent publisher signature.

A check retrieves notes without downloading the archive. An authenticated
administrator approves the reviewed version and digest from a successful
check no older than 48 hours. The separate installer retrieves that exact
archive, verifies digest and executable version, swaps atomically and tests
the claimed service over loopback. Failure attempts rollback and checks the
old version. Never silently downgrade. See [interruption recovery](troubleshooting.md#recover-an-interrupted-controller-update).
Source builds have no configured channel. A private or incomplete release
may produce a failed check. Continue with verified staging.

### Qualification and promotion gates

The Cloud rehearsal uses disposable builds 0.90.1 and 0.90.2 from the same
commit. They are synthetic identifiers, with no reserved tags. It exercises
real release binaries and a loopback TLS proxy with a temporary trust root.
SSH, service management and GitHub responses are simulated. It checks both
archive manifests, offline byte-for-byte rebuilds, the provider TLS fixture,
Linux launcher truncation and retry, interrupted guest enrollment, claim
rotation and replay denial, sign-in, update approval, digest mismatch,
truncated download, failed restart, rollback, upgrade, source retrieval and
offline recovery after a simulated interrupted swap. The host installer
fixtures run separately under `verify`. They cover pinned, Latest and staged
selection, prerequisite approval, planning and mocked provider operations.

Before claiming native qualification record OS, tool versions, exact commit,
version, hashes and results for the following cases on authorized targets.

1. On Windows AMD64 with OpenSSH, 64-bit PowerShell and current curl.exe,
   follow the [Windows guide](install-controller.md#windows-workstation).
   Test a path containing spaces. Verify the ZIP and both binaries, run the
   enrollment help command, then exercise the signed-off launcher and host CA.
   Interrupt the transfer, reject a mismatched ZIP, retry, interrupt first
   boot and resume from the original private directory. Check host-key
   denial, loopback handoff, single-use claim and cleanup. Repeat from staged
   files without GitHub. Check temporary directories after success and failure.
2. On Linux AMD64 and a separately approved disposable Proxmox node,
   compare online and staged plans with the same trusted inventory and seed.
   Decline first, verify no changes, then approve only the intended guest.
   Check serial identity, SSH pinning, enrollment key retirement and recovery.
   Exercise actual systemd user restart, an unhealthy candidate and a power
   interruption. Inspect the journal, restore offline, verify sign-in and
   data, reconcile guest ownership and remove only approved disposable state.
3. After separate publication authority, verify immutable assets at the exact
   tag with Latest withheld, using intended user access. Compare API asset
   digests and redirect hosts. Check missing access and download failures.
   Under the [promotion procedure](release-policy.md#publish), verify both
   GitHub Latest and the separate lightweight Git tag against the peeled
   commit. Exercise discovery after promotion, check that a prerelease or
   older maintenance publication cannot take over, and rehearse partial
   pointer failure in isolation. Stop on divergence. Retain prior packages.
   Confirm source availability and compatibility separately for workstation
   and controller versions before advertising support.

## Public alpha activation

**Current state:** Public-alpha publishing is paused by the owner’s December 22
decision under [#74](https://github.com/baldbandit01/oikela/issues/74).
The source planner and publisher, and the workflow publish job, deny new
releases while Candidate qualification remains available. The steps below
describe a later activation only; do not use a repository variable or manual
dispatch to resume publishing. Obtain separate owner authorization and review
the changes to all three source gates first.

The [owner grant](decisions/adr-private-prereleases.md) covers one repository and
one release line. Keep `OIKELA_PUBLIC_ALPHA` unset until the reviewed workflow
is merged and the controls below are verified. Pull requests always qualify
without publishing. Never upload a PR artifact as a release.

1. Verify the exact repository ID (1473505382), public visibility, protected
   main, immutable releases, restricted fork workflows and read-only default
   token. Reconcile any outstanding runs, drafts, prior delivery and the
   approved source, rights, security contact and asset inventory in
   [#74](https://github.com/baldbandit01/oikela/issues/74) and
   [#76](https://github.com/baldbandit01/oikela/issues/76).
2. Use a dedicated GitHub App installed only on this repository. Grant
   Contents write, Actions read and Pull requests read. No administration
   or workflow write access. Create the `public-alpha` environment restricted
   to the branch `main` only. Put `ALPHA_APP_CLIENT_ID` in its variables and
   `ALPHA_APP_PRIVATE_KEY` in its secrets. Keep the key out of repository-wide
   secrets, logs and local configuration. Verify the pinned token action is allowed.
3. Preserve protection across the transition. First enforce a separate rule
   blocking updates, deletions and force pushes for all `v*` and `latest`
   tags with no bypass. Add a creation-only rule for `v0.4.0-alpha.*`
   with only the dedicated App allowed to bypass creation. Verify both rules
   before excluding that prefix from the original combined rule. Leave
   creation of all other versions and `latest` restricted. The publisher
   also enforces a positive numeric suffix and refuses existing tags.
   If these controls cannot be scoped, keep publication off.
4. Verify a read-only PR run, including the negative release tests, both
   platforms and the exact merged revision on main. Set the repository
   Actions variable `OIKELA_PUBLIC_ALPHA` to `v0.4.0-alpha` last. Dispatch
   **Candidate qualification** on main to process pending package changes.
   Check the first real delivery before circulating a link. Do not recreate
   builds merely to test the switch.

The present source pause also requires reconciling and stopping any older
publishing runs, since they may have loaded an earlier workflow revision.
For a later authorized activation, unset the repository variable and stop
outstanding publishing runs to pause again. The variable is sampled per run.
Reconcile the release, draft and tag
before retrying. A failed or missing delivery after a planned build or
verification retry is an engineering defect. Record the run, failing step
and exact version. Keep previously verified releases available.

## Alpha candidate rehearsal

[Policy and authority](release-policy.md) · [Workstation walkthrough](prerelease.md)

The [workflow](../.github/workflows/candidate.yml) compares the packager’s inputs on reviewed main with the last verified release. Installer, recovery, runtime and embedded UI changes run promptly. Other shipped changes accumulate until 03:17 America/Denver (09:17 UTC in daylight time, 10:17 standard). Edit the schedule in the workflow to change it. Delays are harmless. Dispatch **Candidate qualification → main** for a milestone or requested test. Empty input differences never publish. Review the notes template and licensing before integration.

Run source checks under both permission masks, then reproduce the additional gates with

```bash
bash tests/extended-fixtures.sh
bash tests/cloud-development.sh qualify
bash tests/candidate.sh "$(mktemp -d)/kit" 0.4.0-alpha.1
```

The build verifies modules, tagged tests and credential scans on tracked and vendored source. Review new dependencies and secrets manually.

Both platform builds, native Windows extraction and help, independent Linux staging, interruption, claim replay denial, recovery, notices, authenticated source and offline byte-identical rebuilds must pass. The hosted jobs do not prove full hardware or household usability. The seven-day artifact ID and manifest digest bind publication to tested bytes. Only the protected publisher job obtains a short-lived App token for writes. It checks exact inventory, revision, notes and sidecars, uploads a draft, verifies GitHub digests, then publishes with a permanent tag, prerelease true and make_latest false. Read-only jobs compare every download to the qualified manifest and exercise signed-out Linux and Windows selectors. Each native runner downloads the public Setup executable without credentials, verifies it before running it and checks that Experimental resolves to the exact version and commit. Inspect the run, tag, checksums and retrieval before using the build.

### Interrupted publication

The unpublished v0.4.0-alpha.3 belongs to [run 49091191617](https://github.com/baldbandit01/oikela/actions/runs/49091191617).
Main advanced during upload. Preserve that draft and skip its number. The
allocator checks the reviewed revision, release ID, notes and asset digests
when visible. A tag collision or changed draft requires investigation.
Apply the same rule to [alpha.13](https://github.com/baldbandit01/oikela/actions/runs/50707853258).
Its upload stopped after ten assets and main advanced. Neither draft is a
downloadable release. Both numbers stay reserved even when the planner
cannot see drafts. The release guide change triggers fresh qualification
of current main for alpha.14 on merge. Verify both downloads before
announcing availability. Leave the two drafts intact.


For a dropped connection, timeout or HTTP 408, 500, 502, 503 or 504, the
publisher checks GitHub again after 1, 2 and 4 seconds. It accepts a matching
upload even when the response was lost. It sends at most three requests
per asset. A conflicting or incomplete asset stops recovery.

If attempts run out or main advances during a checked upload, the protected
job can save a seven-day receipt. Its name binds the draft identity, notes
and asset digests. Its only file is the qualified checksum manifest. A later
main can skip the number when the recent 100 artifacts include that receipt
from a failed Candidate publisher and the draft still matches. The successor
records the reservation in its immutable notes. An unknown or changed draft,
missing evidence or a tag conflict requires investigation. Do not delete,
edit or publish a superseded draft. Verify both downloads as usual.

For the same main revision, use **Re-run failed jobs** with the original artifact. An owned draft must match run ID, commit, version, notes and manifest. Only missing assets can be added. An already published match is verified again. Never replace bytes, reuse tags or delete a release to retry. On mismatch, stale main, incomplete upload or expired artifact, preserve evidence and inspect the release and tag. Stop for review if the draft cannot be matched. If publication succeeded but retrieval failed, retry the read-only jobs or dispatch main to verify the existing release before claiming availability. Never promote an experimental build.

### Upgrade boundary

An experimental build reports its version for health and matching-version repair. Stable discovery rejects prereleases. A future experimental upgrade requires explicit installation-level opt-in, numeric channel ordering, verified workstation staging for private assets, compatibility and migration review, administrator digest approval, interruption and rollback tests and a separate return-to-stable decision. Never install a different version as a repair shortcut.

The [installation experience assessment](installation-experience.md) records
the consumer journey, native package alternatives, trust boundaries and
remaining physical qualification. Hosted candidate gates now include the
standalone programs and actual published kit retrieval on both platforms.
