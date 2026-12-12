# Troubleshoot an installation or household

## The installer cannot download an archive

Check that the installer was obtained through the approved channel and
matches the expected version and digest. A publisher setting changes where
the launcher looks. It does not make the launcher compatible with GitHub
Releases. See the [distribution transition](releases.md#distribution-transition)
and [staged-artifact path](install-controller.md#verify-and-stage-the-release).
Stop at a checksum mismatch and obtain the expected digest and archive
through independent, trusted channels.

## Claim or setup was interrupted

Use the original workstation or host enrollment context and trusted
connection. Resume from its private enrollment directory and check the
reported operation state. If a guest was created, reconcile its identity
and task history before submitting any further create request. A browser
session can expire while a separate operation is still running.

Open the printed claim URL through the intended local connection. Check
that the trusted forward is still running, that you are using the exact
address printed by the installer, and that the host key agrees with a
trusted console or enrollment record. For the resume entry points see
[install and configuration](install-controller.md#resume-an-existing-enrollment).

## Household sign-in or an application fails

Check local portal access first, including DNS, the expected HTTPS
hostname, and the certificate. Use the previously verified independent
recovery sign-in if the ordinary identity service is unavailable. If one
optional application failed, confirm the core home and protection status
before retrying it from its own operation view. See
[networking](networking.md#verify-household-https) and
[Photos setup](household.md#add-photos).

## Backup or away access cannot be verified

Check the last verified backup and its receipt, then verify that the
destination is still available. Follow [protection and recovery](protection-and-recovery.md)
before replacing a destination or starting over. For private access, first
confirm a working local sign-in, then check from an enrolled device on a
different network. A working tunnel by itself does not verify household
access. See [the away-access check](networking.md#check-access-from-away).

When reporting a problem, include the version and platform, the last
completed stage, the exact symptom, and what you already checked. Use a
synthetic example and omit keys, tokens, private addresses, recovery
material, and household data. See [contribution guidance](contributing.md).
