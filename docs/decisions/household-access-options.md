# Household access and sharing

**December 23, 2026 · Planning record for [#229](https://github.com/baldbandit01/oikela/issues/229).** The owner asked to capture household choice before further networking work. This proposal develops [managed family hosting](adr-managed-family-hosting.md). It leaves the default, provider, tenancy model and trust contracts open for [#60](https://github.com/baldbandit01/oikela/issues/60). It grants no operational authority or support commitment.

## Start with the household's choices

A family may want to share a photo album with a guest while keeping the rest of the library private. Ask where people can connect, who may sign in and what a guest can see or change. Show the effective audience before applying a change. Let the owner revisit it later.

| Household choice | Away from home | Sharing |
|---|---|---|
| Private only | Require an authorized private connection. No public route to household applications. | Explain why external links will not work. Require an explicit policy change before publication. |
| Mixed | Start private. Let the owner enable internet access per supported service. | Offer a limited share where the integration can isolate it. |
| Internet access | Supported applications are reachable without a VPN. Keep sign-in and permissions for personal content. Let individual apps stay private. | Require an explicit audience for guest access or public publication. |

Mixed is a candidate default. Explain device enrollment, availability away from home, exposure and the effect of changing modes. Preview affected invitations and links. When narrowing access, withdraw disallowed routes and verify old links cannot bypass the change. Report incomplete changes and keep uncertain paths closed.

## Keep the first home small

Continue #193 and #194 together. Under #29, verify the private workload network, intended service access through the edge, and denial of direct access outside approved roles. Keep storage, infrastructure administration and recovery separate. Check effective behavior across restart, interrupted changes, retry and rollback. Preserve upstream connectivity and independent operator access. A bridge configuration alone cannot prove these outcomes.

Household administration covers membership, capacity, sharing and ordinary recovery within delegated authority. Infrastructure administration remains private. Changing a household setting must never publish infrastructure controls. Keep the [Lake Test](adr-lake-test.md), trusted HTTPS without a purchased domain and a recovery path independent of the proxy, mesh and identity service.

## Evaluate the edge separately

The candidate combines private mesh, access policy and reverse proxy at the edge using NetBird. Compare with the existing NetBird and Traefik reference in #31. Transitional deployments do not define product requirements. Keep production workloads private behind the edge. Verify service-specific access and preserve the ability to replace the provider.

For HTTP, distinguish [NetBird-only access](https://docs.netbird.io/manage/reverse-proxy/authentication) on a private-capable cluster from an internet endpoint with SSO group restrictions. The former checks connected peers and their groups. The latter still offers an internet route. Do not assume both proxy methods can be enabled together. Verify application sign-in separately, including native clients.

Evaluate an isolated ZITADEL service at the edge or a protected service with an independently reachable login route. Preserve identity database isolation under #201. Demonstrate cold start and first device enrollment without requiring the session being established. Exercise DNS, certificate renewal, identity and mesh outages, lost devices and revocation. Show what remains available locally and remotely. Retain branded activation under #175.

## Integrations and independent homes

Under #42, #198 and #199, integrations describe endpoints, protocols, authentication and client compatibility, internal dependencies, outbound needs, large uploads, WebSockets and native sharing. Intersect those capabilities with household policy. Test an expiring album link and a document invitation with separate viewing and editing rights. If a private application cannot expose only the requested share, explain the limit and decline publication. Test revocation with a fresh client.

Under #195 and #196, change, recover and move one home while another remains usable with a different policy. Compare per-home management, separate accounts on shared infrastructure and logical separation within shared management. Measure operating cost, isolation, failure impact, operator delegation and independent exit. Preserve portable policy intent. Revalidate identities and device relationships under fresh authority without copying old host credentials or promising seamless device transfer.
