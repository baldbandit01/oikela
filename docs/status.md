# Implementation status

**Alpha.** Start with the [fictional preview](operator-preview.md). Infrastructure results below apply only to the recorded disposable profiles. Use synthetic data and independent recovery. No production or migration guarantee.

The [v0.2.20 lineage](baseline-transition.md) continues through historical [RC1](https://github.com/baldbandit01/oikela/releases/tag/v0.3.0-rc.1). Check [candidate runs](https://github.com/baldbandit01/oikela/actions/workflows/candidate.yml) for each version’s publication and Linux and Windows retrieval results. Staged launcher tests and simulated service recovery do not establish full native enrollment, real systemd recovery or household acceptance. See the [roadmap](roadmap.md) and [requirements](requirements.md).

The [minimum ownership sequencing decision](decisions/adr-minimum-household-ownership.md)
is accepted as of 2026-12-12. The continuous
[qualification #70](https://github.com/baldbandit01/oikela/issues/70) remains open:
independent clean-device management, member revocation surviving working
replacement restore, independent original export and a fresh verified backup
have not been demonstrated together by this reconciliation. Household-scale
Photo Import #44 now requires that evidence in addition to M4/#43 and matching
qualified importer revisions. Disposable synthetic importer experiments remain
independent under existing authority. See the
[protocol](household-ownership-qualification.md); no live drill or migration ran.

**Lake Test gap:** the binding [workstation-independence requirement](decisions/adr-lake-test.md)
applies during enrollment as well as ongoing management. The current native
installer keeps essential enrollment records and a connection key on its
initiating computer and is not fully compliant. The isolated research build
exercises private HTTPS claim, server-authorized resident checkpoint
continuation and management/OIDC migration. It does not yet establish
pre-controller recovery, automatic trusted bootstrap, guided remote device
enrollment or actual mobile qualification. See the
[stage matrix](controller-enrollment-lab.md#the-lake-test).

| Component | Implemented or observed | Remaining |
|---|---|---|
| Offline foundation | Python planner, collector and preflight, synthetic inventories and the Ansible guest-baseline rehearsal. | General service apply and arbitrary topology support. Python and Ansible remain development or rehearsal tools. |
| Installer and provider | Standalone Windows/Linux setup retrieves verified kits without source or development tools; stable, experimental and exact selection, private/public access and retained offline recovery. Existing workstation and host enrollment entry points. Verified Debian image, scoped enrollment, serial host key, pinned SSH, resumable handoff, claim and recovery. Native controller and disposable VM/LXC rehearsals and synthetic failure cases exist. | [Physical Windows/Linux and household qualification](https://github.com/baldbandit01/oikela/issues/13), fresh-site installation and full cleanup or revocation under each candidate. |
| Resident controller | Go service with local protected state, authenticated web actions, backup/recovery, drift review and scoped provider workflow. Local reconstruction and browser/session continuations exercised. | Multi-administrator lifecycle, successor usability and wider drift/replacement scenarios. |
| Core household | Guided setup for independently managed or reviewed managed networking. Actual private HTTPS, permanent owner authorization, first backup and restore, independent recovery and resumed use exercised in isolated profiles. | Default trusted addressing and device trust, full replacement, intended household-owner walkthrough and production qualification. |
| Native managed networking | Scoped host worker, reviewed allocation, authenticated transport, exact operation replay, disposable VM attachment and target-local rollback after real reboot. Fresh managed household HTTPS and owner sign-in exercised. | Wider product network profiles and resource-isolation qualification. Verify exact intended paths and denial independently. |
| Addressing and protection | Connected-domain ACME using a separate validation authority, renewal after restart in local fixtures, provider-assigned-address input, mounted encrypted backup and snapshot replay. | Full live delegated-address and automatically provisioned disk/NAS journeys. |
| Private access | Isolated CGNAT carried actual household HTTPS, with scoped relay and enrolled device proof. Local access survived revocation and relay disablement. NetBird and Headscale/Tailscale were compared with Linux devices. | Native phones, hosted enrollment and lost-device recovery, current provider economics and operator experience. |
| Ongoing household management | Portal management links and controller OIDC callbacks use the installer workstation's loopback tunnel. The controller and automatic backup scheduler continue independently. | Durable private HTTPS management from another authorized device after installer/workstation shutdown and infrastructure restart. Household portal sign-in alone does not supply this path. |
| Optional Photos | Real post-onboarding install, sign-in, synthetic upload, independently verified archive, matching originals and databases. | Mobile capture, migration/import at scale, provider portability and clean replacement. External Photo Import remains an independent integration dependency. |
| Brand and site | Approved Soft Spiral geometry, editable and production assets, design-system handoff and static site with historical browser/contrast QA. | Original onboarding/use exports, rights and distribution verification, and live hosting qualification. |

The [qualification guide](controller-enrollment-lab.md) records scope for the
controller, managed and independent households, optional Photos and relay.
The [resident record](resident-controller.md) preserves installer,
authentication, state, updater and backup/recovery details. The early
Windows work encountered a string-valued console port, delayed first-boot
key capture, missing direct routes, ambiguous readiness progress and a
referrer/origin mismatch on claim. Later candidates added compatible ticket
decoding, independently verified keys, a trusted local forward, progress
and same-origin submission. Requalification remains version and profile
specific.

Engineering qualification and intended household acceptance remain separate.
The design and engineering open items are tracked under the
[decision register](decisions/README.md) and
[requirements register](requirements.md).
