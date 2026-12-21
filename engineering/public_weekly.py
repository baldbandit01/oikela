"""Read-only weekly fallback from current public Oikela GitHub metadata.

This is a point-in-time observation of issue and PR records, not retained
engineering execution evidence or a source of authorization.
"""
from __future__ import annotations

import argparse
import csv
import io
import json
from pathlib import Path

from .capture import GitHub
from .evidence import canonical, instant, utcnow
from .public_evidence import REPOSITORY, REPOSITORY_ID, repository_guard, timestamp

LIMIT_PAGES = 100
COHORTS = ("historical", "dry_run", "in_flight", "live")
METRICS = ("issues_seen", "pulls_seen", "issues_open_now", "pulls_open_now",
           "issues_created_in_window", "issues_currently_closed_in_window",
           "pulls_merged_in_window")


def pages(api, route):
    """Fail rather than claim a complete current inventory after a partial read."""
    result = []
    for page in range(1, LIMIT_PAGES + 1):
        batch = api.get(f"{route}?state=all&per_page=100&page={page}")
        if type(batch) is not list or len(batch) > 100:
            raise ValueError("invalid public metadata page")
        result.extend(batch)
        if len(batch) < 100:
            return result
    raise ValueError("public metadata pagination bound reached")


def identity(row, kind, observed):
    if type(row) is not dict or type(row.get("number")) is not int or not 0 < row["number"] <= 2**31 - 1:
        raise ValueError("invalid public item number")
    if row.get("state") not in {"open", "closed"}:
        raise ValueError("invalid public item state")
    created = timestamp(row.get("created_at"))
    if instant(created) > observed:
        raise ValueError("public item follows observation")
    if kind == "issue":
        if "closed_at" not in row:
            raise ValueError("public issue closure field missing")
        closed = row["closed_at"]
        if (row["state"] == "open") != (closed is None):
            raise ValueError("public issue state and closure conflict")
        if closed is not None and not instant(created) <= instant(timestamp(closed)) <= observed:
            raise ValueError("invalid public issue closure time")
    else:
        if "merged_at" not in row:
            raise ValueError("public merge field missing")
        merged = row["merged_at"]
        if merged is not None and (row["state"] != "closed" or
                                   not instant(created) <= instant(timestamp(merged)) <= observed):
            raise ValueError("invalid public merge time")
    return row["number"]


def report(api, start, end, observed_at=None):
    repository_guard(api)
    start, end = map(timestamp, (start, end))
    all_issues = pages(api, "issues")
    all_pulls = pages(api, "pulls")
    observed_at = timestamp(observed_at if observed_at is not None else utcnow())
    beginning, finish, observed = map(instant, (start, end, observed_at))
    if not beginning < finish <= observed:
        raise ValueError("window must end by the completed observation")
    issues, pull_numbers = {}, set()
    for row in all_issues:
        number = identity(row, "issue", observed)
        if number in issues or number in pull_numbers:
            raise ValueError("duplicate public issue page")
        if "pull_request" in row:
            pull_numbers.add(number)
        else:
            issues[number] = row
    pulls = {}
    for row in all_pulls:
        number = identity(row, "pull", observed)
        if number in pulls or number not in pull_numbers:
            raise ValueError("public PR inventory mismatch")
        pulls[number] = row
    if set(pulls) != pull_numbers:
        raise ValueError("incomplete public PR inventory")

    def in_window(value):
        return value is not None and beginning <= instant(value) < finish

    counts = {
        "issues_seen": len(issues), "pulls_seen": len(pulls),
        "issues_open_now": sum(row["state"] == "open" for row in issues.values()),
        "pulls_open_now": sum(row["state"] == "open" for row in pulls.values()),
        "issues_created_in_window": sum(in_window(row["created_at"]) for row in issues.values()),
        "issues_currently_closed_in_window": sum(in_window(row.get("closed_at")) for row in issues.values()),
        "pulls_merged_in_window": sum(in_window(row.get("merged_at")) for row in pulls.values()),
    }
    return {
        "schema_version": 1, "repository_id": REPOSITORY_ID,
        "window_start": start, "window_end": end, "observed_at": observed_at,
        "source": "current_public_github_rest", "counts": counts,
        "cohorts": {name: None for name in COHORTS},
        "coverage": {
            "current_issue_and_pr_pages": "terminated_unverified_snapshot",
            "historical_transitions": "incomplete",
            "ready_cycles": "unknown",
            "unfinished_age_from_ready": "unknown",
            "accepted_outcomes": "unknown",
            "first_pass_checks": "unknown",
            "execution_attempts": "unknown",
        },
    }


def render(value, format_name):
    if format_name == "json":
        return json.dumps(value, indent=2, sort_keys=True) + "\n"
    if format_name == "jsonl":
        return canonical(value) + "\n"
    if format_name == "markdown":
        lines = ["# Public engineering metadata fallback", "",
                 f"UTC window: {value['window_start']} to {value['window_end']} (end exclusive).",
                 f"Observed at: {value['observed_at']}.", "",
                 "| Public metadata count | Value |", "| --- | ---: |"]
        lines.extend(f"| {key.replace('_', ' ')} | {value['counts'][key]} |" for key in METRICS)
        lines.extend(["", "These are public GitHub issue and PR records returned by paginated reads, not an atomic snapshot. Concurrent changes may be missed. Closures reflect only each issue’s current closed timestamp; reopened or transient states may be missing. Open counts are near observation, not a historical window end.",
                      "Ready cycles, unfinished age from Ready, accepted outcomes, first-pass checks and execution attempts are unknown. Historical, rehearsal, in-flight and live engineering cohorts are unmeasured. This report cannot authorize work.", ""])
        return "\n".join(lines)
    if format_name == "csv":
        output = io.StringIO()
        writer = csv.writer(output, lineterminator="\n")
        writer.writerow(("schema_version", "repository_id", "window_start", "window_end", "observed_at", "source", "metric", "value"))
        for key in METRICS:
            writer.writerow((value["schema_version"], value["repository_id"], value["window_start"],
                             value["window_end"], value["observed_at"], value["source"], key, value["counts"][key]))
        for key, state in sorted(value["coverage"].items()):
            writer.writerow((value["schema_version"], value["repository_id"], value["window_start"],
                             value["window_end"], value["observed_at"], value["source"], "coverage." + key, state))
        for key in COHORTS:
            writer.writerow((value["schema_version"], value["repository_id"], value["window_start"],
                             value["window_end"], value["observed_at"], value["source"], "cohort." + key, "unknown"))
        return output.getvalue()
    raise ValueError("unsupported report format")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repository", required=True)
    parser.add_argument("--start", required=True, help="inclusive UTC window start")
    parser.add_argument("--end", required=True, help="exclusive UTC window end")
    parser.add_argument("--format", choices=("json", "jsonl", "markdown", "csv"), default="markdown")
    parser.add_argument("--output", help="new local report file; defaults to stdout")
    args = parser.parse_args()
    api = GitHub(args.repository)
    payload = render(report(api, args.start, args.end), args.format)
    if args.output:
        with Path(args.output).open("x") as file:
            file.write(payload)
    else:
        print(payload, end="")


if __name__ == "__main__":
    main()
