# Set up and use your home

Start here when [Setup](prerelease.md) shows a browser address and a code.
Use sample files while you try Oikela. You can finish without adding any apps.

Keep the computer you started with and leave Setup open. If you close it,
your home can keep running while you lose the connection you need to
manage it. [Reconnect from the original computer](troubleshooting.md#claim-or-setup-was-interrupted)
before starting over.

## Finish household setup

1. **Claim.** Use the browser address and code printed by the installer through the trusted local connection. Save the offered temporary recovery material privately. If interrupted, [resume the existing controller](troubleshooting.md#claim-or-setup-was-interrupted).
2. **Connect.** Review the provider, storage, and network discovered for this home. Confirm only a plan you recognize and have authority to use. [Review the network and address choices](networking.md#choose-a-network).
3. **Make It Yours.** Set the home name, access mode, and address. Choose a backup destination that will still be reachable after the failure you want to recover from. [Plan protection and recovery](protection-and-recovery.md#choose-and-verify-protection).
4. **Prepare.** Use the permanent owner account for the sign-in and access checks. Verify the independent recovery sign-in, then wait for the first backup and restore check. Keep the recovery material somewhere you can reach while the home is down.
5. **Welcome.** Open the household and verify that the permanent owner can sign in. At this point a core home can be ready without any optional application installed.

If you see a **one-time activation password**, use it only for your first
sign-in. Your owner password is for everyday use. Save the separate recovery
password somewhere you can reach if household sign-in stops working. Keep
the temporary setup password until Oikela finishes checking the first backup.

On advanced domain forms, **Show** reveals only the key beside it. Choose
**Hide** or close the connection details to mask it again. These keys come
from your domain provider and are separate from your household passwords.

## Manage sign-in and operator access

Use the household portal for daily use. Select **Manage Home** to return to
household management. The controller's **Account** area manages controller
access and recovery. An independently verified recovery sign-in is useful
when the ordinary household identity service is unavailable.

Use **Manage Home** and **Set up Photos** on the computer you started
with. Copying the address to your phone won’t open the same connection.
Keep your recovery instructions and a separate way to reach your server.
If you can’t get back in, [follow the recovery steps](troubleshooting.md#claim-or-setup-was-interrupted).

- To change the controller recovery password, choose **Manage access → Change recovery password** or open **Account** in controller administration. Enter your current recovery password and save the replacement privately. This signs out all controller sessions. To return to Manage access, use your everyday owner password. It stays the same. **Sign out** ends the current browser session.
- Use **Account → Manage SSH access** to replace the controller owner's managed public key or set operator defaults for future workloads. Keep the corresponding private key on your workstation. Existing workload accounts and unrelated authorized keys are preserved.
- Use **Account → Controller updates** only with a configured and verified release channel. Read the notes and confirm the release there. See [distribution transition](releases.md#distribution-transition) before relying on in-app updates.

Individual administrator lifecycle, successor access, and full household
invitations and device management still have open qualification or design
work. See the [administrator access decision](decisions/adr-administrator-access-and-recovery.md)
and [current status](status.md).

## Applications and integrations

### Add Photos

From a core home, choose **Set up Photos** in the household portal or open
**Photos** from **Welcome**. Sign in as the household owner, then choose
**Authorize Photos installation**. If setup stops and offers **Resume Photos
setup**, continue the recorded operation. If the page expires or your home
changes, choose **Review Photos again**. This checks progress without starting
another installation or backup. Sign in again if asked.

When asked, open Photos in a new tab and use your household sign-in. Return
to Oikela and select **Verify and protect Photos**. When it is ready, use
**Open Photos**. On a disposable test home, a synthetic photo is enough to
check upload and later verify a restore.

The [Photos qualification](controller-enrollment-lab.md#optional-photos-after-core-onboarding)
covered sign-in, a synthetic upload, and independent backup retrieval. Native
phone upload and clean application replacement remain open. If Photos setup
fails, continue using the core home and review the app error before retrying.

### Evaluate other integrations

Oikela integrates independently maintained applications. Immich is the
Photos reference provider. Photo Import via Immich-Bridge is separate
integration work, with large-library cases still open. Check [current
status](status.md) before planning a migration. Keep the source library
until the intended data and metadata can be verified at the destination.

The [reference architecture](architecture.md#household-rollout) records
other candidates for future work. The historical Forgejo reference is optional. Installation, backup and restoration require no Git service.
