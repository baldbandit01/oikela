"""Collect a Proxmox preflight snapshot with read-only API calls."""

import argparse
import getpass
import ipaddress
import json
from pathlib import Path
import ssl
import socket
from urllib.error import HTTPError, URLError
from urllib.parse import urlsplit
from urllib.request import HTTPSHandler, HTTPRedirectHandler, ProxyHandler, Request, build_opener
import warnings

from bootstrap.plan import LABEL, read_json, require, require_keys
from bootstrap.preflight import ipv4_set, nonnegative_int

MIB = 1024**2
GIB = 1024**3


class RefuseRedirects(HTTPRedirectHandler):
    def redirect_request(self, request, fp, code, message, headers, new_url):
        return None


def api_origin(url):
    parts = urlsplit(url)
    require(parts.scheme == "https" and parts.hostname and parts.username is None
            and parts.password is None and parts.path in ("", "/")
            and not parts.query and not parts.fragment,
            "API URL must be a bare HTTPS origin without credentials")
    require(parts.port is None or parts.port > 0, "invalid API port")
    return f"https://{parts.netloc}"


class ProxmoxReader:
    def __init__(self, url, token, ca_file=None):
        self.origin = api_origin(url)
        require(token.isascii() and token.isprintable() and "!" in token and "=" in token,
                "invalid Proxmox API token")
        self.authorization = f"PVEAPIToken={token}"
        context = ssl.create_default_context(cafile=ca_file)
        self.opener = build_opener(ProxyHandler({}), HTTPSHandler(context=context), RefuseRedirects())

    def get(self, path):
        request = Request(f"{self.origin}/api2/json{path}", method="GET",
                          headers={"Authorization": self.authorization, "Accept": "application/json"})
        try:
            with self.opener.open(request, timeout=15) as response:
                result = json.load(response)
        except HTTPError as error:
            error.close()
            raise ValueError(f"Proxmox GET {path} returned HTTP {error.code}") from None
        except URLError as error:
            reason = error.reason
            if isinstance(reason, ssl.SSLCertVerificationError):
                detail = f"TLS certificate verification failed ({reason.verify_message})"
            elif isinstance(reason, socket.gaierror):
                detail = "DNS lookup failed"
            elif isinstance(reason, TimeoutError):
                detail = "connection timed out"
            elif isinstance(reason, ConnectionRefusedError):
                detail = "connection refused"
            elif isinstance(reason, OSError):
                detail = f"connection failed ({type(reason).__name__}, errno {reason.errno})"
            else:
                detail = "connection failed"
            raise ValueError(f"Proxmox GET {path}: {detail}") from None
        except (OSError, ValueError) as error:
            raise ValueError(f"Proxmox GET {path} failed ({type(error).__name__})") from None
        require(isinstance(result, dict) and "data" in result, f"invalid Proxmox response for {path}")
        return result["data"]


def rows(value, label):
    require(isinstance(value, list) and all(isinstance(row, dict) for row in value),
            f"invalid Proxmox {label} list")
    return value


def collect(reader, node, claims):
    require(isinstance(node, str) and LABEL.fullmatch(node), "invalid Proxmox node name")
    require_keys(claims, ("allocated_ipv4", "allocated_ipv4_networks", "reserved_memory_mib",
                          "reserved_disk_gib"), "operator claims")
    addresses = ipv4_set(claims["allocated_ipv4"], "allocated_ipv4", ipaddress.IPv4Address)
    networks = ipv4_set(claims["allocated_ipv4_networks"], "allocated_ipv4_networks", ipaddress.IPv4Network)
    require(nonnegative_int(claims["reserved_memory_mib"]) and nonnegative_int(claims["reserved_disk_gib"]),
            "capacity reserves must be nonnegative integers")

    nodes = rows(reader.get("/nodes"), "node")
    matches = [row for row in nodes if row.get("node") == node]
    require(len(matches) == 1 and matches[0].get("status") in ("online", "offline", "unknown"),
            "target node is missing or has invalid status")
    online = matches[0]["status"] == "online"

    guest_ids = set()
    for row in rows(reader.get("/cluster/resources?type=vm"), "cluster guest"):
        guest_id = row.get("vmid")
        require(row.get("type") in ("qemu", "lxc") and type(guest_id) is int
                and 100 <= guest_id <= 999999999, "invalid Proxmox cluster guest")
        guest_ids.add(guest_id)

    memory_mib = 0
    storage = {}
    if online:
        status = reader.get(f"/nodes/{node}/status")
        memory = status.get("memory") if isinstance(status, dict) else None
        require(isinstance(memory, dict), "missing Proxmox memory data")
        available = memory.get("available", memory.get("free"))
        require(nonnegative_int(available), "invalid available memory from Proxmox")
        memory_mib = max(0, available // MIB - claims["reserved_memory_mib"])

        for row in rows(reader.get(f"/nodes/{node}/network"), "network"):
            cidr = row.get("cidr")
            if not cidr and row.get("address") and row.get("netmask") is not None:
                cidr = f"{row['address']}/{row['netmask']}"
            if cidr:
                interface = ipaddress.IPv4Interface(cidr)
                addresses.add(interface.ip)
                networks.add(interface.network)
            elif row.get("address") or row.get("method") == "dhcp":
                raise ValueError("Proxmox interface has no known IPv4 prefix; verify node network data")

        for row in rows(reader.get(f"/nodes/{node}/storage"), "storage"):
            name = row.get("storage")
            active = row.get("active", 0)
            enabled = row.get("enabled", 0)
            require(isinstance(name, str) and name and name not in storage
                    and type(active) in (bool, int) and active in (0, 1)
                    and type(enabled) in (bool, int) and enabled in (0, 1), "invalid Proxmox storage state")
            usable = bool(active and enabled)
            available = row.get("avail", 0 if not usable else None)
            content = row.get("content", "" if not usable else None)
            require(isinstance(content, str) and nonnegative_int(available), "invalid Proxmox storage details")
            storage[name] = {
                "available": usable,
                "content": sorted(filter(None, content.split(","))),
                "available_gib": max(0, available // GIB - claims["reserved_disk_gib"]) if usable else 0,
            }
    return {
        "schema": 1, "node": node, "online": online, "available_memory_mib": memory_mib,
        "cluster_guest_ids": sorted(guest_ids),
        "allocated_ipv4": [str(value) for value in sorted(addresses)],
        "allocated_ipv4_networks": [str(value) for value in sorted(networks)],
        "storage": storage,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--url", required=True, help="Proxmox HTTPS origin, including its port")
    parser.add_argument("--node", required=True)
    parser.add_argument("--claims", required=True, type=Path, help="Local network allocations and capacity reserves")
    parser.add_argument("--ca-file", type=Path, help="Trusted CA certificate for the Proxmox endpoint")
    args = parser.parse_args()
    try:
        api_origin(args.url)
        claims = read_json(args.claims)
        with warnings.catch_warnings():
            warnings.simplefilter("error", getpass.GetPassWarning)
            token = getpass.getpass("Proxmox API token (user@realm!name=secret): ")
        result = collect(ProxmoxReader(args.url, token, args.ca_file), args.node, claims)
    except (ValueError, TypeError, OSError, EOFError, getpass.GetPassWarning) as error:
        parser.error(str(error))
    print(json.dumps(result, indent=2, sort_keys=True))


if __name__ == "__main__":
    main()
