# Bootstrap and validation

**Scope:** Reference foundation planner, site conventions and qualification procedures. For current controller installation see [installer guide](install-controller.md). Historical approvals apply to their specific operations.

## Install contract

The first implementation targets an enrolled, preinstalled Proxmox host. Use
one inventory for interactive answers and automation. Collect the domain and
DNS delegation, one-IP network and address space, target host and disks,
backup destination, and independent recovery identities. Keep secret values
outside repository history. Use placeholder names and synthetic data for
initial fixtures.

1. Validate inventory with no infrastructure writes. Detect subnet and resource
   collisions, missing capabilities, and unapproved storage targets.
2. Render a reviewable plan tied to the inventory and release revision. Reuse
   the existing plan-and-resume approach without inheriting guest IDs,
   allocations, or the old migration order.
3. Establish and verify local admin and console recovery first. Provision guests
   with Proxmox API or CLI, then use Cloud-Init for VMs and Ansible for guest and
   service configuration. Start DNS, database, Traefik, and Zitadel before
   NetBird enrollment. Start Forgejo after its own dependencies are ready.
4. Record progress after checking each stage. On a retry, verify existing
   resources and reject unexpected ownership or drift before writing.
5. Hand off service URLs, actionable status, backup and restore results, and
   recovery instructions. A later bare-metal profile can generate a Proxmox
   unattended answer file from approved disks and use the same guest bootstrap.
   Start from a release bundle accessible without the stack being installed.

## Acceptance gates

| Stage | Evidence required |
| --- | --- |
| Offline implementation | Versioned example inventory, deterministic plan, repeatable fixture tests for conflicts, retries, failed prerequisites, and preserved owner overrides. |
| Disposable one-IP rehearsal | Direct and Proxy routes, certificate issuance and renewal, denied unauthorized access, remote peer enrollment, and independent operator recovery with DNS, NetBird, Zitadel, and Forgejo unavailable in turn. |
| Replacement-guest recovery | Restore from the encrypted off-site destination using the recovery packet. Record elapsed time, restored data age, known data and metadata checks, and credential dependencies. |
| Reference storage | Test mapped IDs, expected export and sentinel checks, cold boot with missing storage, link interruption under I/O, remount, quota exhaustion, and ownership-preserving restore. |
| Photos and Bridge | Native AMD64 image set from one Bridge revision, Immich database extension query and restore, remote phone upload, synthetic import and export, fail-closed worker mounts, and working-space recovery. |

The historical bootstrap's five synthetic tests passed during design review.
They exercised the reference checkout only. The offline planner below has its
own fixture suite. Runtime rehearsals, image builds, publication, and live provider
changes require their own approved execution scope.

## Run the offline planner

Use Python 3 with no third-party packages. Pass the full revision of the
release being planned. The example uses reserved DNS and public IP values.

```sh
python3 -B bootstrap/plan.py inventory/examples/one-ip.json --revision "$(git rev-parse HEAD)"
python3 -B -m unittest discover -s tests -v
```

The output includes the inventory digest, plan digest, and ordered stages with
explicit prerequisites. Fill `reserved_networks` with all allocations the guest
network must avoid, including storage, management, and routed LANs. Address
and guest-ID collision checks use the supplied inventory and observations.

To assess a retry, pass `--observed path/to/observation.json`. The observation
must carry the same `revision` and `inventory_sha256` as the plan. Begin with
`"resources": {}` and `"occupied_guests": []`. Resource keys are stage names.
Each resource carries `owner` (the stage name for managed resources),
`settings` (the observed values), and a boolean `verified` from the operator
or future verifier. Occupied guests carry numeric `id`, string `ip`, and
string `owner`.

A stage without verified prerequisites is blocked. Matching resources that
still require a check are marked `verify`. Address or ID conflicts, owner-managed
resources, and changes to managed settings prevent dependent stages from
proceeding. Additional settings are preserved. The assessment reads the
supplied facts and makes no changes. Authenticated collection for the preflight snapshot is described below.
Collecting retry observations and applying a plan remain future work.

## Review the Proxmox preflight

Run these commands from the repository root to read the latest commit and
exercise the synthetic pass case. Replace `HEAD` with the commit you want to
review if the branch has moved.

