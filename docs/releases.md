# Maintain Oikela releases

GitHub is the development platform, with `main` as the integrated branch.
GitHub Releases is the official distribution destination. The source,
installer delivery, and controller update feed have separate readiness
checks. This guide documents packaging and acceptance. Follow the
[release policy](release-policy.md) for SemVer, review, authorization and promotion.

## Version and artifact selection

Use a new approved version for the selected source revision. Preserve the
[existing version lineage](baseline-transition.md). Historical release tags
stay with their historical source revisions. Use a versioned GitHub release
for the matching tag and candidate artifacts after cutover checks pass.
Label candidate scope so people can distinguish it from production support.
See [GitHub release management](https://docs.github.com/en/repositories/releasing-projects-on-github/managing-releases-in-a-repository).

## Build a versioned release

These commands require a stable numeric version such as MAJOR.MINOR.PATCH.
The packager and update entry generator reject prerelease suffixes. Until
prerelease packaging is implemented and verified, keep prereleases out of this
workflow. Do not remove a suffix to make a candidate appear stable.

Build from the exact source revision selected for the release. Verify the
static Linux AMD64 binary and run the regression tests before packaging.

```bash
version=${OIKELA_NEXT_RELEASE_VERSION:?Set the newly approved release version}
revision="$(git rev-parse HEAD)"
build_dir="$(mktemp -d)"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false \
  -ldflags "-X main.releaseVersion=$version" -o "$build_dir/oikela-linux-amd64" ./cmd/oikela
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -buildvcs=false \
  -o "$build_dir/oikela-enroll.exe" ./cmd/oikela
read -r binary_sha256 _ < <(sha256sum "$build_dir/oikela-linux-amd64")
read -r windows_sha256 _ < <(sha256sum "$build_dir/oikela-enroll.exe")
bash bootstrap/package-release.sh --version "$version" --revision "$revision" \
  --binary "$build_dir/oikela-linux-amd64" --binary-sha256 "$binary_sha256" \
  --windows-binary "$build_dir/oikela-enroll.exe" --windows-binary-sha256 "$windows_sha256" \
  --output-dir "$build_dir/package"
(
  cd "$build_dir/package"
  sha256sum -c SHA256SUMS
  sha256sum -c "oikela-$version-linux-amd64.tar.gz.sha256" setup-controller.sh.sha256
  sha256sum -c "oikela-$version-windows-amd64.zip.sha256"
)
```

## Verify and distribute approved assets

The release archive filename and `RELEASE` metadata use the unprefixed
semantic version. Source tags use a `v` prefix. Verify the version, full
revision, and architecture in the metadata. Keep the Linux AMD64 archive,
Windows AMD64 ZIP, standalone host launcher and their checksum sidecars
together. The standalone launcher is generated after packaging and pins the
archive digest. The archive also contains a launcher for staged use.

After explicit release approval, publish only the matching reviewed assets
and release notes. Verify asset names and checksums using the same download
path and repository visibility the users will have. Provide expected digests
through an independently trusted channel. Keep a verified staged copy for
offline enrollment and recovery. An approved release can use
`bootstrap/write-controller-release.sh` to generate an update entry
from the verified archive and release notes.

## Distribution transition

The v0.2.20 workstation candidate still has verified legacy Forgejo package
artifacts. The legacy update index was last observed at v0.2.19. These are
separate surfaces. There are no installed households to migrate. Use a fresh disposable
installation and two distinct candidate builds to test GitHub distribution,
updates, interrupted downloads, rollback and offline recovery with Forgejo
unavailable. Archive historical packages separately. A legacy bridge release
is unnecessary. Forgejo may still appear as an application in a reference profile.

| Surface | Existing behavior | What to verify before cutover |
| --- | --- | --- |
| Linux and Windows workstation launchers | `OIKELA_RELEASE_PACKAGE_BASE` supplies a base URL. The launchers append a bare version and pinned asset name, and do not follow redirects. | Resolve the exact GitHub release tag and assets. Verify download and repository access on both platforms. Recheck pins and enrollment handoff. |
| Interactive host setup | `OIKELA_RELEASE_REGISTRY` and `OIKELA_RELEASE_PUBLISHER` select a Forgejo-style registry. Discovery calls the Forgejo package API. Custom HTTPS and staged files take separately trusted digests. | Verify GitHub release selection, host prerequisites, and independently trusted digests. Re-run staged install and recovery with the legacy service unavailable. |
| Resident controller updates | Release builds can inject `releaseIndexURL` and `releasePackageBase` using the existing Go linker settings. The client expects Oikela's release metadata and uses a bare-version asset path. The client rejects redirects. Source builds have no update feed by default. | Verify the index, approved version selection, acquisition of the exact reviewed archive, authenticated access if applicable, credential handling, restart and rollback. |
| Lower-level staged wrapper | Can verify local staged files. Its explicit unauthenticated HTTPS retrieval supports HTTPS redirects if supplied with an independent digest. | Exercise the staged recovery procedure and real GitHub asset URLs under the intended access model before documenting them as operational. |

GitHub release assets use tag-based download routes. The API can return a
redirect or serve the data directly. Release clients need explicit handling
of that behavior while preserving HTTPS, digest checks, and credential
boundaries. A new base URL alone is insufficient for the current clients.
See [GitHub's asset download documentation](https://docs.github.com/en/rest/releases/assets#get-a-release-asset).

For a release configured with an update feed, the linker settings are
`-X oikela/internal/resident.releaseIndexURL=URL` and
`-X oikela/internal/resident.releasePackageBase=URL`. Use approved HTTPS
endpoints and keep credentials out of the binary and URLs. Document the
actual update and install paths only after the staged and native checks
pass. [Installer guidance](install-controller.md) continues to cover
verified candidate artifacts and offline staging.
