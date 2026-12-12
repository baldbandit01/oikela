# Releasing software on GitHub

Follow the [owner decision](decisions/adr-private-prereleases.md) and [qualification procedure](releases.md#private-candidate-rehearsal).

## Distribution levels

- Development uses temporary CI artifacts. Never promote PR artifacts.
- Alpha is active for private `baldbandit01/oikela`. After all gates pass on reviewed main, publish numbered experimental GitHub prereleases promptly for meaningful changes and nightly for pending inputs. Assigned agents may dispatch main for milestones, requested builds and retries. Standing authority includes permanent tags, verified uploads and retrieval. Disable Latest and leave the moving tag untouched. Disclose pending hardware and household tests.
- Beta (feature complete) and RC (final qualification) each require the owner to open the line before the same cadence applies.
- Stable requires individual owner authorization for repository, version and commit, full qualification and separate Latest promotion.

No live operations or visibility changes. Pause publishing and reconcile in-flight jobs before a visibility switch. Public CI may qualify read-only. Enabling public releases requires a separate owner decision naming repository, line and safeguards after reviewing provenance, history, RC exposure, artifacts, contact routes, external PR permissions and branch protections. Only then may that scope resume without per-build approval.

## Choose the version

Use [Semantic Versioning 2.0.0](https://semver.org/) and a permanent Git tag such as `v0.3.0`. The public compatibility surface includes documented commands, configuration, service interfaces and supported import, restore and update contracts. Declare affected contracts and migration steps in the PR.

- During 0.x development use a patch for compatible fixes and a minor for new capabilities or breaking changes. Call out breaking changes explicitly.
- From 1.0 onward increment major for incompatible changes, minor for compatible features and deprecations, and patch for compatible fixes. Reset lower components after a higher increment.
- Use numbered prereleases such as `v0.3.0-rc.1`. Never move or reuse a version tag or replace published bytes. Build metadata does not change precedence.
- Each repository versions its releases independently. A documentation seed creates no version. Retain existing product lineage without attaching historical versions to new source.

## Publish

The following full procedure applies to stable production releases. Experimental builds follow the separate automated gates above.

1. Prepare a release PR with version, changelog, scope, compatibility, upgrade and recovery notes. Verify clean builds, tests, packaging and supported platform checks. Record the exact reviewed commit on main.
2. From that commit build the release assets once. Record versions, artifact names, SHA-256 checksums and provenance. Exclude credentials, private evidence, lab-only tooling and unapproved assets. Confirm distribution rights and required notices.
3. Before publication require a passing full suite and all applicable release qualification on the exact candidate, including installation, upgrade and recovery tests where applicable. Resolve any missing evidence first. After authorization create the permanent version tag on that commit and draft the matching GitHub Release. Attach the exact tested packages, applicable launchers, checksums, release metadata and notes. Validate the asset inventory and version mapping. Enable immutable releases where available before publishing.
4. Publish with the correct prerelease flag and explicitly withhold Latest while verifying the published candidate. Set `make_latest=false` when using the API, which defaults to true for a newly published stable release. Keep prereleases and older maintenance releases out of Latest. Verify downloads and expected digests, then exercise the applicable installation, update, rollback and recovery paths. [Release API settings](https://docs.github.com/en/rest/releases/releases#create-a-release)
5. Promote only a verified and approved stable release. Under one authorized publisher, record and compare both prior states: GitHub Latest's version tag and the Git object ID at `refs/tags/latest`. Verify the permanent version tag resolves to the reviewed commit. Set GitHub Latest and update the separate lightweight Git tag `latest` to that peeled commit. Use an expected-old-value update for the moving Git ref, including an expected absent ref on first promotion. Verify the release designation, tag and commit after both writes. The two writes are separate. On a partial failure, pause promotion and restore the prior approved state where safe, including an absent pointer on first promotion when applicable. If either reference changed unexpectedly, stop and reconcile with the publisher before overwriting it. Preserve every permanent version tag and use release records named for their versions.
6. Close the milestone and publish migration guidance. If rollback is necessary, pause promotion, document the affected versions, restore the approved stable pointers and publish fixes under a new version. Do not silently downgrade installed software.

Resolve a channel to an exact version and verify the approved artifact. A moving pointer is not an integrity check or permission to install. Preserve separate workstation and controller compatibility decisions when their versions differ.
