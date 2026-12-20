# Oikela

![Oikela Soft Spiral and wordmark](brand/dist/logos/horizontal-color.svg)

**Your digital life. Effortlessly yours.**

A family photo should still be yours when you change phones, switch providers,
or lose the computer that set everything up. Oikela is an open-source project
to give households a digital home of their own, as easy to use as a hosted
service, with a real choice about where their data lives.

We want independent apps to feel like parts of one home. Sign in once, decide
who can see the family library, and know when your photos were last protected.
If a disk fails, you should be able to recover. If you prefer another service,
take your originals with you. If the person who set things up is away, another
authorized person should be able to take over from a phone.

The tools to protect and recover your home should stay free, even if you
never pay for hosting. [Our commitments](docs/product-constitution.md)
and [product specification](docs/product-specification.md) explain why backup,
recovery and the freedom to leave belong in the design from day one.

## [Download Experimental Alpha](https://github.com/baldbandit01/oikela/releases)

On the newest published `v0.4.0-alpha.N` release, download **Oikela-Setup.exe**
for Windows or **oikela-setup-linux-amd64** for Linux. Both require AMD64.
[Verify the download](docs/prerelease.md) before opening it. Choose
**Experimental** and answer **No** to private download. No GitHub account
is required. Use a disposable test site and synthetic data only.
Include the version Setup displays when reporting feedback.

## What you can try today

**Oikela is in alpha.** The controller implements guided setup, owner sign-in,
backup checks and optional Photos. [Results and limits](docs/status.md) describe
which parts have run together on disposable systems. We still need to prove
recovery after losing the setup computer, everyday phone administration and
the full journey with household members.

- **Explore the interface.** The [developer preview](docs/operator-preview.md)
  runs fictional scenarios in a browser. You need a Linux x86-64 checkout,
  [build tools and network access for setup](docs/contributing.md#set-up-and-build),
  and a free loopback port. No server or household credentials are needed.
- **Evaluate an installation.** Start with the [verified download steps](docs/prerelease.md)
  on Windows or Linux AMD64. Choose **Experimental** or an exact alpha.
  There is no stable release. Enrollment needs a prepared disposable Proxmox
  site, synthetic data, independent access and the original setup computer.
  Keep real household data out of this experiment.

## Find your guide

| If you want to… | Start here |
| --- | --- |
| Download and set up a development candidate | [Download and setup](docs/prerelease.md), [site preparation](docs/install-controller.md) and [Operate a household](docs/household.md) |
| Build, test, or contribute changes | [Build and test](docs/contributing.md) and [contribute](CONTRIBUTING.md) |
| Evaluate the design, security boundaries, or qualification evidence | [Documentation index](docs/README.md) |
| Understand release packaging or the distribution transition | [Release maintainer guide](docs/releases.md) |

Track current priorities in [GitHub Issues](https://github.com/baldbandit01/oikela/issues).
GitHub Releases is the distribution channel. See the
[qualification limits and staging options](docs/releases.md#distribution-transition)
before attempting a download or upgrade.

See the [changelog](CHANGELOG.md) for user-visible changes and the
[security guide](SECURITY.md) for private reporting.

The core software uses AGPL-3.0-only. See [component licenses](docs/licensing.md) for documentation, examples, website and design assets, and [brand usage](TRADEMARKS.md) for project identification.
