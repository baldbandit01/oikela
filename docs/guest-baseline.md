# Guest baseline

**Scope:** Reference and rehearsal tooling. The product runtime commitment is in [control-plane decisions](control-plane-design.md).

This Ansible baseline is retained for rehearsal and comparison. The oikela
product runtime will not require it.

## Where automation runs

| Component | Responsibility |
| --- | --- |
| External Ansible controller | Read inventory and authorized credentials, run preflight, and orchestrate approved changes. Use the enrolled controller guest on an approved private management path. An operator workstation can run the initial offline checks. |
| Hypervisor or compute provider | Expose read-only inventory and a separately permissioned provisioning interface. Create guests and deliver first-boot metadata through a provider adapter. |
| Guest | Start with Python, SSH access, and an administrative account from Cloud-Init or the container enrollment path. The baseline then converges common Debian settings over SSH. |
| Source and CI | GitHub `main` holds integrated source and synthetic examples. Use private inventory with the authorized operator. Ordinary CI runs offline checks. An isolated deployment runner is a separate deployment option. |

Run the offline checks from a development environment. A live controller
needs an authorized route to the guests. The existing Proxmox API snapshot
token remains read-only. It does not authorize guest creation or SSH. For this standalone role, prepare and enroll the approved guests before a controller run. Proxmox provider workflows are covered in the [qualification record](controller-enrollment-lab.md).

For oikela, put the installer on a workstation, temporary trusted
controller, or explicitly provisioned management guest. The wizard collects
site inputs and enrolls the provider. A hypervisor-side enrollment step can
be a small adapter where necessary. The workflow and recovery bundle remain
available independently of the hypervisor and the source or release host.

See [controller bootstrap](controller-bootstrap.md) for the controller-first plan.

## Review the role offline

The role uses Ansible Core 2.19 and the controller's OpenSSH tools. All
targets and operator keys originate in inventory. See
[example inventory](../ansible/inventory/examples/debian.yml). To syntax-check
and exercise two synthetic inventories, run from the repository root:

```sh
bash tests/guest-baseline.sh
```

For reviewed inventory on a connected controller, use
`ansible-playbook -i /path/to/inventory.yml ansible/guest-baseline.yml --tags validate`
for controller-side input validation. The live apply is the same command
without `--tags validate` and needs its own execution approval.

The role preserves entries outside its managed authorized-keys block. It
installs common Debian packages, creates the inventory-selected operator,
and writes a managed sudo policy. Existing sudo grants from Cloud-Init or
other files remain in effect until reviewed separately. Verify effective
sudo for adopted guests. Docker membership is opt-in and requires an
existing docker group. Existing supplementary memberships are preserved.
The role does not provision Docker.

Supply a unique console recovery password hash only through a protected input,
such as encrypted Ansible variables. Reuse the same hash on repeat runs to
avoid rotating the credential. Keep the underlying password in the independent
recovery kit. If the input is omitted, the role leaves the current password
state alone.

The key-only SSH drop-in is an explicit guest-wide opt-in. Confirm a working
key login and console recovery before enabling it. The role checks the effective
policy for the operator in a local SSH context before reload. During live
qualification, test a fresh SSH login from the real controller and review
any address-dependent Match directives. Exercise a second apply on both a
disposable VM and an LXC to check idempotence. The offline suite does not
qualify runtime account changes, SSH reload, or privilege policy.
