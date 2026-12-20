# Restored access rehearsal

This Linux experiment checks one part of the [minimum ownership journey](household-ownership-qualification.md).
It uses the resident scheduler, local sign-in and receipt handlers, Go backup
client and recovery implementation against a disposable
Kopia server, two small SQL fixtures and an HTTPS test handler. It cannot
qualify a household, select a trust policy or replace native app testing.

After [development setup](development.md), set `OIKELA_TEST_KOPIA` to the
verified Linux AMD64 Kopia 0.23.1 executable and `OIKELA_TEST_POSTGRES` to
the PostgreSQL bin directory. Run as an ordinary user with loopback and Unix
sockets available. Run `bash tests/cloud-development.sh verify` or, with
the configured Go toolchain, run

```sh
go test -count=1 -v ./internal/resident ./internal/proxmox -run 'TestRestoredMemberAccess|TestReplacementGrantLifetime|TestHouseholdMembershipRehearsal'
```

Check that all three tests ran. Missing tools skip the database rehearsal.
The test uses temporary directories, closes its servers, and keeps the
reference digest and authorization revision in the test process. Its local
repository cannot demonstrate independent physical protection.

## What changes between points

- A holds a live invitation recipient with access to a shared PNG. Expired,
  superseded, wrong-person and replayed invitations fail. The fixture checks
  that the member cannot manage the home. Taking the media directory away
  interrupts reads while management still responds. Reattaching it restores
  the member read. The catalog records the expected original digest.
  Each capture uses a staged synthetic guest payload. The test signs in
  with the independent password and downloads the selected receipt through
  the controller handler. It compares the digest, snapshot, capture interval
  and verification time with controller state.
- B follows removal. First substitute different bytes at the expected path.
  The fixture refuses the read and the capture. Verify that A remains
  selected with its original times, including after restarting the scheduler.
  Restore the correct media and retry the same operation. Only the verified
  post-removal receipt can be used for this replacement.
  With the original service, controller and database stopped and
  source path moved aside, restore the selected receipt into an empty
  directory. Replay both dumps in a fresh cluster and start a new handler.
  Check the old session, new login and old share URL against the owner read.
  Decode a separate PNG copy and compare its SHA-256 with the reference.
  Only the original bytes leave. The database caption, links, accounts and
  sharing state stay behind. Re-read the source.
- C contains a unique new caption. Restore it again and compare the exact
  value. Start another handler and repeat owner reads and all three denials.
  Log each capture interval separately from verification.
- Separately restore A. The model holds member access for review if the
  independent revision is missing or differs. This assumes a trusted current
  revision. A rollback of both records is outside this model.

## Can core protection continue without Photos? (#92)

The production scheduler still selects a combined point once Photos is
ready. This experiment separates three questions. Run the commands above
plus the following checks.

```sh
go test -race -count=1 ./internal/resident -run '^TestCombinedCaptureAcrossDueTime$'
python3 -B -m unittest discover -s tests -p test_capture_continuity.py
```

1. **Can the scheduler start another capture?** Advance only the scheduler
   clock while a combined producer is waiting. The next due request reports
   busy and preserves the previous receipt. This measures contention. The
   worker's real timeout and any household service budget remain untested.
2. **Can the guest produce the changed settings?** With synthetic Docker
   responses, an explicit core request succeeds after storage, dump,
   startup or responsiveness failure. During a stalled Photos dump the
   normal guest lock blocks that request. Changing only the lock path in a
   temporary copy of the script allows the changed settings to be captured
   while Photos remains stopped. The pending restart record stays intact.
   The fixture does not establish safe concurrent database dumps or resource
   isolation. Keep the production lock until those checks exist.
3. **Can a later removal survive independently?** Between A and B, while the
   original fails the catalog check, the test producer takes a distinct
   core-only point with a PostgreSQL identity dump. It holds its receipt
   separately and reconciles a retry. The failed combined operation keeps
   A and its own retry ID. After source shutdown, recover the separate
   point to an empty directory and replay only identity. The removed member
   stays inactive, the consumed invitation stays gone and the recovery
   password still matches. The synthetic handler permits owner sign-in
   and management. The older combined point still contains older rights.

