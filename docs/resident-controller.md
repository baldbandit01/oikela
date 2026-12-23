# M3 resident controller development evidence

For current operator tasks, start with [installation](install-controller.md)
and the [household guide](household.md). This reference preserves engineering
procedures and evidence. See [implementation status](status.md) for the scope
of current qualification.

The Go prototype provides a local reference workload and an authenticated
Proxmox onboarding screen. The native VM path is a development candidate.
App-driven live qualification and the LXC evidence gate remain open.

## Enroll the controller and continue in the browser

Run `oikela enroll` from the operator workstation. Enter the Proxmox address
and use a temporary authorized Proxmox sign-in. The CLI finds online hosts,
VM disk storage, a separate staging datastore, available networks and a
suggested VM ID. Where more than one choice is available, choose from the
list. Supply the controller address reserved by the infrastructure owner and
its gateway. Review the plan before it changes anything. A prepared fresh
site needs a trusted Proxmox HTTPS certificate, an eligible staging datastore
and a network that permits the workstation to reach the controller guest.

The CLI creates a private workstation SSH key for the new guest. It verifies
the Debian image, uploads it through the native Proxmox API, creates the
controller VM stopped, checks the configuration, and starts it. The native
serial console takes the guest host key from first boot. Oikela pins that key
for SSH and checks Cloud-Init, the static network and sudo in the guest. The
operation record identifies the last known task after interruption.
`oikela enroll --resume DIRECTORY` resumes the SSH handoff. If enrollment
stopped during host-key capture, sign in to the same Proxmox site again.
Oikela checks the recorded start task and VM configuration before reopening
the serial console and shows progress while waiting for the host key.
If the console has already emitted the first-boot key, obtain the existing
guest's Ed25519 public host key through trusted administrative access.
Use `--resume DIRECTORY --trusted-host-key FILE` (PowerShell launcher
`-Resume DIRECTORY -TrustedHostKey FILE`) to resume using that public key.
Oikela verifies the recorded start and the current VM before pinning the
key, then SSH verifies the presented key before guest access. A key fetched
only from the guest network does not establish this trust. Inspect the
recorded provider task before another write when initial creation or start
could not be confirmed.

For enrollment or recovery from a workstation without a route to the
controller's private address, keep a trusted SSH local forward open to port
22 at the reserved guest address. Use `--ssh-forward-port PORT` (PowerShell
`-SshForwardPort PORT`).
The guest's verified host key is still checked against its real address.
The same forward carries guest verification, installation and the browser
handoff. Use a separate port for the SSH forward than the browser's 18794.

To update an existing unclaimed controller during recovery, add
`--refresh-unclaimed` to `enroll --resume` (PowerShell `-RefreshUnclaimed`).
For a different installed executable, Oikela checks the service definition
and administrator state, restarts only the guest's controller service,
checks its claim endpoint, and rolls back the executable on failure.
Once the updated controller responds, the command issues a fresh claim code.
For an already claimed guest, use `--refresh-claimed` (PowerShell
`-RefreshClaimed`) instead. The refresh keeps the administrator and pending
provider state. Sign in again after the service restarts.

If an earlier enrollment created both tokens but stopped before saving
their credentials, the interrupted setup screen can accept replacement
tokens for the same users. Create privilege-separated tokens named
`controller-recovery`, assign the existing roles at the same paths and
with the same propagation, and enter only each token value into the
recovery form. The token IDs are already filled in. Oikela requires the
recorded scope and verifies the effective grants before saving. Revoke the
original unused tokens after verification.

New automatic enrollments save only valid public certificate blocks from a
supplied Proxmox CA file. Use a certificate-only file. An empty CA setting
continues to use system trust; a nonempty file without a usable certificate
stops enrollment. This does not clean material saved by older versions.

New automatic enrollments also save the approved server, site scope and
public certificate before creating accounts. Recovery checks confirmed
permissions against this pending record. Changing or losing setup preferences
does not change the recovery server. The record clears after credentials are
saved. Older journals without it still use saved preferences. Check the
displayed server before entering replacement tokens. If the connection or
certificate settings change after opening the form, reload and review the
server again. Incomplete permissions still need administrator reconciliation.

For an existing controller VM with an already verified SSH host key:

```sh
oikela enroll --controller oikela-controller
```

Both paths install and enable the controller's systemd user service inside
the Linux AMD64 guest, open a host-key-verified SSH tunnel and check the web
app at `http://127.0.0.1:18794/claim`. On an AMD64 Linux workstation Oikela
uses its own executable. On another workstation platform, supply the
verified controller executable with `--binary`. An existing guest needs
SSH key access and non-interactive sudo for enabling systemd lingering if
it is not already enabled. Leave the tunnel command open while using the
browser. The service continues when the tunnel closes.

Enter the one-time claim code in the browser. If the code is invalid or
expired, focus returns to that field with correction guidance. If Oikela
cannot verify the request or complete Claim, focus moves to the error message.
Follow its next step; if a controller error remains after one reload, return
to Setup on the computer that started the installation and check its status.
Save the one-time local recovery password, then sign in as `admin`. If Claim
succeeds but the setup session cannot open, the error appears before the
password and its save controls. Save the password, then choose **Reconnect to
setup**. In
**Sign-in settings**, link an
existing OIDC identity or continue with local sign-in. The app shows the
exact redirect URL for registration with the identity provider. Linking
requires a verified sign-in at the issuer and the same active local
administrator session from start to finish. If you sign out or the session
expires, sign in locally and start linking again. Subsequent access matches
the issuer and subject. If either
changes, the controller rejects pending sign-ins for the old identity and
ends its sessions on the next request. Local
recovery remains available during an issuer outage, and the access log
distinguishes local recovery from OIDC. Active sessions expire on controller
restart. This development slice links one external identity to the local
administrator. Multiple administrator accounts, managed issuer enrollment
and linked-account rotation remain foundation work.

