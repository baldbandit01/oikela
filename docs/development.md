# Development and verification

Use [Cloud and local setup](cloud-development.md) for prerequisites, the synthetic operator preview and network requirements. From the owning repository root on Linux x86-64 run:

```sh
bash tests/cloud-development.sh setup
bash tests/cloud-development.sh verify
```

Run setup again when the pinned toolchain or modules change. Use the session context probe only to diagnose a checkout or capability problem. The test suite needs loopback and local Unix stream sockets. A blocked fixture leaves the corresponding behavior unverified. Run that check on a capable runner before claiming coverage.

Follow the [review and merge rules](../CONTRIBUTING.md#before-merging).

## Address reservation rehearsal

Run `go test -race -count=50 ./internal/proxmox -run TestReservationRehearsal`
to exercise #28 against a synthetic address manager. The fixture supplies
network-specific offers, complete allocation records, a freshness deadline,
atomic revision checks and lookup by installation operation. It uses the
product IPv4 selector only on explicit offers. The two simultaneous requests
read the same revision before either can write.

The rehearsal assumes the manager retains reservations until explicitly
released. It tests interrupted replies and rechecks ownership before use.
It provides no router integration, persistent operation record or guarantee
that a particular manager can enforce those conditions.

## Product boundary

Ship Go product binaries and decision logic. Python is for development, fixtures, lab automation and release construction. Household installation and operation must not require Oikela Python helpers. Upstream components may have their own dependencies. Keep the historical Python-backed workload rehearsal behind the `oikela_lab` build tag and use matching helpers staged separately. Product releases use the default build. The serial host-key capture helper remains in the release archive. Use verified fresh upstream images. Preserve scoped access and independent recovery.

## Match evidence to the claim

| Claim | Evidence |
|---|---|
| Experiment | A reproducible demonstration with synthetic inputs and explicit limits. |
| Integrated behavior | Components exercised together through normal entry points. Include meaningful failures, interruption and retry. |
| Qualified profile | Identify versions and conditions, validate boundaries, operation, recovery and cleanup on the authorized target. |
| Household usability | An intended participant completes the journey under its stated conditions. Check plain language, keyboard access, focus, contrast and responsive behavior. |
| Published release | Reviewed build, distribution checks and [applicable publication authority](release-policy.md). State supported scope separately. |

Verify task-specific behavior as well as regression checks. Cover least privilege, interruptions, retry, cleanup and independent recovery where the change affects them. Distinguish historical results from current runs. Summarize evidence in the PR. Keep raw lab records private. Follow [qualification guidance](controller-enrollment-lab.md) for live environments. Verify target identity, scope and cleanup before using real infrastructure. A previous run confers no access.

For setup session continuation, stall **Keep working** before response headers and during body parsing. After 15 seconds of active page time, confirm a connection warning and an enabled retry without losing unsaved edits. Restore connectivity and confirm automatic checks only read status, expiry wins over a late success, and no continuation POST is replayed. Repeat on a narrow screen and with keyboard focus on the form.

For distribution changes also run `bash tests/cloud-development.sh qualify`
from a clean committed checkout as an ordinary Linux AMD64 user. It needs
Python 3.11+, file, flock and free loopback port 18794. The [release
guide](releases.md#qualification-and-promotion-gates) describes the isolated
fixtures, executable checks and remaining native tests.
