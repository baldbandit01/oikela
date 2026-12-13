# Set up and test Oikela

Oikela development belongs on the [GitHub repository](https://github.com/baldbandit01/oikela).
`main` is the integrated branch. Read the [contribution policy](../CONTRIBUTING.md)
and [requirements](requirements.md) before changing behavior. Use [Issues](https://github.com/baldbandit01/oikela/issues) for current priorities
and the [roadmap](roadmap.md) for milestone dependencies. Use [implementation status](status.md) and the
linked qualification records to understand what already works.

Check [sign-off and assignment evidence](../CONTRIBUTING.md#contributions-and-sign-off) for each contribution before opening the PR.

## Set up and build

From an Oikela checkout on Linux x86-64, prepare Bash, Git, curl, GNU tar and
coreutils, Python 3, Perl, jq, OpenSSL and the OpenSSH client. The setup script
downloads the pinned Go toolchain and verifies the modules. A build with the
prepared cache needs no release package service or provider credentials.

```sh
bash tests/cloud-development.sh setup
run_dir=$(mktemp -d)
bash tests/cloud-development.sh build "$run_dir/oikela"
"$run_dir/oikela" preview --port 18793
```

Open the [loopback preview](http://127.0.0.1:18793/) from the same machine.
Use [Cloud setup](cloud-development.md) for dependency destinations and
private preview options. [Website development](../website/README.md)
has separate commands and browser dependencies.

## Prepare a change

Use the reviewed-branch workflow in the [contribution policy](../CONTRIBUTING.md).
Describe the affected household or operator journey, the existing behavior,
and how a reviewer can reproduce the change. Use disposable data in tests
and examples. Check legacy configuration and recovery as applicable. For a
bug report, include the observed outcome, expected outcome, version,
platform, and a small reproduction using synthetic inputs. Keep real
credentials, topology and household data out of public reports.

## Testing and qualification

```sh
bash tests/cloud-development.sh verify
```

This runs Go tests and vet, Python fixtures, and shell syntax checks. Keep
IPv4 loopback available for HTTP and TLS fixtures, allow local Unix stream sockets for host-key fixtures, and install jq so installer
and GitHub discovery cases run. For the actual provider client against a loopback
TLS fixture, use the development binary built above. Stop the foreground
preview first so the same terminal still has the `run_dir` variable.

```sh
python3 -B tests/lab/api.py "$run_dir/oikela"
```

The [qualification record](controller-enrollment-lab.md#repeatable-local-qualification)
lists separate kernel, native VM/LXC, and backup exercises. The
[guest baseline checks](guest-baseline.md#review-the-role-offline) are
optional Ansible rehearsal tests. Report which scopes you actually exercised.
Synthetic UI, installer and TLS fixtures do not establish real-device,
provider or household-owner acceptance.
