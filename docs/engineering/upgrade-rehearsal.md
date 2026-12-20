# Upgrade and rollback rehearsal

Issue #53 tracks compatibility qualification. This engineering exercise covers
the controller's reference workload only. It introduces no migration format,
compatibility guarantee or change to the [release policy](../release-policy.md).

## What the test establishes

Run from the repository root with the development Go toolchain.

```sh
go test -race -count=3 ./internal/resident -run 'TestStateCompatibility|TestFailedUpdate|TestOnlyNewerStable|TestPrereleaseHealth'
```

The test uses separate temporary directories, the real executable swap
function with stand-in files and a simulated restart. It writes a schema 1
record using the controller and copies it before the attempted upgrade.
Schema 2 and its reader exist only in the test.

| Interruption or failure | Required observation |
|---|---|
| Health failure before the state change | The previous executable is restored. Its reader opens the unchanged record. |
| Health failure after the state change | The previous executable returns to disk but its reader refuses the new record. Recovery needs attention. The simulated newer reader recovers all recorded values. |
| Either failure | The saved copy is unchanged. The schema 1 reader opens it in a separate directory and finds the original operation ID. |
| A previous swap left its rollback file behind | A second swap stops without replacing any of the three files or restarting. |
| Missing, repeated, unknown or incompatible fields in the reference record | Opening fails before interrupted work can be recorded. A subsequent valid open can reconcile it. |

A binary rollback can leave the service unavailable. Preserve both generations
and follow [interruption recovery](../troubleshooting.md#recover-an-interrupted-controller-update).
Never edit the schema number to force startup. An older backup may lack later
edits and access removals. Inspect it separately before considering recovery.

## Remaining evidence before any managed promotion

Record both revisions, exact artifacts and digests, the recovery point and the
verifier for each pair. The versions below identify inputs in this revision.
No upgrade pair has passed on the strength of this rehearsal.

| Surface | Further checks |
|---|---|
| Debian 13 AMD64 VM or container | Record the dated image and publisher evidence from #50. Rehearse fresh boot, interruption, disk recovery and restart on the selected provider. |
| Controller and setup | Check the release channel, signed or otherwise approved provenance under #65, all private stores, pending jobs and the claimed service under the actual service manager. |
| Household identity | Test the [pinned ZITADEL and login 4.20.2 with PostgreSQL 17.11](../../internal/household/identity.sh). Restore keys, issuer and grants. Confirm owner return and denial for removed members. |
| Photos | Test the [pinned Immich 3.4.2, PostgreSQL 14 with VectorChord 0.4.3 and pgvectors 0.2.0, and Valkey 9](../../internal/photos/prepare.sh). Verify originals, metadata, access and application restart under #42. |
| Backup | Record Kopia versions and repository format. Restore a separate copy with the intended reader and compare contents and access before considering any transition. |

For each candidate, interrupt before and after each persistent change. Retain
a verified independent backup and the original installation. If the old
reader cannot safely use the changed data, exercise a compatible forward fix
on an isolated copy. A health response alone cannot establish recovery.

An abandoned dependency or changed license needs a separate owner review
under #65 before promising support or choosing a replacement. Preserve access
to existing data and evaluate export and replacement options under #45.
Those scenarios still require qualification. Neither upstream publication nor
issue readiness selects a stable release. Experimental builds keep the
[separate release rules](../releases.md).
