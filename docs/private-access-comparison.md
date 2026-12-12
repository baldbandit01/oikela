# Private access lab comparison

Both overlays ran on a disposable, isolated Docker network with synthetic
household identities. A fresh member used browser authentication, reached
a synthetic HTTP service on the home overlay, and then lost access after
the owner removed that specific device. The home service remained
reachable locally. A fresh replacement device signed in and reached the
same service with direct paths disabled. The original device stayed denied.

| Check | NetBird | Tailscale client with Headscale |
| --- | --- | --- |
| Versions and identity | NetBird server and client 0.84.0. The server used its embedded Dex identity provider. | Tailscale 1.106.4, Headscale 0.29.8, and independently reachable Dex 2.44.0. |
| First household device | The owner issued a one-use member invitation. The member accepted it, then completed the client's browser device-code sign-in. The home peer used a separate one-use setup key. | The fresh client opened a browser registration link. The member authenticated with Dex and confirmed the node registration in Headscale. The home peer used a separate one-use preauthorization key. |
| Reachability and revocation | The enrolled device reached an HTTP service bound only to the home overlay address. The owner's peer deletion removed that device and a new request from the running client failed. | The enrolled device reached the same HTTP payload over a private TCP forward to the home service. Headscale node deletion removed the device and a new request from the running client failed. |
| Replacing a lost device | The same member enrolled another device. Client diagnostics reported a relayed connection and the new device reached the service. | The same member authenticated and registered another device. It reached the service using the embedded DERP relay. |
| Local operation | The home served the test payload locally after device removal. | The home served the test payload locally after device removal. |

