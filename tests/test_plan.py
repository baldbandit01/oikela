import copy
import json
from pathlib import Path
import subprocess
import sys
import unittest

from bootstrap.plan import assess, render_plan


ROOT = Path(__file__).resolve().parents[1]
INVENTORY = ROOT / "inventory/examples/one-ip.json"
REVISION = "a" * 40


class PlanTest(unittest.TestCase):
    def setUp(self):
        self.inventory = json.loads(INVENTORY.read_text())
        self.plan = render_plan(self.inventory, REVISION)
        self.observed = {
            "inventory_sha256": self.plan["inventory_sha256"],
            "revision": REVISION,
            "resources": {},
            "occupied_guests": [],
        }

    def record(self, name, verified=True, owner=None):
        stage = next(stage for stage in self.plan["stages"] if stage["name"] == name)
        current = {
            "owner": name if owner is None else owner,
            "verified": verified,
            "settings": copy.deepcopy(stage["settings"]),
        }
        self.observed["resources"][name] = current
        return current["settings"]

    def statuses(self):
        return assess(self.plan, self.observed)["statuses"]

    def test_cli_and_deterministic_plan(self):
        self.inventory["guests"] = dict(reversed(list(self.inventory["guests"].items())))
        self.assertEqual(render_plan(self.inventory, REVISION), self.plan)
        self.assertNotEqual(render_plan(self.inventory, "b" * 40)["plan_sha256"], self.plan["plan_sha256"])
        output = subprocess.check_output([
            sys.executable, "-B", str(ROOT / "bootstrap/plan.py"), str(INVENTORY), "--revision", REVISION,
        ], text=True)
        self.assertEqual(json.loads(output), self.plan)

    def test_apps_depend_on_their_own_guests_and_database(self):
        stages = {stage["name"]: stage for stage in self.plan["stages"]}
        self.assertEqual(stages["backup-restore"]["requires"], ["netbird"])
        self.assertNotIn("guest-forgejo", stages)
        self.assertIn("guest-zitadel", stages["zitadel"]["requires"])
        self.assertIn("postgresql", stages["zitadel"]["requires"])
        self.assertEqual(stages["guest-zitadel"]["settings"]["kind"], "lxc")
        for app in ("traefik", "netbird"):
            self.assertEqual(stages[f"guest-{app}"]["settings"]["kind"], "vm")

    def test_address_conflicts(self):
        self.inventory["reserved_networks"].append("10.77.0.0/16")
        with self.assertRaisesRegex(ValueError, "overlaps"):
            render_plan(self.inventory, REVISION)
        self.inventory["reserved_networks"].pop()
        self.inventory["guests"]["postgresql"]["ip"] = self.inventory["guest_gateway"]
        with self.assertRaisesRegex(ValueError, "duplicate guest or gateway"):
            render_plan(self.inventory, REVISION)

    def test_duplicate_guest_ids(self):
        self.inventory["guests"]["postgresql"]["id"] = self.inventory["guests"]["traefik"]["id"]
        with self.assertRaisesRegex(ValueError, "duplicate guest ID"):
            render_plan(self.inventory, REVISION)

    def test_existing_guest_conflicts_on_id_or_address(self):
        for guest in (
            {"id": 301, "ip": "10.77.10.90", "owner": "owner"},
            {"id": 500, "ip": "10.77.10.10", "owner": "owner"},
            {"id": 301, "ip": "10.77.10.10", "owner": "guest-traefik"},
        ):
            with self.subTest(guest=guest):
                self.observed["occupied_guests"] = [guest]
                self.assertEqual(self.statuses()["guest-traefik"], "collision")

    def test_retry_waits_for_verification_and_rechecks_dependencies(self):
        self.record("recovery-access")
        self.record("guest-network", verified=False)
        self.record("guest-traefik")
        self.assertEqual(self.statuses()["guest-network"], "verify")
        self.assertEqual(self.statuses()["guest-traefik"], "blocked")
        self.observed["resources"]["guest-network"]["verified"] = True
        self.observed["occupied_guests"] = [{"id": 301, "ip": "10.77.10.10", "owner": "guest-traefik"}]
        self.assertEqual(self.statuses()["guest-traefik"], "verified")
        self.assertEqual(self.statuses()["guest-postgresql"], "pending")
        self.assertEqual(self.statuses()["zitadel"], "blocked")

    def test_owner_changes_preserved_and_dependents_blocked(self):
        self.record("recovery-access")
        self.record("guest-network")["owner_note"] = "preserve"
        self.record("guest-traefik", owner="owner")
        self.record("guest-postgresql")["storage"] = "owner-storage"
        before = copy.deepcopy(self.observed)
        status = self.statuses()
        self.assertEqual(status["guest-network"], "verified")
        self.assertEqual(status["guest-traefik"], "owner-managed")
        self.assertEqual(status["guest-postgresql"], "drift")
        self.assertEqual(status["traefik"], "blocked")
        self.assertEqual(status["postgresql"], "blocked")
        self.assertEqual(self.observed, before)

    def test_observation_from_different_plan_rejected(self):
        self.observed["inventory_sha256"] = "different"
        with self.assertRaisesRegex(ValueError, "does not match"):
            self.statuses()


if __name__ == "__main__":
    unittest.main()
