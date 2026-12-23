# Consumer installation refinement

The later [Lake Test decision](decisions/adr-lake-test.md) is binding across
this journey and every provider. A standalone setup executable removes
development prerequisites but does not establish workstation independence:
delegated enrollment still keeps its journal and connection key on the
initiating computer. Track that gap under [#88](https://github.com/baldbandit01/oikela/issues/88)
and qualify the complete [loss matrix](controller-enrollment-lab.md#the-lake-test).
Downloaded private/public release access is separate from management exposure;
default administration is private HTTPS with guided private away access.

## Managed profile

Under [managed family hosting](decisions/adr-managed-family-hosting.md), separate the operator's one-time platform setup from an invited owner's first use. Start with fresh Debian 13 on both machines. Explain which machine will run applications and which will store files. Show the selected disks and impact before approval. Oikela prepares Incus and OpenZFS, verifies readiness and handles its internal addresses, controller creation and storage attachment. Ask how much space to give a home and who should own it. Verify actual service access before showing success. Existing alpha screens remain regression references.

## Independent journey assessment

Evaluated the historical journey at 3346226 from the perspective of a person
who can download an application but does not administer systems. This is an
engineering assessment, not a participant usability study.

The entry guide starts with an infrastructure product rather than the
household task. The private walkthrough requires Git, GitHub CLI login,
cloning, selecting a Git revision, entering a checkout, finding a selector,
interpreting a release run, and moving staged paths into another command.
Linux also needs jq, Bash and archive/checksum commands. Windows requires
PowerShell scripting and script policy decisions. Repeated commands expose
channel terms, filesystem globbing and provider details before the user sees
setup. Errors leave a user to discover whether files are safe to reuse.
The existing selectors and launchers already provide digest verification,
exact selection, credential isolation and staged recovery worth preserving.

## Approach and alternatives

| Approach | Assessment |
|---|---|
| Downloadable Go setup program | Selected. Existing Go toolchain and terminal dependency; native Windows EXE and static Linux AMD64 executable. One downloaded application retrieves and validates an existing kit, then delegates to existing enrollment. No new product dependencies or provider-specific download code. |
| Existing standalone shell/PowerShell selectors | Retained for technical workflows. Removing cloning alone still leaves jq/CLI or script execution policy, multiple prerequisites and commands. |
| WinGet/MSIX/MSI | Defer. No existing package identity, approved catalog, signing certificate or installer lifecycle. A wrapper would not remove the server enrollment prerequisites. Do not imply SmartScreen reputation or bypass policy. A signed package can later wrap the same verified kit path. |
| deb/rpm/apt/dnf/Flatpak | Defer Oikela packaging. No supported signed repository or desktop runtime contract. Do not install a workstation daemon or require root simply to retrieve an enrollment kit. Use apt/dnf only as optional guidance for the existing OpenSSH prerequisite. |
| Browser download and manual extraction | Supported offline fallback, but manual checksum comparisons, extraction and binary selection are error-prone for routine setup. |
| Browser device-code authentication | Defer a new OAuth client registration and its permissions. Reuse the existing optional CLI login or a hidden, read-only token while distribution is private. Public downloads need no login. |
| Pipe-to-shell or new update service | Rejected. Weakens deliberate review or adds unnecessary infrastructure and ongoing authority. |

This is Class B implementation within the assigned installation architecture.
No new provider, trust root, stable support promise, repository visibility,
controller update channel or live infrastructure operation. Stable remains
GitHub Latest. Experimental remains the owner-opened numeric alpha line;
exact tags work independently, including historical RC1. Never promote PR
artifacts. Governance v4's private main-only gates still govern publication.
[v0.4.0-alpha.2](https://github.com/baldbandit01/oikela/releases/tag/v0.4.0-alpha.2)
introduced standalone Setup downloads. Earlier immutable versions retain
their original launchers. See [download and verification](prerelease.md).

## Boundaries and recovery

Trust remains the reviewed setup executable plus GitHub HTTPS and repository
control. Compare the initial executable against an independently trusted
record before execution. API asset digests authenticate delivered bytes
within that trust; internal manifests check extraction consistency, not an
independent publisher signature. All files are extracted privately; traversal,
links, duplicate paths, unexpected file types, expansion limits and unlisted
files fail closed. Only API requests carry the workstation token; allowed
HTTPS CDN redirects strip it. Error messages omit response bodies, raw URLs,
redirect queries and credentials. No credential persistence or provider handoff.

Downloads have time limits, size limits, visible stages and bounded retry.
Verified archives and an informational record stay in the user's cache.
Failed extraction removes its temporary directory. Previously verified files
are retained for offline recovery and rechecked before reuse. Setup never
chooses resume automatically: after enrollment may have changed a server,
the user must inspect the recorded operation and explicitly resume it. Browser
handoff, provider approval, certificates, SSH identity and rollback behavior
remain the existing enrollment architecture.

## Evidence and remaining qualification

Run `bash tests/cloud-development.sh verify` and `qualify`, plus the candidate
workflow. `internal/setup` fixtures exercise anonymous/authenticated HTTPS
retrieval, CDN credential stripping, stable isolation, numeric pagination,
exact selection, missing access, truncation/retry, cache reuse, digest failure,
malicious redirects, unsafe extraction and internal manifest failures. Native
Windows runs those fixtures and the built EXE in the hosted candidate job.
Linux runs the standalone artifact without a checkout. Corresponding-source
qualification rebuilds all four executables byte for byte. Publication keeps
Latest disabled, then hosted Linux and Windows fetch and verify the actual
published setup program and use it to retrieve and verify the published kit.
Public access is tested synthetically. A managed Cloud proxy can supply
repository credentials even when the application sends no token; such a
request does not prove anonymous access. This private repository cannot prove
anonymous public GitHub retrieval without a separately authorized publication.

Hosted runners do not qualify a household's PC. Remaining: clean physical
Windows/Linux computers, Windows download reputation and organizational policy,
non-English and accessible terminal use, slow and interrupted real networks,
corporate proxies, missing OpenSSH installation, a prepared real test site,
first boot, host-key denial, browser handoff, cleanup/revocation, power loss,
real systemd restart/rollback, full replacement and recovery, and an intended
household member completing the journey. No live operations in this assignment.
