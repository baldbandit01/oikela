# Oikela

![Oikela Soft Spiral and wordmark](brand/dist/logos/horizontal-color.svg)

Oikela helps households run their own digital home. It brings independent
applications together so people can sign in, use services such as a private
photo library, and protect and recover their data without having to manage
each application separately.

The goal is to make everyday use as approachable as a hosted service while
keeping the household in control. Backup and recovery are part of setting
up a home. People should be able to inspect, move, or leave their setup, and
another authorized person should be able to take over if the original
administrator is unavailable. The [product specification](docs/product-specification.md)
explains those commitments and what it will take to meet them.

## What you can try today

**Oikela is alpha.** Start with the [fictional local preview](docs/operator-preview.md). It needs no server, credentials or household data.

Only technical evaluators should try installation on disposable Proxmox infrastructure with synthetic data. [Tested profiles](docs/status.md) cover parts of setup, backup and restore. Native platforms, complete disaster recovery and household usability still need qualification. Do not rely on production safety or migration between experimental builds.

## Find your guide

| If you want to… | Start here |
| --- | --- |
| Download and set up a development candidate | [Download and setup](docs/prerelease.md), [site preparation](docs/install-controller.md) and [Operate a household](docs/household.md) |
| Build, test, or contribute changes | [Build and test](docs/contributing.md) and [contribute](CONTRIBUTING.md) |
| Evaluate the design, security boundaries, or qualification evidence | [Documentation index](docs/README.md) |
| Understand release packaging or the distribution transition | [Release maintainer guide](docs/releases.md) |

GitHub is the development platform, with `main` as the integrated branch.
GitHub Releases is the distribution channel. See the
[qualification limits and staging options](docs/releases.md#distribution-transition)
before attempting a download or upgrade.

See the [changelog](CHANGELOG.md) for user-visible changes and the
[security guide](SECURITY.md) for private reporting.

The core software uses AGPL-3.0-only. See [component licenses](docs/licensing.md) for documentation, examples, website and design assets, and [brand usage](TRADEMARKS.md) for project identification.
