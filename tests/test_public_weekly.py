import copy
import csv
import io
import json
import unittest

from engineering.public_evidence import REPOSITORY, REPOSITORY_ID
from engineering.public_weekly import pages, render, report

START = "2026-12-14T00:00:00Z"
END = "2026-12-21T00:00:00Z"
OBSERVED = "2026-12-21T12:00:00Z"


def item(number, created, state="open", closed=None, pr=False, merged=None):
    row = {"number": number, "created_at": created, "closed_at": closed,
           "state": state, "title": "private-note-marker", "body": "secret@example.invalid"}
    if pr:
        row["pull_request"] = {"url": "https://example.invalid/private"}
        return row, {"number": number, "created_at": created, "state": state,
                     "merged_at": merged, "user": {"email": "secret@example.invalid"}}
    return row


class PublicAPI:
    repository = REPOSITORY

    def __init__(self):
        self.meta = {"id": REPOSITORY_ID, "full_name": REPOSITORY,
                     "private": False, "fork": False, "visibility": "public"}
        self.issues = [item(1, "2026-12-01T00:00:00Z"),
                       item(2, START, "closed", "2026-12-20T00:00:00Z"),
                       item(3, END, pr=True)[0],
                       item(4, "2026-12-20T00:00:00Z", pr=True)[0]]
        self.pulls = [item(3, END, pr=True)[1],
                      item(4, "2026-12-20T00:00:00Z", "closed", pr=True,
                           merged="2026-12-20T12:00:00Z")[1]]
        self.calls = []

    def get(self, path):
        self.calls.append(path)
        if path == "":
            return self.meta
        route, params = path.split("?", 1)
        if params != "state=all&per_page=100&page=1":
            raise AssertionError(path)
        return copy.deepcopy(self.issues if route == "issues" else self.pulls)


class WeeklyFallbackTests(unittest.TestCase):
    def test_current_public_counts_and_explicit_unknowns(self):
        api = PublicAPI()
        result = report(api, START, END, OBSERVED)
        self.assertEqual(result["counts"], {
            "issues_seen": 2, "pulls_seen": 2, "issues_open_now": 1,
            "pulls_open_now": 1, "issues_created_in_window": 1,
            "issues_currently_closed_in_window": 1, "pulls_merged_in_window": 1})
        self.assertEqual(result["coverage"]["ready_cycles"], "unknown")
        self.assertTrue(all(value is None for value in result["cohorts"].values()))
        self.assertEqual(api.calls[:1], [""])
        for format_name in ("json", "jsonl", "markdown", "csv"):
            output = render(result, format_name)
            for private in ("private-note-marker", "secret@example.invalid", "private.invalid"):
                self.assertNotIn(private, output)
        self.assertEqual(json.loads(render(result, "jsonl")), result)
        self.assertIn("Open counts are near observation", render(result, "markdown"))
        rows = list(csv.DictReader(io.StringIO(render(result, "csv"))))
        self.assertEqual(len(rows), 18)
        self.assertEqual(rows[-1]["metric"], "cohort.live")
        self.assertEqual(rows[-1]["value"], "unknown")

    def test_pagination_duplicate_and_partial_failure(self):
        api = PublicAPI()
        api.issues = [item(number, "2026-12-01T00:00:00Z") for number in range(1, 102)]
        api.pulls = []
        original = api.get

        def paged(path):
            if path.startswith("issues?"):
                page = int(path.rsplit("page=", 1)[1])
                return api.issues[(page-1)*100:page*100]
            if path.startswith("pulls?"):
                return []
            return original(path)

        api.get = paged
        self.assertEqual(len(pages(api, "issues")), 101)
        self.assertEqual(report(api, START, END, OBSERVED)["counts"]["issues_seen"], 101)
        api.issues[100] = copy.deepcopy(api.issues[0])
        with self.assertRaisesRegex(ValueError, "duplicate"):
            report(api, START, END, OBSERVED)
        api.get = lambda path: (_ for _ in ()).throw(ValueError("read failed")) if path.startswith("issues?") else paged(path)
        with self.assertRaisesRegex(ValueError, "read failed"):
            report(api, START, END, OBSERVED)

    def test_wrong_scope_malformed_source_and_future_window_fail(self):
        api = PublicAPI()
        api.meta["private"] = True
        with self.assertRaises(ValueError):
            report(api, START, END, OBSERVED)
        api = PublicAPI()
        api.issues[0]["created_at"] = "2026-12-21T13:00:00Z"
        with self.assertRaises(ValueError):
            report(api, START, END, OBSERVED)
        api = PublicAPI()
        api.pulls = []
        with self.assertRaisesRegex(ValueError, "incomplete public PR inventory"):
            report(api, START, END, OBSERVED)
        with self.assertRaises(ValueError):
            report(PublicAPI(), START, "2026-12-22T00:00:00Z", OBSERVED)

    def test_contradictory_and_missing_source_timestamps_fail_closed(self):
        api = PublicAPI()
        api.issues[0]["closed_at"] = START
        with self.assertRaisesRegex(ValueError, "state and closure conflict"):
            report(api, START, END, OBSERVED)
        api = PublicAPI()
        api.issues[1]["created_at"] = END
        with self.assertRaisesRegex(ValueError, "closure time"):
            report(api, START, END, OBSERVED)
        api = PublicAPI()
        api.pulls[1]["created_at"] = END
        with self.assertRaisesRegex(ValueError, "merge time"):
            report(api, START, END, OBSERVED)
        api = PublicAPI()
        del api.pulls[0]["merged_at"]
        with self.assertRaisesRegex(ValueError, "merge field missing"):
            report(api, START, END, OBSERVED)
        # An explicit null is a valid observation that this PR is unmerged.
        self.assertIsNone(PublicAPI().pulls[0]["merged_at"])
        report(PublicAPI(), START, END, OBSERVED)


if __name__ == "__main__":
    unittest.main()
