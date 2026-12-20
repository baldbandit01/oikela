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

## Losing the old site and its download service

[Issue #51](https://github.com/baldbandit01/oikela/issues/51) separates
a household's service identity from the machines that currently run it.
Use the Linux tools above and run both tests without skips.

```sh
go test -race -count=1 -v ./internal/resident -run 'TestProviderRebinding|TestRestoredMemberAccess'
```

During a planned move the old operator can still revoke grants, confirm
the last backup and assist with name transfer. This exercise removes the
old controller, app and source database after point B. No last-minute
configuration export follows. It assumes the household already controls
its name and separately knows the correct issuer, owner subject and client.
It retains the recovery executable, PostgreSQL tools, repository access,
independent recovery password and selected receipt. The private test server
continues to serve the repository.

1. Block the backup tool publisher in the Go HTTP client. With an empty
   tool cache recovery must fail without exposing a partial tree. With the
   pinned Kopia binary available, recovery must verify the binary and
   restore without another publisher request.
2. Compare the recovered controller records to the expected household.
   The test uses the controller's managed-owner check on synthetic records.
   A different issuer, subject, client or domain requires review. A matching
   display name alone proves nothing.
3. Keep archived credentials out of the live provider path. The
   [placement fixture](../internal/resident/rebind_linux_test.go) models a
   newly authorized Proxmox site with a different origin, node, guest,
   network, storage and audit and workload grants. The test rejects mixed
   or old values against that specific approval. It does not require every
   move to change every identifier.
4. Check the known original and access denials, update the caption and
   protect the replacement. Recover the new point in a separate directory.
   Confirm the same owner mapping, replacement placement and grants, the
   new caption and member denial. The old point retains its old placement.

The logged time covers the blocked attempt through a synthetic owner read
and denial checks. It excludes acquiring a host, bringing up a network,
transferring names, issuing grants and real sign-in. Budget separately for
replacement hardware, storage, download time and any retained domain.
There is no measured household time or cost estimate.

The protected records contain sensitive credentials. Anyone who can
restore them can read those records. A previous operator may still hold
copies, keys or active grants at the original site. A new grant cannot
revoke those or undo past disclosure. Rotate credentials and independently
confirm revocation where possible. Treat unreachable providers as unresolved.

This experiment does not enroll a real target, run a restored issuer,
verify old-site fencing, replace a lost domain, recover lost keys or show
that a normal install retains a complete offline kit. Loss of a hosted
relay or namespace can still interrupt remote access. The existing
[provider comparison](https://github.com/baldbandit01/oikela/pull/5)
at `96e8cb4` proposes comparing authorization, recovery and maintenance
under equivalent conditions. No Incus adoption or support for blank
hardware, NAS, Compose, hybrid or multi-node placement follows. Research
owner disposition and live qualification remain open.
