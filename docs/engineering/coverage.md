# Requirement coverage and gap assessment

Reconciled December 12, 2026 against initial main `3346226d1b02b913e23bc581b2d08711711e2b2d`, then installer integration `dc7c7ea13eaab178137403b02444603a3d177308`. Snapshot UTC: `2026-12-12T09:37:06.222532Z`. Current operational work lives in [GitHub index #14](https://github.com/baldbandit01/oikela/issues/14).

The [Lake Test decision](../decisions/adr-lake-test.md) adds two IDs to the original 38. All 40 register IDs have linked operational coverage. The active scope covers 39 because R-HOSTED-001 remains a future principle. Multiple issue links describe complementary slices, never extra requirements. No orphaned registered ID was found.

This assessment does not equate a code path, passing fixture, historical lab run or published alpha with full requirement acceptance. Partial implementation evidence is preserved in issue references. This pilot inventory starts with zero full-requirement implementation/acceptance certifications: no full household lifecycle was requalified by this engineering assignment. Existing narrow implementation remains useful evidence, not absent work.

| Requirement | Gap and operational coverage |
|---|---|
| R-DOMAIN-001 | [#27](https://github.com/baldbandit01/oikela/issues/27), [#60](https://github.com/baldbandit01/oikela/issues/60) |
| R-DNS-001 | [#27](https://github.com/baldbandit01/oikela/issues/27), [#31](https://github.com/baldbandit01/oikela/issues/31), [#60](https://github.com/baldbandit01/oikela/issues/60) |
| R-BACKUP-001 | [#32](https://github.com/baldbandit01/oikela/issues/32), [#34](https://github.com/baldbandit01/oikela/issues/34), [#61](https://github.com/baldbandit01/oikela/issues/61) |
| R-BACKUP-002 | [#33](https://github.com/baldbandit01/oikela/issues/33), [#34](https://github.com/baldbandit01/oikela/issues/34), [#35](https://github.com/baldbandit01/oikela/issues/35), [#36](https://github.com/baldbandit01/oikela/issues/36), [#43](https://github.com/baldbandit01/oikela/issues/43), [#61](https://github.com/baldbandit01/oikela/issues/61) |
| R-SECRETS-001 | [#37](https://github.com/baldbandit01/oikela/issues/37), [#40](https://github.com/baldbandit01/oikela/issues/40), [#41](https://github.com/baldbandit01/oikela/issues/41), [#63](https://github.com/baldbandit01/oikela/issues/63) |
| R-UPGRADE-001 | [#42](https://github.com/baldbandit01/oikela/issues/42), [#50](https://github.com/baldbandit01/oikela/issues/50), [#53](https://github.com/baldbandit01/oikela/issues/53), [#54](https://github.com/baldbandit01/oikela/issues/54), [#65](https://github.com/baldbandit01/oikela/issues/65) |
| R-NONTECH-001 | [#129](https://github.com/baldbandit01/oikela/issues/129), [#13](https://github.com/baldbandit01/oikela/issues/13), [#23](https://github.com/baldbandit01/oikela/issues/23), [#25](https://github.com/baldbandit01/oikela/issues/25), [#35](https://github.com/baldbandit01/oikela/issues/35), [#38](https://github.com/baldbandit01/oikela/issues/38), [#47](https://github.com/baldbandit01/oikela/issues/47), [#52](https://github.com/baldbandit01/oikela/issues/52), [#57](https://github.com/baldbandit01/oikela/issues/57), [#59](https://github.com/baldbandit01/oikela/issues/59) |
| R-CONFIGREC-001 | [#26](https://github.com/baldbandit01/oikela/issues/26), [#35](https://github.com/baldbandit01/oikela/issues/35), [#36](https://github.com/baldbandit01/oikela/issues/36), [#39](https://github.com/baldbandit01/oikela/issues/39), [#40](https://github.com/baldbandit01/oikela/issues/40), [#51](https://github.com/baldbandit01/oikela/issues/51), [#63](https://github.com/baldbandit01/oikela/issues/63) |
| R-REMOTE-001 | [#30](https://github.com/baldbandit01/oikela/issues/30), [#31](https://github.com/baldbandit01/oikela/issues/31), [#43](https://github.com/baldbandit01/oikela/issues/43), [#60](https://github.com/baldbandit01/oikela/issues/60) |
| R-PORTABILITY-001 | [#45](https://github.com/baldbandit01/oikela/issues/45), [#46](https://github.com/baldbandit01/oikela/issues/46), [#51](https://github.com/baldbandit01/oikela/issues/51) |
| R-PROVIDER-001 | [#38](https://github.com/baldbandit01/oikela/issues/38), [#42](https://github.com/baldbandit01/oikela/issues/42), [#44](https://github.com/baldbandit01/oikela/issues/44), [#45](https://github.com/baldbandit01/oikela/issues/45), [#46](https://github.com/baldbandit01/oikela/issues/46), [#51](https://github.com/baldbandit01/oikela/issues/51), [#60](https://github.com/baldbandit01/oikela/issues/60) |
| R-WORKSTATION-001 | [#88](https://github.com/baldbandit01/oikela/issues/88), [#59](https://github.com/baldbandit01/oikela/issues/59), [#60](https://github.com/baldbandit01/oikela/issues/60), [#63](https://github.com/baldbandit01/oikela/issues/63) |
| R-SUCCESSION-001 | [#36](https://github.com/baldbandit01/oikela/issues/36), [#39](https://github.com/baldbandit01/oikela/issues/39), [#62](https://github.com/baldbandit01/oikela/issues/62) |
| R-EXIT-001 | [#26](https://github.com/baldbandit01/oikela/issues/26), [#42](https://github.com/baldbandit01/oikela/issues/42), [#44](https://github.com/baldbandit01/oikela/issues/44), [#45](https://github.com/baldbandit01/oikela/issues/45), [#54](https://github.com/baldbandit01/oikela/issues/54) |
| R-HOSTED-001 | [#46](https://github.com/baldbandit01/oikela/issues/46), [#65](https://github.com/baldbandit01/oikela/issues/65) |
| F-BOOT | [#13](https://github.com/baldbandit01/oikela/issues/13), [#28](https://github.com/baldbandit01/oikela/issues/28), [#47](https://github.com/baldbandit01/oikela/issues/47) |
| F-IMAGE | [#48](https://github.com/baldbandit01/oikela/issues/48), [#50](https://github.com/baldbandit01/oikela/issues/50), [#65](https://github.com/baldbandit01/oikela/issues/65) |
| F-ENROLL | [#28](https://github.com/baldbandit01/oikela/issues/28), [#40](https://github.com/baldbandit01/oikela/issues/40), [#47](https://github.com/baldbandit01/oikela/issues/47), [#48](https://github.com/baldbandit01/oikela/issues/48), [#49](https://github.com/baldbandit01/oikela/issues/49), [#63](https://github.com/baldbandit01/oikela/issues/63) |
| F-MANAGE | [#23](https://github.com/baldbandit01/oikela/issues/23), [#26](https://github.com/baldbandit01/oikela/issues/26), [#58](https://github.com/baldbandit01/oikela/issues/58), [#63](https://github.com/baldbandit01/oikela/issues/63), [#68](https://github.com/baldbandit01/oikela/issues/68) |
| F-PEOPLE | [#30](https://github.com/baldbandit01/oikela/issues/30), [#37](https://github.com/baldbandit01/oikela/issues/37), [#38](https://github.com/baldbandit01/oikela/issues/38), [#62](https://github.com/baldbandit01/oikela/issues/62) |
| F-APPS | [#33](https://github.com/baldbandit01/oikela/issues/33), [#42](https://github.com/baldbandit01/oikela/issues/42), [#43](https://github.com/baldbandit01/oikela/issues/43), [#46](https://github.com/baldbandit01/oikela/issues/46), [#53](https://github.com/baldbandit01/oikela/issues/53) |
| F-IMPORT | [#44](https://github.com/baldbandit01/oikela/issues/44) |
| F-ADMIN | [#23](https://github.com/baldbandit01/oikela/issues/23), [#25](https://github.com/baldbandit01/oikela/issues/25), [#37](https://github.com/baldbandit01/oikela/issues/37), [#59](https://github.com/baldbandit01/oikela/issues/59) |
| F-UX | [#129](https://github.com/baldbandit01/oikela/issues/129), [#52](https://github.com/baldbandit01/oikela/issues/52), [#57](https://github.com/baldbandit01/oikela/issues/57) |
| N-SEC | [#23](https://github.com/baldbandit01/oikela/issues/23), [#27](https://github.com/baldbandit01/oikela/issues/27), [#30](https://github.com/baldbandit01/oikela/issues/30), [#37](https://github.com/baldbandit01/oikela/issues/37), [#39](https://github.com/baldbandit01/oikela/issues/39), [#40](https://github.com/baldbandit01/oikela/issues/40), [#41](https://github.com/baldbandit01/oikela/issues/41), [#50](https://github.com/baldbandit01/oikela/issues/50), [#54](https://github.com/baldbandit01/oikela/issues/54), [#58](https://github.com/baldbandit01/oikela/issues/58), [#59](https://github.com/baldbandit01/oikela/issues/59), [#62](https://github.com/baldbandit01/oikela/issues/62), [#65](https://github.com/baldbandit01/oikela/issues/65), [#67](https://github.com/baldbandit01/oikela/issues/67), [#68](https://github.com/baldbandit01/oikela/issues/68), [#69](https://github.com/baldbandit01/oikela/issues/69) |
| N-ROLLBACK | [#29](https://github.com/baldbandit01/oikela/issues/29) |
| N-RUNTIME | [#48](https://github.com/baldbandit01/oikela/issues/48) |
| N-REPRO | [#13](https://github.com/baldbandit01/oikela/issues/13), [#24](https://github.com/baldbandit01/oikela/issues/24), [#26](https://github.com/baldbandit01/oikela/issues/26), [#28](https://github.com/baldbandit01/oikela/issues/28), [#35](https://github.com/baldbandit01/oikela/issues/35), [#47](https://github.com/baldbandit01/oikela/issues/47), [#49](https://github.com/baldbandit01/oikela/issues/49), [#50](https://github.com/baldbandit01/oikela/issues/50), [#53](https://github.com/baldbandit01/oikela/issues/53), [#55](https://github.com/baldbandit01/oikela/issues/55), [#57](https://github.com/baldbandit01/oikela/issues/57), [#58](https://github.com/baldbandit01/oikela/issues/58), [#67](https://github.com/baldbandit01/oikela/issues/67), [#68](https://github.com/baldbandit01/oikela/issues/68), [#69](https://github.com/baldbandit01/oikela/issues/69) |
| N-ISOLATE | [#29](https://github.com/baldbandit01/oikela/issues/29), [#31](https://github.com/baldbandit01/oikela/issues/31), [#33](https://github.com/baldbandit01/oikela/issues/33), [#41](https://github.com/baldbandit01/oikela/issues/41), [#44](https://github.com/baldbandit01/oikela/issues/44), [#48](https://github.com/baldbandit01/oikela/issues/48), [#55](https://github.com/baldbandit01/oikela/issues/55), [#61](https://github.com/baldbandit01/oikela/issues/61) |
| N-OPS | [#129](https://github.com/baldbandit01/oikela/issues/129), [#25](https://github.com/baldbandit01/oikela/issues/25), [#31](https://github.com/baldbandit01/oikela/issues/31), [#32](https://github.com/baldbandit01/oikela/issues/32), [#34](https://github.com/baldbandit01/oikela/issues/34), [#36](https://github.com/baldbandit01/oikela/issues/36) |
| N-ACCESS | [#52](https://github.com/baldbandit01/oikela/issues/52) |
| F-SETUP-STATE | [#24](https://github.com/baldbandit01/oikela/issues/24) |
| F-SETUP-CORE | [#24](https://github.com/baldbandit01/oikela/issues/24) |
| F-SETUP-NET | [#28](https://github.com/baldbandit01/oikela/issues/28), [#29](https://github.com/baldbandit01/oikela/issues/29) |
| F-SETUP-ACCESS | [#27](https://github.com/baldbandit01/oikela/issues/27), [#30](https://github.com/baldbandit01/oikela/issues/30) |
| F-SETUP-PROTECT | [#32](https://github.com/baldbandit01/oikela/issues/32), [#61](https://github.com/baldbandit01/oikela/issues/61) |
| F-SETUP-APPS | [#43](https://github.com/baldbandit01/oikela/issues/43) |
| F-SETUP-LAKE | [#88](https://github.com/baldbandit01/oikela/issues/88), [#23](https://github.com/baldbandit01/oikela/issues/23), [#24](https://github.com/baldbandit01/oikela/issues/24), [#13](https://github.com/baldbandit01/oikela/issues/13), [#40](https://github.com/baldbandit01/oikela/issues/40) |
| F-SETUP-UX | [#52](https://github.com/baldbandit01/oikela/issues/52) |
| N-DEV-LIFECYCLE | [#49](https://github.com/baldbandit01/oikela/issues/49), [#55](https://github.com/baldbandit01/oikela/issues/55) |

December 17 addendum. The [Six-Month Test](../six-month-test.md) refines
R-NONTECH-001, F-UX and N-OPS. [Household independence](../decisions/adr-household-independence.md)
maps recovery and exit to existing work. No additional registered IDs or
acceptance credit. Keep #70 and its original evidence separate.

## What the implementation demonstrates

- Core-only and managed private household lab profiles demonstrate real owner sign-in, first backup/restore and independent recovery. Current management links still depend on the workstation loopback tunnel; ongoing management and second-device trust remain gaps.
- DNS-01, staged certificates, local renewal and provider-address input exist. Standard-client public trust, assignment authority, mobile access and provider outage/exit require separate evidence and decisions.
- Backup receipts and clean archive/database replay exist. Full replacement rebind, latest recoverable point from an old receipt and physical source loss remain distinct outcomes.
- The resident controller is a modular Go service with protected files and a narrow transactional reference state. One linked administrator, reference-string drift and current Compose placement do not settle multi-person lifecycle, succession, broad managed history or app/storage isolation.
- Optional Photos has a real install/upload/archive scenario. Native capture, application replacement, provider migration and external Photo Import still have independent gates. Incus #3 / draft #5 and Oikela Connect research retain their research status.
- GitHub private-alpha packaging, immutable delivery, source rebuilds and standalone Windows/Linux setup are implemented. Physical enrollment, real service recovery, intended participant acceptance and public/stable clearance are not established by hosted checks.

## Additional review coverage

Concurrent review found more specific work without changing approved scope: recovery receipt #56; slow-start/credential boundaries #64; Photos backup disruption/storage pressure #66; continuous minimum ownership qualification #70 (retaining next-day clean-device use); accepted sequencing decision #71; public-readiness prerequisites #72–#77; nightly qualification #78–#85. These are linked into native parents and the index. They refine the broader outcomes rather than authorize product implementation.

The dated [status](../status.md), [requirement register](../requirements.md), [roadmap](../roadmap.md) and [decision register](../decisions/README.md) retain durable authority. Proposed storage, provider, trust and succession changes remain owner decisions. The #71 sequencing decision is accepted; its separate #70 demonstration remains open. See [operating guide](operating-guide.md) for refinement and Project handling.

## Minimum ownership sequencing reconciliation (2026-12-12)

Reconciled against main `e80e736098b7b652898edbb3e8aef706b04be0d1` under the
direct owner assignment. The [accepted ADR](../decisions/adr-minimum-household-ownership.md)
and [acceptance mapping](../requirements.md#minimum-ownership-qualification-sequence-owner-approved-2026-12-12)
add #70's continuous journey to F-SETUP-CORE, F-SETUP-APPS, F-PEOPLE,
R-BACKUP-002, R-CONFIGREC-001, R-EXIT-001 and F-IMPORT coverage. Existing owning
issues and the then-current 38-ID inventory were unchanged by #71. It conferred no certification. #70 reuses #35/#38/#43 and narrow #45 evidence; #44 retains #43 and
adds #70 for household-scale qualification, leaving disposable importer
experiments independent. #70 does not require #44. This
reconciliation supplies documentation evidence only, not household acceptance.
