# Changelog

## Unreleased

- Adopt The Lake Test as a binding, provider-independent requirement from
  enrollment onward. Reconcile specification, requirements, backlog and loss
  qualification; record the current workstation-only enrollment gap.
- Research only: add reviewed private-address binding, outcome-based access
  choices, secure initial claim, server-authorized browser continuation and
  separate confidential OIDC callback migration. No ordinary public option.

- Explain the installer connection still required for household management,
  app setup and manual backups after onboarding. Household services and the
  resident automatic backup scheduler continue independently.
- Research branch only: exercise a separate HTTPS management origin with
  linked administrator sign-in, protection, backup requests, restart and
  independent rescue. The experiment requires an explicit test build tag;
  it adds no product listener, route or certificate-provider dependency.

External contributions still require DCO 1.1 sign-off. [Direct agent work under an authorized assignment](CONTRIBUTING.md#owner-authorized-project-development) is exempt from mandatory human certification.

The first GitHub development baseline follows the v0.2.20 workstation installer candidate. See the [development history](docs/baseline-transition.md) for earlier milestones. No previous tag is assigned to this snapshot.

- Build Linux, Windows and host installation kits from a reviewed commit
  for GitHub Releases. Include checksums, notices and rebuildable source.
- Review GitHub Latest controller updates before installation. Verify the
  exact version and archive, restore after failed restart and recover a
  stopped controller from trusted staged files.
