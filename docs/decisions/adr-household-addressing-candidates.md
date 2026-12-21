# Household addressing and trusted HTTPS — candidate strategy

**Status:** Proposed implementation strategy, not a permanent provider
selection or qualification claim. 2026-12-09. Implements the accepted
[onboarding refinement](adr-onboarding-refinement.md), R-DOMAIN-001,
R-DNS-001, R-REMOTE-001 and F-SETUP-ACCESS. The current lab private CA and
delegated DNS remain a regression/advanced profile.

## Accepted constraint · December 20, 2026

Under the [owner sign-in decision](adr-provider-hosted-owner-sign-in.md), every candidate
must demonstrate browser trust for management and household sign-in before
first credential creation. Test both destinations again after installer loss.
The choice of addressing strategy remains open.

## Separation of concerns

Keep a stable canonical household namespace separate from the home display
name, account identifiers, physical placement, and connectivity preference.
Model address authority, DNS resolution, certificate issuer/renewal and
private connectivity separately, but verify them in one readiness operation.
Use the same canonical HTTPS origins on local and approved remote devices.
The router or private network determines reachability; certificate issuance
does not authorize public ingress. Do not publish a private service merely
to obtain a certificate.

## Candidate comparison

| Approach | Local and remote access, devices | Trust, DNS, operational and recovery consequences |
|---|---|---|
| Household-owned domain + automated ACME DNS-01 | Stable dedicated home zone; local private resolver; private remote network routes and resolves the same names. Standard HTTPS works on Windows/macOS/Linux/Android/iOS when OS/browser/native app DNS and routing work. Custom domain supported. | Public DNS validation of TXT records without reachable web server. Independent registrar/DNS and public CA dependency for issuance and renewal. Minimize DNS grants and keep credentials in controller, not web app. Verify actual authoritative propagation; deploy & verify new chain before retiring previous. Domain ownership reduces provider migration risk, but renewal, registrar and domain costs remain. |
| Delegated opaque household subdomain + same ACME process | Same local/private remote/standard-client design, no household-owned domain required. Stable opaque zone name avoids putting the chosen display name in DNS/CT. | Delegating operator holds parent namespace and must provide durable assignment, account recovery, authorization, revocation and transfer/exit. CA and parent DNS outage affect new issuance/renewal. No public ingress necessary. Requires governance of operator availability, cost, privacy and migration; do not introduce mandatory Oikela-operated central service by default without owner decision. |
| Private connectivity-provided DNS and TLS (Tailscale example) | Device enrollment required; documented clients for all five intended OS families. Private HTTPS on assigned device FQDN; local-only access still relies on an enrolled private network, not ordinary LAN DNS. Named device certificates don't directly establish the current multi-origin household architecture. | Provider-issued coordination name, public CA, CT reveals certificate names. Local key custody and automated certificate retrieval possible. Evaluate per-origin identity/app callbacks, native app resolution, offline/coordination outages, enrollment and costs. Changing provider may require renaming issuer and clients; never make current provider namespace immutable. |
| Self-managed or hosted private connectivity (NetBird reference) + separate registered/delegated DNS/ACME | Existing private network reference, client-specific DNS and routes; local access by private resolver. Separate public CA validation channel; custom or delegated name. | Does not itself establish publicly trusted service certificates. DNS client behavior differs by OS including Android Private DNS; do not disable general device protections as a default. Qualify split resolution, restricted access and provider-independent recovery. Running management/relay/DNS has maintenance and possible hosted cost. |
| Locally generated private CA | LAN/private remote DNS and routing possible even disconnected. | Existing isolated lab mechanism; users must install trust on each device, and some native apps may manage trust separately. Not default. Preserve local CA renewal, chain validation and migration; never instruct bypass of warnings. |

All public certificate variants disclose certified names in certificate
transparency. Use non-identifying generated host labels where possible and
explain the distinction between public names and private service access.
Internet loss must not break local operation while valid certificates and
local DNS/identity persist; expired cert or unresolved DNS must fail closed
with actionable recovery, not a downgrade. Private remote access inherently
depends on working network paths; distinguish local service health from remote
endpoint health.

## Recommended incremental implementation

1. Start with user-owned or operator-delegated zone, ACME DNS-01 and existing
   independently managed private routing (no incoming Internet traffic).
   Implement issuance and renewal against a test ACME endpoint and a scoped DNS
   credential; separate public validation records from private A/AAAA records.
   Verify chain and exact names with the normal trust store, then atomically
   install into the existing proxy and verify real endpoint TLS. Test expiry,
   renewal outage, DNS conflict, old chain preservation and replay after restart.
