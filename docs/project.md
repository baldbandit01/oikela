# Where decisions live

Oikela helps households set up, use, protect, recover and move their digital lives
without depending on a single administrator. Ordinary household operations should
be usable without systems administration knowledge. Independent applications and
providers remain replaceable. Users retain control over their data and environment,
including exit.

## Documentation map and authority

| Question | Source |
|---|---|
| What must Oikela do, for whom and why? | [Living specification](product-specification.md). Preserve requirements, rationale, journeys and their recorded decision status. |
| What principles endure? | [Constitution](product-constitution.md), a concise summary of the specification. |
| How do we know a requirement is met? | [Requirements register](requirements.md) links IDs to acceptance and evidence. |
| What is the direction and sequence? | [Strategy](product-strategy.md) owns outcomes. [Roadmap](roadmap.md) owns dependencies. GitHub Issues track actual work. |
| What works today? | [Status](status.md) summarizes tested scope. [Qualification](controller-enrollment-lab.md) records conditions and remaining gaps. |
| What technical choices bind us? | [Decisions](decisions/README.md) and [control plane](control-plane-design.md). The [reference architecture](architecture.md) illustrates one profile. |
| How should it look and behave? | The [brand](../brand/README.md) governs identity. Approved experience decisions, design systems and references govern the frontend within their approved scope, including Direction D and the five-stage onboarding journey. The [experience record](resident-controller.md#m1-guided-setup) identifies the scope and evidence. |
| How do we change and ship it? | [Contributing](../CONTRIBUTING.md), [engineering](development.md), [release policy](release-policy.md) and [packaging guide](releases.md). |

## Apply decisions to the work

The living specification governs product requirements, their rationale and
their recorded status. The project owner approves changes to product
commitments, approved design or architecture, durable trust boundaries,
and documentation authority. The contribution policy covers routine work and repository
integration. The applicable environment owner governs operations on that
environment.

Apply each record within its scope. Accepted requirements and decisions
govern the affected work. A proposal, example, implementation or rehearsal
supplies evidence and does not by itself establish approval or support.
If an approved decision supersedes an earlier provision, update the
specification or design source and affected summaries together. Preserve
requirement and decision IDs, rationale, journeys and supersession. Escalate
a material conflict to the project owner while continuing unaffected work.

Start with the assignment, current status and the requirements, journeys,
approved design and ADRs affecting the change. For work crossing a product
boundary, consult the applicable foundational specification sections on
intended household outcomes, ownership, attention, consumer interaction and
success. Technical acceptance and household usability require their own
evidence. Routine edits consult the material needed to preserve those
boundaries.

Private access needs a stable namespace and trusted HTTPS. Household ownership of a public domain and installation of Photos are optional for core onboarding. See the [onboarding decision](decisions/adr-onboarding-refinement.md).
