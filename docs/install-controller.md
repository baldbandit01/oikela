# Set up Oikela

**Alpha.** Try the [fictional preview](operator-preview.md) first. Only technical evaluators with disposable Proxmox infrastructure, synthetic data, reviewed storage and network allocations and independent access should continue. Full native platform coverage, replacement recovery and household usability remain [unqualified](status.md). No production or experimental migration guarantees.

The Linux archive includes this guide as `INSTALL.md`. Read linked guides in the [repository](https://github.com/baldbandit01/oikela) at the kit revision.

## Start on your computer

Follow [Download and set up Oikela](prerelease.md). Download the standalone
Windows or Linux setup program, verify it, and choose **Experimental**
or an exact alpha. The default **Stable** has no release yet. No repository checkout or development tools are needed.
The program checks prerequisites and retains verified files for recovery.
The rest of this guide covers the current test-site preparation and advanced
entry points. Download and verification are independent of the server provider.

## Choose and verify installer artifacts

Keep the kit for [offline use](#verify-and-stage-the-release). Never pipe a moving URL into a shell or copy GitHub credentials to a node.

## Enrollment entry points

Use the launcher appropriate to your starting machine. The guided
enrollment path creates a controller guest through the trusted Proxmox
HTTPS API, runs the service inside the guest, and prints the claim address
for your browser. Review privileges, host identity, allocation, and
recovery access before approving provider changes.

### Linux workstation

Use a regular user on Linux AMD64. Install curl, GNU checksum and archive
tools, and OpenSSH. Run the verified release asset with
`sh ./get-oikela.sh`. The source checkout contains an unpinned template.
The generated launcher verifies the pinned archive and its internal
checksums. From a verified extracted kit run `./oikela-linux-amd64 enroll`
to avoid the release download. A new guest can still require a Debian
image download and access to the provider.

### Windows workstation

Use 64-bit PowerShell on Windows AMD64 with Windows OpenSSH Client and
a current curl.exe. Compare the output of
`Get-FileHash .\get-oikela.ps1 -Algorithm SHA256` with the trusted launcher
record. Run `& .\get-oikela.ps1` from the verified download directory.
For staging, verify the ZIP with Get-FileHash before Expand-Archive into
a new private directory. Verify the extracted executable hashes against
the approved records and run
`& .\oikela-enroll.exe enroll --binary .\oikela-linux-amd64` from there.
Use `--resume` and `--provider-ca` with the executable. Follow local
script-signing requirements. For a site with its own CA, obtain its
certificate from a trusted administrator or console. Use `-ProviderCA` on
Windows or `--provider-ca` on Linux.

### Fresh Proxmox host

Use the node's existing administrator access. Obtain the SSH fingerprint
at the console with `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` and
compare it to the key presented by the SSH client. Forward workstation
loopback to port 18794 on host loopback when the installer requires that
browser handoff.

```sh
: "${proxmox_host:?Set the reviewed Proxmox hostname}"
ssh -o HostKeyAlgorithms=ssh-ed25519 -o ExitOnForwardFailure=yes \
  -L 127.0.0.1:18794:127.0.0.1:18794 "root@$proxmox_host"
```

Run the verified Linux launcher in the approved root session on the node
with `sh ./get-oikela.sh`. It selects host mode only on a Proxmox node.
For the interactive host workflow, run the separately verified
`bash ./setup-controller.sh` for its pinned version. Add `--custom-artifacts`
to select Latest with a separately trusted SHA-256 or to provide staged
archive and seed paths. Use the HTTPS hostname covered by the
node certificate. Host enrollment reads the local Proxmox CA for that
site. Keep the SSH forward open and open only the address the installer
prints. Continue with [household setup](household.md#finish-household-setup).

## Resume an existing enrollment

Use the original machine and account, the private enrollment directory, and
any trusted browser or SSH forward used before. Pass `--resume` on Linux or
`-Resume` in PowerShell. To refresh an already claimed controller where the
verified candidate supports it, use `--refresh-claimed` on Linux or
`-RefreshClaimed` on Windows with resume. Recovery of the existing
operation is separate from creating a new guest. Preserve the enrollment
record and inspect provider history when you cannot tell whether creation
or cleanup completed. See [troubleshooting](troubleshooting.md#claim-or-setup-was-interrupted).

## Choose site settings and approve a plan

The host setup installer shows which commands are missing and the package
changes it proposes. Review these separately from the provider action. With
a verified `setup-controller.sh`, its `--custom-artifacts` mode accepts
staged inputs and independently trusted digests. In live mode, a read-only
precheck can suggest bridge and network values. Confirm the guest ID and
address against the actual allocation record. In staged mode, enter the
reviewed site settings and snapshot yourself.

Use an operator public key and keep the private part on your workstation.
Review the selected bridge, address, storage, seed and release checksums,
capacity, and proposed operations. With the host setup installer, a blank
approval saves the preview without provisioning. Choose `stopped` for a
create-stopped operation, or `enroll` when approval includes full
enrollment and API access is available. Recheck the plan after any changed
input or interrupted create.

Preserve the private plan, receipt and verified artifacts off-host. Keep
credentials separate. If temporary enrollment access remains after an
interruption, reconcile the recorded guest and key using trusted access
before revoking it. The [qualification record](controller-enrollment-lab.md)
retains the detailed evidence for these behaviors.

## Verify and stage the release

Obtain the expected archive and executable SHA-256 and the exact release
revision from trusted release records. Verify the archive before extracting
it privately, then use `sha256sum -c SHA256SUMS` in the extracted directory
to check the contents. The included manifest checks file integrity after
extraction. It does not establish archive provenance.

Obtain the dated Debian AMD64 QCOW2 and its expected SHA-512 from the
publisher's manifest. Stage them with a controller-only inventory, fresh
read-only snapshot including operator allocation claims, and the operator
public key. Make all required files available independently of the node.

### Offline preview

From the verified release directory, set these values from your trusted
release and seed records, not by hashing the files you just downloaded:

```bash
binary_sha256=EXPECTED_BINARY_SHA256
image_sha512=EXPECTED_PUBLISHER_SEED_SHA512
revision=FULL_RELEASE_GIT_REVISION

bash ./install-controller.sh \
  --binary ./oikela-linux-amd64 --binary-sha256 "$binary_sha256" \
  --image /private/debian-seed.qcow2 --image-sha512 "$image_sha512" \
  --revision "$revision" --inventory /private/controller.json \
  --snapshot /private/proxmox-snapshot.json --public-key /private/operator.pub
```

This mode does not invoke curl, connect to Proxmox, or run Proxmox host
commands. The wrapper verifies both artifact hashes and checks that the seed
hash matches the Go plan. Go validates the inventory, snapshot and key.
Bash, standard Debian file/checksum utilities and `ssh-keygen` are needed;
Python and Ansible are not. Use a private executable `TMPDIR` if `/tmp` is
mounted `noexec`. Preserve the files and exact command with the plan digest.

### Optional HTTPS retrieval

The lower-level wrapper also takes `--binary-url` and `--image-url` with the
same independently trusted digest inputs. It accepts unauthenticated HTTPS
URLs and HTTPS redirects. Stage a privately obtained file instead of putting
credentials in a URL. The staged-file path has no implicit network fallback.
The [release maintainer guide](releases.md) tracks verification of actual
GitHub Releases assets across installer paths.

## Apply an approved plan

On the **reviewed Proxmox node**, use the same command and exact inputs with
`--approve APPROVED_PLAN_SHA256` only after the operator approves the
create-stopped plan. Reconfirm allocation, bridge and capacity immediately
before approval; changed inputs need a new preview and approval digest.
The wrapper rejects mismatched approval and delegates execution to Go.
Go checks the node, verifies the standalone seed again, rechecks the ID,
and creates one stopped VM with autoboot disabled. It requires the operator's
existing host-local privileges and `qm`, `pvesh` and `qemu-img`. The wrapper
does not grant privileges, create tokens, install services, or start a VM.

If apply fails partway, inspect the candidate and task history before retrying.
Review generated Cloud-Init while stopped. First boot and enrollment are
separate operations. Keep an independently reachable copy of the release,
seed, private inputs and recovery instructions for outages.

## Temporary Photos access in the private demo

Only the private 0.4.0-photosdemo.1 build enables this experiment. Keep the
installer connection open. Use **Open Photos** and your everyday owner
password. The controller checks your owner identity and signs you in to
Photos. The application opens separately on photos.localhost using the same
local port. Return to Photos setup to verify and protect the library.

Use a modern browser that resolves names under .localhost to loopback. No
change to system trust, DNS or the hosts file is part of the experiment.
Use only a trusted local device and an existing loopback-only connection.
The controller handles a short-lived single-use handoff and holds the Photos
session in memory. Sign out of Photos when done. The connection ends after
45 minutes or when controller authorization expires. Reopen Photos from
the controller for another session. Direct access from other devices,
native clients and sharing links still depend on private household access.
This experiment does not establish the long-term access model.