2. Support stable private DNS resolution with an independently verified local
   resolver and private connectivity adapter. Keep the issuer address stable
   through migration; changed namespace requires explicit OIDC and app callback
   migration, verification, rollback and recovery. Do not rewrite a live home
   silently.
3. Evaluate optional delegated namespace provider and private connectivity
   native certificates through isolated reversible experiments. A permanent
   provider dependency, associated obligations/cost or trust change is an
   owner-level decision. Do not require purchasing domains as the sole
   nontechnical path.
4. Use the same browser and native-client endpoint matrix for local and away
   access: actual DNS resolution, publicly trusted TLS, owner sign-in, correct
   application authorization, device restart, loss of CA/DNS/connectivity
   provider and supported recovery. Health probes alone do not qualify this.

## Primary provider documentation examined

- [Let's Encrypt challenge types](https://letsencrypt.org/docs/challenge-types/):
  DNS-01 can authenticate a name for a non-public web service, and automation
  depends on DNS update support.
- [Let's Encrypt CT logs](https://letsencrypt.org/docs/ct-logs/): issuance is
  logged publicly.
- [Tailscale HTTPS](https://tailscale.com/docs/how-to/set-up-https-certificates)
  and [supported client installation](https://tailscale.com/docs/install):
  certificates cover assigned fully qualified node names and the provider
  documents public names, key custody, expiry and client setup.
- [NetBird DNS](https://docs.netbird.io/manage/dns) and
  [private Networks](https://docs.netbird.io/manage/networks): private name
  resolution and scoped routing; actual client configuration and device support
  require qualification.

No provider account, real domain, public record, certificate or network policy
was created or changed during this evaluation. Existing lab CA use is a
narrow advanced profile, not F-SETUP-ACCESS qualified.

### First isolated implementation increment

The existing delegated RFC 2136 adapter now supports exact-value ACME DNS-01
TXT challenge creation/removal for explicitly scoped non-wildcard names.
It requires authenticated authoritative readback, a vacant name before
creation, an exact-value prerequisite before removal, and refuses conflicting
owner records, wildcard or out-of-zone names, and malformed challenge values.
The loopback DNS integration test exercises both existing delegation checks
and the new ACME operations, including replay and conflict preservation.
No public DNS write, CA issuance, certificate deployment or renewal occurred.
The separate issuing/renewal operation and real scoped public validation
credentials remain necessary before exposing a trusted-HTTPS setup choice.

### ACME order and DNS journal development checkpoint

The Go ACME library now supplies the order/authorization/finalization
candidate, using a caller-supplied registered account at an explicit CA.
The candidate requests the exact core home and owner sign-in hostnames;
it rejects other authorizations, unexpected certificate identifiers,
key mismatch and untrusted chains. It does not change the live certificate.
A separate DNS publisher persists the exact pending challenge before writing,
checks recursive readback after authoritative confirmation, and can reconcile
an interrupted cleanup without replacing unrelated DNS records. Neither
component requires Oikela to host the household's domain.

Local tests exercised issuance against a fixture authority, exact hostname
and chain validation, and cleanup after an ambiguous/canceled write. This
is not yet wired into account registration, staged proxy deployment, a
scheduled renewal operation, or the setup UI. Public issuance qualification
requires a publicly delegated test name and narrowly scoped credentials;
the existing private lab namespace cannot supply that proof.

### Development-only certificate qualification

Use a local ACME test authority, a delegated synthetic DNS zone, and a
separate private resolver view in the development environment. The authority
sees DNS-01 TXT records. Lab clients resolve only the household service
addresses through the private view. Install the test root in disposable
client profiles and require ordinary TLS and hostname validation. Reuse the
same service names for login and household access. Exercise issuance,
renewal, failed validation, stale DNS cleanup, and restoration of the
previous certificate after a failed deployment.

The current Go fixture can exercise chain and name acceptance immediately.
A local ACME protocol server would additionally exercise account, order and
DNS exchanges over the wire. A configurable lab-only certificate lifetime
would allow renewal tests in one run. Public trust-store acceptance and
external DNS propagation require a separate qualification environment.

The loopback ACME protocol fixture now runs the actual Go ACME client
through directory discovery, order creation, both DNS-01 authorizations,
CSR finalization and chain download. The fixture signs the CSR with a
test root and checks that each challenge was published before accepting it.
The issuer removes both validation records before the test finishes.
The fixture uses an in-memory DNS record store. Actual DNS propagation and
proxy deployment remain separate qualification steps.
