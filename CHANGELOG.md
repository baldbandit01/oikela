# Changelog

## Unreleased

External contributions still require DCO 1.1 sign-off. [Direct agent work under an authorized assignment](CONTRIBUTING.md#owner-authorized-project-development) is exempt from mandatory human certification.

The first GitHub development baseline follows the v0.2.20 workstation installer candidate. See the [development history](docs/baseline-transition.md) for earlier milestones. No previous tag is assigned to this snapshot.

- Build Linux, Windows and host installation kits from a reviewed commit
  for GitHub Releases. Include checksums, notices and rebuildable source.
- Review GitHub Latest controller updates before installation. Verify the
  exact version and archive, restore after failed restart and recover a
  stopped controller from trusted staged files.
