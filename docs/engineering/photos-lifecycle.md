# Optional Photos lifecycle review

Review draft 1 for [#42](https://github.com/baldbandit01/oikela/issues/42).
The recovered draft originally compared historical revision `93c5111`;
current behavior must be checked against the PR's stated main base and head.
This describes one integration. Its review revision,
application version and archive profile evolve separately. It defines no
external schema, automatic migration or general application interface.

## What the household asks for

The owner enables a private Photos service after home setup. A person can
own originals, belong to a household and grant access to selected items.
Those are separate facts. Neither administering the host nor holding a
backup proves ownership of an original. Treat a guest ID, login subject,
database row or provider URL as a binding to review on replacement.

| Boundary | Current behavior and review limits |
| --- | --- |
| Approval | The [controller](../../internal/resident/home_photos.go) requires completed core preparation with verified owner access, recovery and retired setup, a ready workload, a verified backup destination and matching owner authorization. The review digest binds the preparation plan and Photos version. Changing either requires a new review. |
| Placement | [Guest preparation](../../internal/photos/prepare.sh) uses the existing household workload, a private Compose project and a loopback bootstrap port. It checks the operation marker and owner stop. Directory checks cannot establish physical independence, spare capacity under load or the identity of a previously replaced disk. |
| Components | Immich v3.4.2, Valkey 9 and PostgreSQL 14 with VectorChord 0.4.3 and pgvectors 0.2.0 are pinned by image digest in the guest script. Check those digests as well as versions. A matching application tag alone cannot prove database compatibility. |
| Access | A separate OAuth client uses the household issuer. Configuration disables password login and automatic registration. Verify the reviewed hostname, certificate, owner and portal route. A successful ping alone cannot confirm a person's rights. |
| Custody | Library files, the database, the bootstrap administrator record, OAuth settings and database credentials reside in the guest. A privileged host operator can inspect or change guest storage. The controller handles identity settings and connection secrets. An authorized archive reader can see private application and controller material. Keep credentials outside portable examples and reports. |
| Protection | Installation waits for owner access. The protection step checks that owner, captures and reads back the combined archive, then pins readiness in the portal. Check actual capture times and the saved receipt. A core-only receipt does not cover Photos. A verified archive alone cannot prove native startup. |

## Retry and compatibility examples

1. **New installation.** With an approved empty workload, start the pinned
   loopback service. Record owner confirmation only after signup or a
   successful login with the recorded bootstrap credentials. Retain the
   original operation ID if the reply is lost.
2. **Interrupted after signup.** If the owner marker matches and the
   administrator record survives, the preparation step leaves Compose
   alone. The [connection step](../../internal/photos/connect.sh) finishes
   the configuration and starts with both Compose files. A missing later
   step can be completed only when the saved prerequisites still agree.
3. **Established service.** A retry must not launch the base project alone.
   Preserve secrets and existing originals. Compare the reviewed OAuth
   settings and overlay before applying them. If the recorded route
   baseline exists but the overlay is missing, stop for review. Preserve
   intervening owner edits. If the current routes file cannot be read, both
   preparation and connection stop before changing Compose or access records;
   a failed route search is not evidence that Photos has no route. A failed
   proxy update can restore the old route only while the expected files still
   match.
4. **Interrupted protection.** A controller restart retains the saved phase
   and pending capture ID. The prior core receipt stays selected until
   verification succeeds. A newer combined point is needed after an
   access removal. Never reconnect uncertain grants from an older copy.

| Archive | What a recovery drill must check |
| --- | --- |
| `core-v1` | Home settings and identity only. Reject a Photos library or Photos dump in this profile. |
| `core-with-photos-v1` | Require the core, Photos dump, library, access configuration and associated private records. Check originals and their catalog together. Review current authorization separately before access. |
| Legacy combined archive | Preserve the existing legacy verification path. Missing modern markers cannot establish the newer profile. Require an explicit compatibility review before activation. |
| Unknown profile or mismatched operation | Refuse activation. Preserve the source, earlier receipt and any independent history. |

## Current code and accepted boundary

At [31bbc82](https://github.com/baldbandit01/oikela/tree/31bbc82a855f8de7ab1c9092922539f742703134), [identity registration](../../internal/household/registry.go) stores Photos-specific client fields. [Setup](../../internal/resident/home_prepare.go) binds the Photos version. [Capture](../../internal/resident/home_capture.sh) stops the application server while PostgreSQL remains available. [Verification](../../internal/resident/home_backup.go) expects a custom database archive. These are implementation choices, not requirements for other providers.

Apply [native capability reuse](../decisions/adr-native-capabilities.md) and [the catalog and lifecycle contract](../decisions/adr-application-catalog.md). Compare a completed native export with the existing path under concurrent changes. Verify matching media and usable restore. Retain coverage for the previous format. No native capture result or general integration API is claimed here.

## Operations still requiring evidence

- **Upgrade and rollback (#53).** Inventory image digests, database major
  version, extensions, migration state, issuer and routes. Require a
  readable pre-change point. Probe a private copy before promotion. If
  migration has changed the database, keep it isolated and recover forward
  or restore a matched prior set after reviewing newer changes. Never point
  an old binary at an unsupported newer schema.
- **Share or give a copy (#45).** A grant can be withdrawn. A delivered
  copy may remain with its recipient. A bare original loses album,
  caption, identity and grant context unless explicitly transferred.
  Report omissions and privacy changes before copying. Require an
  independent reader and compare originals with the source still intact.
- **Detach, remove or delete.** Detachment requires working independent
  administration and sign-in before Oikela management is withdrawn.
  Stopping service or removing management must preserve originals and
  recovery material. Deleting content requires separate authority. No
  deletion, provider substitution or schema adoption is approved here.

## Reproduce with synthetic fixtures

```sh
python3 -B -m unittest discover -s tests -p test_photos_retry.py
go test -race -count=1 ./internal/photos ./internal/resident \
  -run 'TestPhotosLifecycle|TestPhotosReview|TestPhotosRoute|TestPhotosConnectCarries|TestOptionalPhotosRoute|TestConfigure|TestCoreArchiveRequires'
```

These checks run the real guest scripts with stand-ins for Docker and HTTP,
and exercise local controller state and archive validation. The
[route-read retry fixture](../../tests/test_photos_retry.py) makes both guest
scripts return a distinct internal result before access changes, then removes
the fault and verifies a clean retry with the original library and database.
The controller maps that result to a saved issue and owner-visible retry
message in both preparation and access setup; optional Photos shows the same
safe message on its own screen and asks a signed-out owner to sign in first.
Synthetic controller tests reload the saved interruption, submit both setup
retry actions and the optional Photos authorization action, then check that
the stale issue is cleared and the ready core remains intact. They do not
complete an external identity round trip or a live Photos installation.
The route branch carries a distinct stderr marker as well as an exit code;
the controller scans complete lines without retaining guest output.
an unrelated guest failure with the same code keeps generic guidance. Other
guest failures retain their existing generic handling. This does not cover
every possible late read error after a
`grep -q` match or prove a live household Resume. The
[access rehearsal](../ownership-rehearsal.md) uses synthetic tables.
Native Immich startup, live issuer behavior, migration, access after
detachment and real storage failure remain unqualified. Follow the
[versioning decision](../decisions/adr-versioned-contracts.md) before
relying on any portable format. The separate
[one-photograph experiment](../one-photograph-experiment.md) does not
authorize another provider or add a gate to #70.