```sh
git show --stat HEAD
git show HEAD -- bootstrap/preflight.py inventory/examples/one-ip.json tests/test_preflight.py
python3 -B -m unittest discover -s tests -v
python3 -B -m bootstrap.preflight inventory/examples/one-ip.json \
  --revision "$(git rev-parse HEAD)" --snapshot tests/fixtures/proxmox-snapshot.json
```

Start with the inventory and fixture to see the proposed and existing values.
In `bootstrap/preflight.py`, read `evaluate()` for the checks and `main()` for
the entry point. It reads two JSON files and emits a report to standard output.
In the tests, look for each decision you expect the tool to enforce. Try setting
`online` to `false` in a temporary copy of the fixture and running the command
against that copy. Expect a blocked report and exit 1. A passing report exits 0.
Missing or malformed input exits 2.

The snapshot is a normalized set of facts for a new installation. It is not a
raw API export. The collector and operator claims together supply the target
node and its running status, cluster-wide guest IDs, known allocated addresses
and subnets, and the storage enabled on that node with content types and
available space. Collect address claims from network records as well as
Proxmox, since guest IDs and addresses have different sources. Record memory
and disk capacity available to this install after operator reserves and
existing commitments. Keep actual snapshots outside Git.

The example sizes are provisional. The preflight checks the aggregate memory
and disk budget, both VM and LXC content support, and collisions against supplied
allocations. By default it blocks subnet overlap. For deliberate reuse of an existing
network, set `existing_guest_network` to its operator-confirmed name, and
include the exact subnet and gateway in the claims or observed data. Preflight
still checks all proposed guest IPs and blocks other overlapping CIDRs. The
name is an operator declaration. The collector does not verify SDN identity,
VNet attachment, or firewall policy. A pass describes the supplied snapshot. It does
not establish freshness, address discovery completeness, CPU capacity,
image availability, ingress reachability, or readiness to provision.

## Review and run the snapshot collector

The collector makes five GET requests for nodes, cluster guest IDs, target node
memory, target node interfaces, and target node storage. TLS certificate and
hostname checks stay enabled. The client refuses redirects and proxies. It
reads a token from a hidden terminal prompt and emits only the normalized
snapshot to standard output. The API response and transport tests use simulated
responses with no network calls.

Before an authorized collection, verify that both the token and its backing
user have effective audit visibility across all cluster guests and the selected
node and storage. Proxmox can filter resource listings by permissions. A
successful HTTP response alone cannot establish complete guest visibility.
Use a privilege-separated audit token with no write privileges. If the endpoint
uses the Proxmox cluster CA, use a trusted local copy of its public CA certificate.
[Proxmox API and token guidance](https://pve.proxmox.com/pve-docs/pve-admin-guide.pdf)

Prepare an operator claims JSON file outside Git. Include allocated guest,
DHCP, SDN, routed and other off-node addresses and subnets relevant to the
installation. Proxmox interface data alone does not enumerate those claims.
Reserve memory and disk for host headroom and existing commitments beyond
what the API's available capacity already accounts for.

```json
{
  "allocated_ipv4": ["192.168.50.10"],
  "allocated_ipv4_networks": ["192.168.50.0/24"],
  "reserved_memory_mib": 4096,
  "reserved_disk_gib": 10
}
```

For a future authorized run, substitute the approved origin, node, private
files, and CA in this example. Omit the CA option if the origin's certificate
chains to system trust.

```sh
python3 -B -m bootstrap.collect_proxmox --url https://pve.example:8006 \
  --node example-pve --claims /private/proxmox-claims.json \
  --ca-file /private/proxmox-ca.pem > /private/proxmox-snapshot.json
```

Use the resulting snapshot as the preflight input. Recollect and verify the
source data before any provisioning decision. The collector does not create or
configure guests.

To review offline, read the GET client and normalization in
`bootstrap/collect_proxmox.py`, then run
`python3 -B -m unittest discover -s tests -p 'test_collect_proxmox.py' -v`.

## Fresh-image qualification

Template and clone rehearsals provided evidence about firmware, storage
mapping, boot and recovery. Current controller and workload provisioning
follows the [fresh-image decision](decisions/adr-fresh-image-infrastructure-provisioning.md).
Use reviewed upstream images and allocate guest IDs from current provider
inventory. Historical guest numbering and templates were tenant-specific.
