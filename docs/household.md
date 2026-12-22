# Set up and use your home

Start here when [Setup](prerelease.md) shows a browser address and a code.
Use sample files while you try Oikela. You can finish without adding any apps.

Keep the computer you started with and leave Setup open. If you close it,
your home can keep running while you lose the connection you need to
manage it. [Reconnect from the original computer](troubleshooting.md#claim-or-setup-was-interrupted)
before starting over.

If you see **Keep working**, select it to stay on this form. If setup asks you
to save changes, do so before time runs out. The confirmation follows the
button so keyboard users can find it. If your session has already ended,
follow **Sign in to resume setup** and review saved choices. Changes you have
not submitted may still need to be entered again.

## Finish household setup

1. **Claim.** Use the browser address and code printed by the installer through the trusted local connection. Save the offered temporary recovery material privately. If interrupted, [resume the existing controller](troubleshooting.md#claim-or-setup-was-interrupted).
2. **Connect.** Review the provider, storage, and network discovered for this home. If you enter an existing hardware password or token, use **Show password** or **Show token** beside that field to check it, then hide it again. Each field starts hidden and is hidden again when you switch access methods, submit or leave the page. Confirm only a plan you recognize and have authority to use. [Review the network and address choices](networking.md#choose-a-network).
3. **Make It Yours.** Set the home name, access mode, and address. Choose a backup destination that will still be reachable after the failure you want to recover from. [Plan protection and recovery](protection-and-recovery.md#choose-and-verify-protection).
4. **Prepare.** Use the permanent owner account for the sign-in and access checks. Verify the independent recovery sign-in, then wait for the first backup and restore check. Keep the recovery material somewhere you can reach while the home is down.
5. **Welcome.** Open the household and verify that the permanent owner can sign in. At this point a core home can be ready without any optional application installed.

## Manage sign-in and operator access

Use the household portal for daily use. Select **Manage Home** to return to
household management. The controller's **Manage access** page shows owner
sign-in and recovery; advanced controller access remains available there.
An independently verified recovery sign-in is useful when the ordinary
household identity service is unavailable.
After setup, **Welcome → Manage access** opens your household access page.
It shows your owner sign-in and the independent recovery option, with a way
back to Welcome. If your controller session has ended, sign in through your
home's sign-in service and return to that page. Technical controller settings
are under **Advanced controller administration**.
If the home sign-in service is unavailable, use your independent recovery
password. **Manage access** then offers **Open controller administration**
without sending you back through the unavailable service.

The recovery password is separate from the everyday sign-in password. During
setup, Oikela asks you to enter it once more to check that you can use it
before your first backup.

Use **Manage Home** and **Set up Photos** on the computer you started
with. Copying the address to your phone won’t open the same connection.
Keep your recovery instructions and a separate way to reach your server.
If you can’t get back in, [follow the recovery steps](troubleshooting.md#claim-or-setup-was-interrupted).

- To change the controller recovery password, use **Manage access → Change recovery password** and provide the current recovery password. Save the replacement privately. The change signs out controller sessions. **Sign out** ends the current browser session.
- Use **Show password** beside a recovery password field to check what you typed, then **Hide password** when you are done. Each field starts hidden, including setup, recovery sign-in and password change. Showing a password does not save or submit it.
- Use **Manage access → Advanced controller administration → Open controller administration → Manage SSH access** to replace the controller owner's managed public key or set operator defaults for future workloads. Keep the corresponding private key on your workstation. Existing workload accounts and unrelated authorized keys are preserved.
- Use **Manage access → Advanced controller administration → Open controller administration → Controller updates** only with a configured and verified release channel. Read the notes and confirm the release there. See [distribution transition](releases.md#distribution-transition) before relying on in-app updates.

Individual administrator lifecycle, successor access, and full household
invitations and device management still have open qualification or design
work. See the [administrator access decision](decisions/adr-administrator-access-and-recovery.md)
and [current status](status.md).

## Applications and integrations

### Add Photos

From a core home, choose **Set up Photos** in the household portal or open
**Photos** from **Welcome**. Sign in as the household owner, then choose
**Authorize Photos installation**. If Oikela says it couldn't confirm a secure
connection, check [secure connection troubleshooting](troubleshooting.md#photos-setup-paused-during-a-secure-connection-check)
before choosing **Resume Photos setup**. If an earlier page expires or your
home changes, choose **Review Photos again**. That checks current progress
without starting another installation. Sign in again if asked.

If Oikela says it couldn't save Photos progress, ask the person who manages
your home to check controller storage and restart Oikela. You can leave the
page. After the restart, sign in and choose **Check again**; reloading the
page alone cannot repair a failed save. Do not treat a
previous Photos success message as a verified backup until the saved status
confirms it.
If the backup is verified but the home link is unfinished, choose **Finish
Photos setup** after signing in as owner. Oikela checks the saved result and
finishes the link without starting another Photos capture.

If Oikela says it couldn't read your home's access settings, use the retry
button shown on that screen. On the Photos page, sign in as owner first if
asked, then choose **Resume Photos setup**. Your existing Photos data is kept
at this pause. This message concerns saved access settings; the separate
secure connection message follows the troubleshooting steps linked above.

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
