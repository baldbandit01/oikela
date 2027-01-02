# Open-Source Personal Digital Ecosystem

## Product Vision & Requirements

**Draft 0.1.0**
**August 2026**

**Status:** Discovery Draft
**Purpose:** Establish the product vision, requirements, principles, known constraints, observed pain points, and unresolved questions for an open-source ecosystem that makes ownership of a person's digital life as effortless as today's major consumer technology ecosystems.




> **“I don't understand this. I don't know how to do it. But I'm tired of giving away my life as the price of being able to have my content.”**

That is the problem.

## Managed family hosting amendment · December 23, 2026

The owner approved [managed family hosting](decisions/adr-managed-family-hosting.md) for v1. A trusted operator supplies two dedicated machines with fresh Debian 13 and approves the resources. Oikela installs and manages Incus and OpenZFS. From a browser the operator can create independent homes, give them space, see what is protected and recover from interruptions. Oikela provisions itself and operates the internal network and separate storage. A household can use a private home without operating a server, delegate care, change administrators and leave with its data. An owner may finish setup with no optional applications. The [requirements register](requirements.md#managed-family-hosting) defines observable outcomes. Preserve the discovery record and broader long-term goals below.

## North Star

**The user should not have to care how it works. It just has to work.**

The platform must reproduce the convenience, reliability, integration, and invisibility people expect from major consumer technology ecosystems without requiring them to surrender ownership of their digital lives.

A person should be able to move away from a corporate ecosystem without becoming a systems administrator.

After migration, they should be able to stop thinking about the infrastructure.

They take a picture.

It appears in Photos.

It is backed up.

It is backed up again if they choose an additional level of protection.

It is available on their phone, computer, and other authorized devices.

They can share it.

Their family can access what has been shared with them.

Updates happen safely.

Certificates renew.

Backups are checked.

Failures that can be resolved automatically are resolved automatically.

And the user gets on with their life.

**If ownership requires the normal user to routinely care about how any of this works, the product is not finished.**




# 1. Purpose of This Document

Draft 0.1.0 is a discovery document.

It is not an implementation specification, final architecture, roadmap, commitment to particular upstream applications, or promise of a particular technology.

It captures:

- the human problem being addressed;
- the product we believe should exist;
- the users for whom it should exist;
- the principles that constrain its design;
- requirements already considered non-negotiable;
- requirements whose outcomes are understood but implementations remain open;
- representative user journeys;
- known pain points observed while assembling similar environments manually;
- major security, recovery, portability, and continuity concerns;
- and questions we do not yet know how to answer.

Early versions of this document should preserve uncertainty rather than manufacture precision.

Requirements may initially expand as additional users, contributors, maintainers, designers, architects, security specialists, and implementers expose missing considerations.

Later versions may contract substantially as seemingly independent problems are understood as manifestations of common underlying requirements.

The goal of Draft 0.1.0 is not to know everything.

The goal is to accurately describe what we currently know, explicitly identify what we do not know, and give other people enough information to challenge both.

References to existing open-source projects throughout discovery are examples of existing capabilities or potential providers. Unless explicitly stated otherwise, they are not permanent technology selections.




# 2. The Human Problem

The open-source community has already solved an extraordinary number of individual consumer technology problems.

Open-source applications exist for:

- photos;
- files;
- document editing;
- calendars;
- contacts;
- notes;
- recipes;
- media;
- password management;
- identity;
- home automation;
- private networking;
- communication;
- backup;
- and many other capabilities.

The fundamental problem is increasingly not:

**“Does an alternative exist?”**

The problem is:

**“How the hell does a normal person use all of this?”**

Today, leaving a major corporate technology ecosystem frequently requires becoming a systems administrator or permanently depending on someone who is one.

A person may need to understand some combination of:

- Linux;
- containers;
- databases;
- reverse proxies;
- TLS certificates;
- DNS;
- domains;
- NAT;
- CGNAT;
- firewalls;
- VPNs;
- identity providers;
- OIDC;
- storage;
- object storage;
- backup engines;
- networking;
- application configuration;
- secrets;
- upgrades;
- compatibility;
- disaster recovery;
- and application-specific migration tooling.

That is not a reasonable prerequisite for owning one's digital life.

The target user does not want a new hobby.

They want their pictures.

They want their files.

They want their calendar.

They want their recipes.

They want their documents.

They want their digital life.

And they increasingly may prefer that ownership of those things not require surrendering enormous amounts of information about themselves to a small collection of corporations.

But they also do not want to care about infrastructure.

**That is the gap this project exists to close.**




# 3. Product Vision

The project will create an open-source personal digital ecosystem from existing independent open-source applications.

It will not attempt to replace mature open-source applications simply because they were developed independently.

Instead, it will provide the connective product layer around them.

That layer will make independent products behave like parts of one coherent consumer ecosystem.

The platform should eventually provide common capabilities including:

- installation;
- infrastructure enrollment;
- application orchestration;
- identity;
- users;
- groups;
- authorization;
- networking;
- secure remote access;
- ingress;
- domains;
- DNS;
- certificates;
- secrets;
- storage;
- backup;
- recovery;
- migration;
- export;
- application lifecycle management;
- compatibility management;
- monitoring;
- branding;
- common navigation;
- configuration history;
- administrative continuity;
- and portability.

The underlying applications remain independent projects.

They should continue operating independently wherever technically possible.

The orchestration layer exists to make them work together.

It should not become a prerequisite for owning the user's own environment.




# 4. Primary User

The primary user wants to own their digital life without taking on a systems
administration job. Design the same guided experience for two people.

- **An owner unfamiliar with administration** can use everyday apps and follow a
  wizard. When a drive fills up, they want to understand what is safe and which
  choice will give them more space.
- **A technically capable owner who declines routine administration** could
  replace a drive or diagnose a network fault. They may keep paying for an
  existing service if ownership means spending weekends maintaining it.

The first owner sets the comprehension bar. The second exposes work that a
skilled tester might do without mentioning it. Both must be able to decline
advanced controls and get the same protection. An enthusiast may inspect,
customize, export or detach by choice. Keep that freedom without making
enthusiast behavior the default.

People can change their appetite for maintenance over time. Ability, willingness
and authority are independent. An expert household member gains no administrative
rights through skill. A successor needs explicit authority even if they helped
set up the household. These are design hypotheses to validate under §31.

They may know how to:

- install an app;
- create an account;
- scan a QR code;
- follow a setup wizard;
- buy a domain when guided through the process;
- connect an external drive;
- select a storage plan;
- invite a family member;
- or click a button that says “Move my photos.”

They should not need to know what:

- Docker;
- Kubernetes;
- PostgreSQL;
- OIDC;
- WireGuard;
- reverse proxy;
- TLS;
- A record;
- CNAME;
- API token;
- object storage;
- subnet;
- NAT;
- or YAML

means.

And they should not have to learn.

Designing for someone acting as a technical administrator, developer, architect
or contributor is a separate concern. The same person may want a completely
ordinary household experience at home.

When they choose to customize, they already have tools.

They have source code.

They have configuration files.

They have shells.

They have Git.

They can modify whatever they want.

The consumer product should not become a generalized infrastructure-management console merely because technical users may want to customize their environments.




# 5. The Mom Test

Every major user-facing decision should be evaluated against a simple question:

**Could a motivated but nontechnical person successfully do this without needing a technically sophisticated family member?**

More specifically:

- Can they install it?
- Can they understand what it is asking?
- Can they migrate their existing data?
- Can they invite another person?
- Can they use it away from home?
- Can they understand whether their data is protected?
- Can they respond when something genuinely requires attention?
- Can they replace failed hardware?
- Can they recover their environment?
- Can another authorized person take over if the original administrator is unavailable?
- Can they leave?
- Can they do all of those things without learning infrastructure terminology?

Usability testing should not teach the user how to complete the task.

Give the user a goal.

Watch what happens.

Where they stop is a problem.

Where they become confused is a problem.

Where they become afraid that clicking something will destroy their data is a problem.

Where they need to ask what a word means is potentially a problem.

Where they need the technically sophisticated person standing beside them to intervene is a problem.

The user's confusion is not evidence that the user needs training.

It is evidence that the abstraction may be incomplete.




# 6. North Star Experience

The competitive experience is not “good for self-hosting.”

The competitive experience is the consumer technology ecosystem people already use.

The user should experience:

**Take picture → picture exists.**

Not:

Take picture → remember to upload → check server → verify backup → inspect storage → troubleshoot sync.

Likewise:

**Create document → document exists.**

**Add calendar event → calendar event exists.**

**Save file → file exists.**

**Invite family member → family member can use the appropriate services.**

**Leave home → services still work.**

The migration from a corporate ecosystem should primarily be a change in destination and ownership, not a permanent increase in cognitive burden.

The system should reproduce the expectation users have already learned:

**I do the thing. The technology handles everything else.**




# 7. Product Model: An Ecosystem Built Backwards

Traditional technology ecosystems often begin with a platform and expand into applications.

This project begins with independent applications and works backward.

The applications already exist.

The goal is to build the shared ecosystem around them until the seams become increasingly irrelevant to the normal user.

This means independent projects may:

- use different programming languages;
- have different databases;
- expose different APIs;
- use different configuration mechanisms;
- support different identity standards;
- have different deployment models;
- expose different backup mechanisms;
- support different branding capabilities;
- and evolve on different schedules.

That inconsistency is not the user's problem.

It is the integration layer's problem.




# 8. Capabilities Are Stable; Providers Are Replaceable

The product should distinguish between a **capability** and the **provider** implementing that capability.

Examples:

**Photos** is a capability.

A particular photo-management application is a provider.

**Identity** is a capability.

A particular identity platform is a provider.

**Private Access** is a capability.

A particular mesh-networking or VPN product is a provider.

**Backup** is a capability.

A particular backup engine, NAS, object-storage provider, external drive, or combination may participate in providing it.

**Compute** is a capability.

A home server, VPS, hosted environment, or distributed combination may provide it.

The normal user should primarily interact with capabilities.

The platform handles providers.

Provider choices may change over time.

The ecosystem should not define “Photos” as permanently synonymous with one application.

Where practical, the platform should support migration between providers without requiring the user to manually reconstruct the capability.




# 9. Product Constitution

## 9.1 It Just Works

Technical complexity is the platform's problem.

Routine operation must not require:

- SSH;
- command-line administration;
- manual configuration-file editing;
- certificate management;
- DNS administration;
- identity-provider configuration;
- database administration;
- or manual cross-application integration.

## 9.2 It Is Protected

A service that is operational but has no valid backup strategy is not fully healthy.

Backup is part of deployment and operation, not an optional afterthought.

## 9.3 It Is Yours

Users retain control over their environment.

They may:

- inspect it;
- modify it;
- extend it;
- export from it;
- migrate it;
- detach management;
- fork it;
- or leave entirely.

The orchestration layer must not intentionally create dependency on itself.

## 9.4 Free Means Free

Capabilities necessary for safe ownership must not be artificially withheld behind a paid tier.

## 9.5 No Economic Lock-In

A future hosted service may charge for infrastructure and operation.

It must not derive its value from making self-hosting intentionally worse or departure intentionally painful.

## 9.6 Ownership Must Not Require Vigilance

The system should perform routine:

- maintenance;
- monitoring;
- backup;
- validation;
- retries;
- certificate management;
- updates;
- rollback;
- and recoverable remediation

without requiring regular human attention.

## 9.7 As Easy as the Corporate Alternative

Users should not have to accept a meaningfully worse everyday experience as the price of ownership.

## 9.8 No Indispensable Administrator

The environment must not become permanently stranded because the person who established it becomes unavailable, incapacitated, or dead.

## 9.9 Unknown Does Not Mean Invalid

Configuration is not automatically wrong merely because the orchestration layer did not create it.

## 9.10 Abstraction Without Deception

Complexity may be hidden.

Risk may not.

The platform must explain meaningful protection, availability, and recovery limitations accurately.




# 10. Attention Is a Failure Budget

Human attention should be treated as a scarce operational resource.

A healthy environment should ideally require no routine administrator intervention.

The platform may perform hundreds of operations without notifying the user:

- backups;
- backup retries;
- certificate renewals;
- health checks;
- application updates;
- database maintenance;
- configuration reconciliation;
- network recovery;
- DNS changes;
- storage validation;
- or automatic rollback.

The user should not care that these happened if they completed safely.

A normal user should be interrupted only when the system cannot safely resolve a condition without:

- a decision;
- new information;
- physical intervention;
- payment;
- replacement hardware;
- or another action only the user can perform.

Success should eventually be measurable partly through:

**How rarely does a normal administrator need to interact with the administration interface?**

Count the work outside the interface too. A family member who renews a certificate,
a support engineer who silently restarts a service and an owner who replaces an
expired credential all spent time keeping the home running. A quiet dashboard
can hide failure. Confirm outcomes independently under Appendix H.




# 11. Hard Requirements

## R-DOMAIN-001 — Domain Required

**Status: DECIDED / NON-NEGOTIABLE**

A managed production environment requires a domain.

The platform is not required to support normal production operation based solely on an unstable public IP address.

A stable namespace is foundational to identity, routing, portability, recovery, and understandable service addressing.

The platform should guide the user through acquiring or connecting an existing domain.

**Owner clarification (2026-12-09):** a stable household namespace remains
required, but private access does not require the household to purchase or own
a public domain. Local-only and private remote access are independent of
public exposure. The default experience must use trusted HTTPS in standard
browsers and supported native apps without manual CA installation. Addressing,
private DNS, connectivity, issuance, renewal and recovery must be designed and
qualified together. See [onboarding refinement decision](decisions/adr-onboarding-refinement.md).




## R-DNS-001 — Managed DNS

**Status: DECIDED / NON-NEGOTIABLE**

The platform must provide appropriate authoritative or delegated DNS management.

Where a registrar or DNS provider exposes an API, the user should be able to provide appropriate credentials and allow the platform to manage required records.

Normal users should not manually create and maintain DNS records for individual services.




## R-BACKUP-001 — Backup Required

**Status: DECIDED / NON-NEGOTIABLE**

A managed production environment may not complete normal setup with zero backup protection.

At least one valid backup destination must be configured. Under the
[storage and protection decision](decisions/adr-storage-protection.md),
verify an encrypted, separately addressable recovery point outside the
primary physical pool and preserve independent recovery access. A same-pool
copy alone cannot satisfy this requirement, even on a separate compute host.

The target user may not understand the consequences of operating without backup. Making ownership accessible includes establishing a minimum recoverability baseline.

The platform does not guarantee durability beyond the protection strategy selected by the user.

A user may choose a weaker strategy after being clearly informed of its limitations.




## R-BACKUP-002 — Backup Must Be Operated, Not Merely Configured

**Status: DECIDED CAPABILITY**

The platform must not consider the existence of a configured backup destination sufficient.

It should, where technically practical:

- schedule backups;
- execute backups;
- detect failures;
- retry appropriate failures;
- monitor destination availability;
- monitor capacity;
- validate backup health;
- verify recoverability;
- and notify the user only when intervention is required.

Ownership must not require the user to remember to back up their data.

Enforce core reserves and preserve essential operations during optional
workload failure within qualified conditions. With healthy core and backup
dependencies, a failed app capture must still allow new core protection.
Preserve the last verified point, report exclusions and distinguish capture
from verification. Bound routine interruption independently of accumulated
media. Check compatibility and authorization before combining points.
See the [approved outcomes](decisions/adr-storage-protection.md).




## R-SECRETS-001 — Built-In Secrets Management

**Status: DECIDED / NON-NEGOTIABLE**

Secrets management must be built into the platform.

Normal users should not manually create, distribute, copy, or rotate service secrets.

Authorized technical administrators may inspect or retrieve secrets where appropriate and securely permitted.




## R-UPGRADE-001 — Tested Upstream Releases

**Status: DECIDED / NON-NEGOTIABLE**

Upstream releases must not be automatically promoted to normal managed environments merely because an upstream project published them.

Releases must pass appropriate compatibility and upgrade testing before normal managed deployment.

Users who intentionally choose unapproved releases may do so through direct modification or other technical mechanisms, but those versions exist outside the managed compatibility guarantee.




## R-NONTECH-001 — Nontechnical Normal Operation

**Status: DECIDED / NON-NEGOTIABLE**

Normal:

- installation;
- onboarding;
- user administration;
- application selection;
- daily use;
- backup;
- updates;
- remote access;
- monitoring;
- and routine recovery

must not require systems-administration knowledge.

A capable owner must also be free to decline routine technical work. Offer
plain-language outcomes and safe defaults. Explain costs, risks, exclusions
and choices with real consequences. Make technical details available on
request. Evaluate the first attempt under §5 and ongoing effort under Appendix H.




## R-CONFIGREC-001 — Configuration Recovery

**Status: DECIDED CAPABILITY / STORAGE METHOD OPTIONAL**

The platform must support recovery of sufficient managed configuration to reconstruct an environment.

Configuration recovery is separate from user-data backup.

Users may choose where recovery material is stored.

The project may offer an optional encrypted configuration-recovery service.

The user may decline that service.




## R-REMOTE-001 — Remote Access Is End-to-End

**Status: DECIDED CAPABILITY**

Remote access is not complete merely because network connectivity exists.

The user must be able to use the service from the remote endpoint.

If a client application is required, the onboarding experience must guide the user through:

1. obtaining the application;
2. installing it;
3. authenticating;
4. enrolling the device;
5. configuring required connectivity;
6. and validating that access works.

The user should not manually configure tunnels, routes, keys, endpoints, or network topology during normal onboarding.




## R-PORTABILITY-001 — Infrastructure Portability

**Status: PRODUCT REQUIREMENT / IMPLEMENTATION OPEN**

The environment should support movement of capabilities among supported:

- home infrastructure;
- VPS infrastructure;
- hosted infrastructure;
- hybrid environments;
- and multi-node environments

without requiring manual reconstruction.

Infrastructure placement should be deployment state.

It should not define the user's identity or ownership.




## R-PROVIDER-001 — Provider Independence

**Status: PRODUCT REQUIREMENT / IMPLEMENTATION OPEN**

User-facing capabilities must not be unnecessarily coupled to one underlying application.

The architecture should permit provider substitution and, where feasible, migration while preserving relevant:

- data;
- metadata;
- identity;
- permissions;
- relationships;
- and user intent.




## R-SUCCESSION-001 — Administrative Continuity

**Status: DECIDED REQUIREMENT / SECURITY MODEL OPEN**

Continued operation and recovery must not permanently depend on the availability of the original administrator.

Owners must be able to establish appropriate successor administration without simply sharing the original administrator's personal password.

The exact security and trust model remains open.




## R-EXIT-001 — Exit and Detachment

**Status: DECIDED / NON-NEGOTIABLE**

Users must be able to:

- export their data;
- migrate supported capabilities;
- detach the orchestration layer;
- and leave the ecosystem

without artificial penalties.

Underlying applications should remain independently operable wherever technically practical.




## R-HOSTED-001 — Hosted Service Without Captivity

**Status: PRINCIPLE / FUTURE OFFERING**

A future hosted service may provide infrastructure and operational convenience.

Its existence must not cripple the self-managed version.

Migration between hosted and self-managed environments must remain a product goal.

The project should optimize a future hosted offering for sustainability rather than extraction.
A complete self-managed path must remain available even if no such service launches.

Pricing and operating economics are intentionally unresolved.




# 12. Backup, Protection, and Risk

Backup is mandatory.

A particular level of redundancy is not.

Users may select supported protection strategies appropriate to their cost, infrastructure, and risk tolerance.

For example:

**Primary copy only**

Not permitted as a normal managed configuration.

**Primary copy + snapshot on the same pool**

Useful for some mistakes. Losing that pool loses both copies, so this alone
does not qualify for managed production.

**Primary copy + local external backup**

Protects against some storage failures.

May not protect against:

- theft;
- fire;
- flood;
- simultaneous hardware destruction;
- or physical loss of the location.

**Primary copy + off-site backup**

Provides stronger protection against local disaster.

May introduce:

- recurring cost;
- third-party dependency;
- bandwidth requirements;
- and provider-specific availability guarantees.

**Additional redundant protection**

May provide still greater durability.

The UI must explain these differences in terms normal people understand.

It should not require them to understand storage architecture.

The platform must not imply that a single home server and USB drive provide the same durability characteristics as a hyperscale cloud platform.

The user's ownership model changes who controls the data.

It does not suspend physics.




# 13. Configuration Recovery

Data backup answers:

**“Where is my data?”**

Configuration recovery answers:

**“How do I rebuild the thing that knows what to do with my data?”**

A complete recovery flow should eventually be capable of:

1. establishing replacement infrastructure;
2. bootstrapping the platform;
3. authenticating the recovery operation;
4. restoring managed configuration;
5. recovering protected secrets as permitted by the recovery model;
6. reconstructing networking;
7. reconstructing DNS;
8. redeploying applications;
9. restoring identity and authorization;
10. reconnecting storage and backup;
11. restoring user data;
12. and validating the resulting environment.

The long-term desired experience is:

**Obtain replacement infrastructure → bootstrap → authenticate → Recover My Setup.**

Not:

**Find the person who remembers how all 37 services were configured.**




# 14. Representative User Journeys

## 14.1 I Want to Start

The user:

1. learns the minimum resources required;
2. selects or identifies supported infrastructure;
3. connects a domain;
4. runs a minimal bootstrap operation;
5. opens a web installer;
6. answers understandable questions;
7. establishes backup;
8. creates the initial administrator;
9. and reaches a working environment.

**Owner clarification (2026-12-09):** setup concludes with a fully operational
core platform, including verified connectivity, permanent owner authentication
and authorization, storage, required backup protection and restoration,
independent recovery and retirement or restriction of temporary setup access.
Zero optional applications is a valid completed home. Application installation,
including Photos, follows onboarding and has independent lifecycle, protection
and failure/recovery gates. See [onboarding refinement decision](decisions/adr-onboarding-refinement.md).

The initial script should primarily bootstrap the web-based installation and orchestration experience.

It should not itself become a massive interactive systems-administration script.




## 14.2 I Want My Photos Back

The user selects Photos.

The platform should guide them through:

1. identifying their current source;
2. obtaining data from that source;
3. importing the data;
4. preserving meaningful metadata;
5. handling duplicates;
6. validating migration;
7. establishing ongoing automatic photo capture;
8. establishing backup;
9. and verifying remote access.

The end state is:

**Take picture → picture appears.**




## 14.3 I Want My Family Here

The administrator should be able to:

1. create or import people;
2. create understandable groups;
3. assign access;
4. send invitations;
5. allow users to onboard themselves;
6. and reuse common identity across applications wherever providers permit.

Normal users should not create separate accounts manually in every application.




## 14.4 I Want Access Away From Home

The platform determines or asks for the minimum information necessary to establish remote connectivity.

Where appropriate, it should:

- detect networking constraints;
- account for NAT or CGNAT;
- establish secure connectivity;
- configure routing;
- provide or configure ingress;
- direct the user to required client software;
- enroll the endpoint;
- authenticate the user;
- and validate access.

The user should not need to understand why any particular networking mechanism was required.




## 14.5 I Want Another Service

The user selects a capability.

For example:

**Recipes**

The platform handles applicable:

- provider deployment;
- dependencies;
- storage;
- identity;
- authorization;
- networking;
- ingress;
- DNS;
- certificates;
- backup;
- monitoring;
- branding;
- and lifecycle management.

The user gets Recipes.




## 14.6 I Bought Another Computer or Server

The user should be able to enroll supported additional infrastructure.

The platform may then allow supported capabilities to be:

- assigned;
- distributed;
- replicated;
- or moved

without requiring manual reconstruction.




## 14.7 Something Broke

The platform should:

1. detect the condition;
2. determine whether it can safely recover;
3. retry where appropriate;
4. repair where appropriate;
5. roll back where appropriate;
6. validate the resulting state;
7. and notify the user only if meaningful action is required.

For managed Photos, an explicit owner stop overrides automatic recovery,
including during backup and after restart. Only a fresh owner start may
release that stop. See the [owner decision](decisions/adr-photos-owner-stop.md).

The normal user should receive:

**“Your backup drive needs to be reconnected.”**

Not:

**“Mount target /dev/sdb1 unavailable; repository snapshot job returned exit code 32.”**




## 14.8 Everything Died

The user:

1. obtains replacement infrastructure;
2. bootstraps the platform;
3. selects recovery;
4. authenticates;
5. restores configuration;
6. restores data;
7. and validates the environment.

The recovery experience should assume that the person performing it may not be the person who originally built the environment.

From a fresh verified download or a retained offline kit, offer **Recover my
household** alongside new setup. With the controller offline, guide an authorized
person through independent recovery access. Explain what was captured, when it
was checked, what might be missing, which storage must be preserved and whether
the target fits. If evidence is missing, explain how to get it before any
destructive step. Preserve newer surviving files and the last usable backup.

Recreate services, settings and relationships on suitable resources. Show what
works now, what is still returning and what remains unprotected. Confirm sign-in,
authorized use, denied access and a new verified backup. Automate technical steps
without concealing a decision about trust, spending or data loss. A bootable
image is one possible delivery method. This is the target journey, not a claim
that today's installer prepares blank hardware.




## 14.9 The Original Administrator Is Gone

An appropriately authorized successor should be able to assume administration using previously established continuity mechanisms.

The system must not require the original administrator's personal credentials.




## 14.10 I Want to Leave

The user should be able to:

- export data;
- migrate supported capabilities;
- move infrastructure;
- move from hosted to self-managed;
- move from self-managed to hosted;
- change supported providers;
- or remove the orchestration layer.

Ownership includes the right to leave.




## 14.11 I Changed Something Myself

Technical users may directly modify their environment.

The platform detects that managed state has changed.

Where practical, it determines:

- what changed;
- whether the change affects something it manages;
- whether the change conflicts with a managed requirement;
- and whether the unknown state can simply be preserved.

The technical administrator should be able to choose among actions such as:

- keep the change;
- register an exception;
- stop management of the affected setting or capability;
- or restore the managed configuration.

The platform should not fight the owner for control of the owner's own system.




# 15. Migration Is a First-Class Product Capability

Installation does not solve the user's problem.

People already have years or decades of digital history elsewhere.

Migration must therefore be part of the product.

Where source platforms require export or takeout processes, the ecosystem should guide the user through them and automate as much of the remaining process as technically possible.

Migration should consider preservation of meaningful semantics.

For Photos, that may include:

- capture dates;
- modification dates;
- albums;
- favorites;
- locations;
- metadata sidecars;
- descriptions;
- duplicates;
- sharing information;
- and other provider-specific information.

Other capabilities will have different migration semantics.

Calendars are not Photos.

Contacts are not Files.

Mail is not Recipes.

The platform should generalize what can genuinely be generalized while allowing capability-specific and provider-specific migration logic where necessary.

The long-term goal is not merely:

**Corporate ecosystem → open-source ecosystem.**

It is:

**Source → destination, with ownership and portability preserved wherever possible.**




# 16. Identity, People, and Groups

The person retains ownership when a household relationship or sign-in provider changes. See [Appendix I](#appendix-i--individual-ownership-and-contracts).

Identity should exist at the ecosystem level.

Users should not need to understand that individual applications may have independent internal identity mechanisms.

The platform should establish common:

- people;
- groups;
- authentication;
- authorization intent;
- invitations;
- onboarding;
- and account lifecycle

and translate those into provider-specific mechanisms.

Where an application supports modern federated identity, use it.

Where it supports another integration mechanism, adapt it.

Where integration is limited, the provider adapter must define those limitations.

The user should interact with:

**Family**

not:

**OIDC group claim mapping.**




# 17. Branding and Common Experience

An environment should be able to have an identity of its own.

Supported branding should include, where technically practical:

- environment name;
- logo;
- common visual identity;
- application branding;
- and user-facing service names.

Where upstream applications support branding, the platform should apply it.

A common navigation experience should allow users to move among capabilities without requiring every upstream application to become part of one monolithic codebase.

The goal is integration, not unnecessary homogenization.




# 18. Integration and Provider Contract

The approved external contract boundaries apply while the concrete schema remains open. See [Appendix I](#appendix-i--individual-ownership-and-contracts).

The current [F-APPS register](requirements.md#acceptance-examples-for-f-apps) links acceptance tests for [native capability reuse](decisions/adr-native-capabilities.md) and [the catalog and lifecycle contract](decisions/adr-application-catalog.md). These decisions address operational reuse and integration packaging separately. The original discovery wording follows.

The project will eventually require an integration contract capable of accommodating applications with substantially different architectures.

Draft 0.1.0 deliberately does not prescribe its final implementation.

An integration may eventually need to describe:

- prerequisites;
- supported infrastructure;
- deployment;
- dependencies;
- health;
- identity;
- authorization;
- groups;
- networking;
- ingress;
- DNS;
- certificates;
- storage;
- secrets;
- backup;
- recovery;
- version compatibility;
- upgrades;
- rollback;
- migration;
- import;
- export;
- branding;
- common navigation;
- managed-state boundaries;
- and known limitations.

The provider contract must be flexible enough to integrate existing applications rather than requiring existing applications to be rewritten around the orchestration platform.

The project should integrate solved problems rather than recreate them.

Provider selection should consider:

- capability fit;
- maturity;
- licensing;
- security;
- maintainability;
- integration quality;
- community health;
- release practices;
- portability;
- and user experience.




# 19. Managed State, Customization, and Drift

The platform does not own the user's machine.

It manages defined boundaries within the user's environment.

Technical users remain free to:

- inspect;
- modify;
- replace;
- extend;
- fork;
- or directly administer

their environment.

The platform must distinguish among:

1. managed state;
2. externally modified managed state;
3. unmanaged state.

Unknown state is not automatically invalid.

Where custom state does not conflict with a managed requirement, the platform should preserve it.

When a technical administrator changes managed state, the platform should detect the change and provide an understandable choice.

Conceptually:

**Keep my change**

The platform preserves the modification and records an exception or stops managing the affected boundary.

**Restore managed configuration**

The platform returns the setting to the known managed state.

**Stop managing this**

Where feasible, the administrator takes responsibility for the affected capability or configuration boundary.

The governing principle is:

**The platform is responsible for configurations it manages. Users are responsible for modifications they make outside those managed boundaries.**

Or, less formally:

**You own it. You can change it. But if you take over driving that part, you're driving.**

The platform should provide a path back to managed state wherever practical.




# 20. Configuration History and Desired State

The platform should maintain an auditable history of managed configuration changes.

A Git-backed desired-state model is a strong candidate because it could provide:

- history;
- diff;
- provenance;
- rollback;
- auditability;
- and visibility for technical administrators.

However:

**Git-backed desired state is PROPOSED, not DECIDED in Draft 0.1.0.**

The requirement is auditability and recoverable configuration history.

The implementation remains open.

Secrets must not be stored as ordinary plaintext values in configuration history.

The eventual state model must cleanly distinguish auditable configuration from protected secret material.




# 21. Infrastructure Models

The product must not assume one correct topology.

Potential supported environments may include:

- one home computer;
- one home server;
- multiple home nodes;
- a NAS plus compute;
- one VPS;
- multiple VPSs;
- hosted object storage;
- hybrid home/cloud environments;
- project-operated hosted infrastructure;
- or distributed combinations.

Draft 0.1.0 does not dictate what must run at home, what must run on rented infrastructure, or what must be project-hosted beyond explicitly defined hard requirements.

The user should choose based on understandable factors such as:

- cost;
- storage requirements;
- availability;
- performance;
- physical ownership;
- and desired protection.

The platform translates those choices into architecture.




# 22. Connectivity, NAT, and CGNAT

Consumer internet connections are not uniform.

The product must account for realities including:

- changing public IP addresses;
- NAT;
- CGNAT;
- blocked inbound connectivity;
- IPv4 limitations;
- IPv6 availability;
- router differences;
- and provider restrictions.

A stable household namespace remains required; household ownership of a public domain is not required for private access (see R-DOMAIN-001).

The platform should detect or guide users through connectivity constraints and establish supported solutions without requiring the normal user to become a network engineer.

Specific technologies remain implementation choices.




# 23. Hosted Service Principles

Household ownership must work even if the project never operates a hosting
business. The household can rent every machine and delegate every routine
task. It must retain a usable way to keep or recover its home and leave
without the operator's permission. Show who can read data, who controls keys
and copies, what costs money and what happens when a dependency disappears.
Test planned migration separately from abrupt provider loss, including loss
of project services. See the [ownership decision](decisions/adr-household-independence.md).

A future hosted offering is compatible with the project's philosophy.

Some users will want ownership and portability without owning or maintaining physical hardware.

A hosted service may therefore provide:

- infrastructure;
- storage;
- operations;
- maintenance;
- support;
- or other convenience.

Its purpose is not to create another captive ecosystem.

The self-managed product must remain complete.

Hosted users should have a supported path to leave.

Self-managed users should have a supported path to hosted infrastructure.

Moving between them should not require rebuilding a person's digital life.

A hosted offering may also provide sustainable funding for continued development.

The project's economic goal should be sustainability, not maximizing extraction from users.

Exact pricing is outside the scope of Draft 0.1.0.




# 24. Administrative Continuity: The Bus Test

Family infrastructure cannot safely depend forever on one technically capable person.

The product must answer:

**What happens if the person who built everything is hit by a bus tomorrow?**

Authorized users must not permanently lose:

- access;
- administration;
- recovery capability;
- or control

because the original administrator is unavailable.

The platform must eventually support an appropriate succession mechanism.

Potential mechanisms may involve:

- designated successor administrators;
- recovery credentials;
- trusted-party mechanisms;
- quorum;
- escrow;
- emergency recovery;
- or combinations of these.

No specific model is selected in Draft 0.1.0.

This area requires dedicated security design because a mechanism capable of transferring control can also become an attack path.

The requirement is continuity.

The implementation remains open.




# 25. Security and Trust

The orchestration platform may hold or coordinate highly privileged access to:

- identity;
- networking;
- DNS;
- applications;
- secrets;
- backups;
- recovery material;
- infrastructure;
- and configuration.

Security therefore cannot be added later as a hardening exercise.

It is foundational.

Dedicated design will be required for:

- threat modeling;
- privilege separation;
- key management;
- secret storage;
- recovery;
- supply-chain security;
- release verification;
- update signing;
- provider trust;
- least privilege;
- auditability;
- administrative succession;
- compromise recovery;
- and secure defaults.

Convenience must not silently create unacceptable security risk.

When secure operation requires human participation, the interaction should explain the decision in terms the user can understand.




# 26. Upstream Project Philosophy

The ecosystem should collaborate with existing open-source communities rather than unnecessarily compete with them.

The preferred order should generally be:

1. use an existing capability;
2. integrate an existing capability;
3. contribute required improvements upstream where appropriate;
4. create an adapter or compatibility layer;
5. build something new only when a meaningful gap actually exists.

The orchestration project should not attempt to become:

- a photo application;
- an office suite;
- a recipe manager;
- a VPN implementation;
- an identity provider;
- a backup engine;
- or every other capability

merely because those products need to work together.

The project exists because those products **already exist**.

Its value is making them behave like an ecosystem.




# 27. What Stable 1.0 Means

Product readiness and independent contract maturity have separate evidence. See [Appendix I](#appendix-i--individual-ownership-and-contracts).

Draft 0.1.0 does not define 1.0 as:

**“We integrated X applications.”**

A stable 1.0 should represent a complete and usable ownership lifecycle for the capabilities it claims to support.

That lifecycle includes:

- setup;
- identity;
- migration;
- deployment;
- protection;
- normal operation;
- remote use;
- lifecycle management;
- safe updates;
- failure handling;
- recovery;
- administrative continuity;
- and exit.

Implementation milestones may be narrower.

The product vision should not be reduced to an application installer simply because that is easier to ship.

A release is useful when a real nontechnical person can successfully use the supported experience.




# 28. Explicitly Out of Scope for Draft 0.1.0

Draft 0.1.0 does not attempt to:

- select permanent providers for every capability;
- define the final control-plane architecture;
- define the final agent architecture;
- define a universal adapter schema in implementation detail;
- mandate a particular container platform;
- mandate a particular cluster technology;
- mandate a particular operating system;
- commit to a hosted-service price;
- define final legal liability for user-selected backup strategies;
- build a generalized advanced-user infrastructure console;
- promise support for arbitrary manual customization;
- define every application the ecosystem may ever support;
- or produce a final MVP backlog.




# 29. Open Questions

Known open questions include:

1. What is the minimum secure bootstrap and trust-establishment model?
2. How should managed desired state be represented and versioned?
3. How should provider adapters declare ownership boundaries?
4. How should drift be detected without destroying legitimate custom configuration?
5. How should common capability intent be translated across applications with radically different configuration models?
6. Which interoperability concepts can genuinely be universal?
7. Which migration concepts can genuinely be universal?
8. Which migration logic must remain capability-specific?
9. Which migration logic must remain provider-specific?
10. How should successor administration work without creating a backdoor?
11. How should compatibility testing scale across a large provider ecosystem?
12. How should release promotion work?
13. Which hardware platforms should be supported first?
14. Which operating environments should be supported first?
15. How should data move among local storage, NAS storage, VPS storage, hosted storage, and object storage?
16. How should protection levels be presented to normal users?
17. How should cost-versus-risk decisions be communicated?
18. What happens if an external infrastructure provider disappears?
19. What happens if a DNS provider fails?
20. What happens if a domain registrar fails or becomes inaccessible?
21. What happens when an upstream application is abandoned?
22. What happens when an upstream application changes licensing incompatibly?
23. How much cross-application integration can be achieved without direct upstream participation?
24. What capabilities constitute the first genuinely complete end-to-end release?
25. What have we completely failed to consider?




# 30. Observed Pain Log

The pain log records actual friction encountered while manually building environments resembling the proposed ecosystem.

It is evidence.

It is not architecture.

## PAIN-001 — Photo Migration

Moving photo libraries from major consumer platforms can require:

- separate export processes;
- large archives;
- sidecar metadata;
- command-line import tools;
- duplicate handling;
- metadata reconciliation;
- and manual validation.

The existence of a good destination application does not mean migration is accessible.

## PAIN-002 — Cross-System Configuration

Reverse proxy, identity, DNS, certificates, networking, storage, and individual applications commonly require separate configuration.

The administrator becomes the integration layer.

## PAIN-003 — Identity Integration

Applications support different authentication and authorization mechanisms.

Making them behave like one ecosystem requires application-specific work.

## PAIN-004 — Remote Connectivity

CGNAT, NAT, dynamic addressing, firewalls, and different home networking environments can turn “use my files away from home” into an infrastructure project.

## PAIN-005 — Upstream Upgrades

An upstream release can introduce:

- breaking changes;
- schema migrations;
- environment-variable changes;
- compatibility issues;
- or changed dependencies.

A normal user should not discover those problems in production.

## PAIN-006 — Backup as an Afterthought

Many self-hosted installation experiences treat backup as something the administrator should remember to configure later.

For this product, backup is part of installation.

## PAIN-007 — Disaster Recovery Depends on Memory

Manually assembled environments often depend on the original administrator remembering:

- what was installed;
- why;
- where;
- how;
- with what credentials;
- and in what order.

That is not an acceptable recovery strategy.

## PAIN-008 — Family Administrator Dependency

A technically sophisticated family member can accidentally become a permanent single point of failure for an entire family's digital life.

The product must eliminate that dependency.




# 31. Product Discovery and Validation

The product hypothesis should be tested outside the initial social and technical circle.

Record demonstrated technical experience separately from maintenance people
will accept. Ask about the last failure, who fixed it, time and money spent,
and a service they kept paying for because leaving looked like work. Sample
both owner profiles across devices, budgets, accessibility needs and connectivity.
Observe members and prospective successors separately. Age, occupation, hardware
ownership and early adoption do not identify willingness. Look for evidence
against these hypotheses and retain abandonment and assisted attempts.

Discovery should not primarily ask:

**“Would you like a free private alternative to Google?”**

That question is too easy to answer positively.

Research should instead investigate existing behavior.

Questions should explore:

- Where do people keep their photos, files, documents, and other content today?
- How do they feel about those providers?
- Have they ever wanted to leave?
- Have they attempted to leave?
- What stopped them?
- What conveniences are they unwilling to lose?
- What scares them about owning their data?
- How much maintenance are they willing to perform?
- What would they expect to happen automatically?
- Who helps them when technology breaks?
- What would prevent them from switching tomorrow?
- Would they prefer local hardware, hosted infrastructure, or not care as long as it works?
- How much do they care where the underlying infrastructure exists?
- What does “ownership” mean to them, if anything?

A particularly important hypothesis is:

**Many users would prefer that major corporations not possess extensive portions of their digital lives, but they are unwilling to accept meaningful additional effort in exchange.**

If validated, the product requirement is not to convince people to care more about infrastructure.

It is to make infrastructure something they still do not need to care about.




# 32. Usability Validation

Include genuinely nontechnical users and technically capable people who want
no operating duties. Offer identical household goals, with no infrastructure
lesson. Record any intervention before the workaround. If a participant must
open a terminal to succeed, record the failed guided path and the successful
assisted outcome separately. Never withhold help when safety is at stake.

A useful test is:

> **“Move your photos.”**

Then stop helping.

Observe.

Do not explain infrastructure.

Do not explain why the architecture works.

Do not rescue the user immediately when they become confused.

Record:

- where they hesitate;
- where they misunderstand;
- where they become nervous;
- where they choose the wrong thing;
- where terminology fails;
- where the workflow fails;
- and where they ask for help.

Every one of those moments is product evidence.

The product should adapt to normal users.

Normal users should not be trained to adapt to the product.




# 33. Technical Review

Technical reviewers should be invited to attack the product at a deeper level.

Particularly valuable reviewers include people who:

- already self-host for themselves or others;
- maintain open-source projects;
- build generalized migration systems;
- work in infrastructure;
- work in security;
- work in distributed systems;
- build identity systems;
- build backup systems;
- build networking products;
- or have independently encountered the same problems.

Technical review should identify:

- assumptions that cannot survive implementation;
- abstractions that are too broad;
- abstractions that are too narrow;
- hidden dependencies;
- impossible portability promises;
- state that cannot safely be generalized;
- migration semantics that cannot be preserved;
- security boundaries;
- provider limitations;
- operational failure modes;
- and existing open-source solutions the project should reuse.

The correct response to:

**“Someone already solved this.”**

is:

**“Excellent. Integrate it.”**




# 34. Customization and Support Boundary

Users retain the right to modify what they own.

The platform should not prevent technical administrators from changing underlying applications or infrastructure.

However, freedom to modify does not create an unlimited support obligation.

The core contract is:

**We will never stop you from modifying something you own. But we can only guarantee the things we manage.**

When a user intentionally assumes management of a component or setting, the platform may stop providing automated guarantees for that boundary.

Where practical, the system should:

- detect the modification;
- preserve it;
- record the exception;
- explain what management is being relinquished;
- and retain a path back to the last known managed configuration.

The platform should not punish customization.

It should establish clear responsibility.




# 35. Consumer Interface Boundary

The consumer interface exists to eliminate infrastructure administration.

It does not exist to provide every infrastructure control through a graphical interface.

A normal user may see:

**Photos — Working**

**Files — Working**

**Calendar — Working**

**Backup — Protected**

**No action needed**

A technical administrator who wants:

- raw configuration;
- logs;
- Git history;
- container state;
- database access;
- custom network topology;
- unsupported versions;
- or provider-specific configuration

can use the underlying open-source tools and code.

This is intentional.

Building a graphical interface for every advanced technical operation would substantially increase scope while solving a problem technical users already have tools to solve.




# 36. Failure Philosophy

The platform should distinguish among:

### Expected operational events

Handled automatically and normally hidden from the user.

### Recoverable failures

Automatically repaired, retried, failed over, or rolled back where safe.

### Actionable failures

Require user intervention and should be explained in human terms.

### Customization-related failures

May involve configuration outside the managed boundary. The platform should identify the boundary and offer a return to managed state where possible.

### Catastrophic failures

Require recovery workflows designed for people who may have no understanding of the original architecture.

The product should not make every event look like an emergency.

A platform that constantly tells the user about things it successfully handled has not eliminated operational burden. It has merely converted operational burden into notifications.




# 37. Product Success Criteria

Long-term product success should not be measured only by:

- number of applications supported;
- number of installations;
- number of contributors;
- or number of deployments.

Meaningful product metrics should eventually include:

### Setup Completion

Can a nontechnical person establish a supported environment?

### Migration Completion

Can a user successfully move meaningful existing data?

### Attention Required

How frequently does a healthy environment require human administrative intervention?

### Recovery Success

Can a user restore from realistic failures?

### Successor Recovery

Can an authorized successor recover administration without the original administrator?

### Portability

Can users move between supported infrastructure and providers?

### Exit Success

Can users leave without losing their data or becoming trapped?

### User Experience Parity

Does ownership impose meaningful everyday inconvenience compared with the corporate ecosystem being replaced?

The ultimate success case is not that the user loves administering the platform.

It is that the user barely thinks about the platform at all.




# 38. Requirement Status Vocabulary

## DECIDED / NON-NEGOTIABLE

A foundational product constraint.

It can still be revised through an explicit future decision, but it is not currently an implementation preference.

## DECIDED CAPABILITY

The required outcome is established.

Implementation remains open.

## PRODUCT REQUIREMENT / IMPLEMENTATION OPEN

Desired product behavior is established, but architecture and provider strategy remain unresolved.

## PROPOSED

A promising approach worth preserving for further design.

It is not yet a commitment.

## OPEN

A known problem without a selected answer.

## DEFERRED

A valid concern intentionally postponed.

## REFERENCE

An existing project, technology, or pattern used as evidence or illustration rather than a mandated dependency.

## OBSERVED PAIN

A real-world friction point captured during discovery or manual implementation.

## SUPERSEDED

A previous requirement or decision that has been replaced.

The historical reasoning should be preserved rather than silently erased.




# 39. Requirements Provenance

Important requirements should preserve not only what was decided but why.

A requirement record should eventually include, as appropriate:

**Identifier**

**Title**

**Status**

**Requirement**

**Rationale**

**Boundary / limitations**

**Origin**

**Related requirements**

**Superseded decisions**

This prevents future contributors from repeatedly rediscovering the same arguments.

It also allows a reviewer to challenge the rationale rather than merely disagreeing with the final sentence.




# 40. Documentation Model

This document should become the canonical living product specification.

Other documents may be derived from it for different audiences.

## Executive / Human Overview

Approximately two pages.

Audience:

- potential users;
- nontechnical reviewers;
- family members;
- interested contributors;
- decision-makers who need the vision rather than the implementation problem.

## Product Overview

Approximately 10–20 pages as appropriate.

Audience:

- product managers;
- designers;
- maintainers;
- contributors;
- technically literate stakeholders.

Includes:

- problem;
- personas;
- principles;
- journeys;
- capabilities;
- major requirements;
- and important open questions.

## Full Product Vision & Requirements

This document.

Length is determined by the problem rather than an arbitrary page target.

Technical reviewers should be able to examine the complete reasoning.

## Architecture Documentation

Created as architecture becomes sufficiently defined.

Answers:

**How will the product fulfill the requirements?**

## Architecture Decision Records

Created as significant implementation decisions are made.

They should preserve:

- the decision;
- alternatives;
- rationale;
- consequences;
- and later supersession.

## Provider / Integration Specifications

Define how individual providers participate in the ecosystem.

## Implementation Documentation

Defines how the selected architecture is actually built and operated.




# 41. What This Project Is Not

This project is not:

**A prettier Docker installer.**

It is not:

**A self-hosted app store.**

It is not:

**A dashboard linking to independent services.**

It is not:

**A simplified infrastructure console.**

It is not:

**A new implementation of every open-source application.**

It is not:

**A privacy product that expects users to tolerate inconvenience because privacy is morally superior.**

And it is not:

**Another ecosystem whose business model depends on making departure painful.**

It is an attempt to create the integration, orchestration, migration, protection, lifecycle, and recovery layer necessary for existing open-source products to behave like a coherent consumer ecosystem.




# 42. The Standard

The project should continually return to the same test.

The user does not care that:

- Photos uses a database;
- identity uses another application;
- networking uses another technology;
- a reverse proxy exists;
- DNS changed;
- certificates renewed;
- an update was tested;
- an update failed and rolled back;
- backup retried;
- a container restarted;
- configuration was reconciled;
- or storage lives somewhere else.

They care that:

**their picture is there.**

They care that:

**their family can see it when they choose to share it.**

They care that:

**it still exists tomorrow.**

They care that:

**they can get to it from wherever they are.**

And they care that:

**it belongs to them.**

The engineering required to make that experience boring may be enormous.

The experience itself should be boring.




# 43. Request for Critique

Draft 0.1.0 is intended to be challenged.

Reviewers should identify:

- missing journeys;
- broken assumptions;
- security failures;
- recovery failures;
- ownership failures;
- lock-in risks;
- migration problems;
- integration problems;
- accessibility problems;
- operational problems;
- legal concerns;
- provider dependencies;
- existing solutions that should be reused;
- and requirements that should be non-negotiable but are currently missing.

Reviewers are not expected merely to improve the proposed solution.

They should challenge whether the problem itself has been described correctly.

The project should be willing to discover that:

- a requirement is wrong;
- a capability is unnecessary;
- an abstraction does not work;
- an existing project already solves something;
- a proposed solution creates unacceptable risk;
- or the intended user behaves differently than expected.

The central review question is:

# What did we completely miss?




# Appendix A — Working Product Summary

This project proposes an open-source personal digital ecosystem built from independent open-source products.

It provides the common orchestration and integration layer necessary to make those products behave like one coherent consumer experience.

The normal user should not care:

- which application provides Photos;
- which technology provides private access;
- where a workload physically runs;
- how DNS works;
- how certificates work;
- how identity is federated;
- where databases live;
- how backups execute;
- or how applications are upgraded.

Technical users remain free to inspect and modify everything because the environment and software remain theirs.

The consumer product exists for everyone who does **not** want to do that.

The goal is not to teach ordinary people how to self-host.

The goal is to make the fact that they are self-hosting, using hosted open-source infrastructure, or using some combination of the two largely irrelevant to their everyday experience.




# Appendix B — The Product in One Sentence

**Give people the convenience of the corporate ecosystem without requiring them to give the corporate ecosystem their lives in return.**




# Appendix C — The Product in Even Fewer Words

**Mom takes the picture. Everything else is our problem.**

# Appendix D — Approved onboarding refinement (2026-12-09)

This owner decision refines the requirements and journeys above, not their
underlying ownership, protection, security or provider-independence commitments.
Preserve the approved Direction D five-stage experience and brand.

- **Claim:** trusted installer reconnection and clear errors; successful claim
  opens setup session; temporary recovery can be copied/downloaded securely.
  Separate claim, inactivity, absolute session, administrator authorization,
  owner activation and running operation lifetimes; warn before expiry, retain
  durable non-sensitive progress, and recover without duplicating operations.
- **Connect:** discover hardware, network and storage; recommend with evidence,
  disclose ownership and permissions, perform approved checks automatically.
  Managed network, adopt existing plan and independent management are intended
  supported capabilities; unavailable paths must be labeled. Preserve unknown
  configuration and never infer effective end-to-end isolation from one firewall.
  Consider shared physical storage and allocation, not merely free capacity.
- **Make It Yours:** separate home identity, personal owner identity, access
  preference and address/domain from technology. Default private access need
  not require public domain ownership or public service exposure. Evaluate
  certificate/DNS/connectivity together, including private resolution, actual
  trust, renewal, outages, transparency, provider dependency, cost and migration.
  Guide online, internal disk, USB, NAS and existing backup-service connection;
  explain distinct failure domains and require actual validated protection.
  Optional apps are excluded from mandatory setup.
- **Prepare:** show actual order and concurrency, resumable progress and
  meaningful actions. Cohesive permanent owner activation, preserving established
  credentials after interruption; initiate supported authentication exchange
  without redundant clicks. Verify actual authentication and authorization
  automatically after any necessary human ceremony. Establish and verify
  independent recovery, explain its purpose and retire temporary setup access
  only after validation; verify first household backup and restoration.
- **Welcome:** only when all core readiness conditions and required owner
  actions are complete. Entry into the household concludes setup. Optional app
  failures cannot block or impair the completed core home. Photos is the first
  independently qualified post-onboarding installation scenario.
- **Across the journey:** server-authoritative durable state, dependency-aware
  invalidation, idempotent operations, explicit return to the saved stage,
  current progress, accessible keyboard/focus/contrast/responsive error and
  recovery states. Plain American English, outcomes first, technical details
  available progressively; distinguish verified, inferred and owner-confirmed
  information. Exercise the complete journey with intended household owners,
  real infrastructure and browser/device checks, failure/retry/restore and
  cleanup. No capability is qualified merely by its interface.

The [decision record](decisions/adr-onboarding-refinement.md) preserves scope,
prior decisions, qualification and unresolved implementation choices.

# Appendix E — Open-source continuity and commercial independence

Oikela remains open source. The complete self-managed product must provide safe administration, protection, recovery, portability, succession and exit without a paid tier. Official commercial operations may charge for services, infrastructure or support. All first-party software developed specifically to deliver, administer or operate the Oikela ecosystem, including official commercial fleet and management tools, must remain open source.

Independent providers may compete and choose their own terms for separately developed products, subject to the licenses of any material they use. They need no special permission from the project merely to compete. These commitments do not require disclosure of household data, production credentials or unrelated internal business systems. Contributors retain their rights. No mandatory copyright assignment or exclusive relicensing grant applies.

# Appendix F — Approved minimum ownership sequencing (2026-12-12)

The [accepted Class C decision](decisions/adr-minimum-household-ownership.md)
adds minimum ownership evidence before household-scale Photo Import
qualification or entrusting a real collection. Preserve Appendix D's protected
zero-app setup, then install Photos independently. In one continuous household
journey, demonstrate independent administration, granting and revoking another
person's access, working household restore with revocation intact, an exported
original opened independently, and a new verified backup after restoration.
See the [qualification protocol](household-ownership-qualification.md).

This sequences F-SETUP-CORE, F-SETUP-APPS, F-PEOPLE, F-IMPORT, R-BACKUP-002,
R-CONFIGREC-001 and R-EXIT-001 without reducing them. Isolated disposable
synthetic importer experiments may continue under existing authority, with
read-only sources. All other M4–M7 requirements remain, including qualified
matching importer app/runner/processor revisions. #88, capacity/protection,
physical host loss, accessibility, participant acceptance, succession and
complete exit remain separately tracked. The decision selects no provider,
identity/revocation mechanism, storage design or operating permission.

# Appendix G — The Lake Test

Binding owner decision, 2026-12-12, across all current and future providers:

> A consumer should be able to throw the computer they used to install Oikela
> into a lake and still administer their household from their phone, even
> during enrollment, provided they retain authorized access to the server.

The workstation is disposable throughout enrollment and normal operation.
No essential credential, configuration or recovery material may exist only
there. A fresh authorized browser resumes the same server-owned operation
without duplicate/orphan resources or weakened ownership checks. Provide a
supported, guided server-authorized access/recovery process.

Support physical infrastructure-console and separate-workstation installation,
including infrastructure elsewhere. Guide private HTTPS discovery and explicit
private device connectivity without manual tunnels, routes or topology knowledge.
Preserve service identities across local/remote access and independent loopback
technical recovery. Offer explicit internet setup at the command line.
Independently offer local, private away and signed-in public web access
for the household after setup. Trusted HTTPS never means bypassing browser warnings.

Prove permanent loss of all original-client files, keys, cookies and processes
at every significant enrollment stage, immediately after onboarding and during
routine operation using an ordinary supported mobile browser. Historical
workstation-tunnel profiles are insufficient. No computers are physically
damaged in qualification. See [the binding decision](decisions/adr-lake-test.md),
R-WORKSTATION-001, F-SETUP-LAKE and the
[qualification matrix](controller-enrollment-lab.md#the-lake-test).

# Appendix H — The Six-Month Test

> Can a household use Oikela for six months without anyone quietly taking
> a second job as its systems administrator?

The Mom Test asks whether an ordinary owner can do the task. The Lake Test
removes the installation computer. The Six-Month Test removes the assumption
that anyone is watching. Demonstrate ordinary use, verified protection and
recovery over time for each owner profile in §4. No result substitutes for
another test or proves physical host recovery.

Keep the cost of necessary decisions visible. A person may need to replace a
failed disk. They should not need to remember to refresh a receipt after each
backup, understand a storage pool or discover weeks later that protection stopped.

See the [decision](decisions/adr-six-month-test.md) and
[qualification protocol](six-month-test.md). Evidence remains open. This
adds no prerequisite to the minimum ownership demonstration in Appendix F.

# Appendix I — Individual ownership and contracts

**Accepted 2026-12-18, Class C.** These eight decisions refine §§8–9,
12–16, 18, 23–25 and 27. They govern new design within the capabilities
being changed. Current implementation and qualification remain separate.

1. **My originals remain mine.** I may belong to multiple households. Leaving
   one or losing access to it must not transfer ownership or authorize deletion.
   Tell me in advance if the operator can withhold my only copy.
2. **Changing how I sign in must preserve who I am.** A new login, address,
   app or server must not acquire my rights merely by matching a name.
3. **I choose who can help.** Operating my household, recovering a service,
   reading my files and succeeding an administrator are separate powers.
   Explain the difference between helping me and recovering on my behalf.
   Let me choose no delegate, a limited grant or full recovery of my own data.
4. **Sharing and giving a copy have different effects.** Explain which access
   I can withdraw, what someone can retain and what removal or deletion does.
5. **Tell me who can read my information.** Explain operator visibility, keys,
   feature tradeoffs and loss of recovery options before I rely on a service.
   A change of integration must never silently reduce my protection.
6. **Restore my data without reviving old permissions.** Restrict uncertain
   grants until verified. Keep an independent recovery path. A separate disk
   alone does not establish independence from the person controlling it.
7. **I can change providers.** Keep my identity, ownership and intended
   outcome separate from where or how the work is performed. Identify gaps
   when a replacement cannot preserve them.
8. **Another implementation can understand the promises it relies on.**
   Specify external meanings, versions, capabilities, compatibility, examples,
   failures, omissions and evidence. Provide migration paths for supported
   transitions. A private database layout is not a portable contract.

See the [eight ADRs](decisions/README.md#accepted-decisions),
[acceptance mapping](requirements.md#individual-ownership-and-contracts)
and [delivery sequence](roadmap.md#application-and-specification).
The application may qualify a supported profile while related contracts are
still drafts. A successful product run does not certify interoperability.
These principles select no release date, protocol or hosting service.
