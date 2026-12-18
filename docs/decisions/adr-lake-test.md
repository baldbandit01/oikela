# The Lake Test — installation workstation independence

**Status:** Binding owner product decision, 2026-12-12. Implementation and
qualification remain open. Applies to every current and future provider.
**Authority:** Direct owner decision “Owner Decision — Installation Workstation
Independence,” following the owner's private HTTPS management clarifications.

> A consumer should be able to throw the computer they used to install Oikela
> into a lake and still administer their household from their phone, even
> during enrollment, provided they retain authorized access to the server.

The installation computer is disposable throughout the lifecycle, including
before the resident controller exists. No actual computers are to be damaged.
Traceability: R-WORKSTATION-001, F-SETUP-LAKE, F-BOOT, F-ENROLL, F-ADMIN,
F-SETUP-STATE/CORE/ACCESS, R-CONFIGREC-001, N-SEC, N-REPRO and N-ISOLATE.

Companion evidence: the [Six-Month Test](adr-six-month-test.md) measures
ongoing effort when nobody is watching. [Household independence](adr-household-independence.md)
addresses loss of an operator or host. Each exercise answers a different question.

## Accepted outcome and access boundary

- Permanent workstation loss must allow secure continuation on another
  authorized device. Preserve server/provider operation identity, approval,
  intent and resource ownership; reconcile ambiguous writes before retry.
  No duplicate resources, orphaned work or unrecoverable enrollment.
- No essential credential, configuration, receipt or recovery material may
  exist exclusively on that workstation. Verified owners must have a guided
  way to establish/recover browser administration through their server.
- Default management uses a separate private HTTPS endpoint with narrow
  ongoing management routes on a reviewed private address. Explain choices
  as **At home** and **At home and away**, without manual tunnels, route
  configuration or network-topology knowledge.
- Away access requires explicit owner-authorized private device connectivity.
  A server hosted elsewhere does not imply public administration. Preserve
  canonical service identities and issuer across local/authorized remote use.
- Physical infrastructure-console and separate-workstation installations are
  both primary scenarios. A console displays a secure browser link and a
  verified one-time phone handoff; it need not run a browser. Rediscovery and
  reauthorization cannot depend on the first console session being retained.
- Trusted HTTPS, ownership verification and separate administrator authority
  remain mandatory. Connectivity, URL knowledge, household membership,
  matching email or an old installer profile do not grant administration.
- Preserve independent loopback/console technical rescue during household
  DNS, TLS, identity or connectivity failure. Ordinary owner flows do not
  expose loopback addresses or manual SSH-forwarding instructions.

## Choosing access at two different times

Owner clarification, 2026-12-13. This replaces the blanket exclusion of a
public option during onboarding. Oikela continuously records its own progress
under household control, independently of the installing device. A household
must be able to continue without an Oikela-operated service.

1. **How will you open setup?** Keep private setup available. Offer an
   explicit command-line choice to reach the installer over the internet,
   including for a server in a data center. Never infer permission from
   location, an address, or failed private access.
2. **How will your household get home?** Offer home network only, private
   access from approved devices away from home, and web access from anywhere
   with sign-in. The last is the preferred experience for many households.
   Let the owner choose independently of setup. Neither choice grants
   administrator rights or automatically publishes Manage Home.

For today's walkthrough use a domain the household controls for the public
route. Private use still needs a path without buying a domain. Explore an
automatic address through a replaceable provider. Before choosing one, show
who renews it, what happens if that provider disappears, and how a family
moves without losing sign-in. Assume no Oikela hosting, domain registration
or traffic forwarding.

**Offline rehearsal** — run `python3 tests/lab/access_walkthrough.py`.
Try internet setup followed by home-only use, then try the reverse. The
exercise proposes a temporary setup page that closes on expiry or completion.
It simulates owner verification and a lost computer with a disposable record
standing in for the server. It opens no connections. Real public setup needs
separate review of ownership proof, expiry, shutdown and recovery on restart
before deployment. The rehearsal does not qualify these protections.

The accepted private-management direction and Lake Test need no reapproval.
They do not select a namespace/CA/connectivity operator, a pre-controller
journal placement or a server ownership-verification ceremony. They authorize
no live infrastructure, public exposure or release.

