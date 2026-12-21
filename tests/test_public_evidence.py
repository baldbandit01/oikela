import copy
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from engineering.capture import collect
from engineering.evidence import Ledger, canonical, event
from engineering.public_evidence import REPOSITORY, REPOSITORY_ID, main, project, validate_record

NOW = "2026-12-20T10:00:00Z"
SHA = "a" * 40


class PublicAPI:
    repository = REPOSITORY

    def __init__(self):
        self.meta = dict(id=REPOSITORY_ID, full_name=REPOSITORY, private=False,
                         fork=False, visibility="public")

    def get(self, path):
        if path == "":
            return self.meta
        if path == "issues/69":
            return {"number": 69}
        if path == "issues/170":
            return {"number": 170, "pull_request": {}}
        if path == "issues/171":
            return {"number": 171, "pull_request": {}}
        if path == "commits/" + SHA:
            return {"sha": SHA}
        raise ValueError("unverified public reference")


def source(kind="merged", pr=170):
    suffix = "checks:" + "b" * 64 if kind == "check" else "opened" if kind == "pr_opened" else kind
    row = event(REPOSITORY + f"#{pr}:" + suffix, REPOSITORY + "#69", None,
                kind, NOW, mode="historical",
                details={"private_note": "secret@example.invalid", "checks": {"private CI name": "success"},
                         "required_checks": ["private CI name"]},
                related={"pr": REPOSITORY + f"#{pr}", "revision": SHA,
                         "url": "https://private.invalid/key"})
    row["source"] = {"kind": "github_rest", "id": row["event_id"], "verified": True,
                     "secret": "do not copy"}
    return row


