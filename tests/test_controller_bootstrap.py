import json
from pathlib import Path
import unittest

from bootstrap.plan import assess, render_plan
from bootstrap.preflight import evaluate


ROOT = Path(__file__).resolve().parents[1]
REVISION = "a" * 40


class ControllerBootstrapTest(unittest.TestCase):
    def setUp(self):
        self.inventory = json.loads((ROOT / "inventory/examples/proxmox-controller.json").read_text())
        self.snapshot = json.loads((ROOT / "tests/fixtures/proxmox-snapshot.json").read_text())
        self.snapshot["storage"]["local-zfs"]["content"] = ["images"]

    def test_only_controller_is_planned(self):
        plan = render_plan(self.inventory, REVISION)
        self.assertEqual([stage["name"] for stage in plan["stages"]], [
            "recovery-access", "guest-network", "guest-controller",
            "controller-enrollment", "controller-readback", "controller-recovery",
        ])
        self.assertEqual(plan, render_plan(self.inventory, REVISION))
        self.assertFalse(plan["stages"][2]["settings"]["onboot"])
        self.assertEqual(plan["stages"][3]["settings"]["operator"], "home-operator")

    def test_service_guest_cannot_enter_bootstrap_plan(self):
        self.inventory["guests"]["forgejo"] = {}
        with self.assertRaisesRegex(ValueError, "invalid guest roles"):
            render_plan(self.inventory, REVISION)

    def test_seed_digest_must_be_valid(self):
        self.inventory["seed_image_sha512"] = "missing"
        with self.assertRaisesRegex(ValueError, "SHA-512 digest"):
            render_plan(self.inventory, REVISION)

    def test_preflight_requires_no_template_and_checks_vm_budget(self):
        report = evaluate(self.inventory, REVISION, self.snapshot)
        self.assertEqual(report["status"], "pass")
        self.assertEqual(report["required_memory_mib"], 2048)
        self.assertEqual(report["required_disk_gib"], 16)
        self.snapshot["allocated_ipv4"].append(self.inventory["guests"]["controller"]["ip"])
        findings = evaluate(self.inventory, REVISION, self.snapshot)["findings"]
        self.assertEqual(len(findings), 1)
        self.assertIn("address", findings[0])

    def test_enrollment_gates_readback_and_recovery(self):
        plan = render_plan(self.inventory, REVISION)
        observation = {
            "revision": REVISION, "inventory_sha256": plan["inventory_sha256"],
            "resources": {}, "occupied_guests": [],
        }
        for stage in plan["stages"][:3]:
            name = stage["name"]
            observation["resources"][name] = {
                "owner": name, "settings": stage["settings"], "verified": True,
            }
        statuses = assess(plan, observation)["statuses"]
        self.assertEqual(statuses["controller-enrollment"], "pending")
        self.assertEqual(statuses["controller-readback"], "blocked")
        self.assertEqual(statuses["controller-recovery"], "blocked")
