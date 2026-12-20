# Household access and recovery evidence

This engineering review maps [N-SEC, N-ISOLATE and R-SECRETS-001](requirements.md)
to synthetic checks on the Linux reference profile. It adds no trust grants.
Read it with the [architecture](architecture.md#responsibility-and-trust-boundaries),
[application visibility decision](decisions/adr-integration-trust.md) and
[current authorization decision](decisions/adr-recovery-authority.md).
Keep incident details and raw operational evidence in the
[private reporting process](../SECURITY.md).

## What a passing test establishes

| Boundary and potential loss | Control and source check | What still needs evidence |
|---|---|---|
| Installer or distribution service supplies an unintended build | [TestIntegrityAndRedirectDenial and TestExtractionBoundaries](../internal/setup/setup_test.go) reject unsafe retrieval and extraction. | Independent publisher trust and recovery on a clean workstation after loss of the original installer. |
| Provider grants authority over unrelated infrastructure | [TestNativeEnrollmentUsesSeparateScopedIdentities](../internal/proxmox/enrollment_test.go) rejects excess permissions and checks that the journal excludes credentials. | Confirm effective grants and revocation from independent provider access. A provider operator can still control hosted machines. |
| Controller or guest connection reaches the wrong target | [TestManagedTransportPinsBothPeersAndMatchesReceipt](../internal/proxmox/managed_listener_linux_test.go) rejects unexpected peers and a mismatched operation. [TestNativeVMChecksStoppedConfigurationBeforeStart](../internal/proxmox/enrollment_test.go) checks the start sequence including loss of a response. | A trusted connection cannot establish guest integrity. Reconcile actual guest identity and isolation before resuming an interrupted operation. |
| Administrator loses an enrolled device or the issuer becomes unavailable | [TestBrowserOIDCAndIndependentRecoveryOverLoopback](../internal/resident/oidc_test.go) checks account changes, session denial and independent local recovery. | An offline issuer provides no proof of issuer integrity. Revoking controller sessions alone leaves upstream device and application credentials to verify. |
| A removed member regains access during restore | [TestRestoredMemberAccess](../internal/resident/ownership_linux_test.go) checks modeled member denial alongside owner reads. | This PostgreSQL fixture uses modeled permissions. Live application sessions and independent sharing links have separate behavior. Current grant history must be established independently. |
| A managed key update affects another operator | [TestControllerOwnerKeyUpdateKeepsEnrollmentAndUnmanagedKeys](../internal/resident/operator_access_test.go) checks preservation of other keys and refuses malformed input. | A file update alone cannot prove the old key is refused on every target or terminate existing connections. |
| Import worker changes source media or gains excess access | The [M5 gate](roadmap.md#minimum-ownership-before-household-scale-import-owner-approved-2026-12-12) requires matching qualified images. | No worker isolation credit here. Require source preservation, denied unrelated reads and writes, restricted destination access and withdrawal of temporary grants on cancellation. |
| DNS changes extend beyond reviewed names or a certificate misidentifies the home | [TestScopedACMEChallengeUsesAuthenticatedPrerequisites](../internal/dnsprovider/dynamic_test.go) checks scope and unrelated records. [TestACMECandidateRequiresReviewedNamesAndTrustedChain](../internal/household/acme_test.go) rejects unexpected names and trust chains. | Re-establish domain control and client trust independently after authority loss. A valid certificate alone cannot prove the underlying service is healthy. |
| Overlay reports access from an unintended device | [TestPrivateRelayRequiresFreshEnrolledOwnerAndIngress](../internal/resident/home_remote_test.go) rejects stale observations, other peers and missing traffic. | Proof parsing cannot demonstrate packet isolation or device revocation on the live path. |
| Backup contents or permissions are stale or unsuitable for recovery | [TestReplacementRejectsUnsafeArchiveEntries](../internal/resident/replacement_linux_test.go) checks extraction. [TestWelcomeRequiresVerifiedBackupReceipt](../internal/resident/home_backup_test.go) requires evidence of protection. | A receipt alone cannot guarantee current access, repository availability, independent key custody or restored application behavior. |

## Independent recovery rehearsal

Run `bash tests/cloud-development.sh verify` with the
[development prerequisites](cloud-development.md). Check individual skips.
For the optional member fixture use the
[ownership protocol](household-ownership-qualification.md).
For the administrator path run
`go test -v -count=1 ./internal/resident -run '^TestBrowserOIDCAndIndependentRecoveryOverLoopback$'`.

The loopback test keeps a signed-in administrator client, shuts down the
fixture issuer and starts a separate client with an empty cookie jar. Local
recovery rotates the recovery password. Both sessions must lose access before
restart. A reopened controller with the same trusted state must reject the
old session and password, accept the new password from a fresh client and
allow authenticated management. Neither password belongs in the access log.

This assumes an intact controller and independent recovery secret. Restarting
a trusted controller cannot qualify recovery from a compromised one. For
independent review, distinguish the following cases before any live drill.

* **Device or operator key lost.** Require a separate authorized device or
  console. Confirm the old grant is withdrawn, new access works and unrelated
  operators retain their access. Check existing sessions separately.
* **Issuer untrusted.** Require independently established local authority.
  Keep affected access restricted until the issuer, account mapping and
  current grants have been re-established. Check pending callbacks, fresh
  sign-ins and active application sessions separately.
* **Controller untrusted.** Require independently verified installation
  media, provider access and recovery material. On an isolated replacement,
  establish current authority before enabling restored access. Verify denial
  of old grants, an authorized original export and a new recoverable backup.
  Stop if current authority or backup provenance cannot be established.

These are review criteria. Any new trust policy, live resource change or
cutover remains subject to separate approval and the applicable qualification
gates.
