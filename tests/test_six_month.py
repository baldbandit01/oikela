import json
from datetime import date
from pathlib import Path
import subprocess
import sys
import unittest

from engineering.six_month import CHECKS, TRIGGERS, anniversary, review

ROOT = Path(__file__).resolve().parents[1]
SAMPLE = ROOT / "docs/engineering/six-month-drill.json"


class ObservationTest(unittest.TestCase):
    def setUp(self):
        self.record = json.loads(SAMPLE.read_text())
        self.event = self.record["events"][0]
        self.period = self.record["periods"][0]
        self.record.update(mode="independent", events=[self.event], periods=[self.period],
                           final=dict.fromkeys(CHECKS, "checked"), setup="unassisted")
        self.period["end"] = "2024-07-31"

    def test_calendar_and_separate_months(self):
        self.assertEqual(anniversary(date(2023, 8, 31), 6), date(2024, 2, 29))
        self.assertEqual(anniversary(date(2024, 8, 31), 6), date(2025, 2, 28))
        self.record["events"].append(dict(self.event, date="2024-02-29", repeat_prompts=1))
        report = review(self.record)
        self.assertEqual([m["accounted_days"] for m in report["months"]], [29, 31, 30, 31, 30, 31])
        self.assertEqual([m["events"] for m in report["months"][:2]], [1, 1])
        self.assertEqual(report["failures"], [])
        self.assertEqual(report["gaps"], [])
        self.assertIn("renewal", report["triggers_without_checked_outcome"])
        self.assertTrue(report["requires_human_review"])
        self.assertNotIn("pass", report)

    def test_drill_cannot_account_for_elapsed_use(self):
        result = review(json.loads(SAMPLE.read_text()))
        self.assertEqual(sum(m["accounted_days"] for m in result["months"]), 0)
        self.assertEqual(set(result["triggers_without_checked_outcome"]), TRIGGERS)
        self.assertEqual(result["known_minutes_by_actor"], {"owner": 15, "engineer": 8})
        self.assertEqual(result["events_by_work"], {"rescue": 1, "physical": 1, "inspection": 1})
        self.assertEqual(result["known_totals"]["exposure_minutes"], 120)
        self.assertEqual(result["known_totals"]["cost_minor"], 5000)
        self.assertIn("missing recovery revocation", result["gaps"])
        self.assertEqual(set(result["failures"]), {"failed", "silent protection lapse",
                         "required technical rescue", "repeat_prompts exceeded", "recovery new-backup"})

    def test_early_end_or_inactivity_never_erases_a_rescue(self):
        for actor in ["owner", "family", "vendor", "engineer"]:
            self.event.update(actor=actor, work="rescue")
            self.record["withdrawn"] = True
            self.period.update(use="inactive", protection="unknown")
            report = review(self.record)
            self.assertIn("required technical rescue", report["failures"])
            self.assertIn("withdrawal", report["gaps"])
            self.assertIn("incomplete calendar coverage", report["gaps"])

    def test_no_credit_for_unobserved_or_future_days(self):
        result = review(self.record, today=date(2024, 2, 1))
        self.assertEqual(sum(m["accounted_days"] for m in result["months"]), 1)
        self.assertIn("event outside verified observation", result["gaps"])
        self.period.update(help_known=False)
        self.assertIn("incomplete calendar coverage", review(self.record)["gaps"])

    def test_limits_are_cumulative_and_predeclared(self):
        self.event.update(effort_minutes=31, lost_minutes=23, work="consent")
        self.record["events"].append(dict(self.event, date="2024-05-01", work="spending"))
        self.assertEqual(set(review(self.record)["failures"]),
                         {"repeat_prompts exceeded", "effort_minutes exceeded", "lost_minutes exceeded"})
        self.record["limits"]["declared"] = "2024-04-30"
        self.assertIn("limits not established before handoff", review(self.record)["gaps"])
        self.record["limits"] = None
        self.assertIn("no predeclared limits", review(self.record)["gaps"])

    def test_profiles_and_support_stay_separate(self):
        self.record.update(mode="managed", profile="unfamiliar", apps="core", setup="assisted")
        self.event.update(actor="vendor", work="chore", outcome="false-assurance")
        result = review(self.record)
        self.assertIn("no independent observation", result["gaps"])
        self.assertEqual(result["profile"], "unfamiliar")
        self.assertEqual(result["setup"], "assisted")
        self.assertEqual(result["apps"], "core")
        self.assertEqual(set(result["failures"]), {"required technical chore", "false-assurance"})

    def test_gaps_and_overlaps(self):
        self.period.update(end="2024-02-28")
        self.record["periods"].append(dict(self.period, start="2024-02-29", end="2024-07-31"))
        self.assertIn("incomplete calendar coverage", review(self.record)["gaps"])
        self.period.update(end="2024-03-01", use="unknown")
        with self.assertRaises(ValueError):
            review(self.record)

    def test_unknown_duration_preserves_failure_and_lower_bound(self):
        self.event.update(work="rescue", effort_minutes=None, lost_minutes=None)
        self.record["events"].append(dict(self.event, date="2024-03-01", work="physical",
                                          effort_minutes=32, lost_minutes=50))
        report = review(self.record)
        self.assertIn("partial totals", report["gaps"])
        self.assertEqual(report["missing_counts"], {"effort_minutes": 1, "lost_minutes": 1})
        self.assertEqual(report["known_totals"]["effort_minutes"], 32)
        self.assertEqual(report["months"][0]["incomplete_events"], 1)
        self.assertIn("required technical rescue", report["failures"])
        self.assertIn("lost_minutes exceeded", report["failures"])

    def test_bad_counts_or_evidence_are_never_silent_zeroes(self):
        for changes in [{"cost_minor": True}, {"repeat_prompts": -1}, {"effort_minutes": 12.5},
                        {"date": "2024-07-31"}, {"date": "2024-02-30"}, {"work": "unknown"}]:
            with self.subTest(changes=changes), self.assertRaises(ValueError):
                review(dict(self.record, events=[dict(self.event, **changes)]))

    def test_private_fields_and_ambiguous_json_rejected_without_echo(self):
        for raw in [json.dumps(dict(self.record, private="secret-fixture")),
                    SAMPLE.read_text().replace('"mode":', '"mode": "secret-fixture", "mode":')]:
            run = subprocess.run([sys.executable, "-B", "engineering/six_month.py"],
                                 cwd=ROOT, input=raw, text=True, capture_output=True)
            self.assertNotEqual(run.returncode, 0)
            self.assertEqual(run.stdout, "")
            self.assertNotIn("secret-fixture", run.stderr)
            self.assertNotIn("Traceback", run.stderr)
