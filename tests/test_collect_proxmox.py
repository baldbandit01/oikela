import io
import json
from pathlib import Path
import unittest
from unittest.mock import patch
from urllib.error import HTTPError, URLError

from bootstrap.collect_proxmox import GIB, MIB, ProxmoxReader, RefuseRedirects, collect
from bootstrap.preflight import evaluate


class FakeReader:
    def __init__(self, responses):
        self.responses = responses
        self.paths = []

    def get(self, path):
        self.paths.append(path)
        return self.responses[path]


class CollectorTest(unittest.TestCase):
    def setUp(self):
        self.responses = {
            "/nodes": [{"node": "example-pve", "status": "online"}],
            "/cluster/resources?type=vm": [
                {"type": "lxc", "vmid": 200}, {"type": "qemu", "vmid": 100},
            ],
            "/nodes/example-pve/status": {"memory": {"available": 36 * GIB + 9}},
            "/nodes/example-pve/network": [
                {"iface": "vmbr2", "cidr": "10.77.20.1/24"},
                {"iface": "vmbr3", "address": "10.80.0.1", "netmask": "255.255.255.0"},
                {"iface": "vmbr4", "cidr6": "2001:db8::1/64"},
            ],
            "/nodes/example-pve/storage": [
                {"storage": "local-zfs", "active": 1, "enabled": True,
                 "avail": 210 * GIB + 9, "content": "rootdir,images"},
                {"storage": "inactive", "enabled": 1},
            ],
        }
        self.reader = FakeReader(self.responses)
        self.claims = {
            "allocated_ipv4": ["192.168.50.10", "10.77.20.1"],
            "allocated_ipv4_networks": ["192.168.50.0/24"],
            "reserved_memory_mib": 4096,
            "reserved_disk_gib": 10,
        }

    def snapshot(self):
        return collect(self.reader, "example-pve", self.claims)

    def test_snapshot_feeds_preflight_and_reports_external_conflicts(self):
        inventory = json.loads(Path("inventory/examples/one-ip.json").read_text())
        snapshot = self.snapshot()
        self.assertEqual(self.reader.paths, list(self.responses))
        self.assertEqual(snapshot["cluster_guest_ids"], [100, 200])
        self.assertEqual(snapshot["allocated_ipv4"], ["10.77.20.1", "10.80.0.1", "192.168.50.10"])
        self.assertEqual(snapshot["allocated_ipv4_networks"], ["10.77.20.0/24", "10.80.0.0/24", "192.168.50.0/24"])
        self.assertEqual(snapshot["available_memory_mib"], 32768)
        self.assertEqual(snapshot["storage"]["local-zfs"]["available_gib"], 200)
        self.assertFalse(snapshot["storage"]["inactive"]["available"])
        self.assertEqual(evaluate(inventory, "a" * 40, snapshot)["status"], "pass")
        self.claims["allocated_ipv4"].append("10.77.10.13")
        self.assertIn("zitadel: address", evaluate(inventory, "a" * 40, self.snapshot())["findings"][0])

    def test_offline_node_skips_node_specific_requests(self):
        self.responses["/nodes"][0]["status"] = "offline"
        snapshot = self.snapshot()
        self.assertFalse(snapshot["online"])
        self.assertEqual(snapshot["storage"], {})
        self.assertEqual(self.reader.paths, ["/nodes", "/cluster/resources?type=vm"])

    def test_pve8_free_memory_and_excess_reserve(self):
        self.responses["/nodes/example-pve/status"]["memory"] = {"free": 15 * MIB}
        self.assertEqual(self.snapshot()["available_memory_mib"], 0)

    def test_malformed_api_data_fails_closed(self):
        self.responses["/cluster/resources?type=vm"] = [{"type": "qemu"}]
        with self.assertRaisesRegex(ValueError, "invalid Proxmox cluster guest"):
            self.snapshot()

    def test_https_get_and_sanitized_http_failure(self):
        token = "reader@pve!test=fixture-secret"
        with patch("bootstrap.collect_proxmox.build_opener") as build:
            reader = ProxmoxReader("https://pve.example:8006", token)
            opener = build.return_value
            opener.open.return_value = io.BytesIO(b'{"data": []}')
            self.assertEqual(reader.get("/nodes"), [])
            request = opener.open.call_args.args[0]
            self.assertEqual(request.get_method(), "GET")
            self.assertEqual(request.full_url, "https://pve.example:8006/api2/json/nodes")
            self.assertEqual(request.get_header("Authorization"), f"PVEAPIToken={token}")
            self.assertIsInstance(build.call_args.args[-1], RefuseRedirects)
            self.assertIsNone(build.call_args.args[-1].redirect_request(request, None, 302, "", {}, "https://other.example"))
            opener.open.side_effect = HTTPError(request.full_url, 403, token, {}, None)
            with self.assertRaisesRegex(ValueError, "^Proxmox GET /nodes returned HTTP 403$"):
                reader.get("/nodes")

    def test_transport_error_identifies_timeout_without_raw_message(self):
        with patch("bootstrap.collect_proxmox.build_opener") as build:
            reader = ProxmoxReader("https://pve.example", "reader@pve!test=fixture-secret")
            build.return_value.open.side_effect = URLError(TimeoutError("internal details"))
            with self.assertRaisesRegex(ValueError, "^Proxmox GET /nodes: connection timed out$"):
                reader.get("/nodes")

    def test_unsafe_urls_rejected(self):
        for url in ("http://pve.example", "https://user:pass@pve.example", "https://pve.example/nodes"):
            with self.subTest(url=url), self.assertRaisesRegex(ValueError, "bare HTTPS origin"):
                ProxmoxReader(url, "reader@pve!test=fixture-secret")
