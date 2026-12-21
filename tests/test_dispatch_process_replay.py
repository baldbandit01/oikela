"""Fresh-process interruption proof for synthetic claims only."""

import json
from pathlib import Path
import sqlite3
import subprocess
import sys
import tempfile
import time
import unittest

from engineering.demo import ready
from engineering.dispatch_model import FixtureCoordinator, Ineligible


CHILD = Path(__file__).parent / "fixtures" / "dispatch_process.py"


class DispatchProcessReplayTests(unittest.TestCase):
    def child(self, mode, stage, database, effects, output, withdraw=False):
        process = subprocess.Popen(
            [sys.executable, "-B", str(CHILD), mode, stage,
             str(database), str(effects), str(output)],
            stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
            cwd=CHILD.parents[2],
        )
        try:
            if mode in {"start", "gate"}:
                deadline = time.monotonic() + 10
                while not output.exists() and process.poll() is None and time.monotonic() < deadline:
                    time.sleep(.02)
                if not output.exists():
                    if process.poll() is None:
                        process.kill()
                    _, stderr = process.communicate(timeout=5)
                    self.fail("fixture child did not checkpoint: " + stderr.decode())
                result = json.loads(output.read_text(encoding="utf-8"))
                if mode == "gate":
                    if withdraw:
                        coordinator = FixtureCoordinator(database)
                        try:
                            coordinator.withdraw(result["key"])
                        finally:
                            coordinator.close()
                    process.stdin.write(b"g")
                    process.stdin.flush()
                    process.stdin.close()
                    process.stdin = None
                    _, stderr = process.communicate(timeout=10)
                    self.assertEqual(process.returncode, 0, stderr.decode())
                    return result, json.loads(Path(str(output) + ".final").read_text(encoding="utf-8"))
                process.kill()
                process.communicate(timeout=5)
                self.assertIsNotNone(process.returncode)
                return result
            _, stderr = process.communicate(timeout=10)
            self.assertEqual(process.returncode, 0, stderr.decode())
            return json.loads(output.read_text(encoding="utf-8"))
        finally:
            if process.poll() is None:
                process.kill()
                process.communicate(timeout=5)

    def test_interrupted_claim_replay_and_withdrawal(self):
        for stage, effects_expected in (("claim_only", 0), ("effect", 1)):
            with self.subTest(stage=stage), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                database, effects = root / "claims.sqlite", root / "effects"
                first = self.child("start", stage, database, effects, root / "first.json")
                self.assertTrue(first["created"])
                self.assertEqual(self.child("replay", stage, database, effects, root / "second.json")["created"], False)
                coordinator = FixtureCoordinator(database)
                coordinator.paused = False
                try:
                    with sqlite3.connect(database) as readback:
                        self.assertEqual(readback.execute("SELECT COUNT(*) FROM claims").fetchone()[0], 1)
                    other = ready("B", path="component-A/sub")
                    with self.assertRaises(Ineligible):
                        coordinator.claim("fixture/repo", other, other["details"]["scope"],
                                          "Ready", measurement_ready=True)
                    self.assertEqual(coordinator.reconcile(first["key"], "unknown"), "launch-unknown")
                    coordinator.withdraw(first["key"])
                    blocked = self.child("replay", stage, database, effects, root / "third.json")
                    self.assertIn("withdrawn", blocked["blocked"])
                    if stage == "claim_only":
                        self.assertEqual(coordinator.reconcile(first["key"], "absent"), "released")
                    else:
                        with self.assertRaises(Ineligible):
                            coordinator.reconcile(first["key"], "absent")
                        self.assertEqual(coordinator.reconcile(first["key"], "stopped", "fixture-execution"), "released")
                    blocked = self.child("replay", stage, database, effects, root / "fourth.json")
                    self.assertIn("withdrawn", blocked["blocked"])
                finally:
                    coordinator.close()
                lines = effects.read_text(encoding="utf-8").splitlines() if effects.exists() else []
                self.assertEqual(len(lines), effects_expected)

    def test_withdrawal_before_binding_blocks_first_effect(self):
        for withdraw, effects_expected in ((False, 1), (True, 0)):
            with self.subTest(withdraw=withdraw), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                effects = root / "effects"
                claim, result = self.child("gate", "effect", root / "claims.sqlite",
                                           effects, root / "checkpoint.json", withdraw=withdraw)
                self.assertTrue(claim["created"])
                self.assertEqual(result["phase"], "cancel-required" if withdraw else "in-progress")
                lines = effects.read_text(encoding="utf-8").splitlines() if effects.exists() else []
                self.assertEqual(len(lines), effects_expected)

    def test_bound_execution_withdrawal_and_stop_replay_across_processes(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            database, effects = root / "claims.sqlite", root / "effects"

            # The first process persists a binding and one fake effect, then
            # disappears. Every subsequent decision uses a fresh process.
            first = self.child("start", "effect", database, effects, root / "first.json")
            self.assertEqual(first["phase"], "in-progress")
            self.assertEqual(self.child("withdraw", "effect", database, effects,
                                        root / "withdraw.json")["phase"], "cancel-required")
            self.assertIn("withdrawn", self.child("replay", "effect", database, effects,
                                                   root / "replay.json")["blocked"])
            for stage in ("unknown", "wrong-stop", "absent", "accepted"):
                with self.subTest(stage=stage):
                    observed = self.child("observe", stage, database, effects,
                                          root / (stage + ".json"))
                    if stage == "unknown":
                        self.assertEqual(observed["phase"], "cancel-required")
                    else:
                        self.assertIn("blocked", observed)
                    self.assertIn("overlap", self.child("other", "claim_only", database, effects,
                                                        root / (stage + "-other.json"))["blocked"])

            self.assertEqual(self.child("observe", "stopped", database, effects,
                                        root / "stopped.json")["phase"], "released")
            self.assertIn("withdrawn", self.child("replay", "effect", database, effects,
                                                   root / "after-stop.json")["blocked"])
            self.assertTrue(self.child("other", "claim_only", database, effects,
                                       root / "new-claim.json")["created"])
            with sqlite3.connect(database) as readback:
                rows = readback.execute("SELECT issue, phase, execution_id, revoked FROM claims ORDER BY issue").fetchall()
            self.assertEqual(rows, [("A", "released", "fixture-execution", 1),
                                    ("B", "claimed", None, 0)])
            self.assertEqual(effects.read_text(encoding="utf-8").splitlines(), ["synthetic effect"])


if __name__ == "__main__":
    unittest.main()
