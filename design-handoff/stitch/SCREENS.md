# Oikela journeys and screens

Use [DESIGN.md](DESIGN.md) for visual direction and [PRODUCT.md](PRODUCT.md) for product scope. Screen names, groupings, navigation labels and compositions below are **proposals for Stitch review**. Evidence labels describe the underlying capability. Treat all prototype records and situations as fictional.

## Roles and navigation requirements

- **Installer or operator.** Enter through the trusted browser handoff. See the current step, the last completed check, and a safe way to recover when setup is interrupted. Review the exact changes and their scope before approval.
- **Administrator.** Enter through authorized sign-in or the independent local recovery path. Find environment health, pending work, workloads, protection and account access. Keep provider details available in context. Enforce access at the action boundary, including when an administrator link is opened directly.
- **Household member.** Enter through an invitation or household sign-in once that capability is ready. Navigate by everyday capabilities. Household identity alone cannot grant controller administration. Show actionable help for unavailable services without exposing privileged controls.
- **Authorized successor.** Use a dedicated, authorized recovery journey that survives the original administrator's absence. The future succession policy determines eligibility and proof.

**Proposed navigation.** Keep claim and setup outside the signed-in shell. For the operator prototype, try **Overview**, **Workloads** and **Settings**, with account and sign-out reachable throughout signed-in flows. Give an ongoing operation a stable detail destination that can be reopened. For future household prototypes, try **Home**, capability entry points such as **Photos**, and **Account**. Keep setup, recovery and household navigation distinct. Show current location and preserve the reviewed state on back, reconnect and resume when safe.

## Representative screens

| Journey and role | Capability status | Proposed screens and interactions |
|---|---|---|
| Claim controller · installer | Prepared-site trial demonstrated. Interrupted and unconfigured-site flows need qualification. | **Claim Oikela → Set up administrator → Continue to site setup.** Show which step was verified and what remains. Include an expired or already-used claim with a safe restart path. |
| Connect a site · administrator | Scoped site setup exercised on a prepared site. Missing-prerequisite path remains a roadmap gate. | **Site readiness → Review connection → Connection result.** Start from discovered choices. Explain unavailable storage or networking and which check must pass. Separate observation from permissions to change the site. |
| Create a workload · administrator | Scoped fresh VM created and verified in a prepared-site trial. Full VM and container lifecycle qualification remains open. | **Workloads → Plan placement and storage → Review → Operation detail → Workload detail.** Summarize the artifact, reserved resources and scope before approval. Show the current check, elapsed time, failure reason, retry or resume, and what remains unverified. Verify existing state before retrying a partial operation. |
| Sign in and recover · administrator | Local recovery exercised. Linked administrator sign-in and household denial verified in isolation. | **Sign in → Overview**, with **Local recovery** available independently. Include a provider-unavailable state, authorization denial, sign-out and expired session. |
| Manage, update and reconcile · administrator | Drift proven locally and updates exercised in an isolated rehearsal. Integrated lifecycle is M3/M7. | **Overview → Workload detail → Review detected change → Adopt / Restore / Detach → Outcome.** Explain consequences and preserve unknown settings. In **Updates**, review available changes, show progress, and distinguish success from rollback and pending verification. |
| Set up and use Photos · administrator and household member | The December 7, 2026 brief recorded M4 as on hold pending prioritization after M3. See [current Photos evidence](../../docs/status.md) and [M4 acceptance criteria](../../docs/roadmap.md). | **Set up Photos → Review prerequisites and protection → Verify access → Open Photos.** Show who can access it, whether remote use is verified, and what is protected. Continue into the independent Photos app for daily use. |
| Import an existing library · household member or authorized operator | M5 roadmap. Separate import work provides development evidence only. | **Choose source and destination → Review import → Track progress → Read report.** Explain source preservation, duplicates, album and metadata results, partial completion and safe resume. |
| Invite people and onboard a device · organizer and household member | M6 roadmap. Delegation model remains open. | **People → Invite → Accept invitation → Home → Use Photos away from home.** Make permissions clear, handle expired invitations and prove access from the intended device. |
| Protect, restore, export and hand over · administrator or successor | Production protection is required. Complete lifecycle is M7 roadmap. | **Protection → Verify restore**, **Export and detach → Review → Outcome**, and **Recover administration**. Show last verified recovery, expected restore point and limitations. Keep a usable export and independent recovery path visible. |

## First prototype pass

Prototype the installer and administrator path first, from claim through a reviewed workload plan to a verified result. Include a missing prerequisite, an interrupted operation and independent recovery sign-in. This slice tests the immediate design need while preserving space for the household experience. A separate future storyboard can test the household path from invitation to opening Photos. Mark its screens as roadmap throughout the prototype.

Review the prototypes at narrow and wide sizes, in both themes and by keyboard. In each state check that the person can tell where they are, what actually happened, whether their data or access is affected, and which safe action is available. Check long labels, empty and loading states, stale or partial results, denied access and recovery from interruption.
