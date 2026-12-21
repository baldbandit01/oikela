"""Read-only projection of selected engineering observations for public review.

This module never writes a Git ref. Source evidence remains private; only the
explicit schema below may leave the projector. Public persistence is a later gate.
"""
from __future__ import annotations

import argparse
import json
import re
from pathlib import Path

from .capture import GitHub
from .evidence import canonical, instant, validate

REPOSITORY = "baldbandit01/oikela"
REPOSITORY_ID = 1473505382
DATA_REF = "ops/engineering-evidence"
VERSION = 1
COHORTS = {"historical", "in_flight", "dry_run", "live"}
EVENTS = {"intake", "issue_closed", "pr_opened", "merged", "check", "gap", "inventory"}
RESULTS = {"observed", "success", "failure", "incomplete", "unknown"}
FIELDS = {"schema_version", "repository_id", "cohort", "event", "result",
          "event_at", "observed_at", "issue", "pr", "revision", "count", "duration_seconds"}
SHA = re.compile(r"[0-9a-f]{40}\Z")
UTC = re.compile(r"[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{1,6})?Z\Z")


def timestamp(value):
    if type(value) is not str or not UTC.fullmatch(value):
        raise ValueError("bounded UTC timestamp required")
    parsed = instant(value)
    if not 2000 <= parsed.year <= 2100:
        raise ValueError("timestamp outside public reporting range")
    precision = "microseconds" if parsed.microsecond else "seconds"
    return parsed.isoformat(timespec=precision).replace("+00:00", "Z")


def repository_guard(api):
    if api.repository != REPOSITORY:
        raise ValueError("public evidence requires the pinned repository")
    meta = api.get("")
    if (type(meta.get("id")) is not int or meta["id"] != REPOSITORY_ID or
            meta.get("full_name") != REPOSITORY or meta.get("private") is not False or
            meta.get("fork") is not False or meta.get("visibility") != "public"):
        raise ValueError("public repository identity or scope mismatch")


def number(value, kind, api):
    if value is None:
        return None
    if type(value) is not str or not re.fullmatch(re.escape(REPOSITORY) + r"#[1-9][0-9]*", value):
        raise ValueError("reference is not a public Oikela number")
    result = int(value.rsplit("#", 1)[1])
    if result > 2**31 - 1:
        raise ValueError("reference exceeds public number bound")
    item = api.get(f"issues/{result}")
    if item.get("number") != result or ("pull_request" in item) != (kind == "pr"):
        raise ValueError("reference type or identity mismatch")
    return result


def validate_record(record):
    if type(record) is not dict or set(record) != FIELDS:
        raise ValueError("unknown or missing public field")
    if record["schema_version"] != VERSION or type(record["schema_version"]) is not int:
        raise ValueError("unsupported public schema")
    if record["repository_id"] != REPOSITORY_ID or type(record["repository_id"]) is not int:
        raise ValueError("wrong public destination")
    if record["cohort"] not in COHORTS or record["event"] not in EVENTS or record["result"] not in RESULTS:
        raise ValueError("unsupported public code")
    if record["observed_at"] != timestamp(record["observed_at"]):
        raise ValueError("noncanonical observation time")
    if record["event_at"] is not None:
        if record["event_at"] != timestamp(record["event_at"]):
            raise ValueError("noncanonical event time")
        if instant(record["event_at"]) > instant(record["observed_at"]):
            raise ValueError("event follows observation")
    for key in ("issue", "pr"):
        if record[key] is not None and (type(record[key]) is not int or not 0 < record[key] <= 2**31 - 1):
            raise ValueError("invalid public number")
    if record["revision"] is not None and (type(record["revision"]) is not str or not SHA.fullmatch(record["revision"])):
        raise ValueError("invalid public revision")
    if type(record["count"]) is not int or not 0 <= record["count"] <= 1_000_000:
        raise ValueError("invalid public count")
    if record["duration_seconds"] is not None and (type(record["duration_seconds"]) is not int or
            not 0 <= record["duration_seconds"] <= 31_536_000):
        raise ValueError("invalid public duration")
    return record


