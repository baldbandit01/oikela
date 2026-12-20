# Minimum household ownership qualification

**State:** Not demonstrated by this documentation reconciliation.
The [accepted sequencing decision](decisions/adr-minimum-household-ownership.md)
is recorded separately from the evidence in
[#70](https://github.com/baldbandit01/oikela/issues/70).
[#71](https://github.com/baldbandit01/oikela/issues/71) tracks the decision,
not execution of this drill. No live operations are assigned here.

## Conditions and evidence

When separately assigned and operationally authorized, use one disposable
household, one traceable candidate and synthetic content throughout. Record
the verifier, exact candidate/kit and component revisions, supported profile,
starting state, prior manual preparation and independently held recovery
material. Retain the expected original digest and access history outside the
environment being restored. Record evidence, failure, assistance and cleanup
for every step; keep credentials, personal data and raw operational records
private. A simulation establishes only its stated synthetic scope.

Retain #70's original zero-app and next-day clean-device acceptance. Reuse
matching evidence from #35, #38, #43 and the narrow original-export part of
#45 only for the same candidate, conditions and continuous household journey.
Full provider migration and complete exit remain in #45.

| Step | Required observation |
|---|---|
| Establish | Start on a disposable preinstalled provider with no controller, owner, claim or saved session. Record address allocation, DNS, routing, staging storage, trust and backup preparation. Complete Claim → Connect → Make It Yours → Prepare → Welcome with zero apps, interrupt/resume once, verify independent sign-in, retire temporary access, restore a backup and save recovery material off-host. |
| Return | Close the original browser, installer and tunnel. Return on a clean authorized second device over trusted private HTTPS without manual CA installation or exceptions. Open Manage Home, inspect protection age, request another backup and check the Photos setup destination without installing it. Restart and repeat the next day. Record first failure and assistance before any prepared-trust comparison. |
| Share | Install Photos after completed core. Add one known synthetic original and invite an ordinary member. Verify shared-item access and denial of administration. Preserve core readiness if optional installation fails. |
| Revoke | Revoke that member. Retry an existing session, a new sign-in and an old share link; deny further server access. Record a verified backup captured after revocation and its authorization history. This cannot retract copies already downloaded. |
| Restore | Make the original environment unavailable without destroying it. On clean replacement resources, restore using independently held recovery material. Demonstrate owner sign-in and a working application, read the known original, and repeat all member-denial checks. Archive extraction or database replay alone is insufficient. |
| Leave | Export the original from the restored system, open it outside Oikela and compare its digest with the independently held expected value. Document metadata/sharing omissions. Keep the source intact. |
| Continue | Make a new change on the restored home and create a new backup. Verify the recovery point contains the change. Report capture time separately from verification time. |

Missing or failed required observations leave the demonstration open. Name the
verifier and original criteria before recording acceptance; PR merge and issue
closure are not household acceptance. Record operator rescue honestly and
retain failures. Current blockers include trusted independent management,
member lifecycle and complete replacement recovery; repository checks cannot
substitute for this journey.

## Installation-first run and lab boundaries

The first live work in the existing #70 assignment exercises ordinary household
installation using the distributed, verified Linux AMD64 kit. Use one
management workstation and two independent nested Proxmox hosts on an isolated
development network. Verify the actual allocation and unique host identities.
Start on the first host and reserve the second as a clean replacement. Record
the exact kit digest and provider preparation before the first run, including
network, addressing, DNS, routing, trust, storage and backup dependencies. Report
lab allocation and measured workload needs separately. This profile starts with
Proxmox installed. Physical platform and intended-household evaluation remain
in [#13](https://github.com/baldbandit01/oikela/issues/13) and #52.

Before live work, verify the named allocation, allowed operations, interruption
window, independent backup destination, recovery custody and cleanup under
existing grants. Keep sensitive lab details and raw evidence in the private
handoff and run record. Limit work to allocated resources. Preserve the physical
host, source template, production and unrelated machines. The engineering
connection must stay out of the household access path.

Complete Establish and Return before Share. Run the first attempt with ordinary
device trust. At the first failure, capture expected and observed behavior,
evidence and every intervention. Stop the affected run, fix in scope, add
regression coverage and rerun from a clean baseline as appropriate. Keep
engineering-assisted comparisons distinct in the evidence and flag dependencies
on the setup workstation separately against
[The Lake Test](https://github.com/baldbandit01/oikela/issues/88). Parallel
recovery work under the existing assignment can continue when it does not delay
installation.

Take the source nested host offline intact within the authorized interruption
window. Restore on the second host from the verified post-revocation backup.
The backup must be encrypted and off the primary physical pool under
[#61](decisions/adr-storage-protection.md), with recovery material independently
accessible. Confirm working owner access and application reads alongside the
three denial checks. Keep the evidence bounded to the nested rehearsal.

After the first attempt, report the last verified step, the first failure or next
untested step, assistance, proposed fix and impact on the December 31, 2026
Mountain time target in one private checkpoint. Keep #70 open until the
continuous journey passes on one candidate and #35, #38 and #43 are satisfied.
Keep bulk import, real libraries and discretionary Photos work outside this run.

## Check the selected backup after removal

In the private one-member experiment, run
`go test -tags=oikela_photos_demo -count=1 ./internal/resident -run '^TestMember'`
with synthetic state. The default build does not expose the experiment.

On **People**, a verified result requires a completed removal, a saved
receipt with confirmed Photos coverage and a capture that began strictly
after removal. A check dated in the future, uncertain coverage or a failed
controller save cannot confirm that result. A backup already underway when
access was removed may finish successfully and still be too early. If that
happens, use **Check backup**, wait for the current attempt to finish and
start a fresh backup. Check **People** again before selecting a receipt.

In the tagged experiment, capture verification compares the private member
record before capture, in the copy read back from storage and again on the
controller. A missing or changed record prevents verification. This also
applies when a retry finds an existing snapshot and skips the producer.
Earlier receipts do not acquire this evidence retroactively.

On Linux, set `OIKELA_TEST_KOPIA` to the pinned executable for the disposable
repository check in `TestMemberRemovalKopiaReadback`. Confirm it ran. The test
retries a pre-removal operation, rejects that snapshot, captures under a fresh
operation ID and restores to a separate directory after deleting the fixture
record on the source. It checks the exact removal record and original bytes.
The application databases are placeholders in this test.

This screen compares controller records. It cannot establish the actual
permissions inside a restored application. Independently confirm provider
revocation, the selected receipt and the restored owner's access alongside
the required denial checks. A passing synthetic test grants no authority
to interrupt a home or switch to a replacement.

## Older-backup safety review

The handoff also proposes restoring a backup captured before revocation when
later authorization history is unavailable. Rehearse this with synthetic
identities when authorized: an older restore must not silently reinstate
access. Document uncertainty, keep affected access restricted pending verified
review, and route new policy/mechanism choices to
[#62](https://github.com/baldbandit01/oikela/issues/62) and
[#63](https://github.com/baldbandit01/oikela/issues/63).
This review case does not assert that the owner selected a revocation design
or that it has been implemented.

## Dependency boundary

The added order is replacement/member/Photos capabilities → #70 → household-scale
#44 qualification. #44 also retains #43/M4 and matching qualified external
importer app/runner/processor revisions. #70 requires neither #44 nor full
M6/M7/#45 completion. Isolated synthetic parser, metadata, duplicate,
cancellation and resume experiments may continue under existing authority,
with sources read-only. Keep physical host loss, #88, capacity/protection,
accessibility, participant acceptance, succession and complete exit separately
tracked. This qualification grants no migration or dispatch authority.
