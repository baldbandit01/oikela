# Development and verification

Use [Cloud and local setup](cloud-development.md) for prerequisites, the synthetic operator preview and network requirements. From the owning repository root on Linux x86-64 run:

```sh
bash tests/cloud-development.sh setup
bash tests/cloud-development.sh verify
```

Run setup again when the pinned toolchain or modules change. Use the session context probe only to diagnose a checkout or capability problem. The test suite needs loopback and local Unix stream sockets. A blocked fixture leaves the corresponding behavior unverified. Run that check on a capable runner before claiming coverage.

Follow the [review and merge rules](../CONTRIBUTING.md#before-merging).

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

For distribution changes also run `bash tests/cloud-development.sh qualify`
from a clean committed checkout as an ordinary Linux AMD64 user. It needs
Python 3.11+, file, flock and free loopback port 18794. The [release
guide](releases.md#qualification-and-promotion-gates) describes the isolated
fixtures, executable checks and remaining native tests.

## Setup feedback and focus checks

Run these checks alongside the development suite. Node is only needed for
the test fixtures.

```sh
node --test tests/*.test.mjs
go test -count=1 ./internal/resident -run TestSetupErrorFocus
```

The Go test renders setup responses with and without errors. The Node
fixtures exercise focus changes with a simulated document, delayed replies
and session expiry. Contrast checks compare declared colors for selected
surfaces. They do not measure rendered layouts or assistive technology.

For [#52](https://github.com/baldbandit01/oikela/issues/52), keep the
following device checks separate from a household's uncoached first attempt.
Use synthetic information. Record the build, device, browser, input method,
assistive technology, viewport, zoom, theme, result and any help given.

- Start at Claim. Confirm that a clean page leaves focus alone. Submit an
  invalid code. Check that focus returns to the field and that its label,
  instructions and error are announced. Try correcting it by keyboard.
- On the connection, storage, owner and recovery forms, cause a server
  error. Check that it is visible and announced once. Tab through the next
  controls and back. Confirm that **Show** and **Hide** are distinguishable
  for each password, and that errors never reveal a secret.
- Wait for the session warning while typing. Confirm that input retains
  focus. Activate **Keep working** and test success, a lost connection,
  expiry and a late reply after returning to the form. Check the next Tab
  stop. Repeat after extending the session in another tab.
- Stall the first session check, then the reply to **Keep working** before
  and after headers. After 15 seconds of active page time, check for a
  connection warning. The form should stay open. Restore connectivity.
  Confirm that automatic checks only read session status and that the
  warning updates even while focused. Repeat with an expired session.
- Reveal a password, then expire setup while the tab stays visible.
  Confirm it is masked, the Show button is announced as unavailable,
  and the resume link works. In advanced connection recovery, tab into
  both replacement token fields and check that each needs an explicit
  Show action. Check that typing, pasting and focus still work.
- Delay the response to Photos sign-in, installation and protection for
  more than 15 seconds. Check that the status is announced and the next
  link opens Photos progress with a GET. Confirm no second submission.
  Check Back after submission and compare the progress page with the saved
  operation. Repeat with an expired session and verify sign-in is required.
- Open Manage access in a completed home. Expire the owner session
  before following each settings link. Check that an incorrect password
  preserves the destination and that sign-in returns to the intended page.
  Expire the session before saving a recovery password change. Confirm
  the old password still works and the new entry is never replayed.
- Repeat at 320 CSS pixels and with enlarged text, light and dark themes,
  and forced colors. Check that the five stages, focus outlines and long
  warnings remain visible without clipping, overlap or horizontal scrolling.
  Repeat with the supported screen readers and native devices. Leave
  unobserved cases open.
