# Operate a household

This guide describes the development candidate after [controller
enrollment](install-controller.md). Check [implementation status](status.md)
for the profiles exercised and their limits. To explore the interface without
a real household, [run the local preview](operator-preview.md).

The binding [Lake Test](decisions/adr-lake-test.md) requires setup and ordinary
phone administration without the original installation computer. The tunnel
instructions below describe the current legacy candidate, which has not yet
met that requirement; they are not the intended consumer access experience.

## Finish household setup

1. **Claim.** Use the browser address and code printed by the installer through the trusted local connection. Save the offered temporary recovery material privately. If interrupted, [resume the existing controller](troubleshooting.md#claim-or-setup-was-interrupted).
2. **Connect.** Review the provider, storage, and network discovered for this home. Confirm only a plan you recognize and have authority to use. [Review the network and address choices](networking.md#choose-a-network).
3. **Make It Yours.** Set the home name, access mode, and address. Choose a backup destination that will still be reachable after the failure you want to recover from. [Plan protection and recovery](protection-and-recovery.md#choose-and-verify-protection).
4. **Prepare.** For a new core home, choose your permanent owner password in Oikela. If setup stopped after you chose one, use the same password again. Oikela checks owner access automatically. Keep this connection open. Verify the independent recovery sign-in, then wait for the first backup and restore check. Keep the recovery material somewhere you can reach while the home is down.
5. **Welcome.** Select **Enter** to open your core home through the signed-in setup connection. This checks the setup device only. Verify access from another device separately. At this point a core home can be ready without any optional application installed.

During core setup the controller handles your password in memory and contacts
the household sign-in service over verified HTTPS. The owner password goes
only to that service. The controller uses its managed connection to the guest
to read the login service credential for this exchange. The browser receives
neither that credential nor a temporary owner password. If the account requires
additional authentication, setup pauses. The independent recovery password
still works separately from household sign-in.

## Manage sign-in and operator access

Use the household portal for daily use. Select **Manage Home** to return to
household management. The controller's **Account** area manages controller
access and recovery. An independently verified recovery sign-in is useful
when the ordinary household identity service is unavailable.

In this candidate, **Manage Home**, **Set up Photos** and the owner sign-in
callback use the original workstation's loopback connection. Keep the
installer tunnel open for management. Closing the installer or shutting down
that workstation leaves the household services and resident backup scheduler
running, but removes this browser path. The same link on another device
addresses that device itself; household sign-in does not establish a route to
the controller. [Reopen the verified connection](troubleshooting.md#claim-or-setup-was-interrupted)
to resume management. Keep the independent SSH/console and local recovery
instructions available separately. A durable management address is still an
implementation and trust decision; onboarding completion does not prove it.

- To change the controller recovery password, use **Account** and provide the current recovery password. Save the replacement privately. The change signs out controller sessions. **Sign out** ends the current browser session.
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
setup**, continue the recorded operation.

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
