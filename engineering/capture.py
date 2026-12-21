#!/usr/bin/env python3
"""Read-only GitHub evidence adapter. No mutation, authorization inference or dispatch.

Run on a retained private store before a pilot. Historical API backfill is
explicitly separated from live work. Required checks and human effort are not
inferred from green badges, account names or wall-clock time.
"""
import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess
from .evidence import Ledger, canonical, event, fingerprint, instant, utcnow


class GitHub:
    def __init__(self, repository):
        if not re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", repository):
            raise ValueError("owner/repository required")
        self.repository = repository

    def get(self, path):
        # No credentials in arguments or output; gh uses its existing identity.
        suffix = "/" + path if path else ""
        return json.loads(subprocess.check_output(["gh", "api", "repos/" + self.repository + suffix], text=True, stderr=subprocess.PIPE))

    def pages(self, path, key=None):
        values = []
        for page in range(1, 10001):
            sep = "&" if "?" in path else "?"
            result = self.get(path + sep + f"per_page=100&page={page}")
            batch = result[key] if key else result
            values.extend(batch)
            if len(batch) < 100:
                return values
        raise ValueError("pagination bound reached; record gap rather than claim completeness")


def collect(api, ledger, observed_at, mode="historical", correlations=None, required_checks=None):
    instant(observed_at)
    prior = {e["event_id"]: e for e in ledger.events()}
    correlations = correlations or {}
    required_checks = required_checks or {}
    entries = []
    def add(identifier, issue, cycle, kind, occurred, details=None, related=None, actor="ambiguous"):
        e = event(identifier, issue, cycle, kind, occurred, mode=mode, details=details, related=related, actor=actor)
        e["observed_at"] = observed_at
        e["source"] = {"kind": "github_rest", "id": identifier, "verified": True}
        # Replay preserves the original observation timestamp. A changed source
        # event with the same ID becomes a collision, never a silent rewrite.
        if identifier in prior:
            e["observed_at"] = prior[identifier]["observed_at"]
        entries.append(e)

    issues = api.pages("issues?state=all")
    snapshots = []
    for issue in issues:
        number = issue["number"]
        source = f"{api.repository}#{number}"
        if "pull_request" not in issue:
            snapshot = {k: issue.get(k) for k in ("number", "title", "body", "state", "created_at", "updated_at", "closed_at")}
            snapshot["labels"] = sorted(label["name"] for label in issue.get("labels", []))
            snapshots.append(snapshot)
            add(source + ":intake", source, None, "intake", issue["created_at"], related={"issue": issue.get("html_url")})
            if issue.get("closed_at"):
                add(source + ":closed:" + issue["closed_at"], source, None, "issue_closed", issue["closed_at"], related={"issue": issue.get("html_url")})
            # Current body is captured as a versioned private snapshot, never
            # substituted for an approved historical Ready scope.
            continue
        pr = api.get(f"pulls/{number}")
        join = correlations.get(str(number), {})
        outcome, cycle = join.get("issue_id", "unlinked-pr:" + source), join.get("cycle_id")
        related = {"pr": source, "revision": pr["head"]["sha"], "url": pr.get("html_url")}
        # Creation revision may differ from current head. Leave it unknown unless
        # an immutable first-revision source has been supplied by the collector.
        opening = dict(related)
        opening["revision"] = join.get("first_revision")
        add(source + ":opened", outcome, cycle, "pr_opened", pr["created_at"], related=opening)
        if pr.get("merged_at"):
            add(source + ":merged", outcome, cycle, "merged", pr["merged_at"], related={"pr": source, "revision": pr.get("merge_commit_sha"), "url": pr.get("html_url")})
        # Capture all currently retrievable check runs. Missing earlier revisions
        # remain an explicit reconciliation gap; latest-head success is not first-pass.
        checks = api.pages(f"commits/{pr['head']['sha']}/check-runs?filter=all", key="check_runs")
        grouped = {}
        for check in checks:
            attempt = join.get("check_attempts", {}).get(str(check["id"]))
            if type(attempt) is not int:
                attempt = None
            run = (check["check_suite"]["id"], attempt)
            minimal = {k: check.get(k) for k in ("id", "name", "status", "conclusion", "started_at", "completed_at", "head_sha")}
            grouped.setdefault(run, []).append(minimal)
        for (suite, attempt), runs in grouped.items():
            runs.sort(key=lambda r: r["id"])
            # Check-run payload alone does not establish the workflow run_attempt.
            # Explicit attempt registry is needed for first-pass CI.
            states = {}
            for run in runs:
                result = run.get("conclusion") or "pending"
                states[run["name"]] = result if run["name"] not in states else "unknown"
            states = {k: v if v in {"success", "failure", "cancelled", "skipped", "timed_out", "neutral", "action_required", "stale", "pending"} else "unknown" for k, v in states.items()}
            occurred = max((r.get("completed_at") or r.get("started_at") or "") for r in runs) or None
            add(source + ":checks:" + fingerprint(runs), outcome, cycle, "check", occurred,
                details={"attempt": attempt, "required_checks": required_checks.get(str(number), []), "checks": states, "observations": runs}, related={"pr": source, "revision": pr["head"]["sha"], "suite": suite})
        add(source + ":check-gap:" + pr["head"]["sha"], outcome, cycle, "gap", None,
            details={"kind": "first_revision/attempt/required_set unavailable unless supplied; earlier revisions need reconciliation"}, related=related)
    snapshots.sort(key=lambda s: s["number"])
    snapshot_id = hashlib.sha256(canonical(snapshots).encode()).hexdigest()
    add(api.repository + ":snapshot:" + snapshot_id, "inventory:" + api.repository, None, "inventory", None,
        details={"kind": "open_work_snapshot", "snapshot_fingerprint": snapshot_id, "issues": snapshots, "requirements": [], "capture_complete_for": "REST issue and PR metadata only"})
    add(api.repository + ":project-gap", "inventory:" + api.repository, None, "gap", None,
        details={"kind": "Project owner transition source, prior poll bounds and identity separation not available; no Ready authorization inferred"})
    checkpoints = [e for e in prior.values() if e["event_type"] == "inventory" and e["details"].get("kind") == "capture_checkpoint"]
    previous_poll = max((e["observed_at"] for e in checkpoints if instant(e["observed_at"]) < instant(observed_at)), default=None)
    # Commit this checkpoint in the same batch; a partial read never advances it.
    add(api.repository + ":checkpoint:" + observed_at, "inventory:" + api.repository, None, "inventory", None,
        details={"kind": "capture_checkpoint", "prior_successful_poll": previous_poll, "poll": observed_at,
                 "gaps": "REST snapshots cannot recover every transient state; Project/timeline/executor adapters required before activation"})
    return ledger.append(entries)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--db", required=True)
    p.add_argument("--repository", required=True)
    p.add_argument("--mode", choices=["historical", "in_flight", "live"], default="historical")
    p.add_argument("--correlations", help="private verified PR/cycle/revision/attempt registry; correlation grants no authority")
    p.add_argument("--required-checks", help="private exact-revision required-check registry")
    args = p.parse_args()
    ledger = Ledger(args.db)
    observed = utcnow()
    try:
        load = lambda path: json.loads(Path(path).read_text()) if path else {}
        count = collect(GitHub(args.repository), ledger, observed, args.mode, load(args.correlations), load(args.required_checks))
        print(f"Appended {count} observations; no dispatches.")
    except (subprocess.CalledProcessError, ValueError, KeyError):
        failure = event("capture-failed:" + observed, "inventory:" + args.repository, None, "gap", None, mode=args.mode,
                        details={"kind": "capture_failed; successful checkpoint not advanced"})
        failure["observed_at"] = observed
        ledger.append([failure])
        raise SystemExit("Capture incomplete; retained the previous checkpoint and recorded a gap.")
    finally:
        ledger.close()


if __name__ == "__main__":
    main()
