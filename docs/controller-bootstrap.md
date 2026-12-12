# Controller bootstrap

**Scope:** Controller design and milestone rationale. See [installer guide](install-controller.md) for current procedure. Historical Python and Go rehearsal steps and approvals retain their original scope.

oikela bootstrap brings up and enrolls the controller. Once enrolled, the
controller owns plan, approval, apply, and verification. The historical deployment is the
first installation and Proxmox is the first provider. The current Python and Ansible tooling supports the first rehearsal. The
product runtime and first Go slice are defined below.

## Controller rehearsal sequence

Run the existing Python bootstrap first on the approved isolated network.
Verify one stopped controller VM, generated Cloud-Init, first boot, operator
access, and controller-to-Proxmox audit readback. Where separately approved,
use Ansible for the first disposable Debian guest baseline and repeat the
apply to check idempotence. Save the sanitized plan, readback, and failure
cases as reference fixtures. Run no tenant deployment in this rehearsal.

### First Go slice

The offline-tested slice builds as a single Linux AMD64 executable with two
entry points. The first live Go controller rehearsal passed.

- `oikela bootstrap` validates controller-only inventory and renders a
  deterministic plan by default. A separately approved apply on the target
  Proxmox host imports the pinned standalone Debian QCOW2 directly, creates
  exactly one VM on the existing approved bridge, configures NoCloud and the
  enrolled operator public key, and leaves the VM stopped with autoboot off.
  Go inventories may specify `controller_name` as a lowercase DNS label;
  omitting it retains `oikela-controller`. The disposable Go rehearsal uses
  `oikela-controller-dev` to avoid the Python reference's hostname. See
  `inventory/examples/proxmox-controller-dev.json` for synthetic Go-only
  inputs; the Python inventory format and default remain unchanged.
- `oikela provider inspect` runs from the enrolled controller and uses its
  read-only Proxmox credential to verify the target, guest visibility, and
  expected network and storage facts. Operator-guided first boot and release
  staging are sufficient for this slice. A resident service and fully
  automated enrollment follow after the workflow is proven.

Use Go standard-library CLI, HTTP/TLS, JSON, hashing, and subprocess packages.
Keep the Proxmox host commands in the provider code. Reuse the current
inventory and snapshot shape where the semantics still match. Compare plan
intent rather than requiring identical JSON serialization across languages.
Bind each approval to the specific Go release, inventory, snapshot, seed
digest, and public key. Verify the release with an independent trust
reference. The approved asset and recovery instructions must remain available
if the release source is unavailable.

Before a live run, exercise synthetic tests for stale approval, wrong node,
image digest mismatch, unavailable or conflicting guest ID, address and
capacity conflicts, and partial creation. A failed partial apply stops for
readback and review. After a live create, review generated Cloud-Init before
boot, then verify key login, console recovery, and authenticated readback
from the guest. Verify that audit failure is reported without attempting a
write. Run the Go rehearsal using a separately approved controller VM ID and
address, or after an explicitly authorized reset. Keep the Python rehearsal
controller and unrelated guests outside the Go executor's ownership.

Acceptance requires no Python or Ansible on the host or controller **for
these oikela commands**. The Debian seed can carry its own tooling, including
Cloud-Init. Host network and firewall changes, template creation, workload
VM and LXC provisioning, and tenant setup remain later milestones.

### Build and review offline

The [release wrapper instructions](install-controller.md) cover staged files,
optional HTTPS retrieval, and the explicit apply flag. To assemble a local
semantic-versioned distribution from an already verified static Linux AMD64 executable, run
`bootstrap/package-release.sh --binary FILE --binary-sha256 EXPECTED_SHA256
--version 0.2.0 --revision FULL_GIT_REVISION --output-dir NEW_DIRECTORY`. The package includes
only the executable, wrapper, public documentation, synthetic example and
checksums; it does not publish or bundle site inputs or the seed.

The interactive `bootstrap/setup-controller.sh` entry point additionally
collects controller-only inventory and claims, refreshes the audit snapshot,
verifies the release archive and Debian seed, and prompts for the reviewed
approval digest in one operator session. It accepts staged artifacts and a
staged snapshot when connectivity is unavailable.

### Approved installer milestone: complete single-command enrollment

**Historical milestone.** See [current status](status.md) for the completed
controller enrollment rehearsal and subsequent work.

The first live Go rehearsal verified the create, boot, SSH access and
authenticated provider inspection workflow with operator-assisted steps.
The next iteration should integrate those steps into one installer session,
with sensible defaults, brief site-specific questions and clear progress.

