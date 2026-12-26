"""Offline comparison for Oikela #57 and draft #103. No activation path.

Supply normalized observations and an independently trusted prior record.
This checks consistency only. It cannot authenticate a snapshot or fetch
current GitHub state. Never use the result as permission to act.
"""

import hashlib
import json
import re
import sys


# Independently checked against the ten steps of Development checks run 49077982522.
BASELINE_SHA256 = "c4ffa72a060a6c5bc1bc1a0620766bf55ac2fe299215c10859a4164cadc47d36"


def require(condition, reason):
    if not condition:
        raise ValueError(reason)


def unique_object(pairs):
    result = dict(pairs)
    require(len(result) == len(pairs), "duplicate JSON key")
    return result


def verify(facts):
    expected = facts["expected"]
    canonical = json.dumps(expected, sort_keys=True, separators=(",", ":")).encode()
    require(hashlib.sha256(canonical).hexdigest() == BASELINE_SHA256, "changed baseline")
    require(set(expected) == {
        "repo_id", "issue", "pr", "base_sha", "head_sha", "files", "run_id", "jobs"
    }, "invalid prior record")
    for field, value in (("repo_id", 1473505382), ("issue", 57), ("pr", 103)):
        require(type(expected[field]) is int and expected[field] == value, "wrong pilot")
    base, head = expected["base_sha"], expected["head_sha"]
    for sha in (base, head):
        require(re.fullmatch("[0-9a-f]{40}", sha) and sha != "0" * 40, "invalid SHA")
    require(base != head, "identical revisions")
    run = expected["run_id"]
    require(type(run) is int and run > 0, "invalid run")
    files = expected["files"]
    require(files == ["design-handoff/stitch/SCREENS.md"], "invalid scope")

    require(set(facts) == {"repo", "issue", "pr", "ci", "expected"}, "invalid snapshot")
    repo, issue, pr, ci = (facts[key] for key in ("repo", "issue", "pr", "ci"))
    require(repo == {"id": expected["repo_id"], "name": "baldbandit01/oikela", "private": True}
            and type(repo["id"]) is int and repo["private"] is True, "wrong repository")
    require(issue == {"number": 57, "state": "open"} and type(issue["number"]) is int,
            "wrong or closed issue")
    require(pr == {"number": 103, "state": "open", "draft": True, "base_sha": base,
                   "head_sha": head, "files": files}
            and type(pr["number"]) is int and pr["draft"] is True, "draft or scope changed")
    require(set(ci) == {"run_id", "head_sha", "conclusion", "jobs"}
            and type(ci["run_id"]) is int and ci["run_id"] == run
            and ci["head_sha"] == head and ci["conclusion"] == "success",
            "run changed or unsuccessful")

    jobs = expected["jobs"]
    require(isinstance(jobs, dict) and "oikela-source" in jobs
            and isinstance(ci["jobs"], list),
            "missing job evidence")
    observed = unique_object([(job["name"], job) for job in ci["jobs"]])
    require(observed.keys() == jobs.keys(), "job set changed")
    for name, steps in jobs.items():
        require(isinstance(name, str) and name.strip() and isinstance(steps, list)
                and steps and len(set(steps)) == len(steps)
                and all(isinstance(step, str) and step.strip() for step in steps),
                "invalid prior job")
        require(observed[name] == {
            "name": name, "conclusion": "success",
            "steps": [{"name": step, "conclusion": "success"} for step in steps],
        }, "job or step changed or unsuccessful")


def blocked(reason):
    return {"status": "blocked", "reason": reason, "launch": False, "writes": False}


def replay(facts):
    try:
        verify(facts)
    except ValueError as error:
        return blocked(str(error))
    except (KeyError, TypeError, AttributeError, RecursionError):
        return blocked("missing or malformed evidence")
    return {"status": "already_covered", "reason": "matching draft #103",
            "launch": False, "writes": False}


def main(path):
    try:
        with open(path, encoding="utf-8") as source:
            result = replay(json.load(source, object_pairs_hook=unique_object))
    except (OSError, ValueError, RecursionError):
        result = blocked("unreadable or invalid snapshot")
    print(json.dumps(result, sort_keys=True))
    return int(result["status"] == "blocked")


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit("usage: python3 engineering/pilot_replay.py SNAPSHOT.json")
    sys.exit(main(sys.argv[1]))