class PublicEvidenceTests(unittest.TestCase):
    def test_replay_deduplicates_and_never_copies_private_fields(self):
        row = source()
        result = project([row, row], PublicAPI())
        self.assertEqual(len(result), 1)
        self.assertEqual((result[0]["issue"], result[0]["pr"], result[0]["revision"]), (69, 170, SHA))
        self.assertNotIn("private", str(result))
        self.assertNotIn("secret", str(result))
        self.assertNotIn("CI name", str(result))
        self.assertEqual(project([row], PublicAPI()), result)

    def test_mixed_source_and_wrong_destination_fail_closed(self):
        row = source()
        foreign = copy.deepcopy(row)
        foreign["issue_id"] = "other/repo#69"
        with self.assertRaises(ValueError):
            project([row, foreign], PublicAPI())
        foreign = copy.deepcopy(row)
        foreign["source"]["kind"] = "fixture"
        with self.assertRaises(ValueError):
            project([row, foreign], PublicAPI())
        api = PublicAPI()
        api.meta["id"] = 3
        with self.assertRaises(ValueError):
            project([row], api)
        api = PublicAPI()
        api.meta["private"] = True
        with self.assertRaises(ValueError):
            project([row], api)

    def test_public_schema_rejects_extra_fields_bad_types_and_references(self):
        result = project([source()], PublicAPI())[0]
        for change in ({"raw_log": "secret"}, {"count": True}, {"duration_seconds": -1},
                       {"revision": "private-tip"}, {"observed_at": "2026-12-20"}):
            candidate = dict(result, **change)
            with self.assertRaises(ValueError):
                validate_record(candidate)
        row = source()
        row["related"]["revision"] = "b" * 40
        with self.assertRaises(ValueError):
            project([row], PublicAPI())

    def test_check_result_uses_codes_only(self):
        result = project([source("check")], PublicAPI())
        self.assertEqual(result[0]["result"], "success")

    def test_source_pr_mismatch_unknown_event_and_unknown_inventory_fail(self):
        row = source()
        row["related"]["pr"] = REPOSITORY + "#171"
        with self.assertRaises(ValueError):
            project([source(), row], PublicAPI())
        row = source()
        row["event_type"] = "typo"
        with self.assertRaises(ValueError):
            project([source(), row], PublicAPI())
        row = source("inventory")
        row["event_id"] = row["source"]["id"] = REPOSITORY + ":inventory:x"
        row["issue_id"] = "inventory:" + REPOSITORY
        row["details"] = {"kind": "unknown"}
        with self.assertRaises(ValueError):
            project([source(), row], PublicAPI())

    def test_timestamp_normalization_and_rejection(self):
        row = source()
        row["observed_at"] = "2026-12-20T10:00:00.1Z"
        result = project([row], PublicAPI())[0]
        self.assertEqual(result["observed_at"], "2026-12-20T10:00:00.100000Z")
        for invalid in ("2026-12-20T10:00Z", "2026-12-20T10:00:00+00:00",
                        "2026-12-20T10:00:00.1234567Z", "1999-12-20T10:00:00Z"):
            candidate = copy.deepcopy(row)
            candidate["observed_at"] = invalid
            with self.assertRaises(ValueError):
                project([candidate], PublicAPI())

    def test_mixed_cli_batch_leaves_no_export(self):
        self.assertEqual(len(project([source(), source("pr_opened", pr=171)], PublicAPI())), 2)
        with tempfile.TemporaryDirectory() as temp:
            source_file = Path(temp) / "private.jsonl"
            output_file = Path(temp) / "public.jsonl"
            args = ["public_evidence", "--repository", REPOSITORY,
                    "--input", str(source_file), "--output", str(output_file)]
            opening = source("pr_opened", pr=171)
            mislabeled = copy.deepcopy(opening)
            mislabeled["event_type"] = "merged"  # change only the event meaning
            wrong_unlinked = copy.deepcopy(opening)
            wrong_unlinked["issue_id"] = "unlinked-pr:" + REPOSITORY + "#170"
            misplaced_inventory = copy.deepcopy(opening)
            misplaced_inventory["issue_id"] = "inventory:" + REPOSITORY
            for bad in (mislabeled, wrong_unlinked, misplaced_inventory):
                source_file.write_text(canonical(source()) + "\n" + canonical(opening) + "\n" + canonical(bad) + "\n")
                with patch("sys.argv", args), patch("engineering.public_evidence.GitHub", return_value=PublicAPI()):
                    with self.assertRaises(ValueError):
                        main()
                self.assertFalse(output_file.exists())

    def test_unlinked_and_inventory_scope_must_match_event(self):
        row = source("pr_opened", pr=171)
        row["issue_id"] = "unlinked-pr:" + REPOSITORY + "#171"
        self.assertEqual(project([row], PublicAPI())[0]["pr"], 171)
        wrong = copy.deepcopy(row)
        wrong["issue_id"] = "unlinked-pr:" + REPOSITORY + "#170"
        with self.assertRaises(ValueError):
            project([source(), wrong], PublicAPI())
        wrong = source()
        wrong["issue_id"] = "inventory:" + REPOSITORY
        with self.assertRaises(ValueError):
            project([source(), wrong], PublicAPI())

    def test_capture_checkpoint_projects_without_private_snapshot(self):
        checkpoint = source("inventory")
        checkpoint["event_id"] = checkpoint["source"]["id"] = REPOSITORY + ":checkpoint:" + NOW
        checkpoint["issue_id"] = "inventory:" + REPOSITORY
        checkpoint["details"] = {"kind": "capture_checkpoint", "gaps": "private marker"}
        checkpoint["related"] = {}
        snapshot = copy.deepcopy(checkpoint)
        snapshot["details"]["kind"] = "open_work_snapshot"
        snapshot["details"]["snapshot_fingerprint"] = "c" * 64
        snapshot["event_id"] = snapshot["source"]["id"] = REPOSITORY + ":snapshot:" + "c" * 64
        result = project([checkpoint, snapshot], PublicAPI())
        self.assertEqual(len(result), 1)
        self.assertIsNone(result[0]["issue"])
        self.assertNotIn("private marker", str(result))

    def test_read_only_replay_of_actual_capture_shape(self):
        class CaptureAPI:
            repository = REPOSITORY

            def pages(self, path, key=None):
                if path.startswith("issues?"):
                    return [{"number": 69, "created_at": NOW, "state": "open", "labels": []},
                            {"number": 170, "pull_request": {}}]
                return []

            def get(self, path):
                if path == "pulls/170":
                    return {"created_at": NOW, "merged_at": None,
                            "head": {"sha": SHA}}
                raise ValueError(path)

        with tempfile.TemporaryDirectory() as temp:
            ledger = Ledger(Path(temp) / "private.sqlite")
            try:
                collect(CaptureAPI(), ledger, NOW, correlations={"170": {"issue_id": REPOSITORY + "#69", "first_revision": SHA}})
                result = project(ledger.events(), PublicAPI())
                self.assertEqual({row["event"] for row in result}, {"intake", "pr_opened", "gap", "inventory"})
                self.assertNotIn("open_work_snapshot", str(result))
            finally:
                ledger.close()


if __name__ == "__main__":
    unittest.main()
