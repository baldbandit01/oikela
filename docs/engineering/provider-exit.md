# Can a household recover after losing its address?

Research for #60, #27, #35 and #59. No provider or migration policy has
been selected. Assume the household has its controller, independently
saved recovery material and a reachable local management connection.
The old provider can no longer renew or transfer the name.
This starts with a completed home; it does not qualify first activation.
The accepted Option C decision requires a trusted household sign-in origin
from first activation and limits the permanent owner password to the
household-hosted identity provider.

**Local recovery still works under those assumptions.** In a synthetic
completed home with no usable identity certificate, normal sign-in failed.
After a restart the controller accepted the independent recovery password
at `/auth/local` and returned the prior recovery receipt. The receipt
identifies a backup. Restoring it also requires the archive and credentials.
The fixture supplies the local route and recovery material. It does not
show how a household reaches that route after losing its provider.

**The home still needs a working address.** Welcome builds the app links
from the recorded domain. A certificate warning does not establish that
the old name remains safe. If control has been lost, avoid those links.
A valid new assignment cannot overwrite the old one through enrollment.
Matching the owner's subject identifier under another issuer does not
preserve owner authority.

| Question | Delegated random name and ACME DNS-01 | Connectivity provider name and TLS |
|---|---|---|
| What can keep working locally? | Private DNS, routing and an unexpired certificate can work while the issuer is down if the name is still controlled. | Depends on the enrolled device, local routes, cached policy, resolver and remaining certificate lifetime. Test each dependency offline. |
| What must phones support? | A trusted chain and private resolution in browsers and native apps. Away access also needs a private route. | A supported client, device enrollment and private resolution. Check whether the provider covers all app and sign-in names. |
| Who could help retain the original name? | The parent zone operator can redelegate if its policy permits. DNS-01 alone cannot transfer ownership. | The connectivity provider controls the assigned suffix and transfers. Losing the account may also remove the route to recovery. |
| What if that operator is gone? | Obtain a different delegation and verify control, DNS and certificates independently. | Establish an independent local route first, then enroll a replacement network or use a separate delegation. |
| What might be exposed or cost money? | Public certificate logs can reveal the stable random label and service names. Delegation, DNS and renewal operations need funding. | Publicly logged certificates can expose device and network labels. Check plan limits, device fees and account recovery obligations. |

## Recommended next test

Compare an opaque delegation and connectivity-provider naming with private
connectivity kept separate. A surviving delegation could let the household
change transport while keeping the same issuer; that advantage disappears
when the name itself is lost. Neither option currently proves recovery after
permanent name loss. #60 retains the owner decision on namespace authority
and provider obligations. Require these checks before proposing migration
as a supported feature.

1. Reach the controller from an unprepared device without the former
   provider, manually installing trust, editing DNS or opening a tunnel.
   The local fixture starts after this step.
2. Prove control of the new name, private resolution and trusted HTTPS on
   the actual household, sign-in and Photos endpoints. Keep the old name
   out of redirects, recovery links and credential submission.
3. Using independent recovery authority, review the old and new issuer
   bindings, callback addresses, app registrations and stable account IDs.
   Verify the same people, ownership, photos and grants. Recheck removed
   members and prior sessions. Never infer continuity from a matching
   email, display name or subject alone.
4. Interrupt and resume the migration. Preserve a local way back if the
   new provider fails. Do not fall back to a name the household lost.
   Verify a fresh recovery point and repeat on replacement hardware.

## Reproduce the bounded evidence

Run `go test ./internal/resident -run 'ProviderExit|AssignedAddress|LocalACMEProductLifecycle'`.
The local authority fixture exercises issuance, renewal failure, expiry
and restart using a test root. The outage test supplies a certificate
warning and missing certificate, with a preexisting private controller
route. It does not run a provider transfer, public certificate issuance,
native app login or a clean-device trial.

See the [candidate comparison and source links](../decisions/adr-household-addressing-candidates.md)
and [identity decision](../decisions/adr-identity-independence.md).
