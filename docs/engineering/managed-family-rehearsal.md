# First-home provisioning rehearsal (#192)

**Status:** Synthetic engineering evidence on the managed family hosting direction. This is a core-only fixture; it does not implement Incus or OpenZFS, qualify an installation, change an archive, or grant access to a host. No household screen or release behavior changed.

## What the fixture demonstrates

Run `go test -count=1 -v ./internal/managedhome`. One HTTP request asks for a core home with 2 CPUs and 4 GB memory on a prepared compute host and 500 GB on a separate storage host. The fake provider records creation of the controller, private network and allocation under one operation. It loses the allocation reply after the allocation exists. A new HTTP client tries while storage is offline and stops safely; after storage returns, it sends the same request, reads back the allocation, creates the remaining workload and receives: “2 CPUs and 4 GB memory assigned on compute (6 CPUs and 12 GB remain); 500 GB assigned on separate storage (600 GB remain).” Each resource was created once. An unrelated home's workload is unchanged. The fixture uses an in-memory operation journal and separate in-memory provider observations; it cannot establish behavior across a controller process or host restart.

The negative controls change the selected storage host after approval, take storage offline, ask for more CPU or storage than available and return a workload on the wrong compute host. They must stop with a review or retry step. None may report the home ready or create a second allocation. The test's portable projection contains household identity and operation ID only. That projection is illustrative: **current product archives still require a Proxmox credential record**, so real portability and old-host authority separation remain unqualified under #63/#195.

Sanitized operation trace from the passing fixture:

```text
review: first-home requests 2 CPUs, 4 GB memory, 500 GB separate storage
create: controller, network, allocation (one each)
interrupt: allocation response lost; home remains needs-attention
retry: second client stops while storage is offline
retry: storage returns; second client observes the same allocation; workload created once
readback: all four resources match home, operation and selected hosts
result: ready; 6 CPUs and 12 GB memory remain on compute; 600 GB remains on separate storage
negative: changed target, missing storage, excess CPU and wrong readback stop
```

This trace contains only synthetic names and capacity examples. It does not include host addresses, credentials, household data or a live operation.

## Existing path and reuse inventory

| Current code | Reuse or replacement for the managed profile |
|---|---|
| `internal/resident/home_prepare.go` | Reuse the core-only choice, reviewed plan digest, phase recording and explicit retry behavior. Replace the hard-coded `proxmox.WorkloadPlan` and guest preparation path after a real adapter is qualified. |
| `internal/resident/provider.go` and `site_readiness.go` | Reuse the distinction between public state and private credentials, reviewed target, readback and stale-target invalidation. The persisted state, enrollment target, fixed workload identity and manual network checks are Proxmox-specific and cannot be transplanted as a new durable schema. |
| `internal/resident/home_storage.go` | Reuse the rule that primary and independent protection storage are checked before continuing. Replace Proxmox storage enumeration and manual per-home placement with separately verified OpenZFS capacity and allocation. #194 must prove enforced limits and reserve behavior. |
| `internal/proxmox/home_resources.go` and `lake_test.go` | Reuse exact operation ownership, observed configuration checks, and the lost-reply/reconciliation test pattern. The VM path, API and disk resize are provider-specific. A fresh Incus adapter needs its own identity, task receipt and readback evidence. |
| `internal/resident/home_backup.go` and `home_recovery.go` | Reuse verified receipt/readback and legacy archive compatibility. The current capture includes `proxmox-credentials.json` and archive validation requires it for core-only archives. Separate portable household data from old provider authority only with a reviewed compatibility and recovery design under #63/#195. |
| Setup and identity flow (`home_setup.go`, `home_identity.go`) | Reuse home identity and core-without-Photos intent. Rework domain, owner activation and access around the managed profile and branded sign-in decision #175; this rehearsal makes no UI claim. |

#42 will consume declared application capacity, database and storage needs after the core-only provisioning boundary is proven. #96 will evaluate a matched Photos recovery point under #195. Neither an application-specific branch in core nor an assumed native backup method is needed for this rehearsal.

## Smallest real adapter step

Implement a **read-only** prepared-pair inventory for one separately authorized disposable Incus compute host and OpenZFS storage host. It must identify both targets, available CPU/memory and usable/assigned/reserved storage, the authorized grant boundary, and a fresh target fingerprint that invalidates stale checks. Compare its observations with the synthetic request before adding any create operation. This requires its own scoped authority and target; this PR grants neither. The following create/reconcile step must prove provider-owned operation identity and readback before it can inherit the fixture's retry claim.

## Decisions, dependencies and effort range

| Gate | Planning range for one engineer | Assumptions and main unknowns |
|---|---:|---|
| #193 + #194 first operated home | 6–12 engineer-weeks | Prepared pair and a separately approved disposable target are available. Includes management bootstrap, Incus create/readback, separate storage allocation, browser flow and interruption tests. #42 precedes application-specific work. Transport, reserve policy and privilege scope remain open. |
| #195 independent recovery | 4–8 engineer-weeks | Requires archive and authority decisions #63, branded activation #175, independent off-pool destination and #96 Photos protection evidence. Legacy restore compatibility and successor testing dominate uncertainty. |
| #196 second independent home | 3–6 engineer-weeks | Follows the protected first home. Includes isolation, delegated care, capacity pressure, departure and one-home recovery while the other continues. Operator and household participation add schedule variability. |

These are effort ranges for planning, not delivery dates or support promises. They exclude waiting for Class C decisions, Class D host access, upstream defects and intended-user availability. #192 itself is a synthetic slice, not a reduction in those later qualification gates. Keep #70 open until its continuous household journey passes. Do not infer a live grant from this fixture or the accepted architecture.