Enrollment used the Linux clients to initiate browser sign-in. The test
did not exercise mobile or desktop graphical client installation, native
Photos apps, hosted provider dashboards, or a real cellular network.
The Tailscale results cover its client with Headscale. They do not qualify
Tailscale Cloud's invitations, approvals or revocation interface. The forced
relay tests demonstrate operation without a direct peer path. The separate
[carrier NAT rehearsal](controller-enrollment-lab.md#private-owner-sign-in-through-an-enrolled-relay) exercised the current
Oikela relay through an actual simulated NAT topology. The device tests
checked new requests after removal. They did not measure existing transfer
termination or compare vendor latency.

## Product implications for review

- **Household setup.** Both clients enrolled a device using a person’s
  identity without entering WireGuard configuration. NetBird’s tested
  self-hosted stack included owner-managed user invitations. The Headscale
  stack needed a separate identity service and a registration confirmation.
  [NetBird local users](https://docs.netbird.io/selfhosted/identity-providers/local)
- **Lost-device recovery.** Both operators removed one device while letting
  the same member register a replacement. If a lost device also retains
  usable sign-in credentials, removing that peer alone is insufficient.
  Device approval, identity session revocation, and the product's local
  recovery path all need review. NetBird documents peer approval for Cloud
  Business and commercially licensed self-hosted deployments. Tailscale
  documents approval on all hosted plans.
  [NetBird approval](https://docs.netbird.io/manage/peers/approve-peers)
  [Tailscale approval](https://tailscale.com/docs/features/access-control/device-management/device-approval)
- **Entirely private homes.** The first device reached the enrollment identity
  service before it had private connectivity. Connecting to the household's
  private identity service can follow enrollment. Making that private service
  the sole prerequisite for enrollment would create a circular dependency.
  Keep the provider's enrollment and relay endpoints reachable independently
  of the household, while the household portal and identity stay private.
- **Where Oikela adds value.** Keep household HTTPS termination and household
  application authorization in Oikela. A provider integration would need
  to guide invitations, limit the overlay to household HTTPS, explain
  device removal, and verify local access after provider failure. A vendor
  client can serve as the device app for that evaluation. Building an Oikela
  companion or operating a VPN control plane would be a separate decision.
  [NetBird resource policy](https://docs.netbird.io/manage/networks/how-routing-peers-work)
  [Tailscale access policy](https://tailscale.com/docs/manage)

Continue evaluating NetBird first for a household-selected service. Its
self-hosted identity and invitation path worked in the lab. Compare it with
Tailscale Cloud on the actual household onboarding experience, especially
per-device approval, phone onboarding, and recovery after losing a device.
If the home operator self-hosts the overlay, include control plane and relay
uptime, backup, security updates, internet reachability, and emergency
access in the ownership decision. Both the current native relay and the
existing Traefik household endpoint remain available during evaluation.

## Phone onboarding and lost-phone recovery

This comparison uses documented phone and hosted console workflows. The
Linux client and self-hosted control tests above do not substitute for
tests in the phone apps or hosted consoles.

| Household action | NetBird | Tailscale Cloud |
| --- | --- | --- |
| Enroll the first phone | Install the Android or iOS app and sign in with the invited identity. A self-hosted deployment also needs its management endpoint configured. Account approval and peer approval are separate controls. [Mobile apps](https://docs.netbird.io/get-started/install/mobile) · [Account approval](https://docs.netbird.io/help/troubleshooting-account-access) | Install the app, accept the OS VPN prompt, and sign in with the household member's invited identity. Android also supports a QR flow using another trusted device. [iOS](https://tailscale.com/docs/install/ios) · [Android](https://tailscale.com/docs/install/android) · [Invitations](https://tailscale.com/docs/features/sharing/how-to/invite-any-user) |
| Approve a particular phone | The peer appears for approval without network access. An administrator approves it in Peers. This gate requires Cloud Business or a commercial Enterprise license for self-hosting. The Cloud Free plan includes access policies and SSO, while per-device approval is listed in Business. [Peer approval](https://docs.netbird.io/manage/peers/approve-peers) · [Plans](https://docs.netbird.io/manage/settings/plans-and-billing) | Enable device approval before enrollment. The phone waits while the administrator approves its entry in Machines. Device approval is documented for every plan, including Personal. [Device approval](https://tailscale.com/docs/features/access-control/device-management/device-approval) |
| Replace a lost phone | Remove the exact hardware peer as an administrator. Enroll the replacement with the same member identity and approve it if the plan has peer approval. If the phone also holds a usable identity session, revoke that session through the identity provider and block the user while recovering the account if necessary. [Peer removal](https://docs.netbird.io/api/resources/peers) · [Session expiration](https://docs.netbird.io/manage/settings/enforce-periodic-user-authentication) | Remove the phone from Machines. With device approval enabled, any fresh enrollment must be approved by an administrator. Removing a device and suspending its member identity remain separate actions. [Remove a device](https://tailscale.com/docs/features/access-control/device-management/how-to/remove) · [Suspend a user](https://tailscale.com/docs/features/sharing/how-to/remove-team-members) |

The plan distinction changes the order for a household pilot. If owner
approval for **each device** is a requirement and hosted coordination is
acceptable, Tailscale Cloud Personal is the first candidate to try. If
operating the control plane independently is more important, continue
evaluating NetBird and include the approval license in that decision.

A hands-on phone trial needs a disposable hosted tenant for each service,
a test owner identity whose recovery works without the test phone, and a
phone or mobile simulator with the vendor app. Use the same household
HTTPS target for both. Confirm the first and replacement phones cannot
reach it before approval. Then remove the original phone while it is
connected and check both an existing session and a new request. Try
enrolling the original phone again with an existing identity session and
verify it is held for approval. Repeat the recovery with the lost phone
assumed to be the owner's MFA device. The owner should still be able to
reach local Oikela recovery, and a separately authorized administrator
should be able to operate the overlay.

The test environment had no registered phone or mobile simulator and no
disposable hosted identities provisioned for either vendor. The hosted
comparison above therefore remains a documentation review. Tailscale
Cloud's public signup offers supported identity providers and an OIDC
option. It does not offer an anonymous hosted test tenant.
[Hosted signup](https://login.tailscale.com/start)
