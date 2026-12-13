import copy
from concurrent.futures import ProcessPoolExecutor
import json
from pathlib import Path
import sqlite3
import tempfile
import unittest

from engineering.demo import arithmetic, extended, ready, START, END, DAY
from engineering.evidence import Ledger, canonical, event, fingerprint, markdown, scorecard
from engineering.dispatch_model import FixtureCoordinator, Ineligible
from engineering.capture import collect


def concurrent_claim(args):
    path, name = args
    c = FixtureCoordinator(path)
    c.paused = False
    e = ready(name)
    try:
        c.claim("fixture/repo", e, e["details"]["scope"], "Ready", measurement_ready=True)
        return True
    except Ineligible:
        return False
    finally:
        c.close()


class EvidenceTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.path = Path(self.temp.name) / "private.sqlite"
        self.ledger = Ledger(self.path)
        self.addCleanup(self.ledger.close)

    def report(self, entries):
        self.ledger.append(entries)
        return scorecard(self.ledger.events(), START, END, "dry_run")

    def test_required_arithmetic_and_queued_missing_effort(self):
        r = self.report(arithmetic())
        a, b = r["issues"]
        self.assertEqual((a["start_minutes"], a["merge_minutes"], a["acceptance_minutes"]), (5, 60, 90))
        self.assertEqual(r["first_pass_ci"]["numerator"], 0)
        self.assertEqual(r["first_pass_ci"]["denominator"], 1)
        self.assertEqual(r["eventual_ci"]["numerator"], 1)
        self.assertEqual(r["counts"]["accepted_in_window"], 1)
        self.assertEqual(r["counts"]["authorized_entering_window"], 2)
        self.assertEqual((b["status"], b["unfinished_age_minutes"], b["human_minutes"]), ("queued", 120, None))
        self.assertEqual(r["human_effort"]["known_minutes"], 12)
        self.assertEqual(r["human_effort"]["issues_with_report"], 1)
        self.assertIsNone(r["costs"]["cost_per_accepted"])

    def test_duplicates_collision_restart_backup_and_corrections(self):
        entries = arithmetic()
        first = self.report(entries)
        self.assertEqual(self.ledger.append(entries), 0)
        self.assertEqual(scorecard(self.ledger.events(), START, END, "dry_run"), first)
        changed = copy.deepcopy(entries[0]); changed["actor"]["kind"] = "automation"
        with self.assertRaises(ValueError):
            self.ledger.append([changed])
        effort = copy.deepcopy(next(e for e in entries if e["event_type"] == "effort"))
        effort["details"]["value"] = 15
        fix = event("correction-1", "A", "A-cycle", "correction", DAY + "10:59:00Z", actor="human", details={"target": effort["event_id"], "replacement": effort})
        self.ledger.append([fix])
        self.assertEqual(scorecard(self.ledger.events(), START, END, "dry_run")["human_effort"]["known_minutes"], 15)
        with self.assertRaises(sqlite3.IntegrityError):
            self.ledger.db.execute("DELETE FROM events")
        with self.assertRaises(sqlite3.IntegrityError):
            self.ledger.db.execute("UPDATE events SET payload='{}'")
        backup = Path(self.temp.name) / "backup.sqlite"
        self.ledger.backup(backup)
        restored = Ledger(backup)
        try:
            self.assertEqual(restored.events(), self.ledger.events())
            self.assertEqual(backup.stat().st_mode & 0o777, 0o600)
        finally:
            restored.close()
        reopened = Ledger(self.path)
        try:
            self.assertEqual(reopened.append(entries), 0)
        finally:
            reopened.close()
        imported = Ledger(Path(self.temp.name) / "jsonl-restored.sqlite")
        try:
            imported.append([json.loads(canonical(e)) for e in self.ledger.events()])
            self.assertEqual(imported.events(), self.ledger.events())
            self.assertEqual(scorecard(imported.events(), START, END, "dry_run"), scorecard(self.ledger.events(), START, END, "dry_run"))
        finally:
            imported.close()

    def test_multiple_prs_block_rework_unverified_and_unfinished(self):
        r = self.report(extended())
        c = next(row for row in r["issues"] if row["issue_id"] == "C")
        self.assertEqual((c["merge_minutes"], c["blocked_minutes"], c["failed_starts"]), (65, 15, 1))
        self.assertEqual(c["intervention_requests"], 1)
        self.assertEqual(c["unplanned_interventions"], 1)
        self.assertIsNone(c["human_minutes"])
        self.assertEqual(c["first_validation"], "rejected")
        self.assertEqual(c["reopens_after_acceptance"], 1)
        self.assertEqual(r["counts"]["unverified_ready"], 1)
        self.assertEqual(r["counts"]["peak_active_execution"], 2)
        self.assertEqual(r["autonomy"]["numerator"], 1)
        self.assertEqual(r["autonomy"]["denominator"], 2)
        self.assertEqual(len(r["quality"]), 1)

    def test_never_infer_ready_or_acceptance_from_creation_merge_or_closure(self):
        entries = arithmetic()
        entries = [e for e in entries if e["event_type"] != "accepted"]
        entries.append(event("closed", "A", "A-cycle", "issue_closed", DAY + "10:50:00Z"))
        entries.append(event("intake-only", "NO-READY", None, "intake", START))
        r = self.report(entries)
        self.assertEqual(r["counts"]["accepted_in_window"], 0)
        self.assertEqual(len(r["issues"]), 2)

    def test_poll_uncertainty_and_observation_cutoff(self):
        e = ready("POLLED")
        e["occurred_at"] = None
        e["observed_at"] = DAY + "09:10:00Z"
        e["details"]["timing_uncertainty"] = {"prior_poll": START, "first_observed": e["observed_at"]}
        r = self.report([e])
        self.assertIsNone(r["issues"][0]["unfinished_age_minutes"])
        self.assertIsNone(r["issues"][0]["ready"])
        self.assertEqual(r["counts"]["authorized_entering_window"], 1)
        late = event("late", "POLLED", "POLLED-cycle", "gap", START, details={"kind": "missed event"})
        late["observed_at"] = DAY + "12:00:00Z"
        self.ledger.append([late])
        self.assertEqual(scorecard(self.ledger.events(), START, END, "dry_run")["gaps"], [])

    def test_cohorts_requirements_costs_and_confirmed_zero(self):
        entries = arithmetic()
        inv = event("inventory-v1", "inventory", None, "inventory", START, details={"requirements": [
            {"id": "R1", "approved": True, "in_scope": True, "backlog": ["A", "B"], "implementation": [], "acceptance": []},
            {"id": "R2", "approved": True, "in_scope": True, "backlog": []},
            {"id": "PROPOSED", "approved": False, "in_scope": True, "backlog": ["A"]}]})
        zero = event("zero", "B", "B-cycle", "effort", DAY + "10:00:00Z", actor="human", details={"status": "known", "value": 0, "category": "review"})
        cost = event("subscription", "ledger", None, "cost", START, details={"status": "unavailable", "category": "fixed_subscription", "basis": "actual", "unit": "USD"})
        r = self.report(entries + [inv, zero, cost])
        self.assertEqual((r["requirements"]["denominator"], r["requirements"]["backlog"]), (2, 1))
        self.assertEqual(r["requirements"]["orphans"], ["R2"])
        self.assertEqual(r["issues"][1]["human_minutes"], 0)
        self.assertEqual(scorecard(self.ledger.events(), START, END, "live")["counts"]["authorized_entering_window"], 0)

    def test_schema_and_atomic_batch(self):
        valid = arithmetic()[0]
        invalid = copy.deepcopy(valid); invalid["event_type"] = "invented"
        with self.assertRaises(ValueError):
            self.ledger.append([valid, invalid])
        self.assertEqual(self.ledger.events(), [])
        bad = event("effort", "A", "A-cycle", "effort", START, details={"status": "known", "value": 3})
        with self.assertRaises(ValueError):
            self.ledger.append([bad])

    def test_read_only_capture_replay_and_missed_source_update(self):
        class FixtureAPI:
            repository = "fixture/repo"
            body = "initial synthetic scope"
            def pages(self, path, key=None):
                return [{"number": 1, "title": "Fixture", "body": self.body, "state": "open", "created_at": START,
                         "updated_at": START, "html_url": "https://example.invalid/issues/1", "labels": []}]
        api = FixtureAPI()
        self.assertEqual(collect(api, self.ledger, DAY + "09:10:00Z"), 4)
        before = self.ledger.events()
        self.assertEqual(collect(api, self.ledger, DAY + "09:10:00Z"), 0)
        self.assertEqual(collect(api, self.ledger, DAY + "09:20:00Z"), 1)
        api.body = "changed source snapshot"
        self.assertEqual(collect(api, self.ledger, DAY + "09:30:00Z"), 2)
        self.assertEqual(self.ledger.events()[:4], before)
        self.assertFalse(any(e["event_type"] == "ready" for e in self.ledger.events()))

    def test_pending_then_success_is_first_pass_but_cancelled_is_missingness(self):
        entries = arithmetic()
        ci = next(e for e in entries if e["event_id"] == "A-ci-1")
        ci["details"]["checks"]["source"] = "pending"
        final = copy.deepcopy(ci)
        final["event_id"] = "A-ci-finish"; final["source"]["id"] = "A-ci-finish"
        final["occurred_at"] = final["observed_at"] = DAY + "09:29:00Z"
        final["details"]["checks"]["source"] = "success"
        r = self.report(entries + [final])
        self.assertEqual(r["first_pass_ci"]["numerator"], 1)
        self.assertEqual(r["check_missingness"]["pending"], 1)
        cancelled = copy.deepcopy(final); cancelled["event_id"] = "cancelled"; cancelled["source"]["id"] = "cancelled"
        cancelled["details"]["checks"]["source"] = "cancelled"
        self.ledger.append([cancelled])
        self.assertEqual(scorecard(self.ledger.events(), START, END, "dry_run")["first_pass_ci"]["numerator"], 0)

    def test_capture_groups_required_checks_by_suite_and_verified_attempt(self):
        class FixtureAPI:
            repository = "fixture/repo"
            def pages(self, path, key=None):
                if path.startswith("issues"):
                    return [{"number": 1, "pull_request": {}}]
                return [{"id": n, "name": name, "check_suite": {"id": 10}, "status": "completed", "conclusion": "success",
                         "started_at": DAY + f"09:{n}:00Z", "completed_at": DAY + "09:30:00Z", "head_sha": "r1"}
                        for n, name in ((10, "unit"), (11, "vet"))]
            def get(self, path):
                return {"head": {"sha": "r1"}, "created_at": DAY + "09:05:00Z", "html_url": "https://example.invalid/pr/1", "merged_at": None}
        self.ledger.append([ready("A")])
        mapping = {"1": {"issue_id": "A", "cycle_id": "A-cycle", "first_revision": "r1", "check_attempts": {"10": 1, "11": 1}}}
        collect(FixtureAPI(), self.ledger, DAY + "10:00:00Z", "dry_run", mapping, {"1": ["unit", "vet"]})
        r = scorecard(self.ledger.events(), START, END, "dry_run")
        self.assertEqual(r["first_pass_ci"]["numerator"], 1)
        checks = [e for e in self.ledger.events() if e["event_type"] == "check"]
        self.assertEqual(len(checks), 1)
        self.assertEqual(len(checks[0]["details"]["observations"]), 2)

    def test_complete_costs_and_estimates_do_not_mix(self):
        entries = arithmetic()
        for category in ("subscription", "separately_billed_usage", "actions", "storage", "infrastructure"):
            entries.append(event("cost-" + category, "ledger", None, "cost", DAY + "10:59:00Z", details={"status": "known", "value": 1, "unit": "USD", "category": category,
                "basis": "actual_incremental", "coverage_complete": True, "window_start": START, "window_end": END}))
        entries.append(event("estimated-cost", "ledger", None, "cost", DAY + "10:59:00Z", details={"status": "known", "value": 1000, "unit": "USD", "category": "subscription", "basis": "allocated_estimate"}))
        r = self.report(entries)
        self.assertEqual(r["costs"]["cost_per_accepted"]["value"], 5)

    def test_renewed_authorization_keeps_original_elapsed_and_reopened_work_visible(self):
        entries = extended()
        second = ready("B", "10:00:00")
        second["event_id"] = second["source"]["id"] = "B-renewed"
        second["cycle_id"] = "B-second-cycle"
        r = self.report(entries + [second])
        b = next(row for row in r["issues"] if row["issue_id"] == "B")
        c = next(row for row in r["issues"] if row["issue_id"] == "C")
        self.assertEqual((b["cycles"], b["unfinished_age_minutes"]), (2, 120))
        self.assertEqual(c["status"], "reopened")
        self.assertFalse(c["currently_accepted"])

    def test_sanitized_view_is_allowlisted(self):
        entries = arithmetic()
        entries[0]["issue_id"] = "private-identity@example.invalid"
        entries[0]["source"]["url"] = "https://private.invalid/secret"
        r = self.report(entries)
        text = markdown(r, sanitized=True)
        self.assertNotIn("private-identity", text)
        self.assertNotIn("private.invalid", text)
        self.assertNotIn("secret", text)

    def test_unknown_intervention_cannot_imply_autonomy_and_end_is_exclusive(self):
        entries = arithmetic()
        entries.append(event("unclassified-human", "A", "A-cycle", "intervention", DAY + "10:25:00Z", actor="human", details={"intervention_id": "unknown-kind"}))
        r = self.report(entries)
        self.assertEqual(r["autonomy"]["denominator"], 0)
        self.assertEqual(scorecard(self.ledger.events(), START, DAY + "10:30:00Z", "dry_run")["counts"]["accepted_in_window"], 0)


class DispatchFixtureTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.path = str(Path(self.temp.name) / "dispatch.sqlite")
        self.c = FixtureCoordinator(self.path)
        self.addCleanup(self.c.close)

    def claim(self, name="A", **kw):
        e = ready(name)
        return self.c.claim("fixture/repo", e, e["details"]["scope"], "Ready", measurement_ready=True, **kw)

    def test_owner_authority_pause_measurement_and_scope_change(self):
        with self.assertRaises(Ineligible): self.claim()
        self.c.paused = False
        e = ready("A")
        with self.assertRaises(Ineligible):
            self.c.claim("wrong/repository", e, e["details"]["scope"], "Ready", measurement_ready=True)
        with self.assertRaises(Ineligible):
            self.c.claim("fixture/repo", e, e["details"]["scope"], "Ready")
        for mutation in ("actor", "source", "scope"):
            bad = copy.deepcopy(e)
            if mutation == "actor": bad["actor"]["kind"] = "automation"
            if mutation == "source": bad["source"]["verified"] = False
            if mutation == "scope": bad["details"]["scope"]["acceptance"].append("expanded")
            with self.assertRaises(Ineligible):
                self.c.claim("fixture/repo", bad, bad["details"]["scope"], "Ready", measurement_ready=True)
        with self.assertRaises(Ineligible):
            self.c.claim("fixture/repo", e, e["details"]["scope"], "Blocked", measurement_ready=True)

    def test_dependency_decision_and_overlap(self):
        self.c.paused = False
        for field in ("risk", "work_type"):
            unknown = ready("UNCLASSIFIED")
            unknown["details"]["scope"][field] = "unknown"
            unknown["details"]["scope_fingerprint"] = fingerprint(unknown["details"]["scope"])
            with self.assertRaises(Ineligible):
                self.c.claim("fixture/repo", unknown, unknown["details"]["scope"], "Ready", measurement_ready=True)
        e = ready("A"); s = e["details"]["scope"]; s["dependencies"] = ["dependency"]; s["risk"] = "C"
        e["details"]["scope_fingerprint"] = fingerprint(s)
        for kwargs in ({}, {"decisions_complete": True}, {"dependencies": {"dependency": "merged"}, "decisions_complete": True}):
            with self.assertRaises(Ineligible):
                self.c.claim("fixture/repo", e, s, "Ready", measurement_ready=True, **kwargs)
        self.c.claim("fixture/repo", e, s, "Ready", measurement_ready=True, decisions_complete=True, dependencies={"dependency": "accepted"})
        other = ready("B", path=s["paths"][0] + "/file.go")
        with self.assertRaises(Ineligible):
            self.c.claim("fixture/repo", other, other["details"]["scope"], "Ready", measurement_ready=True)

    def test_duplicate_unknown_recovery_and_withdrawal(self):
        self.c.paused = False
        first = self.claim()
        self.assertTrue(first["created"])
        self.assertFalse(self.claim()["created"])
        self.assertEqual(self.c.reconcile(first["key"], "unknown"), "launch-unknown")
        reopened = FixtureCoordinator(self.path)
        try:
            reopened.paused = False
            e = ready("A")
            same = reopened.claim("fixture/repo", e, e["details"]["scope"], "In Progress", measurement_ready=True)
            self.assertFalse(same["created"])
            self.assertEqual(reopened.reconcile(first["key"], "running", "fixture-execution"), "in-progress")
            reopened.withdraw(first["key"])
            with self.assertRaises(Ineligible): self.claim()
            self.assertEqual(reopened.reconcile(first["key"], "unknown"), "cancel-required")
            self.assertEqual(reopened.reconcile(first["key"], "stopped", "fixture-execution"), "released")
            with self.assertRaises(Ineligible): self.claim()
        finally:
            reopened.close()

    def test_only_bound_execution_can_release_slot(self):
        self.c.limit = 1
        self.c.paused = False
        key = self.claim()["key"]
        self.c.reconcile(key, "unknown", "unconfirmed")
        with self.assertRaises(Ineligible):
            self.c.reconcile(key, "stopped", "unconfirmed")
        self.c.reconcile(key, "running", "A")
        self.c.withdraw(key)
        for result, identity in (("stopped", "B"), ("stopped", None),
                                 ("accepted", "B"), ("accepted", "A"),
                                 ("absent", None), ("running", "B")):
            with self.assertRaises(Ineligible):
                self.c.reconcile(key, result, identity)
            with self.assertRaises(Ineligible):
                self.claim("B")
        self.assertEqual(self.c.reconcile(key, "stopped", "A"), "released")
        self.assertTrue(self.claim("B")["created"])

    def test_failed_launch_and_valid_completion(self):
        self.c.paused = False
        key = self.claim()["key"]
        self.assertEqual(self.c.reconcile(key, "absent"), "released")
        key = self.claim("B")["key"]
        self.c.reconcile(key, "running", "B")
        self.assertEqual(self.c.reconcile(key, "accepted", "B"), "released")

    def test_atomic_two_assignment_limit_across_processes(self):
        with ProcessPoolExecutor(max_workers=4) as pool:
            results = list(pool.map(concurrent_claim, [(self.path, name) for name in ("A", "B", "C", "D")]))
        self.assertEqual(sum(results), 2)


if __name__ == "__main__":
    unittest.main()