def project(entries, api):
    """Fail closed on any mixed-scope input; return canonical, deduplicated records."""
    repository_guard(api)
    output = {}
    for entry in entries:
        validate(entry)
        if type(entry) is not dict or entry.get("version") != 1 or entry.get("mode") not in COHORTS:
            raise ValueError("unsupported private source")
        source = entry.get("source")
        identifier = entry.get("event_id")
        if (type(source) is not dict or source.get("kind") != "github_rest" or
                source.get("verified") is not True or type(identifier) is not str or
                source.get("id") != identifier or
                not (identifier.startswith(REPOSITORY + "#") or
                     identifier.startswith(REPOSITORY + ":"))):
            raise ValueError("mixed or unverified source")
        issue_ref = entry.get("issue_id")
        if (type(issue_ref) is not str or not (
                re.fullmatch(re.escape(REPOSITORY) + r"#[1-9][0-9]*", issue_ref) or
                re.fullmatch(r"unlinked-pr:" + re.escape(REPOSITORY) + r"#[1-9][0-9]*", issue_ref) or
                issue_ref == "inventory:" + REPOSITORY)):
            raise ValueError("mixed or malformed issue scope")
        related = entry.get("related")
        if type(related) is not dict or type(entry.get("details")) is not dict:
            raise ValueError("invalid source structure")
        kind = entry.get("event_type")
        if kind not in EVENTS:
            raise ValueError("unsupported source event for public replay")
        if kind == "inventory" and entry["details"].get("kind") == "open_work_snapshot":
            continue  # the one recognized private snapshot, never published
        if kind == "inventory" and entry["details"].get("kind") != "capture_checkpoint":
            raise ValueError("unknown inventory source")
        issue = None if issue_ref == "inventory:" + REPOSITORY or issue_ref.startswith("unlinked-pr:") else number(issue_ref, "issue", api)
        pr = number(related.get("pr"), "pr", api)
        if kind in {"pr_opened", "merged", "check"} and pr is None:
            raise ValueError("PR observation lacks public PR")
        source_number = re.match(re.escape(REPOSITORY) + r"#([1-9][0-9]*):", identifier)
        if source_number and int(source_number[1]) != (pr if pr is not None else issue):
            raise ValueError("source reference disagrees with projected reference")
        if kind in {"intake", "issue_closed"} and source_number is None:
            raise ValueError("issue source lacks public number")
        if kind in {"pr_opened", "merged", "check"} and source_number is None:
            raise ValueError("PR source lacks public number")
        revision = related.get("revision")
        if revision is not None:
            if type(revision) is not str or not SHA.fullmatch(revision):
                raise ValueError("invalid source revision")
            api.get("commits/" + revision)  # existence in the pinned public repository
        result = "observed"
        if kind == "check":
            checks = entry["details"].get("checks")
            if type(checks) is not dict or not checks:
                result = "unknown"
            elif all(state == "success" for state in checks.values()):
                result = "success"
            elif any(state == "failure" for state in checks.values()):
                result = "failure"
            else:
                result = "incomplete"
        if kind == "gap":
            result = "unknown"
        record = validate_record({
            "schema_version": VERSION, "repository_id": REPOSITORY_ID,
            "cohort": entry["mode"], "event": kind, "result": result,
            "event_at": timestamp(entry["occurred_at"]) if entry["occurred_at"] is not None else None,
            "observed_at": timestamp(entry["observed_at"]),
            "issue": issue, "pr": pr, "revision": revision,
            "count": 1, "duration_seconds": None,
        })
        output[canonical(record)] = record
    return [output[key] for key in sorted(output)]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--input", required=True, help="local private JSONL export")
    parser.add_argument("--repository", required=True)
    parser.add_argument("--output", help="new local sanitized JSONL; defaults to stdout")
    args = parser.parse_args()
    api = GitHub(args.repository)
    entries = [json.loads(line) for line in Path(args.input).read_text().splitlines() if line.strip()]
    payload = "".join(canonical(row) + "\n" for row in project(entries, api))
    if args.output:
        path = Path(args.output)
        with path.open("x") as file:
            file.write(payload)
    else:
        print(payload, end="")


if __name__ == "__main__":
    main()
