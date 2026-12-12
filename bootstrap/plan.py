"""Render an offline Oikela foundation plan using Python's standard library."""

import argparse
import hashlib
import ipaddress
import json
import re
from pathlib import Path


CONTROLLER_NAME = "oikela-controller"
GUEST_KINDS = {"traefik": "vm", "netbird": "vm", "postgresql": "lxc", "zitadel": "lxc", "forgejo": "lxc"}
PRIVATE_NETWORKS = tuple(
    ipaddress.IPv4Network(cidr) for cidr in ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16")
)
LABEL = re.compile(r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?")
REVISION = re.compile(r"[0-9a-f]{40}|[0-9a-f]{64}")


def require(condition, message):
    if not condition:
        raise ValueError(message)


def require_keys(value, keys, label):
    require(isinstance(value, dict) and set(value) == set(keys), f"invalid {label} fields")


def validate_service_settings(inventory):
    for field in ("dns_provider", "backup_destination"):
        require(isinstance(inventory[field], str) and LABEL.fullmatch(inventory[field]),
                f"{field} must be a lowercase identifier")
    domain = inventory["domain"]
    require(isinstance(domain, str) and "." in domain and len(domain) <= 245
            and all(LABEL.fullmatch(label) for label in domain.split(".")), "invalid domain")
    require(isinstance(inventory["public_ip"], str), "public_ip must be a string")
    public_ip = ipaddress.IPv4Address(inventory["public_ip"])
    documentation_networks = ("192.0.2.0/24", "198.51.100.0/24", "203.0.113.0/24")
    require((public_ip.is_global and not public_ip.is_multicast)
            or any(public_ip in ipaddress.IPv4Network(cidr) for cidr in documentation_networks),
            "public_ip must be a public IPv4 address or a documentation address")


def validate(inventory, revision):
    require(isinstance(inventory, dict), "invalid inventory fields")
    controller = inventory.get("profile") == "proxmox-controller"
    require(type(inventory.get("schema")) is int and inventory["schema"] == 1
            and (controller or inventory.get("profile") == "one-public-ip"),
            "unsupported inventory schema or profile")
    common = {"schema", "profile", "node", "guest_network", "guest_gateway",
              "reserved_networks", "guest_storage", "guests"}
    if controller:
        extra = {"existing_guest_network", "seed_image_sha512", "operator", "operator_key_ref", "recovery_ref"}
    else:
        extra = {"domain", "dns_provider", "public_ip", "backup_destination"}
        if "existing_guest_network" in inventory:
            extra.add("existing_guest_network")
    require_keys(inventory, common | extra, "inventory")
    require(REVISION.fullmatch(revision), "revision must be a full lowercase Git object ID")
    identifiers = ["node", "guest_storage"]
    if "existing_guest_network" in inventory:
        identifiers.append("existing_guest_network")
    if controller:
        identifiers.extend(("operator_key_ref", "recovery_ref"))
        operator = inventory["operator"]
        require(isinstance(operator, str) and re.fullmatch(r"[a-z_][a-z0-9_-]{0,30}", operator)
                and operator != "root", "operator must be a non-root Linux account")
        require(isinstance(inventory["seed_image_sha512"], str)
                and re.fullmatch(r"[0-9a-f]{128}", inventory["seed_image_sha512"]),
                "seed_image_sha512 must be a lowercase SHA-512 digest")
    else:
        validate_service_settings(inventory)
    for field in identifiers:
        require(isinstance(inventory[field], str) and LABEL.fullmatch(inventory[field]),
                f"{field} must be a lowercase identifier")
    for field in ("guest_network", "guest_gateway"):
        require(isinstance(inventory[field], str), f"{field} must be a string")

    guest_network = ipaddress.IPv4Network(inventory["guest_network"])
    require(guest_network.prefixlen <= 29
            and any(guest_network.subnet_of(network) for network in PRIVATE_NETWORKS),
            "guest_network must be private and fit the gateway and service guests")
    require(isinstance(inventory["reserved_networks"], list), "reserved_networks must be a list")
    for cidr in inventory["reserved_networks"]:
        require(not guest_network.overlaps(ipaddress.IPv4Network(cidr)),
                f"guest network overlaps reserved network {cidr}")

    gateway = ipaddress.IPv4Address(inventory["guest_gateway"])
    def usable(address):
        return address in guest_network and address not in (
            guest_network.network_address, guest_network.broadcast_address,
        )

    require(usable(gateway), "gateway must be a usable guest-network address")
    addresses = {gateway}
    guest_ids = set()
    roles = {"controller": "vm"} if controller else GUEST_KINDS
    require_keys(inventory["guests"], roles, "guest roles")
    for role, kind in roles.items():
        guest = inventory["guests"][role]
        guest_fields = ("id", "kind", "ip", "memory_mib", "disk_gib")
        require_keys(guest, guest_fields + (("cores",) if controller else ()), role)
        require(type(guest["id"]) is int and 100 <= guest["id"] <= 999999999,
                f"{role}: invalid Proxmox guest ID")
        require(guest["id"] not in guest_ids, f"{role}: duplicate guest ID")
        require(guest["kind"] == kind, f"{role}: expected {kind}")
        for field in ("memory_mib", "disk_gib") + (("cores",) if controller else ()):
            require(type(guest[field]) is int and guest[field] > 0, f"{role}: invalid {field}")
        require(isinstance(guest["ip"], str), f"{role}: ip must be a string")
        address = ipaddress.IPv4Address(guest["ip"])
        require(usable(address), f"{role}: invalid guest-network address")
        require(address not in addresses, f"{role}: duplicate guest or gateway address")
        addresses.add(address)
        guest_ids.add(guest["id"])


def digest(value):
    canonical = json.dumps(value, sort_keys=True, separators=(",", ":"))
    return hashlib.sha256(canonical.encode()).hexdigest()


def service_stages(inventory):
    domain = inventory["domain"]
    return [
        {"name": "dns", "requires": ["guest-network"], "settings": {
            "domain": domain, "provider": inventory["dns_provider"],
        }},
        {"name": "postgresql", "requires": ["guest-postgresql"], "settings": {}},
        {"name": "traefik", "requires": ["guest-traefik", "dns"], "settings": {
            "public_ip": inventory["public_ip"], "direct_hosts": [f"auth.{domain}", f"direct.{domain}"],
            "proxy_hosts": [f"proxy-test.{domain}"], "proxy_cluster": f"proxy.{domain}",
            "netbird_control": f"access.{domain}",
        }},
        {"name": "zitadel", "requires": ["guest-zitadel", "postgresql", "traefik"], "settings": {
            "issuer": f"https://auth.{domain}",
        }},
        {"name": "netbird", "requires": ["guest-netbird", "zitadel"], "settings": {}},
        {"name": "forgejo", "requires": ["guest-forgejo", "postgresql", "dns"], "settings": {
            "hostname": f"git.{domain}",
        }},
        {"name": "backup-restore", "requires": ["netbird", "forgejo"], "settings": {
            "destination": inventory["backup_destination"],
        }},
    ]


def render_plan(inventory, revision):
    validate(inventory, revision)
    stages = [
        {"name": "recovery-access", "requires": [], "settings": {"node": inventory["node"]}},
        {"name": "guest-network", "requires": ["recovery-access"], "settings": {
            "cidr": inventory["guest_network"], "gateway": inventory["guest_gateway"],
            **({"reuse": inventory["existing_guest_network"]} if "existing_guest_network" in inventory else {}),
        }},
    ]
    for role, guest in sorted(inventory["guests"].items()):
        stages.append({"name": f"guest-{role}", "requires": ["guest-network"], "settings": {
            **guest, "node": inventory["node"], "storage": inventory["guest_storage"],
        }})
    if inventory["profile"] == "proxmox-controller":
        stages[2]["settings"].update(name=CONTROLLER_NAME, seed_image_sha512=inventory["seed_image_sha512"], onboot=False)
        stages.extend([
            {"name": "controller-enrollment", "requires": ["guest-controller"], "settings": {
                "operator": inventory["operator"], "public_key_ref": inventory["operator_key_ref"],
                "release_revision": revision,
            }},
            {"name": "controller-readback", "requires": ["controller-enrollment"], "settings": {
                "provider": "proxmox", "access": "audit",
            }},
            {"name": "controller-recovery", "requires": ["controller-enrollment"], "settings": {
                "recovery_ref": inventory["recovery_ref"],
            }},
        ])
    else:
        stages.extend(service_stages(inventory))
    plan = {"schema": 1, "revision": revision, "inventory_sha256": digest(inventory), "stages": stages}
    return {**plan, "plan_sha256": digest(plan)}


def assess(plan, observed):
    """Assess supplied facts without claiming that any live preflight ran."""
    require_keys(observed, ("inventory_sha256", "revision", "resources", "occupied_guests"), "observation")
    for field in ("inventory_sha256", "revision"):
        require(observed[field] == plan[field], f"observation {field} does not match the plan")
    resources = observed["resources"]
    occupied = observed["occupied_guests"]
    require(isinstance(resources, dict) and isinstance(occupied, list), "invalid observation resources")
    for guest in occupied:
        require_keys(guest, ("id", "ip", "owner"), "occupied guest")
        require(type(guest["id"]) is int and type(guest["ip"]) is str and type(guest["owner"]) is str,
                "invalid occupied guest fields")
        ipaddress.IPv4Address(guest["ip"])

    results = {}
    for stage in plan["stages"]:
        name = stage["name"]
        settings = stage["settings"]
        current = resources.get(name)
        if name in resources:
            require(isinstance(current, dict) and isinstance(current.get("settings"), dict)
                    and type(current.get("verified")) is bool and isinstance(current.get("owner"), str),
                    f"{name}: invalid observed resource")
        status = "pending"
        if name.startswith("guest-") and name != "guest-network" and any(
            (guest["id"] == settings["id"] or guest["ip"] == settings["ip"])
            and (current is None or guest["owner"] != name
                 or guest["id"] != settings["id"] or guest["ip"] != settings["ip"])
            for guest in occupied
        ):
            status = "collision"
        elif current is not None and current["owner"] != name:
            status = "owner-managed"
        elif current is not None and any(
            key not in current["settings"] or current["settings"][key] != value
            for key, value in settings.items()
        ):
            status = "drift"
        elif any(results[dependency] != "verified" for dependency in stage["requires"]):
            status = "blocked"
        elif current is not None:
            status = "verified" if current["verified"] else "verify"
        results[name] = status
    return {"plan_sha256": plan["plan_sha256"], "statuses": results}


def read_json(path):
    return json.loads(path.read_text(encoding="utf-8"))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("inventory", type=Path)
    parser.add_argument("--revision", required=True)
    parser.add_argument("--observed", type=Path, help="Optional local observation JSON for retry assessment")
    args = parser.parse_args()
    try:
        plan = render_plan(read_json(args.inventory), args.revision)
        output = assess(plan, read_json(args.observed)) if args.observed else plan
    except (OSError, ValueError, TypeError) as error:
        parser.error(str(error))
    print(json.dumps(output, indent=2, sort_keys=True))


if __name__ == "__main__":
    main()
