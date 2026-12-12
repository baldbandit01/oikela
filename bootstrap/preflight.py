"""Compare a new Oikela install plan with a local Proxmox snapshot."""

import argparse
import ipaddress
import json
from pathlib import Path

from bootstrap.plan import digest, read_json, render_plan, require, require_keys


def nonnegative_int(value):
    return type(value) is int and value >= 0


def ipv4_set(values, field, parse):
    require(isinstance(values, list) and all(isinstance(value, str) for value in values),
            f"{field} must be a list of IPv4 strings")
    return {parse(value) for value in values}


def evaluate(inventory, revision, snapshot):
    plan = render_plan(inventory, revision)
    require_keys(snapshot, (
        "schema", "node", "online", "available_memory_mib", "cluster_guest_ids",
        "allocated_ipv4", "allocated_ipv4_networks", "storage",
    ), "Proxmox snapshot")
    require(type(snapshot["schema"]) is int and snapshot["schema"] == 1, "unsupported snapshot schema")
    require(isinstance(snapshot["node"], str) and type(snapshot["online"]) is bool,
            "snapshot has invalid node or online fields")
    require(nonnegative_int(snapshot["available_memory_mib"]), "invalid available memory")
    ids = snapshot["cluster_guest_ids"]
    require(isinstance(ids, list) and all(type(guest_id) is int and 100 <= guest_id <= 999999999
                                          for guest_id in ids), "invalid cluster guest IDs")
    addresses = ipv4_set(snapshot["allocated_ipv4"], "allocated_ipv4", ipaddress.IPv4Address)
    networks = ipv4_set(snapshot["allocated_ipv4_networks"], "allocated_ipv4_networks", ipaddress.IPv4Network)
    require(isinstance(snapshot["storage"], dict), "storage must be a mapping")
    for storage in snapshot["storage"].values():
        require_keys(storage, ("available", "content", "available_gib"), "storage entry")
        require(type(storage["available"]) is bool and nonnegative_int(storage["available_gib"])
                and isinstance(storage["content"], list)
                and all(isinstance(kind, str) for kind in storage["content"]),
                "invalid storage availability, capacity, or content")

    guests = inventory["guests"]
    required_memory = sum(guest["memory_mib"] for guest in guests.values())
    required_disk = sum(guest["disk_gib"] for guest in guests.values())
    findings = []

    if snapshot["node"] != inventory["node"]:
        findings.append(f"Snapshot node {snapshot['node']} does not match target {inventory['node']}.")
    if not snapshot["online"]:
        findings.append("Target node is offline.")
    if snapshot["available_memory_mib"] < required_memory:
        findings.append(f"Need {required_memory} MiB RAM, with {snapshot['available_memory_mib']} MiB available.")

    guest_network = ipaddress.IPv4Network(inventory["guest_network"])
    gateway = ipaddress.IPv4Address(inventory["guest_gateway"])
    reuse = inventory.get("existing_guest_network")
    if reuse and (guest_network not in networks or gateway not in addresses):
        findings.append(f"Existing network {reuse} requires the exact subnet and gateway in the snapshot.")
    for network in sorted(networks):
        if guest_network.overlaps(network) and not (reuse and network == guest_network):
            findings.append(f"Guest network {guest_network} overlaps existing allocation {network}.")
    if not reuse and gateway in addresses:
        findings.append(f"Gateway address {inventory['guest_gateway']} is already allocated.")
    for role, guest in sorted(guests.items()):
        if guest["id"] in ids:
            findings.append(f"{role}: guest ID {guest['id']} is already allocated in the cluster.")
        if ipaddress.IPv4Address(guest["ip"]) in addresses:
            findings.append(f"{role}: address {guest['ip']} is already allocated.")

    storage_name = inventory["guest_storage"]
    storage = snapshot["storage"].get(storage_name)
    if storage is None or not storage["available"]:
        findings.append(f"Storage {storage_name} is unavailable on the target node.")
    else:
        required_content = {"vm": "images", "lxc": "rootdir"}
        for content in sorted({required_content[guest["kind"]] for guest in guests.values()}):
            if content not in storage["content"]:
                findings.append(f"Storage {storage_name} does not support {content}.")
        if storage["available_gib"] < required_disk:
            findings.append(f"Need {required_disk} GiB on {storage_name}, with {storage['available_gib']} GiB available.")

    return {
        "status": "blocked" if findings else "pass",
        "plan_sha256": plan["plan_sha256"],
        "snapshot_sha256": digest(snapshot),
        "required_memory_mib": required_memory,
        "required_disk_gib": required_disk,
        "findings": findings,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("inventory", type=Path)
    parser.add_argument("--revision", required=True)
    parser.add_argument("--snapshot", type=Path, required=True)
    args = parser.parse_args()
    try:
        report = evaluate(read_json(args.inventory), args.revision, read_json(args.snapshot))
    except (OSError, ValueError, TypeError) as error:
        parser.error(str(error))
    print(json.dumps(report, indent=2, sort_keys=True))
    return 1 if report["status"] == "blocked" else 0


if __name__ == "__main__":
    raise SystemExit(main())
