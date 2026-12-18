# Product constitution

Oikela enables ordinary people to own and control their digital lives with the
convenience of mainstream consumer ecosystems. Integrate existing independent
open-source applications. The primary user should not need systems administration
skills. The original [discovery draft](../brand/reference/Product-discovery-draft-original.md)
preserves exact requirements, rationale and open questions (§9, §11, §24–26).

- It just works. Routine technical complexity is the platform's responsibility.
- It is protected. Protection is integral to managed production readiness.
- It is yours. Users can inspect, modify, extend, export, migrate, detach and leave.
- Personal ownership survives changes of login, operator and household.
  Membership, custody and administration alone confer no personal rights.
  See the [Class C decisions](product-specification.md#appendix-i--individual-ownership-and-contracts).
- Free means free. Safe ownership capabilities must remain available without a paid tier.
- No economic lock-in. Hosted offerings must preserve self-managed viability and exit.
- Ownership must not require vigilance. Automate safe maintenance and recovery.
- Consumer-grade convenience is the standard.
- No indispensable administrator. Authorized succession must remain possible.
- Unknown configuration is not automatically invalid. Respect owner changes.
- Abstraction without deception. Communicate actual risk and protection accurately.

| Requirement | Status and outcome |
|---|---|
| R-DOMAIN-001, R-DNS-001 | Required stable namespace and managed DNS for production. The [approved clarification](product-specification.md#r-domain-001--domain-required) allows private access without household ownership of a public domain. |
| R-BACKUP-001, R-BACKUP-002 | Require [independent protection off the primary pool](decisions/adr-storage-protection.md) for production. Actively operate, validate and verify recovery. |
| R-SECRETS-001, R-UPGRADE-001 | Non-negotiable built-in secrets management and tested upstream promotion. |
| R-NONTECH-001 | Non-negotiable nontechnical normal operation. |
| R-CONFIGREC-001, R-REMOTE-001 | Decided capabilities: recover managed configuration independently; prove end-to-end remote access. |
| R-PORTABILITY-001, R-PROVIDER-001 | Required direction, implementation open: portable infrastructure and replaceable providers. |
| R-SUCCESSION-001 | Decided administrative continuity; security model open. |
| R-EXIT-001 | Non-negotiable export, migration, detachment and exit without artificial penalty. |
| R-HOSTED-001 | Future offering principle; economics open, self-managed viability and migration preserved. |

Security is foundational. Preserve least privilege, trust boundaries, source data,
recovery and truthful qualification. Experimental narrow slices can demonstrate
partial capability with limits visible. The product owner owns changes to these commitments.

## Open-source continuity

Oikela remains open source. The complete self-managed product must provide safe administration, protection, recovery, portability, succession and exit without a paid tier. Official commercial operations may charge for services, infrastructure or support. All first-party software developed specifically to deliver, administer or operate the Oikela ecosystem, including official commercial fleet and management tools, must remain open source.

Independent providers may compete and choose their own terms for separately developed products, subject to the licenses of any material they use. They need no special permission from the project merely to compete. These commitments do not require disclosure of household data, production credentials or unrelated internal business systems. Contributors retain their rights. No mandatory copyright assignment or exclusive relicensing grant applies.