1. **Resolve and verify the release.** Default to the latest available public
   oikela release, with the optional prompt `Git repo username (leave blank
   to pull the latest public version)`. Support private authenticated downloads
   and staged files. Resolve the selected release to a concrete version and
   authenticate its checksum before executing it; retain that exact artifact
   with the recovery material. Keep provider-specific choices behind the
   common installer workflow.
2. **Resolve and verify the Debian seed.** Discover the current Debian Trixie
   AMD64 genericcloud QCOW2 via
   [Debian's latest cloud image directory](https://cdimage.debian.org/images/cloud/trixie/latest).
   Resolve the latest reference to a dated build, obtain its publisher
   checksum, verify the downloaded image, and bind that exact digest to the
   approved inventory and recovery packet. A staged, verified image remains
   usable during an outage. A later restart or retry uses the reviewed image
   rather than silently resolving latest again.
3. **Collect the operator key and controller-only inventory.** Ask whether
   the operator already has an SSH key. Offer an existing public-key file,
   a pasted OpenSSH public key that the installer saves and validates, or
   guidance to generate a new key on the operator's workstation. An uploaded
   key is optional. Keep the operator's private key under their control.
   Collect the target node, VM ID, network, storage and recovery reference;
   use standard controller sizing unless customized. Generate the inventory
   and refresh the read-only snapshot, including operator allocation claims.
4. **Review and create.** Present the exact proposed controller operation and
   approval digest. On approval, create the single controller VM using the
   Go bootstrap engine on the Proxmox host. Validate the stopped VM's
   generated Cloud-Init, operator key, network, boot order and resource sizing
   against the reviewed plan before first boot. Include first boot in the
   explicitly reviewed installer workflow, stopping on failed validation.
5. **Boot and validate readiness.** Start the reviewed controller, wait for
   Cloud-Init to complete, verify hostname, address, route, SSH access and
   operator sudo privileges. Automating SSH validation requires an available
   enrollment authentication path; design it without moving the operator's
   private key onto the hypervisor. A temporary installer enrollment identity
   with explicit removal after use is one candidate for further design.
6. **Install and verify the controller runtime.** After readiness checks,
   install the verified Linux AMD64 Go executable in the controller, verify
   its checksum, and run authenticated read-only provider inspection from
   the controller itself. Record the outcome and recovery material location.
   The Go bootstrap engine in step 4 runs on the host; the controller runtime
   is enrolled only after the guest passes readiness checks.
7. **Complete the handoff.** Present a concise success summary, controller
   access details, evidence and recovery instructions. Preserve staged only
   installation and recovery operation when the release channel or the public image
   source is unavailable. On failure, report the failed step and any created
   candidate state for review before resuming.

**Local installer implementation:** `bootstrap/setup-controller.sh` now
wraps the existing Go create-stopped executor with release and dated Debian
resolution, independent artifact verification, a full enrollment approval,
readiness checks, runtime installation, inspection, and temporary enrollment
key cleanup. The stopped mode and staged artifacts remain available. The
installer reads the public host key automatically from the candidate's local
Proxmox serial socket and confirms workstation access before handoff. See [installer instructions](install-controller.md).
The workflow is exercised locally with synthetic Proxmox and SSH responses;
real discovery endpoints, Proxmox output and enrollment remain to be qualified
in a separately approved live run.

**Deferred provider enrollment:** In a subsequent iteration, guide or
automate Proxmox API identity and permission setup under the operator's
authorized account. Keep read-only audit and later scoped write permissions
distinct, and avoid granting unnecessary access while provisioning the
controller. The current iteration can use the existing audit token via
protected input. Other provider architectures will have their own enrollment
implementation behind the same installation flow.

From the repository root, with Go installed:

```sh
go test ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o /tmp/oikela ./cmd/oikela
sha256sum /tmp/oikela
```

Use the same reviewed executable on both sides of plan approval. Authenticate
the artifact through a trusted checksum or signature before running it.
The CLI includes its own binary digest in the approval calculation. That
binds the review to the executable. It does not authenticate the executable.

```sh
revision="$(git rev-parse HEAD)"
/tmp/oikela bootstrap --inventory /private/controller.json \
  --snapshot /private/proxmox-snapshot.json --public-key /private/operator.pub \
  --revision "$revision"
```

An authorized live apply adds `--approve APPROVAL_SHA256 --image /private/debian-seed.qcow2`
on the target node. It needs `ssh-keygen`, `qemu-img`, `pvesh`, and `qm`.
The command checks the node, verifies and stages the seed, rechecks the VM
ID, and issues the reviewed command sequence. Recollect the snapshot and
reconfirm the IP and bridge before applying. If the VM is partially created,
inspect the ID and task history before any retry. First boot is a separate
step after Cloud-Init review.

For a future authorized collection, run the following from the controller.
Input the token through standard input using a protected source or a hidden
shell prompt. The client verifies TLS, refuses redirects, and uses GET only.
It exports a normalized snapshot without credentials. Proxmox can hide guests
outside the audit token's permissions. Operator claims remain necessary for
addresses the API cannot see.

```bash
(
  umask 077
  read -rs -p 'Proxmox audit token: ' audit_token
  printf '\n' >&2
  printf '%s\n' "$audit_token" | /tmp/oikela provider inspect \
    --url https://pve.example:8006 --node example-pve \
    --claims /private/operator-claims.json > /private/go-snapshot.json
)
```

Use `--ca-file` if Proxmox needs a separately trusted CA. Review the resulting
guest, network, and storage facts against the expected deployment. Do not
use the already-created controller's address and ID as a new allocation in
preflight.

## Historical Python rehearsal commands

These commands document the earlier rehearsal and its original authorization.
The suggestion below to create workload templates was superseded by the
[fresh-image ADR](decisions/adr-fresh-image-infrastructure-provisioning.md).
Python and Ansible rehearsal tools are outside the required Go controller runtime.

Plan one controller VM on an existing management path. The inventory supplies
the node, network, storage, seed image digest, sizing, operator name, and references for
the enrolled public key and independent recovery kit. The example is synthetic.
Set actual site values in a separate private inventory. Keep credentials
outside inventory. Bootstrap imports a reviewed Debian QCOW2 directly. The
controller can later build and qualify templates for service guests.

From the repository root, render and preflight the controller-only plan:

```sh
revision="$(git rev-parse HEAD)"
python3 -B -m bootstrap.plan /private/controller.json --revision "$revision"
python3 -B -m bootstrap.preflight /private/controller.json --revision "$revision" \
  --snapshot /private/proxmox-snapshot.json
```

The preflight checks the controller's own resource budget and collisions.
Check separately that the seed is from the official dated Debian build and
that its digest matches Debian's manifest. Verify that the named
network is deployed with a suitable management path. The snapshot only has
IDs and address claims. Verify that the eventual access policy can reach the
Proxmox API and planned guests from the controller.

## Handoff and acceptance

1. Review the plan and separately approve initial creation. The operator
   runs the narrow local bootstrap below to create one stopped VM with
   autoboot off.
2. Enroll the controller with the operator key and a reviewed release bundle
   accessible independently of the release channel. Keep an off-controller copy of the
   release, inventory, and protected recovery material. Store the approved
   audit credential separately from the bundle.
3. Run the read-only collector and preflight from the controller. Verify
   operator access and demonstrate that a second authorized operator can
   find the independent recovery material. The controller must be operable
   while Forgejo, Zitadel, and NetBird are unavailable.
4. After bootstrap, qualify the first write workflow on a disposable guest.
   Use separately approved provider write access and guest SSH credentials.
   Run the Debian baseline twice and verify access. Service guests follow
   this rehearsal. Future UI actions will call the same controller workflow.

The controller profile intentionally omits service DNS, public IP, and backup
destination. It identifies an independent recovery kit without reading it.
The service foundation still uses its separate one-public-IP inventory.

## Review and apply the initial VM plan

From a trusted checkout or reviewed release bundle, run the following using the
exact release revision and paths. The default invocation prints the proposed
Proxmox commands and an approval digest. The digest binds the inventory,
snapshot, release revision, approved image SHA-512, and operator public key.

```sh
python3 -B -m bootstrap.provision_controller /private/controller.json \
  --revision "$revision" --snapshot /private/proxmox-snapshot.json \
  --public-key /private/operator.pub
```

For an explicitly approved run on the target Proxmox node, repeat with
`--approve APPROVAL_SHA256 --image /private/debian-seed.qcow2`. The apply
path checks the node name and a fresh cluster-wide VM ID check before creation.
It verifies the staged image against the reviewed digest and checks format,
backing file, and virtual size. Use a freshly collected snapshot and review the
address claim immediately before approval. Only the cluster VM ID is checked
live by apply. Use Python 3.11+ for the bootstrap runner.

The executor creates the one VM, imports the root disk, configures Cloud-Init
and the existing bridge, and leaves the VM stopped. Review its generated
Cloud-Init before first boot. A partial failure stops the run. Inspect the
approved VM ID and task history before retrying. The executor has no deletion,
network hardening, firewall, or guest enrollment commands.

See [control-plane decision notes](control-plane-design.md) for the product
runtime, migration worker, and network rollback requirements.