Never infer that the separate core copy also covers Photos. The experiment
does not merge points. Use B for the combined restore and retain A for the
restricted older-point test. The fixture supplies the extra producer and
retains its receipt in memory. No automatic scheduling, durable selection,
new trust, deployment or native sign-in is established here.

For the next comparison, measure an explicit core capture before each
combined run against independent scheduling under a bounded resource
budget. The first avoids simultaneous dumps but can still miss a later
deadline when Photos stalls. The second must isolate writer authority,
guest locks, capacity and retention. Show both capture windows and the last
compatible set separately. Require current access evidence before any
mixed restore. Keep affected access restricted if that evidence is absent.

## Questions for qualification

For [#63](https://github.com/baldbandit01/oikela/issues/63), the provider
fixture uses the existing management scope check. A persistent grant survives
controller loss until the provider revokes it. A job grant expires without
controller action, but an interrupted job then needs fresh issuance. A new
controller must reject the old VM scope and verify the replacement scope.
Both models require an independent authorized issuer after loss. No host
intervention is modeled. Native VM and LXC issuance, expiry, host assistance
and interrupted revocation remain to be measured under #40 and #48.

For [#42](https://github.com/baldbandit01/oikela/issues/42), keep the
experiment limited to the existing core-with-Photos archive. The deployed
[Photos stack](../internal/photos/prepare.sh) pins Immich and its PostgreSQL
extensions. The test uses PostgreSQL 17 and synthetic tables. It cannot
establish native schema compatibility. Before activation on a replacement,
review the old resource IDs, bind fresh credentials, verify the original
mount and owner mapping, restore the database and originals together, and
check a signed-in read. Keep setup retry independent of core readiness.
Require a readable earlier point before changing app versions. Detachment
must preserve data and revoke management separately from deletion. Native
installation, update, rollback, detach and mobile capture still need proof.

The catalog comparison and refusal are fixture behavior. Native Photos
and guest storage still need their own consistency and isolation evidence.
The replacement uses a fresh simulated completed setup and a new verifier
derived from the held passphrase. It does not reconstruct a controller or
issuer from the archive. Local sign-in exercises the resident handler.
The household handler substitutes fixed proofs for real sessions, one grant for a
group, and a local revision for independent authorization history. The
rehearsal omits provider enrollment, public trust, real people, identity
migration and overnight return. Archive configuration entries are inert.
Never activate them as restored credentials.

## Comparing membership checks for #37, #38 and #62

`TestHouseholdMembershipRehearsal` uses disposable PostgreSQL tables and
assumes an already verified person. Two households deliberately use the
same local name. The second household's administrator can only read their
own assigned album. An ordinary member cannot administer the first home.
One administrator can remove another. The last administrator remains.
A disconnect before commit rolls back the change and its audit event.
Retry after commit leaves one attributed removal.

A cached decision continues to allow access after removal. Checking the
household, person, active membership and album group on each request stops
that read, but makes availability depend on a current authority. Comparing
the grant generation also keeps an old grant invalid if the person rejoins
and receives access again. This model requires explicit group reassignment.
It does not implement invitations, token delivery, concurrent administrator
qualification or application enforcement. The separate restore fixture
covers the older-point case. Restoring old generation numbers alone cannot
establish that a newer removal never happened.

For owner review, prefer explicit individual grants and separate recovery
over automatically making a household member an operator. A designated
successor is easier for a small household to arrange than a quorum, but
needs revocation, notification and an independent challenge before transfer.
A quorum reduces dependence on one person at the cost of losing recovery
when several people are unavailable. Neither option implies access to
personal content. Factor recovery, transfer rights, independent history
custody and review of conflicting restores remain decisions under #62 and
#63. This rehearsal adopts no role policy or persisted format.
