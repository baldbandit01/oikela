"""Run from the repository root with python3 -B -m unittest discover -s tests -p test_pilot_replay.py."""

import copy
import io
import json
import unittest
from contextlib import redirect_stdout
from unittest.mock import mock_open, patch

from engineering.pilot_replay import main, replay


def fixture():
    expected = {
        "repo_id": 1473505382,
        "issue": 57,
        "pr": 103,
        "base_sha": "16a7d28c03eb53fe2621e598d7cd73df4519b4ab",
        "head_sha": "c15e9deb049a3453bbfece2e62712fe417cfd9fe",
        "files": [
            "design-handoff/stitch/SCREENS.md"
        ],
        "run_id": 49077982522,
        "jobs": {
            "oikela-source": [
                "Set up job",
                "Run actions/checkout@d23441a48e516b6c34aea4fa41551a30e30af803",
                "Verify required fixture tooling",
                "Prepare pinned toolchain and verify modules",
                "Build and verify under both permission masks",
                "Require capable serial host-key fixtures",
                "Assemble website",
                "Verify the source checkout remains clean",
                "Post Run actions/checkout@d23441a48e516b6c34aea4fa41551a30e30af803",
                "Complete job"
            ]
        }
    }
    return {
        "repo": {"id": 1473505382, "name": "baldbandit01/oikela", "private": True},
        "issue": {"number": 57, "state": "open"},
        "pr": {"number": 103, "state": "open", "draft": True,
               "base_sha": expected["base_sha"], "head_sha": expected["head_sha"],
               "files": list(expected["files"])},
        "ci": {"run_id": expected["run_id"], "head_sha": expected["head_sha"],
               "conclusion": "success", "jobs": [
                   {"name": name, "conclusion": "success",
                    "steps": [{"name": step, "conclusion": "success"} for step in steps]}
                   for name, steps in expected["jobs"].items()]},
        "expected": expected,
    }


class ReplayTests(unittest.TestCase):
    def check(self, facts, status="blocked"):
        original = copy.deepcopy(facts)
        result = replay(facts)
        self.assertEqual(result["status"], status)
        self.assertIs(result["launch"], False)
        self.assertIs(result["writes"], False)
        self.assertEqual(facts, original)

    def test_repeatable(self):
        facts = fixture()
        self.check(facts, "already_covered")
        self.check(facts, "already_covered")

    def test_identity_and_revision_changes(self):
        for section, key, value in [
            ("repo", "id", 42), ("repo", "name", "someone/oikela"),
            ("repo", "private", 1), ("repo", "private", False),
            ("issue", "number", 58), ("issue", "state", "closed"),
            ("pr", "number", 104), ("pr", "draft", False), ("pr", "draft", 1),
            ("pr", "state", "closed"), ("pr", "base_sha", "c" * 40),
            ("pr", "head_sha", "c" * 40), ("pr", "files", ["other"]),
            ("ci", "head_sha", "c" * 40), ("ci", "run_id", 8), ("ci", "run_id", 7.0),
            ("expected", "pr", 104), ("expected", "issue", 58),
            ("expected", "base_sha", "abcd"), ("expected", "repo_id", 42),
        ]:
            with self.subTest(section=section, key=key, value=value):
                facts = fixture()
                facts[section][key] = value
                self.check(facts)

    def test_missing_fields(self):
        for section in fixture():
            facts = fixture()
            del facts[section]
            self.check(facts)
            for key in fixture()[section]:
                facts = fixture()
                del facts[section][key]
                self.check(facts)
        for value in (None, [], "bad", {}, 1):
            self.check(value)

    def test_incomplete_ci(self):
        for state in ("failure", "cancelled", "pending", "skipped", None):
            for level in range(3):
                facts = fixture()
                ci = facts["ci"]
                job = ci["jobs"][0]
                (ci, job, job["steps"][1])[level]["conclusion"] = state
                self.check(facts)
        facts = fixture()
        jobs = facts["ci"]["jobs"]
        jobs.append(copy.deepcopy(jobs[0]))
        self.check(facts)
        jobs.pop()
        jobs[0]["steps"].pop()
        self.check(facts)
        jobs.clear()
        self.check(facts)

    def test_invalid_prior_even_if_observations_agree(self):
        facts = fixture()
        for section in ("expected", "pr"):
            facts[section]["files"].append("other")
        self.check(facts)
        facts = fixture()
        facts["expected"]["jobs"]["oikela-source"] = []
        facts["ci"]["jobs"][0]["steps"] = []
        self.check(facts)
        facts["expected"]["jobs"] = {}
        facts["ci"]["jobs"] = []
        self.check(facts)

    def test_host_key_evidence_cannot_be_removed_from_both_inputs(self):
        facts = fixture()
        facts["ci"]["jobs"][0]["steps"].pop(5)
        self.check(facts)
        facts["expected"]["jobs"]["oikela-source"].pop(5)
        self.check(facts)

    def test_read_only_cli(self):
        valid = json.dumps(fixture())
        for data, code in [(valid, 0), ('{"repo": null,' + valid[1:], 1), ("{", 1)]:
            output = io.StringIO()
            with patch("builtins.open", mock_open(read_data=data)) as reader:
                with redirect_stdout(output):
                    self.assertEqual(main("snapshot.json"), code)
                reader.assert_called_once_with("snapshot.json", encoding="utf-8")
            self.assertIs(json.loads(output.getvalue())["launch"], False)
