import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

from bootstrap.preflight import evaluate


ROOT = Path(__file__).resolve().parents[1]
INVENTORY = ROOT / "inventory/examples/one-ip.json"
SNAPSHOT = ROOT / "tests/fixtures/proxmox-snapshot.json"
REVISION = "a" * 40


class PreflightTest(unittest.TestCase):
    def setUp(self):
        self.inventory = json.loads(INVENTORY.read_text())
        self.snapshot = json.loads(SNAPSHOT.read_text())

    def report(self):
        return evaluate(self.inventory, REVISION, self.snapshot)

    def test_clean_snapshot_has_expected_budget(self):
        original = json.dumps(self.snapshot)
        report = self.report()
        self.assertEqual(report["status"], "pass")
        self.assertEqual(report["findings"], [])
        self.assertEqual(report["required_memory_mib"], 12288)
        self.assertEqual(report["required_disk_gib"], 104)
        self.assertEqual(json.dumps(self.snapshot), original)

    def test_conflicts_include_reserved_gateway_and_cluster_ids(self):
        self.snapshot["cluster_guest_ids"].append(301)
        self.snapshot["allocated_ipv4"].extend(["10.77.10.1", "10.77.10.11"])
        self.snapshot["allocated_ipv4_networks"].append("10.77.10.128/25")
        report = self.report()
        self.assertEqual(report["status"], "blocked")
        self.assertEqual(len(report["findings"]), 4)
        for expected in ("overlaps", "Gateway address", "guest ID 301", "10.77.10.11"):
            self.assertTrue(any(expected in finding for finding in report["findings"]), report)

    def test_explicit_reuse_requires_exact_subnet_and_gateway(self):
        self.inventory["existing_guest_network"] = "srprod"
        self.assertEqual(self.report()["status"], "blocked")
        self.snapshot["allocated_ipv4_networks"].append("10.77.10.0/24")
        self.snapshot["allocated_ipv4"].append("10.77.10.1")
        self.assertEqual(self.report()["status"], "pass")
        self.snapshot["allocated_ipv4"].append("10.77.10.10")
        self.snapshot["allocated_ipv4_networks"].append("10.77.10.128/25")
        self.assertEqual(len(self.report()["findings"]), 2)

    def test_node_and_capacity_findings_accumulate(self):
        self.snapshot.update(node="other-pve", online=False, available_memory_mib=12287)
        self.snapshot["storage"]["local-zfs"].update(content=["images"], available_gib=103)
        report = self.report()
        self.assertEqual(report["status"], "blocked")
        self.assertEqual(len(report["findings"]), 5)
        for expected in ("target", "offline", "MiB", "rootdir", "GiB"):
            self.assertTrue(any(expected in finding for finding in report["findings"]), report)

    def test_missing_or_disabled_storage_blocks(self):
        self.snapshot["storage"]["local-zfs"]["available"] = False
        self.assertIn("unavailable", self.report()["findings"][0])
        self.snapshot["storage"].clear()
        self.assertIn("unavailable", self.report()["findings"][0])

    def test_invalid_snapshot_cannot_pass(self):
        self.snapshot["available_memory_mib"] = True
        with self.assertRaisesRegex(ValueError, "invalid available memory"):
            self.report()
        self.snapshot["available_memory_mib"] = 32768
        del self.snapshot["cluster_guest_ids"]
        with self.assertRaisesRegex(ValueError, "invalid Proxmox snapshot fields"):
            self.report()

    def test_cli_exit_codes(self):
        with tempfile.TemporaryDirectory() as directory:
            snapshot_path = Path(directory) / "snapshot.json"
            command = [
                sys.executable, "-B", "-m", "bootstrap.preflight", str(INVENTORY),
                "--revision", REVISION, "--snapshot", str(snapshot_path),
            ]
            for online, exit_code in ((True, 0), (False, 1)):
                with self.subTest(online=online):
                    self.snapshot["online"] = online
                    snapshot_path.write_text(json.dumps(self.snapshot))
                    result = subprocess.run(command, cwd=ROOT, capture_output=True, text=True)
                    self.assertEqual(result.returncode, exit_code, result.stderr)
                    self.assertEqual(json.loads(result.stdout), self.report())
            snapshot_path.write_text("{}")
            result = subprocess.run(command, cwd=ROOT, capture_output=True, text=True)
            self.assertEqual(result.returncode, 2)
            self.assertIn("invalid Proxmox snapshot fields", result.stderr)
