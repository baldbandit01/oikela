from contextlib import closing
from pathlib import Path
import sqlite3
import subprocess
import sys
import json
import tempfile
import unittest

from engineering.lab_fixture import plan, reconcile, SLOTS


REVISION = "a" * 40
TARGET = "fixture-a"


class Fixture:
    target = TARGET
    healthy = True
    failure = None

    def __init__(self):
        self.resources = {"support": "service-generation", "other": "unrelated"}
        self.calls = []

    def inventory(self):
        return self.resources.copy()

    def support_healthy(self):
        return self.healthy

    def release(self, slot, expected):
        self.calls.append(slot)
        if self.failure == "replace":
            self.resources[slot] = "new-generation"
        if self.failure == "deny" or self.resources[slot] != expected:
            raise PermissionError("private error")
        if self.failure != "ignore":
            del self.resources[slot]
        if self.failure == "interrupt":
            raise InterruptedError


class LabRecovery(unittest.TestCase):
    def setUp(self):
        root = tempfile.TemporaryDirectory()
        self.addCleanup(root.cleanup)
        self.path = Path(root.name) / "retained.sqlite"
        self.site = Fixture()
        self.before = self.site.inventory()
        self.ids = plan(self.path, REVISION, TARGET, self.before)
        self.site.resources.update(self.ids)

    def recover(self):
        return reconcile(self.path, REVISION, TARGET, self.site)

    def last(self):
        with closing(sqlite3.connect(self.path)) as db:
            return db.execute("SELECT * FROM events ORDER BY rowid DESC LIMIT 1").fetchone()

    def test_lost_response_after_release(self):
        self.site.failure = "interrupt"
        with self.assertRaises(InterruptedError):
            self.recover()
        self.assertEqual(self.last(), ("snapshot", "releasing"))
        self.site.failure = None
        self.assertTrue(self.recover())
        self.assertTrue(self.recover())
        self.assertEqual(self.site.calls, list(reversed(SLOTS)))
        self.assertEqual(self.site.inventory(), self.before)
        self.assertEqual(self.last(), ("scenario", "verified"))

    def test_partial_setup(self):
        del self.site.resources["snapshot"]
        del self.site.resources["guest"]
        self.assertTrue(self.recover())
        self.assertEqual(self.site.calls, list(reversed(SLOTS[:-2])))

    def test_reused_before_or_during_cleanup(self):
        self.site.failure = "replace"
        self.assertFalse(self.recover())
        self.assertFalse(self.recover())
        self.assertEqual(self.last(), ("snapshot", "stale"))
        self.assertEqual(self.site.calls, ["snapshot"])
        self.assertEqual(self.site.resources["snapshot"], "new-generation")
        self.assertIn("guest", self.site.resources)

    def test_refusal_and_false_success(self):
        for fault, outcome in (("deny", "denied"), ("ignore", "unresolved")):
            self.site.failure = fault
            self.assertFalse(self.recover())
            self.assertEqual(self.last(), ("snapshot", outcome))
            self.assertEqual(self.site.inventory(), {**self.before, **self.ids})
        self.site.failure = None
        self.assertTrue(self.recover())
        for value in (b"private error", b"service-generation", b"unrelated"):
            self.assertNotIn(value, self.path.read_bytes())

    def test_support_outage_and_unrelated_drift(self):
        self.site.healthy = False
        self.assertFalse(self.recover())
        self.site.healthy = True
        self.site.resources["other"] = "changed"
        self.assertFalse(self.recover())
        self.assertEqual(self.last(), ("scenario", "changed"))

    def test_refuse_mismatched_or_missing_receipt(self):
        with self.assertRaises(FileExistsError):
            plan(self.path, REVISION, TARGET, self.before)
        with self.assertRaises(sqlite3.OperationalError):
            reconcile(self.path.with_suffix(".missing"), REVISION, TARGET, self.site)
        with self.assertRaises(ValueError):
            reconcile(self.path, "b" * 40, TARGET, self.site)
        self.site.target = "fixture-b"
        with self.assertRaises(ValueError):
            self.recover()
        self.assertEqual(self.site.calls, [])

    def test_worker_exits_after_provider_commit(self):
        provider = self.path.with_suffix(".provider")
        provider.write_text(json.dumps(self.site.inventory()))
        worker = """
from pathlib import Path
import json, os, sys
from engineering.lab_fixture import reconcile
receipt, state, mode = sys.argv[1:]
state = Path(state)

class Site:
    target = "fixture-a"

    def inventory(self):
        return json.loads(state.read_text())

    def release(self, slot, expected):
        data = self.inventory()
        if data.pop(slot) != expected:
            raise PermissionError
        state.write_text(json.dumps(data))
        if mode == "stop":
            os._exit(73)

    def support_healthy(self):
        return self.inventory()["support"] == "service-generation"

sys.exit(0 if reconcile(Path(receipt), "a"*40, Site.target, Site()) else 1)
"""
        for mode, code in (("stop", 73), ("resume", 0)):
            with tempfile.TemporaryDirectory() as workspace:
                result = subprocess.run(
                    [sys.executable, "-B", "-c", worker, self.path, provider, mode],
                    cwd=workspace, env={"PYTHONPATH": str(Path(__file__).resolve().parents[1])},
                    timeout=15,
                )
                self.assertEqual(result.returncode, code)
            if mode == "stop":
                self.assertEqual(self.last(), ("snapshot", "releasing"))
                self.assertNotIn("snapshot", json.loads(provider.read_text()))
        self.assertEqual(json.loads(provider.read_text()), self.before)
        self.assertEqual(self.last(), ("scenario", "verified"))
