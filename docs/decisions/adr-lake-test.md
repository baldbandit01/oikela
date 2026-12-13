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
- Public management is a separate **advanced research/deployment** topic,
  excluded from ordinary onboarding. This later explicit clarification
  supersedes the earlier suggestion of a normal public/private selection.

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

The tagged research build exercises private-bind policy, initial HTTPS claim,
server-authorized continuation at resident checkpoints, confidential-client
OIDC migration, narrow management, denial, interruption and rescue. Its
temporary pairing grant requires the authenticated service account's
protected server filesystem and explicit confirmation. It does not reset
owner credentials or grant membership a new role. That exact pairing/account
mapping is a **proposed trust mechanism**, requiring review before adoption.

Synthetic resident checkpoints are not native provider enrollment. The
pre-controller loss cases, automatic publicly trusted bootstrap issuance,
guided private connectivity provider and actual mobile usability remain open.
The current full installer must not be advertised as Lake Test compliant.

## Remaining consequential decisions

| Contract | Recommendation and required evidence |
|---|---|
| Durable pre-controller authority | Compare recoverable provider operation metadata with a minimal server coordinator. Prove write-ahead intent, ownership readback, concurrent-client serialization and reconstruction without any original client files. No mandatory hosted coordinator without a separate decision. |
| Server-to-browser ownership proof | Verify which existing server/provider authority may pair a replacement browser to the same Oikela account. Define expiry, revocation, attribution, compromise and succession. The service-account prototype is evidence, not a universal trust mapping. |
| Bootstrap namespace/certificate custody | Recommend an opaque stable assigned namespace and replaceable DNS-01 issuance, plus a connected user-domain option. Decide operator obligations, privacy/CT, costs, recovery and exit. Prove issuance/renewal without public management ingress. |
| Guided private connectivity | Select a replaceable enrollment/recovery contract after phone, hosted-server, lost-device and coordination-outage evidence. No manual routing, implicit public fallback or workstation relay. Approval is distinct from verified reachability. |

These decisions concern how to meet the requirement, not whether it applies.
Continue independent work while keeping the full loss matrix and intended
nontechnical mobile-owner walkthrough as release gates.
