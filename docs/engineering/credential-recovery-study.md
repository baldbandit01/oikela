# What a replacement controller can safely resume

Research for [#63](https://github.com/baldbandit01/oikela/issues/63)
against `93c51110c0dc9e44fcb769ab29b58bd7d1b4497c`. The recommendations
below require owner review. They do not select a provider, authorize a
deployment or establish a supported file format.

## What we know

The [enrollment code](../../internal/proxmox/enrollment.go) separates
inspection from management. CreateIdentity uses an administrator-authorized
API session, journals confirmed changes and requests privilege separation.
It specifies no token expiry. Repeating that operation per job would require
a separate issuer with authority to manage identities and grants. Keeping
administrator credentials on the controller would violate the
[enrollment boundary](../decisions/adr-provider-credential-boundaries.md).

The [host-assisted path](../controller-enrollment-lab.md) has a job identity
and explicit cleanup. It uses a host serial socket for VM trust and
`pct exec` for container trust. It requires host participation. The
[workload plan](../../internal/proxmox/workload.go) instead projects grants
for a specific guest, storage and network. QEMU needs extra Cloud-Init and
hardware privileges. The LXC request sets unprivileged mode. These plans
assume a staged image. They do not qualify controller-only staging, startup
or cleanup on either platform.

Run from the repository root with the pinned Go toolchain.

```sh
go test -race -count=10 ./internal/proxmox \
  -run 'InterruptedWorkloadRotation|ReplacementGrantLifetime|ProvisionWorkload|NativeEnrollment'
```

The new rehearsal uses both workload reviews and real VerifyGrants calls
against an in-memory permission endpoint. Each check starts a new client.
A synthetic issuer controls grant visibility, one clock tick of job lifetime
and immediate revocation. No live requests, host intervention or real time
guarantees are involved.

| Event | Persistent scoped credential | Per-job scoped credential |
| --- | --- | --- |
| Controller disappears before revoke, issuer offline for one lifetime | Old scope still works | Old scope denied at expiry |
| Replacement has no new credential | Denied | Denied |
| Issuer grants the replacement a different guest before cleanup | Both grants work on their own guests | Only the new grant works after expiry |
| Revoke commits but reply is lost | Fresh check denies old grant | Old grant already expired. Revoking the still-valid new grant also denies it |
| Extra access-management privilege | Rejected | Rejected |
| Same guest ID and grants with changed IP | Scope passes, approval digest changes | Scope passes, approval digest changes |

Changing the credential does not retire its predecessor. Scope cannot prove
guest identity, the approved address or task completion. A network failure
alone cannot prove revocation. These experiments do not exercise native
token creation or kill an already accepted provider task.

## Recommendation for review

Prefer a distinct persistent scoped workload identity for the initial
unattended path **if** independent revocation and re-enrollment pass the
trial below. It avoids retaining an issuer capable of granting authority for
every job. The tradeoff is continuing access after controller loss until
revocation. Prefer short-lived jobs where a separate restricted issuer can
renew them without host or household intervention. Neither choice changes
inspection rights or grants permission to manage identities.

For routine rotation, serialize by provider and binding generation. Record
intent before issuance, verify the candidate against the exact plan, suspend
writes, retire the predecessor and independently confirm removal before
activation. On suspected loss, revoke first even if this delays service.
If the issuer is unreachable, keep affected writes suspended. After a crash
inspect the provider's user, tokens, roles, ACLs and task state before any
retry. Resolve ambiguous ownership manually. Do not recreate an identity
whose secret response was lost without first reconciling its grants.

### Bounded decision evidence

Before choosing a lifetime, use a separately authorized disposable provider
with one staged VM and one unprivileged LXC. Compare each plan under both
lifetimes. Record provider version, actual privileges, operator prompts,
whether any host command was necessary and the elapsed interval to denial.
Test one allowed action and denial outside the selected guest. Interrupt
before revoke and after provider commit, lose the issuance reply, then
expire mid-task. Check old access from a fresh client and reconcile the
original task by identity before any repeat. Re-enroll on a fresh controller,
deny changed allocations and verify cleanup independently. Stop if a
provider cannot attest scope or retirement. Require an owner choice on the
remaining exposure and availability tradeoff before #40 implementation.
Leave full candidate and lifecycle qualification to #48.

## Independent configuration proposal

Following the [resident decision](../decisions/adr-resident-state-and-recovery.md),
export only a consistent revision of managed intent. An illustrative record
for discussion follows. It omits private endpoint details and secrets.

```json
{
  "version": 1,
  "requires": ["guest-intent", "external-binding"],
  "home": "fixture-home",
  "revision": 8,
  "guests": [{"id": "photos", "kind": "qemu", "profile": "small",
              "network": "home", "storage": "primary", "binding": "workload-2"}],
  "pending": [{"operation": "create-7", "guest": "photos", "phase": "unknown"}]
}
```

- Freeze a committed revision for export. One writer compares the current
  revision and generation before committing each transition. Commit intent
  and audit entry together before an external effect. Record the observed
  result separately. After interruption reconcile unknown work without
  replay. Publish only a complete, independently verifiable export.
- Keep an authenticated copy beyond controller loss. Bind its digest,
  household and revision to separately retained evidence. Keep secret
  references opaque and inert. Resolve them only after independent owner
  recovery and provider verification. An export alone confers no authority.
  Re-enroll if the protected binding is missing. Never infer trust from
  an endpoint contained in a restored archive.
- On a clean system without Git, verify evidence before parsing into an
  isolated draft. Reject unknown required capabilities, unsupported versions,
  duplicate IDs, unresolved references and mismatched homes. Migrate only
  through tested, explicit version steps on a copy. Preserve the source
  and report any loss before activation. Unsupported inputs remain inert.
- Review mappings to actual host identity, cluster, guest, storage, network,
  address and image. Recompute the plan and obtain fresh approval for
  differences. Verify the new scope, observed guest and outstanding tasks
  before enabling writes. A missing guest does not itself authorize creation.
- Keep unresolved intents, issuance and retirement evidence, and revocation
  history through the lifetime of every restorable point that depends on
  them. If history is missing or stale, restrict affected access pending
  independent review under [#133](../decisions/adr-recovery-authority.md).
  Preserve unrelated verified access. Bound routine diagnostics separately.
- The configuration export carries no personal originals, application
  databases, identity secrets or current rights. Recover those separately.
  The original receipt rehearsal (#56) verified only one of three listed
  backups. A newer listing alone cannot prove current authority. Keeping
  both the backup and its only freshness record under one administrator
  leaves that person able to withhold both.

This example is unimplemented. Before adoption decide who holds verification
material, how loss and withdrawal work, how much history may be retained and
which version transitions are guaranteed. Test independent restore, concurrent
updates, torn writes, older exports and missing history before claiming any
guarantee. The #70 walkthrough still requires verified post-removal protection.
