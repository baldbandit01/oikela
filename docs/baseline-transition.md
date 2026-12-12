# Development baseline and version lineage

Oikela's initial product development established an offline planning
foundation, then a Go controller and provider interface, a recoverable
installer, a resident service, guided household setup, independently tested
protection and optional Photos. The living specification, decisions,
qualification findings and open questions preserve the reasoning behind that
work. The historical source and raw operational evidence are retained with the
former source host.

The new development history begins with an integrated, sanitized source
snapshot following the v0.2.20 installer candidate. GitHub is the development
platform and `main` is the integrated branch. It preserves the version
lineage. Source builds identify as development builds. Historical release
tags belong to their original source revisions. A new release number and tag
must identify the actual reviewed build.

| Milestone | Scope |
|---|---|
| v0.2.0–v0.2.9 | Go-led controller enrollment, workstation install, SDN discovery, prerequisite review, image verification, native console key capture and readiness. |
| v0.2.10–v0.2.14 | Reviewed workload lifecycle, resident browser handoff, Linux/Windows and host launchers, interrupted first-boot recovery and independently verified SSH keys. |
| v0.2.15–v0.2.19 | Trusted local SSH forwarding, same-origin claim, account/recovery and navigation, live workload progress, controlled update with rollback. |
| v0.2.20 | Published workstation development candidate and accumulated managed-household qualification. Source build and release artifact qualification are distinct. |

GitHub Releases is the official distribution destination. Installer and
updater compatibility with that destination still needs verification. The
legacy v0.2.20 workstation artifacts and v0.2.19 controller update index
belong to the prior distribution path. Retain the historical release materials in the offline archive. No installed household requires the old service. See the [distribution transition](releases.md#distribution-transition)
for remaining checks and the [installer guide](install-controller.md) for
verified candidate and staged-artifact use.

## Attribution and licensing

The original Oikela development was led by the project owner
[`baldbandit01`](https://github.com/baldbandit01), with Codex assistance.
Keep the bundled third-party notices with their assets. Outfit, DM Sans and
Noto Sans retain their SIL Open Font License notices. The
[component licensing record](licensing.md) distinguishes software, documentation, brand assets and upstream terms.
