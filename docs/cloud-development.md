# Independent development and Cloud setup

## Setup

Start a fresh development branch from the current Oikela `main`. Use Linux x86-64, Git, Bash, curl, GNU tar and
coreutils, Python 3, Perl, jq, OpenSSL and the OpenSSH client. Run this from the
repository mount in the environment's install script.

```sh
bash tests/cloud-development.sh setup
```

The script uses a checksum-pinned Go toolchain and verifies Go modules.
Setup needs HTTPS to `dl.google.com`, `proxy.golang.org`, `sum.golang.org`
and any Go module archive redirects to `storage.googleapis.com`. Use a
writable user cache that is available to the task, or set
`OIKELA_CLOUD_CACHE` explicitly. The build and check commands use
`GOPROXY=off`. Portable setup uses no provider identity or private network.
See the [Cloud environment configuration guide](https://learn.chatgpt.com/docs/environments/cloud-environments)
for the environment's install script and start skill fields.

## Before changing models or runners

Check what the next task needs before moving an active assignment. For
networking work that requires Daybreak, confirm that the selected model
and session actually offer Daybreak. A repository grant alone cannot
supply that capability. Recheck after switching models or resuming in a
new environment. Ordinary source checks have no Daybreak prerequisite.

For disposable integration tests, verify the required runtime, pinned
images and space for expanded layers, volumes and test output. A small
download can still exceed the runner's free space during extraction.

If a prerequisite is missing, preserve the current revision and record
which check could not run, what was observed and the smallest change
needed to retry. Distinguish missing capability, insufficient disk space
and missing authorization. Keep model and account details in private
handoffs. Continue independent checks within scope. A runner failure
leaves product behavior unverified and grants no new access.

## Source checks

```sh
bash tests/cloud-development.sh verify
python3 -B tests/lab/check-session-context.py
```

Run the session probe in a Git checkout. Normal verification runs Go tests and
vet, Python fixtures and shell syntax checks. Keep loopback available to HTTP
and TLS fixtures. Install jq before verification so release discovery and installer cases
run. The Python website builder uses the tracked production assets. Brand-art
regeneration and browser automation have additional optional dependencies
described in the [brand](../brand/README.md) and [website](../website/README.md)
guides.

## Start skill

Use a disposable binary and check that the port is free. Run the synthetic
operator preview in a foreground terminal or a managed background process.

```sh
run_dir=$(mktemp -d)
bash tests/cloud-development.sh build "$run_dir/oikela"
"$run_dir/oikela" preview --port 18793
```

From the same environment, check `curl --fail --silent http://127.0.0.1:18793/`.
The preview intentionally listens on loopback and uses fictional household
state. View it through an available private desktop or an authorized SSH
forward. A hosted HTTP preview requires a service intentionally compatible
with its bind and access model. Do not use a live resident controller or
household state for a source preview. Stop the task-owned process when done.

## Qualification layers

- Ordinary development uses the source checks, synthetic operator preview,
  and static website.
- Synthetic integration exercises local HTTP/TLS and isolated state. Kernel
  and VM tests may additionally need disposable Linux namespaces, nftables,
  QEMU, or verified upstream guest images.
- Live qualification needs an authorized disposable provider/site, exact
  allocation, scoped identities, verified client and device access, and an
  independent restore. See the [qualification guide](controller-enrollment-lab.md).

Use a fresh task for the final setup check. Record the tested revision,
toolchain and test results, and confirm the dependency manifests are unchanged.

## Check privacy before a direct assignment push

In each fresh Cloud checkout, confirm the authenticated GitHub account and
configure its GitHub-provided no-reply address locally before committing.
For a branch containing only your own directly assigned changes, fetch the
base and run this check after the final commit and before each push.

```sh
git fetch origin main
python3 -I engineering/check_outgoing.py
```

The optional check needs GitHub CLI access to the current account and a
complete checkout. It compares the active Git identities, every outgoing
author and committer, and bracketed email addresses in commit messages
against the account’s numeric GitHub no-reply address. A mismatch stops
the check without printing addresses. Review the cause privately. Preserve
external attribution and DCO trailers on mixed branches and review those
branches separately. This check cannot inspect future server-side merges,
file contents or uploaded artifacts. Confirm the merge identity separately.
