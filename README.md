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

Oikela is in development. **The local preview is the easiest way to explore
it.** It shows fictional homes and recovery scenarios without requiring a
server, provider credentials, or household data. [Run the local preview](docs/operator-preview.md).

Preinstalled Proxmox is the first infrastructure target. Real setup today
is for technical operators working in a test environment. Controller
enrollment has Linux AMD64 workstation, Windows AMD64, and Proxmox host entry
points. Disposable Proxmox environments have exercised browser setup, private
HTTPS, owner sign-in, encrypted backup and restore, and adding Photos after
the home is ready. These results apply to the tested configurations. A
general household production install, broad native-device and remote-access
support, and a complete replacement and recovery journey still need
qualification. [See current capabilities and limits](docs/status.md).

## Find your guide

| If you want to… | Start here |
| --- | --- |
| Install a development candidate or understand what a household operator can do | [Installation](docs/install-controller.md) and [Operate a household](docs/household.md) |
| Build, test, or contribute changes | [Build and test](docs/contributing.md) and [contribute](CONTRIBUTING.md) |
| Evaluate the design, security boundaries, or qualification evidence | [Documentation index](docs/README.md) |
| Understand release packaging or the distribution transition | [Release maintainer guide](docs/releases.md) |

GitHub is the development platform, with `main` as the integrated branch.
GitHub Releases is the chosen distribution destination. Installer downloads
and controller updates still have a [transition to complete](docs/releases.md#distribution-transition).

See the [changelog](CHANGELOG.md) for user-visible changes and the
[security guide](SECURITY.md) for private reporting.

The core software uses AGPL-3.0-only. See [component licenses](docs/licensing.md) for documentation, examples, website and design assets, and [brand usage](TRADEMARKS.md) for project identification.
