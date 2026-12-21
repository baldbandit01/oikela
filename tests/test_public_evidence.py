import copy
import unittest

from engineering.evidence import event
from engineering.public_evidence import REPOSITORY, REPOSITORY_ID, project, validate_record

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
        if path == "commits/" + SHA:
            return {"sha": SHA}
        raise ValueError("unverified public reference")


def source(kind="merged"):
    row = event(REPOSITORY + "#170:" + kind, REPOSITORY + "#69", None,
                kind, NOW, mode="historical",
                details={"private_note": "secret@example.invalid", "checks": {"private CI name": "success"}},
                related={"pr": REPOSITORY + "#170", "revision": SHA,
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

    def test_capture_checkpoint_projects_without_private_snapshot(self):
        checkpoint = source("inventory")
        checkpoint["event_id"] = checkpoint["source"]["id"] = REPOSITORY + ":checkpoint:" + NOW
        checkpoint["issue_id"] = "inventory:" + REPOSITORY
        checkpoint["details"] = {"kind": "capture_checkpoint", "gaps": "private marker"}
        snapshot = copy.deepcopy(checkpoint)
        snapshot["details"]["kind"] = "open_work_snapshot"
        snapshot["event_id"] = snapshot["source"]["id"] = REPOSITORY + ":snapshot:private"
        result = project([checkpoint, snapshot], PublicAPI())
        self.assertEqual(len(result), 1)
        self.assertIsNone(result[0]["issue"])
        self.assertNotIn("private marker", str(result))


if __name__ == "__main__":
    unittest.main()
