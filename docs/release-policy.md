# Releasing software on GitHub

See the [packaging guide](releases.md) for current implementation limits. GitHub Releases is the selected distribution channel. Apply the [owner decision](decisions/adr-private-prereleases.md) and the following limits. A merge, draft, preview or experiment is not a release. This policy sets the destination. Confirm actual installer and updater support before advertising downloads.

## Distribution levels

- Development builds use temporary Actions artifacts. PR artifacts are for testing only.
- Experimental numbered prereleases use permanent GitHub Releases under standing owner authority only for private baldbandit01/oikela. The [automated gates](releases.md#private-candidate-rehearsal) must pass on reviewed, integrated main. Publish verified assets as prereleases with Latest explicitly disabled. No moving tag change. Disclose outstanding hardware and household qualification prominently when the candidate is needed for those tests.
- Stable production releases require individual owner authorization for the repository, version and commit, full qualification and separately approved Latest promotion under the procedure below.

The standing grant covers tag creation, upload, publication and verification only. Stop on public visibility and obtain renewed authority. It grants no visibility changes, live operations or stable release authority.

## Choose the version

Use [Semantic Versioning 2.0.0](https://semver.org/) and a permanent Git tag such as `v0.3.0`. The public compatibility surface includes documented commands, configuration, service interfaces and supported import, restore and update contracts. Declare affected contracts and migration steps in the PR.

- During 0.x development use a patch for compatible fixes and a minor for new capabilities or breaking changes. Call out breaking changes explicitly.
- From 1.0 onward increment major for incompatible changes, minor for compatible features and deprecations, and patch for compatible fixes. Reset lower components after a higher increment.
- Use numbered prereleases such as `v0.3.0-rc.1`. Never move or reuse a version tag or replace published bytes. Build metadata does not change precedence.
- Each repository versions its releases independently. A documentation seed creates no version. Retain existing product lineage without attaching historical versions to new source.

## Publish

The following full procedure applies to stable production releases. Experimental RCs follow the separate automated gates above.

1. Prepare a release PR with version, changelog, scope, compatibility, upgrade and recovery notes. Verify clean builds, tests, packaging and supported platform checks. Record the exact reviewed commit on main.
2. From that commit build the release assets once. Record versions, artifact names, SHA-256 checksums and provenance. Exclude credentials, private evidence, lab-only tooling and unapproved assets. Confirm distribution rights and required notices.
3. Before publication require a passing full suite and all applicable release qualification on the exact candidate, including installation, upgrade and recovery tests where applicable. Resolve any missing evidence first. After authorization create the permanent version tag on that commit and draft the matching GitHub Release. Attach the exact tested packages, applicable launchers, checksums, release metadata and notes. Validate the asset inventory and version mapping. Enable immutable releases where available before publishing.
4. Publish with the correct prerelease flag and explicitly withhold Latest while verifying the published candidate. Set `make_latest=false` when using the API, which defaults to true for a newly published stable release. Keep prereleases and older maintenance releases out of Latest. Verify downloads and expected digests, then exercise the applicable installation, update, rollback and recovery paths. [Release API settings](https://docs.github.com/en/rest/releases/releases#create-a-release)
5. Promote only a verified and approved stable release. Under one authorized publisher, record and compare both prior states: GitHub Latest's version tag and the Git object ID at `refs/tags/latest`. Verify the permanent version tag resolves to the reviewed commit. Set GitHub Latest and update the separate lightweight Git tag `latest` to that peeled commit. Use an expected-old-value update for the moving Git ref, including an expected absent ref on first promotion. Verify the release designation, tag and commit after both writes. The two writes are separate. On a partial failure, pause promotion and restore the prior approved state where safe, including an absent pointer on first promotion when applicable. If either reference changed unexpectedly, stop and reconcile with the publisher before overwriting it. Preserve every permanent version tag and use release records named for their versions.
6. Close the milestone and publish migration guidance. If rollback is necessary, pause promotion, document the affected versions, restore the approved stable pointers and publish fixes under a new version. Do not silently downgrade installed software.

Resolve a channel to an exact version and verify the approved artifact. A moving pointer is not an integrity check or permission to install. Preserve separate workstation and controller compatibility decisions when their versions differ.