In **Proxmox**, choose automatic creation with an administrator sign-in or
temporary administrator token, or supply two existing scoped identities.
Oikela discovers choices for the automatic path and shows the exact scope
before approval. Complete staging and VM setup in the browser. Renew the
initial claim by repeating enrollment before the controller is claimed.
After claim, repeating enrollment opens the sign-in URL for the same account.

Builds for this candidate require Go 1.24 or newer to use the patched JOSE
dependency for OIDC token verification.

### Isolated qualification

The development lab booted a verified Debian 13 cloud image in a disposable
QEMU overlay with NoCloud and static IPv4. Firmware boot stalled in the
software emulator, so the lab booted the kernel and initramfs from the same
verified image directly. From the recorded first-boot checkpoint, the built
CLI checked the guest's hostname, address, default route, Cloud-Init and
sudo, then installed the resident systemd service through pinned OpenSSH.
A deliberately incorrect key was rejected. The correct key opened the
browser claim, an incorrect claim code was denied, and reconnect preserved
the original administrator.

A TLS OIDC fixture exercised actual browser HTTP requests through the SSH
tunnel to the controller in the Debian guest. The app linked the initial
administrator, allowed a new OIDC sign-in, denied a different issuer
subject, and allowed local recovery after the fixture became unreachable.
The separate Go integration test preserves those identity checks and audit
attribution. Provider contract fixtures exercise discovery, scoped identity
creation, checksum-bound upload, stopped readback, create/start ordering
and ambiguous-start handling.

The guest rehearsal starts after provider host-key capture. The complete
guided CLI create flow still needs a live run against an isolated native
Proxmox provider, including current artifact upload, console capture,
interruption handling, scoped access and cleanup. The manual reference VM
rehearsal supplies native API evidence for earlier individual steps.

Use **Account** to manage local recovery and single sign-on. Changing the
recovery password requires the current password and signs out all controller
sessions. Save the new password before ending the trusted connection.
Older generated recovery credentials continue to work until changed. A
changed password uses a salted verifier that older controller builds cannot
read. **Sign out** ends just the current browser session.

Use **Account → Manage SSH access** to add or replace the owner public key
on the controller guest's existing service account. This updates only the
owner key managed by the app and preserves the original enrollment and
other authorized keys. Keep the private key in your SSH client. This page
also saves the non-root username and public key to suggest when planning a
future workload. Saving defaults does not change existing workload accounts.

