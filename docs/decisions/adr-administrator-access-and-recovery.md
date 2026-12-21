# Administrator SSO and independent recovery

**Status:** Accepted by the product owner in the M3 decision walkthrough, 2026-12-04.
**Scope:** Administrator access and recovery portion of Q3, and the
independent-access requirement of Q8.

Oikela supports individual administrator identities with privileges separate
from ordinary household access. Always offer a local break-glass administrator
account option. An administrator must be able to link an SSO identity to that
Oikela account for routine administration and retain a separate local
credential for independent recovery. Both sign-in methods resolve to the same
Oikela account and its assigned privileges. Record the sign-in method in audit
evidence so recovery use can be distinguished from routine access.

The local login must work during an identity provider outage. An authorized
successor must be able to recover access without the original administrator's
personal password. Account linking, credential enrollment and storage, sessions,
revocation and the succession procedure require design and qualification.
Linking must verify control of both identities and avoid automatic association
based on matching email addresses.

The [owner sign-in decision](adr-provider-hosted-owner-sign-in.md) applies from the
first SSO credential. Keep the separate local recovery credential usable
when the household provider is unavailable.

For M3, demonstrate linked SSO access in normal operation, local recovery
access with the identity provider unavailable, denial for a household-only
account, and attribution of both sign-in methods. Verify that recovery access
still works after controller restart. The prototype's ephemeral password is
development evidence only.

**Traceability:** F-ADMIN, F-PEOPLE, N-SEC, R-SUCCESSION-001.
