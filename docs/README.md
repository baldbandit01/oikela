# Oikela documentation

## I’m trying Oikela

[Download and open Setup](prerelease.md) on Windows or Linux.
If someone has already prepared your server, you can
[finish setup](household.md#finish-household-setup), sign in and
[check your backup](protection-and-recovery.md#choose-and-verify-protection).
Use sample files and keep your setup computer available.

## I’m helping someone

[Check the download, use an exact version or resume offline](prerelease-details.md).
You can also [explore a fictional home](operator-preview.md) before setting
up a test server.

| Task | Guide |
| --- | --- |
| Choose an environment, verify an artifact, or start controller setup | [Install a controller](install-controller.md) |
| Finish setup, sign in, or manage controller access | [Operate a household](household.md#finish-household-setup) |
| Add Photos or evaluate application and import support | [Applications and integrations](household.md#applications-and-integrations) |
| Check a backup, save recovery material, or recover to another system | [Protection, recovery and portability](protection-and-recovery.md) |
| Choose a network, check an HTTPS address, or test private access from another device | [Networking and remote access](networking.md) |
| Continue after an interrupted install, lost session, or failed check | [Troubleshooting](troubleshooting.md) |

## Contributors and maintainers

[Current capabilities and evidence](status.md) · [Roadmap](roadmap.md)

Start with [contribution and PR rules](../CONTRIBUTING.md). Use [private security reporting](../SECURITY.md) for vulnerabilities. See the [release policy](release-policy.md) and [changelog](../CHANGELOG.md) for versioning and published changes.

| Task | Guide |
| --- | --- |
| Prepare a checkout, build and run source checks | [Contributor guide](contributing.md) |
| Configure a reusable development environment | [Cloud setup](cloud-development.md) |
| Prioritize work, review owner decisions or inspect the paused engineering pilot | [Backlog operating guide](engineering/operating-guide.md), [coverage](engineering/coverage.md) and [measurement](engineering/measurement.md) |
| Choose an appropriate test or reproduce a qualification result | [Testing and qualification](contributing.md#testing-and-qualification) and the [qualification record](controller-enrollment-lab.md) |
| Build a release, verify its artifacts, or assess distribution compatibility | [Release maintainer guide](releases.md) and [version lineage](baseline-transition.md) |
| Work on the website or brand assets | [Website guide](../website/README.md) and [brand system](../brand/README.md) |

## Technical evaluation

- [Architecture](architecture.md) covers the controller, provider and application boundaries. The [control-plane decisions](control-plane-design.md) and [ADR register](decisions/README.md) preserve the decisions, evidence, and open questions.
- [Provider credentials](decisions/adr-provider-credential-boundaries.md), [administrator access](decisions/adr-administrator-access-and-recovery.md), and [resident state and recovery](decisions/adr-resident-state-and-recovery.md) explain the security and trust model.
- The [resident-controller record](resident-controller.md), [bootstrap and preflight guide](bootstrap.md), and [Ansible guest baseline](guest-baseline.md) describe engineering flows and evidence within their recorded scope.
- The [living specification](product-specification.md), [requirements register](requirements.md), and [product strategy](product-strategy.md) explain intended outcomes. Use [implementation status](status.md) for tested scope. The [project definition](project.md) records document authority.