Use **Account → Controller updates** to read release notes and approve an
upgrade. Packaged stable builds check GitHub Latest daily and bind the
selected version and archive digest to the matching controller manifest.
See [distribution and verification](releases.md#distribution-transition).
A separate guest systemd user unit downloads the approved archive, verifies
the pinned SHA-256, replaces the executable, and restarts the controller.
It tests the running version over loopback and restores the previous
executable if the update fails. The feature does not run schema migration
or install host software. An interrupted update that leaves its process
state uncertain requires [offline inspection and recovery](troubleshooting.md#recover-an-interrupted-controller-update)
before another attempt.

An isolated systemd rehearsal exercised the authenticated update page with a
local TLS release fixture. Startup discovered a newer release and displayed
its notes without downloading the archive. Explicit approval updated the
running service to 0.2.19. A follow-up archive with a matching checksum and
version command but a failing service triggered automatic rollback to
0.2.19. The recovery verifier was unchanged and recovery sign-in worked
after both service restarts.

## Reproduce locally

From the repository root on an authorized development machine:

```sh
state=$(mktemp -d)
go run ./cmd/oikela resident --state "$state" init-recovery
go run ./cmd/oikela resident --state "$state" serve
```

Visit the printed IPv4 loopback address. Sign in as `admin` using the one-time
displayed credential. Use a private terminal and retain the credential
separately from the controller directory if restarting the experiment.
Create the reference workload, stop the server, and change the fixture:

```sh
printf '%s\n' 'Oikela disposable reference workload, version 2' > "$state/reference-workload.txt"
go run ./cmd/oikela resident --state "$state" serve
```

Sign in with the same credential. Compare the observed and managed values.
Restore the previous setting, adopt the new one, or detach while preserving the
file. Stop the server before accessing the same directory with the offline CLI.
Export before detaching to test reconstruction in a clean directory:

```sh
clean=$(mktemp -d)
go run ./cmd/oikela resident --state "$state" export > "$clean/config-export.json"
go run ./cmd/oikela resident --state "$clean" restore-config < "$clean/config-export.json"
go run ./cmd/oikela resident --state "$clean" status
```

## Controller-only Proxmox onboarding

Open **Proxmox** from the authenticated resident controller. Run the resident
controller on a machine that can reach the Proxmox HTTPS origin and the guest
management network. SSH and ssh-keygen are needed on the controller.
Proxmox needs its existing API, VM console support for token-owned tickets,
and native storage. Its HTTPS certificate must be trusted by the controller.

1. Enter the allowed node, reserved disposable VM ID (9900–9999), SDN zone,
   and VNet. The default option signs in to Proxmox
   temporarily as an administrator and lets Oikela create both identities.
   A temporary administrator API token can be supplied when the login
   requires an interactive second factor. An administrator may also supply
   two existing privilege-separated tokens from separate Proxmox users.
2. Review **VM disks**, **Installer images**, and **Future ISO files**.
   Oikela reads the existing storage configuration for the selected node,
   filters each list by what it can hold, and recommends the eligible location
   with the most available space. The choices show available space and can be
   changed without changing Proxmox storage. When fresh-site CLI enrollment
   already selected storage, the browser starts with those selections if they
   are still eligible. Installer images need a separate active file-backed
   location dedicated to VM imports and optionally LXC templates. This VM
   profile needs 4 GiB free for disks and 1 GiB free for the installer image.
   Missing required storage stops enrollment before creating identities.
   Oikela rechecks available space against the verified file size before
   upload. It checks disk space, allowed content and the exact uploaded
   volume name again before creating the VM, and stops if a storage type
   changes during upload. Only one
   matching import may be present. An existing file with that name before
   upload stops the attempt. Preserve the earlier task record and review
   the upload before retrying. Oikela does not adopt or delete that file.
   Two locations can share the same physical pool. Free space reported by
   Proxmox cannot establish ownership, reserve capacity or prove that a
   backup is independent. A change between the earlier household review and
   the pre-upload check can still keep the same storage ID with a different eligible type;
   that drift needs a separate binding decision under #47.
   The future ISO location is optional; saving it neither uploads a file nor
   grants upload privileges. Review the specific paths and privileges and approve.
3. Oikela verifies the administrator's required authority, checks the VM ID
   and creates separate audit and workload users, roles and tokens through
   the API. It verifies the tokens' effective grants before saving
   the connection. Inventory access is read-only across guest configurations
   for address discovery. Workload grants cover the reserved VM ID, disk
   storage, selected staging storage and the SDN path. Administrator authority
   is held in memory during onboarding. Explicitly revoke a temporary
   administrator token supplied for the session after enrollment.
4. Enter the VM name, subnet, gateway, known reservations and operator public
   key. Oikela chooses a static IPv4 address unless an available address is
   selected explicitly. It resolves the dated Debian image and checksum and
   presents a review. Approve from the app to begin the VM job.
5. The controller validates the publisher bytes and streams them through
   Proxmox's multipart upload API with the approved SHA-512. It submits a
   stopped create, checks configuration, submits start, captures the
   first-boot host key through Proxmox's scoped serial WebSocket and then
   uses the pinned key to verify Cloud-Init, IPv4, hostname and sudo. The
   controller uses a separate SSH key authorized on the VM's operator
   account. The operator's private key stays on the workstation. The app
   shows the guest host key and fingerprint for direct operator access.

The development slice binds one connection to one reserved disposable VM.
The controller saves scoped credentials and its guest key in a separate
private file, mode 0600, outside the portable export. This is the existing
private state directory's file protection model. Credential rotation,
external secret storage and a separate guest management account remain open.
An interrupted enrollment preserves confirmed provider writes and planned
identities for reconciliation. An interrupted VM job preserves the last
phase and task and offers a read-only state check. The controller does not
replay a write after an ambiguous response or restart.

The unique staged volume remains recorded after import. The reviewed
workload role uses template allocation and audit. Proxmox's native volume
operation requires additional datastore allocation privileges for deletion.
LXC first boot, automatic cleanup of staging with an appropriately scoped
authority, and app-driven live validation remain open.

For the isolated fresh-site trial, start with existing native storage and no
Oikela software on the Proxmox host. Verify the CLI defaults and change one
eligible choice, then verify the browser carries it forward and lets the
operator adjust it. Confirm optional ISO storage can be skipped and choosing
it does not expand the grants. Finish with the scoped identities and a VM
boot and static-network verification through the app.


## Before changing a computer

During Connect, check the host name, Proxmox address, planned guest and
storage before choosing **Prepare and verify environment**. Choose
**Cancel and change details** to discard an unsubmitted plan. This leaves
the existing hardware connection and its grants in place. If creation has
already started, check the recorded operation before trying again.

The technical Proxmox review also names the target and shared-resource
impact. For a managed trial, both review screens explain network activation,
expiry and removal before approval. The technical button says **Approve
network trial and create VM**; an ordinary guest still says **Approve and
create VM**.

The [change review inventory](engineering/guest-review.md) describes which
actions affect shared resources, how to stop and what remains to verify.

## M1 guided setup

This historical M1 record describes Direction D and the approved onboarding
storyboard. Claim, Connect, Make It Yours, Prepare and Welcome lead into
the household experience. The approved brand assets and tokens are served locally. The
resident controller shares a guided header and stage indicator across Claim and
Connect.

| Layer | Implementation and boundary |
|---|---|
| Backend | Preserve the terminal installer, pinned SSH handoff, single-use claim, recovery verifier, same-origin/CSRF checks, scoped Proxmox identity creation and verification, enrollment journal and separate workload plan/review/apply. New claim codes have 32 hexadecimal characters and 128 bits of randomness. The updated client and server still recognize the previous 64-character format. |
| Workflow and contracts | Recovery sign-in resumes at `/setup`, which derives the next screen from current state. Read-only discovery and explicit authorization precede identity writes. An existing compatible network stays under the owner's control. The connection review shows observed address hints with their limits. The saved connection opens read-only readiness checks for the owner-managed network. New connections require a passing check before separately reviewed workload planning. |
| Presentation | Claim accepts a single paste and explains how to keep and use the setup recovery password. Connect leads with permission, discovered hardware and existing network choices. Workload numbers, optional installation storage and exact grants are in details. Single eligible networks and eligible carried-over choices reduce required decisions. Results explain what Oikela checked, what the network owner confirmed and what remains to be tested. |

The setup sign-in lasts up to eight hours and expires after 45 minutes
of inactivity. During the last five minutes of idle time, choose **Keep
working** on a setup form to continue without submitting it. This action
does not save edits or renew Proxmox access. Automatic checks never extend
the sign-in. Near the eight-hour limit, save your changes and sign in again.
After expiry, choose **Sign in to resume setup** to reopen the saved step.
Unsaved edits and passwords may need to be entered again.

Before entering credentials, compare the Proxmox address with the web console
you normally use. The controller and apps can have different addresses.
Use the existing Proxmox administrator account for automatic setup. Oikela
shows the connected address and selected computer through permission review.
**Choose another server** drops the temporary connection and returns to the
editable address. It cannot undo a sign-in already sent to that server. Saved
preferences for the original address do not authorize a new connection.
If a dedicated network trial is unsettled, remove or reconcile it first. A
failed preview or computer change keeps the trial warning and removal action.

Temporary Proxmox access ends five minutes after discovery. Oikela can
still save one late host, ordinary network and disk, or staging selection
from that screen if it matches the options previously shown. It discards
temporary credentials and requires fresh discovery and permission review.
A restart keeps saved preferences and discards the open form's options.
Unsaved edits, managed network approvals and credentials must be entered again.

The prepared-site path is exercised locally from browser-shaped HTTP forms
through automatic credential creation, verification and state reopen. The
fixture provides Proxmox API responses over local TLS. It checks that no
configuration write happens before approval and that token values stay out of
the checkpoint. See `TestGuidedSetupConnectsPreparedHardware` in
`internal/resident/guided_test.go`. Existing claim tests cover same-origin
submission, replay prevention and recovery after restart. For recovery from an
interrupted real identity write, retain the existing
[controller enrollment procedure](#controller-only-proxmox-onboarding) and
the environment owner's private recovery record.

### Direction D presentation correction

Claim was the representative screen. At 1280 × 1024, the Stitch source renders
an 80 px header inside the 1024 px shell, a 960 px stage strip and 7:5 claim
and context columns. Comparing the running screen with the exported reference
identified the larger stage, input and button corner radii and the reference's
compact action row. The shared Direction D stylesheet derives those dimensions,
palette roles and type scales from the export. Recovery, hardware authorization,
network choice and environment review use the same shell and reference layouts.
The comparison omits the storyboard switcher, fictional credentials and
unverified success text. The running screen uses the request host, an empty
code field and the actual claim expiry. It uses the locally served brand fonts
and artwork.

The consumer result now reads **Connection checks passed** when the read-only
checks pass. End-to-end verification remains visible as pending, and the
existing technical tools remain available under disclosure. The household
journey has no separate workload planning action.

A temporary probe can be automated inside a reviewed Connect preparation plan
once the controller can create, identify, verify and remove exactly the approved
probe and any staging it owns. The current native workload operation supplies
several building blocks. It stages a pinned image, creates and boots a scoped
VM, checks the guest configuration and uses a pinned key for SSH verification.
It currently expects a separately reviewed plan and operator public key.
The staging identity cannot delete the staged volume with its present grants,
and automatic cleanup and partial-operation reconciliation are still open.
Before adding automatic execution, define the bounded resources and lifetime,
operation-specific authorization, verification and cleanup readback, and
recovery if a write or cleanup result is ambiguous. Keep negative qualification
scenarios in engineering tests. The consumer needs the environment result and
any action only they can take.

### Independently managed network

For an existing network, the hardware connection is saved before setup asks
for a reservation. Return to setup and open **Advanced network settings**
when the network owner has reserved an address for the home apps. Never use
the controller or Proxmox address. Setup rejects the Proxmox server's literal
IPv4 address and the selected local bridge address when reported. It can miss
aliases, other interfaces and devices outside the visible inventory.

Choose an active network and keep it under the network owner's control. The
owner reserves the IPv4 address in the site's address manager and confirms
private management access, the intended SSH path, and independent console
access. Oikela checks fresh scoped Proxmox access, selected storage, the active
network on the selected computer, vacancy of the reviewed workload number,
configured guest addresses and visible DHCP exclusions. It reads the Proxmox
node's firewall options and rules without adding privileges. Datacenter
firewall options require cluster-wide audit authority, so keep that view and
any external firewall review with the network owner.
[Proxmox node firewall API](https://github.com/proxmox/pve-firewall/blob/master/src/PVE/API2/Firewall/Host.pm),
[Proxmox datacenter firewall API](https://github.com/proxmox/pve-firewall/blob/master/src/PVE/API2/Firewall/Cluster.pm).

The browser saves a timestamped result. Address conflicts and missing owner
confirmation produce a retryable result with the relevant next action. A
passing check saves the network result. If an administrator reviews a probe
through the technical tools, its plan is bound to the checked address. The controller rechecks before starting workload
execution and before submitting creation, including comparison of the node
firewall snapshot. The existing guest verification checks host-key-pinned SSH,
static address, and gateway after boot. The network check itself uses only GET
requests to Proxmox and creates no workload. Existing connections retain their
manual workload planning path until they enter guided readiness.

The local HTTP fixture passed claim through saved readiness, refusal to bypass
the check, the occupied-address result, an inactive network, absent owner
confirmation, and detection of firewall-rule drift. Headless Chromium passed
claim, scoped connection, occupied-address recovery, workload handoff, keyboard
focus, dark mode, and reflow at 320, 390, 768, and 1280 CSS pixels. For the
browser run, set
`OIKELA_GUIDED_BROWSER` to a Chromium executable and
`OIKELA_PLAYWRIGHT_MODULE` to the installed Playwright module, then run
`go test ./internal/resident -run '^TestGuidedSetupConnectsPreparedHardware$' -count=1 -v`
with loopback available. Optionally set `OIKELA_GUIDED_CAPTURES` to a local
capture directory. The browser path exercises the same TLS provider fixture.

Live prepared-site qualification remains open. The fixture cannot establish
external firewall policy, the reservation in the real router or address
manager, actual workload reachability, denied unintended access, or static
address persistence after reboot. Automatic setup and adoption remain separate
paths. They need explicit resource ownership, a scoped plan, target-side
confirmed rollback and independent recovery. The unconfigured-site path and
comprehensive interruption and failure qualification remain open.

At the [December 12 snapshot](https://github.com/baldbandit01/oikela/tree/ce4f33d),
the M1 record described dependencies for later stages. The current
[core journey](household.md#finish-household-setup) implements Make It Yours,
Prepare and Welcome. A saved connection alone cannot establish readiness.
Owner access, recovery and protection checks come before opening the home.
Photos remains optional. See [qualification evidence](status.md) and
[milestone gates](roadmap.md) for what remains to be demonstrated.

### Choosing backup storage

Setup lists eligible writable storage already mounted on the controller.
A device connected to the Proxmox host may still be invisible to the
controller. **Check for drives again** refreshes the list without creating
anything. The controller cannot infer physical separation or enough room
for a household backup from a different mount path or a successful test.
Check where the copies live before selecting a destination.

On Linux, setup reads space on the reviewed mount before saving new backup
credentials, when resuming verification and immediately before creating the
folder. It checks available blocks and, where reported, space for a directory
and its ownership marker. Missing or inconsistent block information stops
setup. A full drive can still be opened for recovery. Quotas, concurrent
writes and the size of the household can still prevent a later backup.
An operator can free space on the same drive and retry. Setup never deletes
existing backups to make room.

For a household capture, Oikela looks for the pending operation in Kopia
first. A committed snapshot can still be read back when the drive reports
no space for new writes. Before starting a new archive, Oikela checks the
open repository’s filesystem. A full drive stops the capture before the
guest streaming step. Household protection keeps the last verified receipt
and offers a retry on the same operation. Its header calls out interrupted
or overdue protection instead of showing a ready badge. Remote Kopia
services do not expose a local filesystem capacity reading to this check.

Each attached storage choice includes a digest of the observed path, source,
device number, filesystem type and mount root. A change to those fields or
a duplicate path requires a new selection. These fields can be reused and
cannot establish a persistent physical device identity. Setup never formats
or mounts a drive. An existing Kopia service has a separate advanced form.
A Show password button beside each backup password field lets you check what
you typed without changing it. The password is hidden again when you submit
the form, reset it or leave the page. Save a connected drive's new backup
password separately; showing it here does not save another copy.
A test file must be saved and restored successfully before review. A verified
household backup remains a separate preparation step.

## Scope and decisions

- The experimental JSON store atomically replaces state under an advisory
  lock. It records intent before changes and records interrupted operations
  on reopening. It retries an interrupted create only when the workload
  is absent. The supported store engine and migration format remain open.
- The export contains a schema version and the managed fixture setting.
  Restoration reconstructs the workload in a clean controller directory.
  Operation history and the administrator verifier are outside this export.
- Only the two recognized fixture values can be adopted or restored. The
  reviewed observed value is checked again before either change. The fixture
  assumes operators do not edit it concurrently with a controller write.
  Real guest configuration needs qualified concurrency and readback semantics.
- The local administrator uses a generated high-entropy credential. The
  prototype stores a private verifier separately from configuration and keeps
  the browser endpoint loopback-only. Linked SSO, individual role enforcement,
  identity-attributed audit, credential rotation and independent successor
  recovery require integration and validation.
- Tests exercise stale review rejection, unknown content preservation,
  clean reconstruction, interrupted creation with and without an existing
  file, local authentication after restart, household request denial and
  authenticated form action protection. HTTP handler tests exercise rendered
  controls and responses. On 2026-12-04 the owner-authorized smoke test ran
  the compiled controller on IPv4 loopback outside the sandbox. HTTP requests
  verified authentication denial, creation, recovery login after restart,
  stale-review rejection, restore, adopt and detach. Both server instances
  stopped cleanly. Browser rendering and assistive-technology checks remain
  open.
- CGO-disabled Go regression tests and Go vet passed. Python discovery ran
  78 tests with three skips. A compiled CLI smoke run verified creation,
  adoption, export, independent reconstruction and byte preservation after
  detachment. `git diff --check` passed.

This development experiment followed the installer work. Resume by reviewing the three M3 ADRs, researching
candidate persistence and identity implementations, and reconciling M2
evidence before wiring scoped live provider actions. No shared infrastructure
or release operations are needed for this demonstration.

## Identity provider evaluation

Shortlist Authelia, Zitadel, and Authentik. Remove Pocket ID from the
default-provider evaluation because routine household sign-in must support
an option besides passkeys. Zitadel remains the initial identity reference.

Authelia offers OIDC and password authentication against a file or LDAP. Its
file backend and SQLite storage make it the lighter candidate to test.
Authelia has no built-in account registration. Evaluate who owns invitations
and account creation, and count any directory or provisioning component in
the operational comparison. Zitadel and Authentik both require PostgreSQL.

Use the same disposable Oikela account and browser/device journeys for all three
providers. Record setup steps, idle and sign-in resource use, password and MFA sign-in without a passkey, optional passkey enrollment
on a second device, account recovery, household denial and group revocation.
Restore the issuer and signing keys into a clean instance and verify that the
Oikela identity link survives. Exercise Oikela's local administrator login
with the issuer offline. Verify management API credential scope before allowing
Oikela to automate user or group management. Confirm license and release
maintenance at the pinned versions. Client compatibility can be evaluated
separately from service deployment.

Sources: [Authelia authentication](https://www.authelia.com/configuration/first-factor/introduction/),
[Authelia SQLite](https://www.authelia.com/configuration/storage/sqlite/),
[Authelia OIDC](https://www.authelia.com/docs/configuration/identity-providers/oidc.html),
[Zitadel requirements](https://zitadel.com/docs/self-hosting/manage/requirements),
and [Authentik configuration](https://docs.goauthentik.io/install-config/configuration).

### Comparison recorded 2026-12-07

This comparison uses upstream documentation and the historical service
requirements, deployment runbook, and backup schedule. It distinguishes documented
features from measured behavior. An SMS gateway would be an optional
household dependency with its own sender account, cost, and delivery failures.
Keep an authenticator-app option and preserve independent Oikela admin recovery
during an identity or messaging outage.

| Provider | Household onboarding and password MFA | SMS OTP | Recovery and ongoing ownership |
| --- | --- | --- | --- |
| Authelia | The operator must create accounts and groups in a user file or LDAP. Oikela would need an invitation and account provisioning workflow for a guided first run. Password plus TOTP is documented. TOTP enrollment uses email verification. | No native SMS authenticator in the documented second-factor options. Duo is an external integration and does not establish a supported SMS enrollment journey. | Email password reset and a documented operator command to remove a lost TOTP enrollment. A single-instance file/SQLite profile has fewer services, but restore must include the user file, configuration, SQLite state and signing/encryption secrets. Count LDAP and any provisioning service if the selected profile needs them. |
| Zitadel | Built-in email invitations and Login V2 authentication setup. Password plus TOTP or SMS can be configured. An existing identity and transactional-email deployment reduced setup work in the first tenant. The complete household invitation and delegation workflow remains open. | Login V2 documents SMS OTP. Twilio or an HTTP SMS gateway can deliver codes. | Test password reset and verified re-enrollment after losing the only enrolled factor. Restore PostgreSQL, the master key and canonical issuer. Inventory the login service separately if selected. Use the documented deployment and backup paths as starting evidence. |
| Authentik | The current minimal invitation blueprint can create the starting enrollment flow. A household-ready flow still needs reviewed prompts, email, default groups, MFA enrollment, and recovery policies. Password plus TOTP is available. | Twilio or a generic HTTP gateway. Wire SMS enrollment and allow its device class in the authentication flow. | Email recovery is configurable and static recovery codes are supported. An operator can generate an authentik recovery key. Restore PostgreSQL and applicable runtime configuration, secrets and files. Maintain the server, worker, database, and configured flows. |

**Provisional M3 recommendation** is to use Zitadel as the first candidate
for a complete household walkthrough. Its built-in invitation and SMS flows
and existing integration experience reduce incremental work. Authelia
remains the candidate for a small, operator-provisioned profile. Authentik is
the candidate if the household journey needs greater control over enrollment
and recovery. Deployment complexity is inferred from components and workflow
ownership. CPU, memory, maintenance effort and real SMS delivery are unmeasured.

In the comparison run, record operator and member steps, elapsed time, and
failure recovery for a new invitation and lost phone. Measure aggregate idle
and sign-in memory and CPU across each provider's dependencies. Use a
synthetic delivery endpoint to test SMS success and failure before any
carrier test. Test access revocation for both new and existing sessions.
Restore on a clean instance with the same issuer and test the linked account
and the independent Oikela local login. Use password plus TOTP as the common
baseline and score SMS separately.

Sources: [Authelia second factors](https://www.authelia.com/configuration/second-factor/introduction/),
[Authelia TOTP recovery](https://www.authelia.com/docs/configuration/one-time-password.html),
[Zitadel invitations](https://zitadel.com/docs/guides/integrate/onboarding/end-users),
[Zitadel Login V2](https://zitadel.com/docs/guides/integrate/login-ui/login-app),
[Zitadel notification providers](https://zitadel.com/docs/guides/manage/customize/notification-providers),
[Authentik invitations](https://docs.goauthentik.io/users-sources/user/invitations/),
[Authentik SMS](https://docs.goauthentik.io/add-secure-apps/flows-stages/stages/authenticator_sms/),
and [Authentik recovery](https://docs.goauthentik.io/sys-mgmt/ops/backup-restore/).

Authelia 4.39.28 configuration parsed successfully in a disposable container
with networking disabled. The image digest was
`sha256:bd97cff4fcbf715b5ff1f9ae286afbe6033afce385302520b0368122d43a6f54` per the registry
pull. The fixture used a local user file, SQLite, filesystem notifications
and a two-factor default. The parser warned that the default applies to all
requests because the fixture had no individual rules. This check did not
exercise OIDC, user onboarding, MFA, or recovery.

### Disposable startup smoke results

All three ran with synthetic state and no published ports. The local Docker
daemon reported the memory snapshots below around initial readiness. These
are startup observations from unequal component sets, with no traffic
benchmark. CPU was still affected by initialization.

| Profile tested | Observed result | Docker memory snapshot |
| --- | --- | ---: |
| Authelia 4.39.28 with file users and SQLite | In-container health HTTP request succeeded after adding a synthetic user. | 56 MiB |
| Zitadel 4.20.2 with PostgreSQL 17.11 | OIDC discovery returned the expected synthetic issuer. The CLI readiness probe did not pass for this fixture. Login V2, proxy, and optional dependencies were outside the sample. | 107 MiB Zitadel + 73 MiB PostgreSQL, about 179 MiB total from unrounded samples |
| Authentik 2026.11.0 with PostgreSQL 17.11 | Server health check passed after worker/database initialization. | 218 MiB server + 171 MiB worker + 73 MiB PostgreSQL, about 463 MiB total from unrounded samples |

Zitadel's first attempt with only loopback failed to derive a machine ID. The
retry used a disposable internal network and a synthetic issuer. Authentik's
early health probes could not read its runtime mode while database migrations
were in progress. A second Authentik startup passed HTTP readiness at about
424 MiB aggregate. Raw local evidence and temporary scripts are under
`/tmp/oikela-m3-authelia/`. No browser onboarding, MFA challenge, carrier
delivery, or clean provider restore was exercised by these smoke checks.

The preliminary profile would offer SMS as an optional household second
factor alongside TOTP. Verify lost-phone and messaging-outage recovery before
enabling it. For administrator sign-in, prefer an authenticator app or
security key, with the independently recoverable Oikela local login retained.

## Retrying Photos setup

When the response to an optional Photos installation is lost, retry the
recorded operation. Oikela compares the routes with the expected configuration
generated from the saved pre-installation file. A matching proxy that answers
the Photos, sign-in and applicable portal checks can keep running. An unhealthy
proxy may still need a restart. An unmatched configuration or missing baseline
needs review. Preserve the current and saved files. If starting the new proxy
fails, Oikela checks both files before restoring the prior routes.

These checks assume one managed writer. They cannot exclude a simultaneous
external edit between a comparison and a file replacement. Proxy health alone
does not prove member sign-in or protection.

## Interrupted Photos capture

Sign in with the permanent household owner account on the resident setup
connection. In **Household protection**, choose **Stop Photos** to keep
Photos off for everyone, including during a backup pause. Reload the page
after a connection error. Wait for confirmation that Photos is stopped.
An unconfirmed request may have reached the guest. Retry the stop if needed.
Use **Start Photos** after the capture ends to restore automatic restart.
Confirm sign-in and run a fresh backup. A service start does not protect
new content. See the [owner-stop decision](decisions/adr-photos-owner-stop.md).

If Photos stays off after a backup, reload **Household protection**. If
you want to restart it, choose **Confirm stop** and then **Start Photos**.
The page retains the last verified receipt but withholds another combined
backup request while Photos is unavailable or its state is unconfirmed.
Confirmation keeps Photos off for everyone until you start it. It requires
an idle backup and an already stopped service. If the service has recovered
or someone else has requested a stop, reload to see its current state.
Open a photo to check your access, then run a fresh backup.

The guest stores the workload, exact container and a fresh stop identifier
in a private file. A managed stop disables Docker restart and confirms the
container exited. A later stop invalidates older start forms. An owner
start restores the managed restart policy. A replacement container or
damaged record needs investigation. A direct Docker stop while the server
is already paused cannot express this durable choice.

During a combined capture the guest holds the backup lock and records the
running Photos container, start generation, workload and capture in a private
`.backup-resume` file before stopping it. A separate local process watches
the capture pipe. Worker loss closes the pipe. The guard also times out
after 45 minutes. It rechecks identity before restarting the same container.
It never starts a previously stopped service or a replacement by name.

After interruption, Protection checks the reviewed Photos HTTPS address
and sign-in settings separately from the selected backup. A local ping
only checks responsiveness. Confirm a member can sign in and
open an original, then check the selected receipt separately. If recovery
fails, inspect the recorded service and owner intent before retrying.
Do not use a surviving intent file as automatic restart authorization after
a reboot. Docker's restart policy governs boot. If both worker and guard
are lost, check the service and owner control before taking action.
The synthetic drill does not qualify real guest reboot or sign-in behavior.

## Replacement recovery drill

The Protection page offers a recovery receipt from the latest verified snapshot.
Save it where it will remain accessible during loss of the household environment.
After a later verified backup, download the updated receipt to recover that newer
point. Keep the backup repository connection details and delegated credential
independently available in protected storage, along with the owner's recovery
password. The receipt contains the snapshot identifier, archive SHA-256, and
verification time. It does not contain a secret or grant repository access.

New receipts also bound capture with controller UTC start and end times.
Changes during that interval may be missing. Later changes are excluded.
Readback checks the archive, not a working application or current repository
availability. Keep earlier receipts. If capture time is unknown, including
for older receipts, a new backup is due. The daily interval starts at the
beginning of capture. An interrupted attempt retries after 30 minutes.
Check access separately and use **Back up now** once the cause is resolved.

On a replacement Linux AMD64 system, the engineering recovery entry point is:

```sh
umask 077
oikela recover-household \
  --snapshot "$snapshot_id" --sha256 "$archive_sha256" \
  --max-bytes "$reviewed_archive_limit" --output "$new_absolute_directory" \
  < "$private_binding_file"
```

The private JSON binding uses `URL`, `Fingerprint`, `Username`, `Hostname`,
and `Password`. Supply an existing private parent directory with enough space for
the extracted contents, filesystem overhead and later application work. By default,
the downloaded archive also uses this filesystem. If it cannot hold both, provide
`--archive-scratch /absolute/private/directory` on another drive. The directory
must already exist, belong to the recovery user and exclude group/other access.
Confirm that the intended drive is mounted at that path and has room for the
full reviewed archive limit before starting; a private directory alone does
not prove either condition. If its mount is missing, the path may resolve to
the wrong filesystem. Check the target's free file entries too, where its
filesystem reports a fixed limit.
The temporary archive is unlinked while open, so do not expect a reusable copy.
After matching the receipt, Oikela estimates the destination's free blocks and
file entries before extraction. This estimate does not reserve space or include
metadata, quotas, concurrent writes, database replay, rebuilt indexes or a new
backup. A passing estimate is not a full replacement-capacity guarantee. The command uses a
fresh repository client, accepts only the pinned TLS certificate and delegated
account, and verifies the exact archive before extraction. The command normally
fetches the pinned Kopia tool. An operator can pre-position the verified
executable as `kopia-0.23.1` with mode `0700` in an absolute private tool cache
and pass `--tool-cache`. Oikela checks the binary's compiled-in digest in both
cases. Backup contents include private provider and application data and should
be handled as credentials. The command stages material privately and publishes
only to a new directory. Backed-up provider records remain inert.
After a successful extraction, the command says no services were started and
warns that an older backup may contain access for someone removed later. Keep
the extracted home offline while reviewing current access before any service
is reconnected. This message is guidance; it does not revoke access, decide
which grants are valid or verify a working replacement.

If you interrupt recovery, wait for the command to exit and check the
requested output path. Oikela checks for cancellation between archive reads
and before the final atomic rename. A filesystem operation in progress can
take time to finish. If the directory is absent, retry from the beginning
with the same verified receipt. If the directory exists, preserve it and
check the outcome before retrying. Publication may have finished just as
you interrupted the command. A retry cannot replace an existing directory.
A power loss or forced kill can leave private staging files in the parent
directory. Keep them protected and never use them as a completed restore.

### Reproduce on isolated development infrastructure

Use the verified Kopia version pinned in `internal/backup/kopia.go`. For real
database replay, use PostgreSQL 17 client and server utilities, including
`initdb`, `postgres`, `pg_dump` and `pg_restore`, with dependencies available
to the development user. These are drill prerequisites. Run as an unprivileged
development user with localhost sockets enabled.

```sh
OIKELA_TEST_KOPIA=/absolute/path/to/kopia \
OIKELA_TEST_POSTGRES=/absolute/path/to/postgresql/17/bin \
go test ./internal/resident -run 'TestReplacement|TestRefreshHTTP' -count=1 -v

go test ./...
go test -tags oikela_lab ./...
```

The Go test creates a disposable TLS Kopia repository and two delegated accounts.
It captures two PostgreSQL databases containing synthetic identity and photo
records, removes the source client's state and original database cluster, and
stops the backup service. It checks that recovery fails while the repository is
unavailable. After restarting the service it retrieves the same snapshot using
only the receipt and delegated binding. It verifies original file bytes and the
owner's recovery verifier, then replays both dumps into a fresh PostgreSQL
cluster and queries the recovered records. Tests also cover an unauthorized
account, a mismatched digest, an incorrect TLS fingerprint, an output size
limit, an existing destination and unsafe archive entries. Temporary lab state
is removed by the test. Unset `OIKELA_TEST_POSTGRES` to run just the archive
exercise with synthetic database payloads.

### Original-receipt rehearsal (#56)

With the pinned Kopia 0.23.1 executable in `OIKELA_TEST_KOPIA`, run
`go test -count=1 -v ./internal/resident -run TestOriginalReceiptRecoveryWindow`.
The synthetic core-only and Photos cases save only the first receipt, create
two later points, discard the original client state and reconnect with a fresh
client. A newer listed archive contains later settings and, in the Photos
case, one small PNG. The first receipt verifies only its original point;
missing and mismatched later points do not publish a recovery directory. A
new capture from the recovered synthetic settings can be restored again.

This measures an archive recovery window using one disposable repository.
The fixture supplies separate connection material; it does not prove a
household retained that material, that the newest listed point is authentic,
that applications start, or that a replacement host works. Keep #56 and #70
open for those conditions and independent access review.

### Remaining acceptance gates

The drill qualifies archive retrieval and database replay after simulated source
loss on one development host. Complete household recovery still requires fresh
controller and guest enrollment with new scoped provider credentials, a reviewed
rebind to private networking and DNS, recovery of the canonical identity issuer
and application configuration, successful sign-in, Photos object reads, and a
new verified backup from the replacement. Archived provider identifiers and
secrets need explicit rebind and rotation. Restoring files on disk does not
establish a working household.

Physical-host-loss qualification requires a repository on independently operated
infrastructure and a replacement compute environment that can reach it after the
original host goes offline. A second VM, separate storage path, or separate
repository process on the original host cannot establish that result. Prefer
an existing separately authorized host and storage failure domain for the next
drill. Until that is available, the single-host drill is useful as a regression
check and the physical-host-loss acceptance gate remains open.
