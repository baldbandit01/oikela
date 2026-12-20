# Durable household management after installer shutdown

**Status:** Research realization, 2026-12-12. The later [Lake Test decision](adr-lake-test.md) accepts separate private HTTPS management and workstation independence throughout enrollment. Concrete bootstrap trust/provider contracts and production qualification remain open.
**Assignment:** Investigate and resolve the original installer/workstation
dependency; implement eligible reversible improvements and prepare an
isolated executable experiment for consequential trust decisions. Material
AI implementation and verification by Codex under this owner assignment.
**Scope:** [PR #110](https://github.com/baldbandit01/oikela/pull/110)
separates the approved direction and negative tests from the tagged protocol
in [PR #89](https://github.com/baldbandit01/oikela/pull/89).

The contribution policy's A/B/C/D rules govern the work. The accepted
[administrator access](adr-administrator-access-and-recovery.md),
[resident state](adr-resident-state-and-recovery.md) and
[onboarding](adr-onboarding-refinement.md) decisions remain authoritative.
Traceability: F-ADMIN, F-MANAGE, F-PEOPLE, F-SETUP-STATE/CORE/ACCESS,
R-CONFIGREC-001, R-REMOTE-001, R-SUCCESSION-001, N-SEC and N-ISOLATE.

## Return rehearsal for #70

The tagged test closes the installer and tries the operating system trust
store first. The disposable certificate fails with an unknown authority.
Only then does a separate test client use prepared trust. The test now
requires fresh sign-in after an observed change to the administrator link
and checks the read-only Photos destination again after restart. It clears
pending flows and sessions on that listener. It does not establish durable
revocation history or cancel requests already executing. Restart is
immediate. A real overnight return and native device trust remain open.

## Findings

The household runs independently of the workstation, but its ongoing browser
management path does not. A new device's loopback address refers to that new
device. Household authentication cannot supply the missing route.

| Area | Evidence and consequence |
|---|---|
| Controller | `internal/resident/http.go:Serve` binds IPv4 loopback only. `handlerWithIdentity` checks the exact Host and loopback HTTP Origin. Closing the installer removes the browser's forward, not resident state or workloads. Widening the bind alone would leave authentication callbacks, cookies and routing incorrect. |
| Portal | `internal/household/portal.go:render` defaults to `http://127.0.0.1:18794`; `internal/resident/home_portal.go` saves the actual alternative loopback port. Manage Home and optional-app setup point there. `ServePortal` accepts only the approved installer origin in default builds. |
| Management identity | `internal/resident/oidc.go` builds callbacks from that loopback host. `internal/household/registry.go:Register` accepts exact loopback callbacks and registers a native client. An installed application's callback set is checked exactly; changing portal links cannot migrate it. |
| Authorization | The permanent owner's verified issuer/subject is linked to the existing administrator. Normal sign-in compares that subject; equal email or household groups confer no authority. The current portal itself admits only its recorded owner; general household membership/invitations are not implemented by this experiment. |
| Protection | `internal/resident/home_schedule.go` runs the resident schedule without an installer. Protection status and manual backup requests are behind controller administrator authentication. Existing receipts remain available after failed captures; interrupted work retains operation identity for reconciliation/retry. |
| Private addressing | The existing names/certificates and fixed service client cover home, auth and optional Photos, not a management origin. `internal/household/private_relay.sh` allows enrolled devices to the household guest's TCP 443 only; it does not authorize controller HTTPS, SSH or provider access. Controller SSH policy is separately rendered in `bootstrap/controller-firewall.py`. |
| Onboarding | Completion checks owner access, independent recovery, restored first backup and setup retirement. It does not verify durable management after the original workstation disappears. Welcome/portal guidance now states this limitation. No requirement or completion contract was silently redefined. |
| Independent rescue | The pinned SSH/console path, local recovery verifier and independent receipt/archive tooling remain separate from household DNS/identity. Local login works after controller restart with the identity service unavailable. Clean-host reconstruction and authorized succession remain wider qualification/design gates. |

`TestInstallerLoopbackDoesNotProvideAnotherDeviceManagement` reproduces the
limitation with separate synthetic client transports and a real local HTTP
controller. The original client reaches management, the second has no such
loopback service, and closing the first listener removes the original path.
No network namespace, host route or firewall is modified.

## Recommended minimum and alternatives

Keep one resident controller and local state authority. Add a distinct
canonical management origin, proposed `https://manage.<household namespace>`,
with a dedicated TLS key and a narrow household management handler. Reuse
the existing protection state, backup journal and explicitly linked
administrator account. Retain the independent installer/rescue listener.
Network reachability is not administrative authorization.

| Option | Benefit | Cost or boundary |
|---|---|---|
| **Recommended first candidate: direct private HTTPS on the controller, restricted to reviewed owner devices/routes** | One runtime and no new persistent relay, agent, database or mandatory hosted service. TLS terminates at the process making authorization decisions. Exact Host/Origin and host-only cookies can be checked directly. | Requires an explicit private controller HTTPS route and reviewed firewall/device policy. Existing household/private-relay rules deliberately do not provide it. Preserve their SSH/provider denials. |
| Separate management hostname on the household gateway, authenticated TLS upstream to a narrow resident endpoint | Reuses current household TCP 443 reachability, including away access. | Adds gateway/backend authentication, upstream reachability and credential rotation/recovery. The household gateway becomes part of management transport trust. Never forward the whole privileged controller UI or trust arbitrary forwarded headers. |
| Workstation tunnel recreated on every device | Preserves the present administrator isolation and can serve as an advanced recovery route. | Requires SSH material, a trusted host record and a workstation process for ordinary management; does not meet the intended household outcome. |
| Provider-native tunnels, names or certificates | Can combine enrollment/routing/issuance in one product. | Couples household lifecycle to a provider and its namespace, clients, recovery and migration. No evidence here justifies making one mandatory. |

No option requires public inbound traffic or an infrastructure-provider API.
Use replaceable private routing and the existing DNS-01 approach for a
dedicated publicly trusted management certificate. Scope DNS credentials to
the needed validation names, keep the private key on the controller, verify
the deployed chain/name before rotation, retain the old working chain on
failure, and test renewal after reboot. A management name is a new durable
namespace/trust contract, not a routine hostname substitution.

Prefer a dedicated confidential web OIDC client with an exact HTTPS callback
and PKCE, bound explicitly to the **same** Oikela administrator account using
the existing verified issuer/subject. This keeps native installer callbacks
separate and avoids requiring setup credentials after their retirement.
Never infer linking from email, household membership, route enrollment or a
portal session. Client registration/migration needs review and provider
qualification; the experiment intentionally does not change live/native
registrations or recreate retired setup credentials.

## Executable experiment

After the ordinary pinned toolchain setup, from this research checkout:

```sh
bash tests/cloud-development.sh setup
bash tests/cloud-development.sh research-management
```

In the selected Cloud workspace use
`OIKELA_CLOUD_CACHE=/workspace/.cache/oikela-cloud` for both commands because
the home cache is read-only. The research command runs the protocol/lifecycle
tests with the race detector and `oikela_management_research` build tag.
All listeners use disposable loopback sockets. Each synthetic device has its
own cookie jar and exact local address map. No real account, domain, CA, DNS
record, private network, provider, system trust store or firewall is changed.
No service remains running after the tests.

The tagged handler loads a private `management-research.json` containing its
origin and TLS material, validates the chain, name, key, expiry and mode,
supports initial claim and authenticated setup at the saved private HTTPS origin, then restricts completed households to protection, receipt download, backup initiation, owner-proven browser pairing, read-only Photos and owner access reviews, and sign-out.
The origin is tied exactly to the saved household namespace. Installer,
provider, SSH, updates, linking and local-password routes are absent.
TLS must terminate at the handler; forwarded headers cannot establish trust.
The tagged prototype now has explicit `resident --state DIR serve-management`, `management-access` and `recover-browser` commands. It can bind only a reviewed private address, runs independent loopback rescue in the same process, and changes no DNS, firewall, device routes or service units. Default binaries reject these experimental commands. Running the experiment is not an ordinary supported installation path.

SSO uses the existing verifier, nonce, state, PKCE, audience and subject
checks. Management uses separate `__Host-` Secure/HttpOnly/SameSite cookies,
45-minute idle and 8-hour absolute session limits, exact HTTPS Origin plus
CSRF on mutations, and a separate session store from rescue. Restart requires
fresh sign-in. Changes to the recorded administrator link or independent
recovery verifier fail closed until the research handler is rebuilt. The
existing audit records distinguish SSO and local recovery without tokens.

In tagged builds, portal configuration accepts only the exact household
management HTTPS origin in addition to the existing installer origin. Its
owner view links to management and a read-only Photos review. App installation remains on the independent
administrator connection. The prototype does not expose app/provider
administration through the household route. The portal test verifies this
rendered handoff; it does not run the portal's owner OIDC exchange end to end.

Research captures include the private endpoint record through the existing
protected controller archive path; extraction preserves it without making it
mandatory for older archives. Rescue remains viable when that record is
absent. TLS material is generated only inside disposable test directories.
Default builds keep the existing origin validation and all installer/rescue
behavior; the new management handler is excluded.

## Evidence and limits

`TestManagementResearchLifecycle` exercises actual HTTP/TLS/OIDC exchanges:

| Scenario | Observed |
|---|---|
| Initial administrator setup | Single-use controller claim, local setup sign-in and verified OIDC linking through existing entry points. |
| Installer/workstation absent | Original listener stopped; a second isolated device signs in at the canonical management origin and reads protection. Its routing map has no installer endpoint. |
| Household-only subject | Denied despite the same owner email and household group claim. A portal cookie does not authorize backup. |
| Narrow privilege boundary | GET/POST to claim, password/recovery, identity linking, SSH, updates, provider setup, raw state and app installation return 404, including for the owner. |
| Transport and request trust | Wrong Host, forwarded HTTP, wrong-name/untrusted/expired certificates, insecure/different origin, wrong key, unprotected config, missing/foreign Origin and missing CSRF are rejected. Callback replay fails. |
| Subsequent backup | Normal Back up now action persists a capture identity. Missing synthetic guest credentials interrupt capture before any external operation. The previous receipt remains valid. |
| Service interruption/restart | Management listener and controller store close; the same origin/TLS identity is reloaded. Old session fails; a third device reauthenticates, reads persisted interrupted status/receipt, and retries the same capture identity. |
| Owner lifecycle | Explicit management sign-out invalidates its session. Independent recovery-verifier rotation blocks existing research sessions. |
| Identity outage | New SSO sign-in fails closed; an existing unexpired session can still read local protection. |
| Independent rescue | With both identity and management stopped and management config removed, the unchanged local recovery path works after controller restart. Audit attribution survives. |
| Endpoint reconstruction | Optional management origin/TLS record is selected for research captures and recovered with the existing private archive extraction path. |

The infrastructure preparation and first verified restore records are
synthetic preconditions. This run does **not** provision a household, perform
a new complete backup/restore, boot a VM, restart systemd/network/DNS/identity
infrastructure, qualify browser/native operating-system trust stores, run a
physical second device, or demonstrate successor usability. Test-root trust
is explicit and isolated; it proves TLS enforcement, not publicly trusted
certificate issuance. The current lifecycle fixture registers a separate exact-callback confidential management client using an owner-issued scoped grant, preserves the native client and local administrator identity, and uses that new client for subsequent real OIDC exchanges. Provider-native qualification and a consumer migration interface remain open. These limits prevent claiming the intended
production outcome is already delivered.

Initial prototype validation at `82c7702` on 2026-12-12 (current follow-up
results are recorded below):

- `tests/cloud-development.sh verify`: passed default Go tests and vet,
  all 81 Python tests, and shell syntax checks.
- Full tagged Go suite with `-race -count=1` and tagged vet: passed 189
  cases/subtests; three optional environment tests initially skipped.
- `tests/cloud-development.sh research-management`: passed the lifecycle
  and portal handoff experiments with the race detector, including the
  final administrator-link invalidation assertion.
- The existing `TestReplacementRecoversFromDisposableKopia` then passed
  separately with the race detector using Kopia 0.23.1. Both its archive and
  executable matched the existing repository SHA-256 pins. It used only a
  disposable local repository, capture and recovery destination. This is
  independent rescue regression evidence, not the new management-triggered
  full household backup omitted above.
- The remaining optional tests require a disposable loop-mounted disk
  (`TestMountedBackupLifecycle`) and a named nested-lab inventory
  (`TestLiveAdoptionInventory`); neither was supplied or exercised. No live
  infrastructure, OS trust-store changes or native-device tests were run.
- Session probe confirmed writable task Git metadata and available loopback.
  Dependency manifests and third-party notices are unchanged.

## Decisions and promotion gates

The owner has accepted separate private HTTPS with narrow management routes. Remaining consequential contracts are listed in [The Lake Test](adr-lake-test.md#remaining-consequential-decisions): durable pre-controller authority, server ownership proof, bootstrap namespace/certificate custody and guided private-connectivity recovery. Recommend
the direct private listener first where the site can provide reviewed
device-to-controller HTTPS routing; use the gateway alternative only when
its additional transport trust is justified. Neither choice approves a
particular connectivity/DNS/CA provider or live deployment.

After that decision, integrate reviewed service startup, private address
resolution, scoped route/firewall changes with target-side rollback,
publicly trusted certificate issuance/renewal/deployment, OIDC registration,
existing-home migration and endpoint recovery. Add an independently verified
management readiness checkpoint before onboarding claims the workstation
can be retired. Prove actual owner sign-in, protection, a fresh completed
backup/restore, infrastructure restart and resumed management on another
authorized device with the installer closed; separately prove household-only
and SSH/provider denials and independent console/local recovery. Observe an
intended owner completing the journey. Do not broaden authorization or claim
household release readiness from this protocol experiment.

No decision, deployment, merge, release or publication is implied by keeping
this experiment on its research branch. No new third-party code, dependency,
license or mandatory service was introduced. Git author and committer were
checked against the authenticated account's numeric GitHub noreply identity
before commits; no human certification or review is fabricated.


### Lake Test follow-up evidence

The later owner decision extends workstation independence to enrollment, not
only completed households. See the binding ADR and loss matrix. The research
command now includes the ten coordinator cases, five negative installer
cases and twelve seeded resident checkpoints. Each replacement follows the
actual server redirects to Connect, network, home, storage, Prepare or
protection. Check the pending action during activation, access verification,
recovery, first backup and retirement. A late Prepare refresh reaches
Welcome without reopening setup routes. Test the separate Photos review
through a fresh owner login without starting an installation.

For the additional retry check, set `OIKELA_TEST_KOPIA` to the verified
Kopia 0.23.1 executable before running `research-management`. The fixture
checks the pinned binary and creates a disposable filesystem repository.
A simulated old capture with recent verification still shows as overdue.
After the real backup request stops at missing guest credentials, the
scheduler retries the same capture ID with a controller-only producer.
Kopia restores the provider record for byte comparison. The new receipt
shows the capture interval separately from verification. This does not
establish a working household restore or a next-day participant return.

The private claim model assumes the owner has an independent random setup
secret before claim. See the [handoff and exit analysis](adr-lake-test.md#proposed-handoff-for-59-pending-owner-decision).
No installer supplies this prerequisite yet.

The native preparation/resume functions have a negative
reproducer of their client-only journal/key dependency. These are distinct
results; green regression checks do not mean the complete product passes The
Lake Test. Public-address binding is rejected and public management is absent
from ordinary outcome-based choices. A private IP bind alone does not prove
isolation from existing NAT, proxy or provider rules; their actual private
reachability and denial need separate qualification.

Historical checks at 8043b80 passed the complete default suite (Go tests/vet,
95 Python tests and shell syntax) after reconciling current main, the full
tagged suite with race detection and tagged vet (222 passing cases/subtests),
and the pinned Kopia recovery
test within that tagged run. The two remaining optional fixtures require a
loop-mounted disk and an authorized live adoption inventory; neither was
supplied. The native journal-loss test reproduces a product failure; it is
not a compliance pass. Test-root TLS, seeded checkpoints and synthetic
device maps do not qualify public trust issuance, phone usability, provider
enrollment, kernel private binding, automated private connectivity or live
infrastructure restart. The earlier extended fixtures also passed the
real headless browser claim/Connect/responsive/keyboard checks and independent
Kopia reconstruction. Those browser checks cover the existing guided setup;
they are not actual mobile or publicly trusted private management qualification.


### Private owner access review for #23

On the tagged listener, Welcome links to `/home/access`. The page accepts
GET only. A fresh owner sign-in returns to the exact account path, ignoring
query parameters. The view requires the recorded administrator session and
a matching household owner, native client, issuer and home. It shows the
household and owner names, independent recovery guidance, protection and
sign-out. Password changes and controller settings stay on the separate
controller connection.

The synthetic lifecycle checks the sign-in destination and the account
binding separately. The test issuer uses a loopback port and the household
binding is supplied after sign-in. This leaves end-to-end guest identity
routing, ordinary device trust, unassisted return and overnight use open.
The normal build excludes these experimental management commands.

### Compatibility with integrated owner setup (#135)

A paired replacement at first activation sees the owner password form.
At access verification and recovery the fixture already has the saved
owner binding. The replacement must confirm that owner before reaching
recovery. The tests follow the redirects, reject a different origin and
check validation of an empty same-origin submission. They do not establish
that a real owner can complete a password exchange on a new device.

After setup, private Welcome points to the household address, Manage access,
protection and a read-only Photos review for homes without Photos. The
controller portal retains installation. Private protection reports Photos
availability without sending server identifiers or offering start and stop
actions to an endpoint that cannot handle them. The original connection
is still required for those actions. This remains a gap for households
that lost their only installer device.

### Private controller sign-in across a restored issuer (#23, #70)

The installer uses a native client with no secret. The research HTTPS
controller uses a confidential client. Integrated owner setup must retain
the saved client credential when building the controller link. A correct
password alone cannot establish the owner's session.

For the isolated Linux Compose fixture with the identity images and
pinned Kopia binary already available, run from the repository root:

```sh
OIKELA_TEST_IDENTITY_RESTORE=1 go test -tags oikela_management_research \
  -count=1 -timeout=6m ./internal/resident \
  -run '^Test(ManagementResearchPrivateExchange|ReplacementOwnerSignIn)$'
```

The private test registers an HTTPS callback with disposable ZITADEL.
It checks that omitting the client secret fails at token exchange before
any owner link or session is issued. The owner can retry with the chosen
password. The test retires setup, captures the database and controller link
with Kopia, stops the original issuer, restores into a new directory and
uses the restored registration to check a fresh owner sign-in.

The fixture supplies the setup session and loads the recovered link into
an isolated controller. A loopback transport stands in for the guest proxy.
This test covers the signed identity exchange and recovery of the client
credential. The full setup handler, guest certificate trust, clean-device
routing and live replacement acceptance remain separate checks.