## Reconciliation and current gap

The [specification](../product-specification.md#appendix-g--the-lake-test),
[requirements](../requirements.md), [qualification matrix](../controller-enrollment-lab.md#the-lake-test)
and [issue #88](https://github.com/baldbandit01/oikela/issues/88) govern the
requirement. Backlog links #15, #23, #24, #13, #40, #59 and #63 preserve the
existing delivery, credential, decision and native/mobile qualification work.

The current installer does **not** meet the complete requirement.
`cmd/oikela/enroll_fresh.go:prepareFreshController` generates `controller-key`
and writes `enrollment.json` in the initiating computer's configuration
directory. `connectFreshController` requires that directory to reconstruct
the approved plan, host trust and connection options. A resident store cannot
supply records it never received. A post-onboarding listener alone is
insufficient.

Older instructions to retain a workstation enrollment directory, key or
tunnel describe the legacy candidate/technical profile; they cannot establish
consumer compliance. The earlier “no Oikela software required on the
infrastructure host” implementation profile cannot justify workstation-only
authority. Compare durable provider metadata/discovery and a minimal
server-side enrollment coordinator before selecting a realization. Preserve
fresh images, scoped credentials, resource ownership and target-side rollback.

## Candidate protocol and limits

1. Authenticate through independently recoverable server/provider authority.
   Persist discoverable reviewed intent **before** any guest/credential
   mutation; serialize operations and retain task/resource identities.
2. Establish private resolution, a stable HTTPS name and browser trust before
   accepting browser administration secrets. A private IP supplies a bind
   address; it does not itself yield an ordinarily trusted browser certificate.
   Never substitute HTTP or certificate-warning bypasses.
3. Display the secure URL and a short-lived ownership handoff at the server or
   installer. Discovery is not authorization. Reissue lost authorization only
   through verified server control and invalidate the old grant.
4. Resume server-owned checkpoints from any authorized browser. Reconcile
   accepted/unacknowledged provider writes and partial credential/account
   creation; never create again merely because the client disappeared.
5. For legacy loopback OIDC, register and verify a separate exact-HTTPS
   confidential client using fresh owner authority. Keep the same local
   administrator's verified issuer/subject and preserve native callbacks and
   independent recovery. Do not relink by email.
6. Restrict ongoing management to approved household routes. Prove fresh-phone
   operation after deleting all original-client state, then after server
   restart and during backup. Preserve the separate technical rescue plane.

The [tagged experiment](https://github.com/baldbandit01/oikela/pull/89) exercises private-bind policy, initial HTTPS claim,
server-authorized continuation at resident checkpoints, confidential-client
OIDC migration, narrow management, denial, interruption and rescue. Its
temporary pairing grant requires the authenticated service account's
protected server filesystem, explicit confirmation and independent owner
proof at redemption. A helper who only holds the code cannot sign in.
The prototype does not reset
owner credentials or grant membership a new role. That exact pairing/account
mapping is a **proposed trust mechanism**, requiring review before adoption.

Synthetic resident checkpoints are not native provider enrollment. The
pre-controller loss cases, automatic publicly trusted bootstrap issuance,
guided private connectivity provider and actual mobile usability remain open.
The current full installer must not be advertised as Lake Test compliant.

## Proposed handoff for #59, pending owner decision

| Moment | Surviving authority and limit | What expires |
|---|---|---|
| Before controller | A verified infrastructure principal may continue the exact approved operation. No household administration. Compare [coordinator and provider metadata](../lake-coordinator-lab.md). | Stop when ownership is ambiguous. Retire creation grants after verified handoff. Provider revocation remains unproved. |
| Claim pending | The server issues a 15-minute code. The owner enters it with an independent random setup secret already held off the workstation. Only its digest is preconfigured in the experiment. | Reissue replaces the code. Successful claim disables further claims even if its response disappears. |
| Owner activation interrupted | A new pairing code and the current recovery password reopen saved setup. The existing local recovery path also requires that password. Preserve the recorded issuer and subject. | A pairing attempt consumes the code even on wrong password. Verified first backup and permanent recovery retire setup access. |
| Established home | Use the linked owner sign-in, or a fresh server code plus permanent recovery password for limited recovery. Keep technical rescue independent. | Old setup sessions, codes and passwords cannot administer the completed home. No helper, email or membership promotion. |

The server-code-only variant would let a helper return after handoff. A
device-only credential could vanish with the first browser. Prefer an
independent owner factor before accepting claim. The test prepositions a
random 32-byte secret and its SHA-256 digest (`InitialOwnerDigest`), then
clears that config field after claim. It does not implement factor delivery,
succession or protection from a malicious host that can rewrite the service.
Owner proof provisioning, loss of all factors and recovery delegation need
#59/#62. State custody, credential rotation and rollback need #63. An older
snapshot cannot prove later revocations. Keep uncertain access restricted
pending verified history in the proposed #70 safety drill.

## Permanent address loss for #60

Prefer replaceable naming, certificate and connectivity adapters. Compare
[address candidates](adr-household-addressing-candidates.md) and the
[Linux device experiments](../private-access-comparison.md). Neither
qualifies a phone. Do not require an Oikela relay or a domain purchase.

| Profile | Temporary outage | Provider disappears permanently |
|---|---|---|
| Opaque delegated name, private DNS and DNS-01 | Local resolution and valid cached credentials can work until expiry. Parent DNS and CA availability govern renewal. Operator bears allocation, abuse and renewal costs. | Retaining a delegated name requires parent cooperation. Without it, use independent console recovery and a new trusted zone. An independently owned domain can move DNS if registration survives. |
| Connectivity-provider name and TLS | Phone enrollment and provider routing may be needed even at home. Coordination loss may prevent adding devices. Client, relay and plan costs depend on operator. | Losing the account can remove both name and route. Rebuild private reachability independently before issuing a new name. Reusing the old name requires the departed provider. |

The independent [Connect experiment](https://github.com/baldbandit01/oikela-connect/pull/4)
showed a direct path through two synthetic NATs, but the signed-in peer
still lacked household ownership. The [restart study](https://github.com/baldbandit01/oikela-connect/pull/6)
isolated a translation delay without settling phone recovery. Keep first
remote enrollment [open](https://github.com/baldbandit01/oikela-connect/issues/5).
Require independent person and device approval, fresh reachability checks
and an explicit unavailable state when direct connectivity fails. Neither
a dedicated public service nor a relay is selected.

Both public certificate profiles disclose labels in CT. Keep keys on the
server and restrict validation credentials. Verify renewal before switching.
On permanent loss, start from console recovery without the old DNS or issuer.
Verify a replacement private route, new chain and address independently.
Freeze external sign-in until owners can verify a mapping of every old
issuer/subject to its existing local person, app account and permissions.
Re-register callbacks, rotate grants, invalidate old sessions and verify
member denial before resuming. Never map by email. The current username
and issuer derive from the domain. The test rejects a valid new certificate
for a different namespace, preserves the link and demonstrates rescue.
There is no verified identity migration yet. Neither profile can promise
exit without the departed provider today.

## Remaining consequential decisions

| Contract | Recommendation and required evidence |
|---|---|
| Durable pre-controller authority | Compare recoverable provider operation metadata with a minimal server coordinator. Prove write-ahead intent, ownership readback, concurrent-client serialization and reconstruction without any original client files. No mandatory hosted coordinator without a separate decision. |
| Server-to-browser ownership proof | Verify which existing server/provider authority may pair a replacement browser to the same Oikela account. Define expiry, revocation, attribution, compromise and succession. The service-account prototype is evidence, not a universal trust mapping. |
| Bootstrap namespace/certificate custody | Start public walkthroughs with a household-controlled domain. Compare replaceable DNS-01 issuance and an optional assigned namespace. Decide operator obligations, privacy/CT, costs, recovery and exit. Prove issuance/renewal without public management ingress. |
| Guided private connectivity | Select a replaceable enrollment/recovery contract after phone, hosted-server, lost-device and coordination-outage evidence. No manual routing, implicit public fallback or workstation relay. Approval is distinct from verified reachability. |

These decisions concern how to meet the requirement, not whether it applies.
Continue independent work while keeping the full loss matrix and intended
nontechnical mobile-owner walkthrough as release gates.
