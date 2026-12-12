#!/usr/bin/env python3
"""Private, provider-neutral engineering evidence. Ingestion/reporting never dispatch.

SQLite is a local implementation, not evidence of durable Cloud retention.
Transport authentication and retained deployment are explicit activation gates.
"""
from __future__ import annotations

import argparse
import csv
import hashlib
import json
import math
import os
from pathlib import Path
import sqlite3
import statistics
from datetime import datetime, timezone

VERSION = 1
MODES = {"historical", "in_flight", "dry_run", "live"}
KINDS = {"human", "automation", "ambiguous", "unknown"}
EVENTS = set("inventory intake refinement_started refined decision_requested ready claimed execution_started execution_stopped start_failed blocked resumed pr_opened check retry review_finding fix_applied merged candidate_available download_verified deployment validation_requested accepted rejected reopened rollback abandoned completed issue_closed authorization_withdrawn effort cost intervention_requested intervention intervention_record gap correction".split())
WORK_TYPES = {"implementation", "research", "documentation", "qualification", "unknown"}
CHECK_STATES = {"success", "failure", "missing", "cancelled", "skipped", "pending", "timed_out", "neutral", "action_required", "stale", "unknown"}


def canonical(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=False, allow_nan=False)


def fingerprint(scope):
    return hashlib.sha256(canonical(scope).encode()).hexdigest()


def instant(value):
    if not isinstance(value, str) or not value.endswith("Z"):
        raise ValueError("timestamps must be explicit UTC ending in Z")
    result = datetime.fromisoformat(value[:-1] + "+00:00")
    if result.utcoffset().total_seconds() != 0:
        raise ValueError("UTC required")
    return result


def utcnow():
    return datetime.now(timezone.utc).isoformat().replace("+00:00", "Z")


def event(event_id, issue_id, cycle_id, event_type, occurred_at, *, mode="dry_run", details=None, actor="automation", verified=True, attempt_id=None, related=None):
    return dict(version=VERSION, event_id=event_id, issue_id=issue_id, cycle_id=cycle_id,
                attempt_id=attempt_id, event_type=event_type, occurred_at=occurred_at,
                observed_at=occurred_at or utcnow(), actor={"kind": actor},
                source={"kind": "fixture" if mode == "dry_run" else "import", "id": event_id, "verified": verified},
                mode=mode, details=details or {}, related=related or {})


def validate(e):
    fields = {"version", "event_id", "issue_id", "cycle_id", "attempt_id", "event_type", "occurred_at", "observed_at", "actor", "source", "mode", "details", "related"}
    if set(e) != fields or e["version"] != VERSION or e["mode"] not in MODES or e["event_type"] not in EVENTS:
        raise ValueError("unsupported event schema")
    if not all(isinstance(e[k], str) and 0 < len(e[k]) <= 512 for k in ("event_id", "issue_id")):
        raise ValueError("stable event and issue IDs required")
    for key in ("cycle_id", "attempt_id"):
        if e[key] is not None and (not isinstance(e[key], str) or not e[key]):
            raise ValueError("invalid cycle/attempt ID")
    if e["occurred_at"] is not None:
        instant(e["occurred_at"])
    instant(e["observed_at"])
    if e["occurred_at"] is not None and instant(e["occurred_at"]) > instant(e["observed_at"]):
        raise ValueError("occurrence cannot follow observation")
    if not isinstance(e["actor"], dict) or e["actor"].get("kind") not in KINDS:
        raise ValueError("explicit actor attribution required")
    if not isinstance(e["source"], dict) or type(e["source"].get("verified")) is not bool or not e["source"].get("id") or not e["source"].get("kind"):
        raise ValueError("source identity and verification required")
    if not isinstance(e["details"], dict) or not isinstance(e["related"], dict):
        raise ValueError("structured details and related evidence required")
    if e["event_type"] in {"ready", "claimed", "execution_started"} and not e["cycle_id"]:
        raise ValueError("authorization cycle required")
    if e["event_type"] == "ready" and isinstance(e["details"].get("scope"), dict):
        s = e["details"]["scope"]
        if s.get("work_type") not in WORK_TYPES or s.get("complexity") not in {"XS", "S", "M", "L", "XL", "unknown"} or s.get("risk") not in {"A", "B", "C", "D", "mixed", "unknown"}:
            raise ValueError("scope uses controlled provider-independent classifications")
    if e["event_type"] == "check":
        d = e["details"]
        if (d.get("attempt") is not None and (type(d["attempt"]) is not int or d["attempt"] < 1)) or not isinstance(d.get("checks"), dict) or not isinstance(d.get("required_checks"), list):
            raise ValueError("check revision, attempt and required-set evidence required")
        if any(v not in CHECK_STATES for v in d["checks"].values()):
            raise ValueError("unsupported check result")
    if e["event_type"] == "correction":
        if not e["source"]["verified"]:
            raise ValueError("a correction requires verified source evidence")
        replacement = e["details"].get("replacement")
        validate(replacement)
        if replacement["event_type"] == "correction" or replacement["event_id"] != e["details"].get("target"):
            raise ValueError("correction must replace a non-correction event under its original ID")
        if (replacement["issue_id"], replacement["cycle_id"], replacement["mode"]) != (e["issue_id"], e["cycle_id"], e["mode"]):
            raise ValueError("correction cannot move issue, cycle or cohort")
    if e["event_type"] in {"effort", "cost"}:
        d = e["details"]
        if d.get("status") not in {"known", "unknown", "unavailable", "inapplicable"}:
            raise ValueError("explicit value state required")
        if d["status"] == "known" and (type(d.get("value")) not in {int, float} or not math.isfinite(d["value"]) or d["value"] < 0):
            raise ValueError("known measurements require finite nonnegative values")
        if e["event_type"] == "effort" and d["status"] == "known" and (e["actor"]["kind"] != "human" or not e["source"]["verified"]):
            raise ValueError("hands-on minutes require a human report")
        if e["event_type"] == "effort" and d.get("unit", "minutes") != "minutes":
            raise ValueError("effort values use minutes")
    return e


class Ledger:
    def __init__(self, path):
        path = Path(path)
        path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
        if path.is_symlink():
            raise ValueError("ledger cannot be a symlink")
        self.db = sqlite3.connect(path, timeout=30, isolation_level=None)
        os.chmod(path, 0o600)
        self.db.executescript("""
            PRAGMA journal_mode=DELETE;
            PRAGMA synchronous=FULL;
            CREATE TABLE IF NOT EXISTS events (sequence INTEGER PRIMARY KEY, id TEXT UNIQUE NOT NULL, payload TEXT NOT NULL);
            CREATE TRIGGER IF NOT EXISTS immutable_update BEFORE UPDATE ON events BEGIN SELECT RAISE(ABORT, 'append only'); END;
            CREATE TRIGGER IF NOT EXISTS immutable_delete BEFORE DELETE ON events BEGIN SELECT RAISE(ABORT, 'append only'); END;
        """)

    def append(self, entries):
        self.db.execute("BEGIN IMMEDIATE")
        count = 0
        try:
            for e in entries:
                validate(e)
                payload = canonical(e)
                previous = self.db.execute("SELECT payload FROM events WHERE id=?", (e["event_id"],)).fetchone()
                if previous:
                    if previous[0] != payload:
                        raise ValueError("event ID collision; append a linked correction")
                    continue
                if e["event_type"] == "correction":
                    target = self.db.execute("SELECT payload FROM events WHERE id=?", (e["details"]["target"],)).fetchone()
                    if not target or json.loads(target[0])["event_type"] == "correction":
                        raise ValueError("correction target missing or recursive")
                    old = json.loads(target[0])
                    replacement = e["details"]["replacement"]
                    if any(old[k] != replacement[k] for k in ("issue_id", "cycle_id", "mode")):
                        raise ValueError("correction cannot reattribute the original event")
                    if old["event_type"] == "ready" and old["details"].get("scope_fingerprint") != replacement["details"].get("scope_fingerprint"):
                        raise ValueError("material scope change requires a renewed authorization cycle")
                    if instant(e["observed_at"]) < instant(old["observed_at"]):
                        raise ValueError("correction cannot precede the observation it corrects")
                self.db.execute("INSERT INTO events(id,payload) VALUES(?,?)", (e["event_id"], payload))
                count += 1
            self.db.execute("COMMIT")
        except BaseException:
            self.db.execute("ROLLBACK")
            raise
        return count

    def events(self, asof=None):
        return [json.loads(row[0]) for row in self.db.execute("SELECT payload FROM events ORDER BY sequence")
                if asof is None or instant(json.loads(row[0])["observed_at"]) <= instant(asof)]

    def backup(self, destination):
        destination = Path(destination)
        if destination.exists():
            raise ValueError("backup destination must be new")
        fd = os.open(destination, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
        os.close(fd)
        with sqlite3.connect(destination) as target:
            self.db.backup(target)
            if target.execute("PRAGMA integrity_check").fetchone()[0] != "ok":
                raise ValueError("backup integrity failed")

    def close(self):
        self.db.close()


def effective(entries, end):
    # Observation time controls which corrections were known for this report.
    values = {}
    for e in entries:
        validate(e)
        if instant(e["observed_at"]) > end:
            continue
        if e["event_type"] == "correction":
            values[e["details"]["target"]] = e["details"]["replacement"]
        else:
            values.setdefault(e["event_id"], e)
    return sorted(values.values(), key=lambda e: (e["occurred_at"] or e["observed_at"], e["event_id"]))


def authorization(e):
    d = e["details"]
    scope = d.get("scope")
    return (e["event_type"] == "ready" and e["source"]["verified"] and
            e["actor"]["kind"] == "human" and d.get("owner_authenticated") is True and
            isinstance(scope, dict) and bool(scope.get("acceptance")) and
            all(scope.get(k) for k in ("requirements", "work_type", "complexity", "risk")) and
            d.get("scope_fingerprint") == fingerprint(scope))


def ratio(n, d):
    return {"numerator": n, "denominator": d, "value": n / d if d else None}


def distribution(values):
    values = sorted(v for v in values if v is not None)
    return {"status": "known" if values else "unavailable", "n": len(values), "median_minutes": statistics.median(values) if values else None,
            "p90_minutes": values[max(0, math.ceil(.9 * len(values)) - 1)] if values else None,
            "individual_minutes": values if len(values) < 10 else None}


def delta(a, b):
    if a is None or b is None:
        return None
    value = (instant(b) - instant(a)).total_seconds() / 60
    return value if value >= 0 else None


def scorecard(entries, start, end, mode="live"):
    begin, finish = instant(start), instant(end)
    if begin >= finish or mode not in MODES:
        raise ValueError("nonempty UTC window and valid cohort required")
    events = [e for e in effective(entries, finish) if (e["mode"] == mode or (e["event_type"] == "inventory" and e["mode"] == "in_flight")) and
              (e["occurred_at"] is None or instant(e["occurred_at"]) < finish)]
    groups = {}
    for e in events:
        if e["event_type"] != "inventory":
            groups.setdefault(e["issue_id"], []).append(e)
    in_window = lambda t: t is not None and begin <= instant(t) < finish
    rows, intervals, prs, findings = [], [], {}, {}
    for issue, history in sorted(groups.items()):
        ready_candidates = [e for e in history if authorization(e)]
        by_cycle = {}
        for e in ready_candidates:
            by_cycle.setdefault(e["cycle_id"], []).append(e)
        ready = [candidates[0] for candidates in by_cycle.values() if len({e["details"]["scope_fingerprint"] for e in candidates}) == 1]
        if not ready:
            continue
        first = ready[0]
        cycles = {e["cycle_id"]: e for e in ready}
        scoped = [e for e in history if e["cycle_id"] in cycles and e["source"]["verified"]]
        at = lambda kind: [e for e in scoped if e["event_type"] == kind]
        starts = at("execution_started")
        initial = starts[0]["occurred_at"] if starts else None
        required_prs, merges = set(), {}
        for e in scoped:
            pr = e["related"].get("pr")
            if pr and e["event_type"] == "pr_opened":
                if e["details"].get("required", True):
                    required_prs.add(pr)
                prs.setdefault(pr, {"opened": e, "checks": []})
            if pr and e["event_type"] == "check":
                prs.setdefault(pr, {"opened": None, "checks": []})["checks"].append(e)
            if pr and e["event_type"] == "merged" and e["source"]["verified"] and e["occurred_at"]:
                merges[pr] = e["occurred_at"]
        # The authorization can declare multiple required PRs before all have opened.
        for r in ready:
            required_prs.update(r["details"].get("required_prs", []))
        merged = max(merges[p] for p in required_prs) if required_prs and required_prs <= merges.keys() else None
        valid_accept = []
        for e in at("accepted"):
            approval = cycles[e["cycle_id"]]
            d = e["details"]
            permitted_verifier = e["actor"]["kind"] == "human" or (e["actor"]["kind"] == "automation" and d.get("acceptance_mode") == "engineering")
            if (e["source"]["verified"] and permitted_verifier and d.get("criteria_verified") is True and
                    d.get("scope_fingerprint") == approval["details"]["scope_fingerprint"] and e["occurred_at"]):
                valid_accept.append(e)
        accepted = valid_accept[-1]["occurred_at"] if valid_accept else None
        reopens = [e for e in at("reopened") if accepted and e["occurred_at"] and e["occurred_at"] > accepted]
        all_reopens = [e for e in at("reopened") if e["occurred_at"] and any(a["occurred_at"] < e["occurred_at"] for a in valid_accept)]
        validations = sorted([e for e in at("rejected") if e["source"]["verified"] and e["occurred_at"]] + valid_accept, key=lambda e: e["occurred_at"] or e["observed_at"])
        first_validation = validations[0]["event_type"] if validations else None
        effort = at("effort")
        known = [e for e in effort if e["details"].get("status") == "known"]
        work_effort = [e for e in known if e["details"].get("category") not in {"setup", "administration"}]
        record = [e for e in at("intervention_record") if e["source"]["verified"]]
        complete = bool(record and record[-1]["details"].get("complete") is True)
        requests = {e["details"].get("request_id", e["event_id"]): e for e in at("intervention_requested")}
        interventions = {e["details"].get("intervention_id", e["event_id"]): e for e in at("intervention") if e["actor"]["kind"] == "human" and e["source"]["verified"]}
        unplanned = [e for e in interventions.values() if e["details"].get("planned") is False]
        complete = complete and all(e["actor"]["kind"] == "human" and type(e["details"].get("planned")) is bool for e in at("intervention"))
        blocks, active, blocked_since, active_since = 0.0, False, None, None
        for e in scoped:
            t, k = e["occurred_at"], e["event_type"]
            if t is None:
                continue
            if k == "blocked" and blocked_since is None:
                blocked_since = t
            if k in {"resumed", "abandoned", "authorization_withdrawn", "accepted"} and blocked_since:
                blocks += delta(blocked_since, t)
                blocked_since = None
            if k in {"execution_started", "resumed"} and e["details"].get("active", True) and not active:
                active, active_since = True, t
            stop = k in {"blocked", "execution_stopped", "start_failed", "authorization_withdrawn", "abandoned", "completed"} or e in valid_accept or (k == "merged" and merged == t)
            if stop and active:
                intervals.append((issue, active_since, t))
                active, active_since = False, None
        if blocked_since:
            blocks += delta(blocked_since, end)
        if active:
            intervals.append((issue, active_since, end))
        downloads = at("download_verified")
        download = next((e["occurred_at"] for e in downloads if e["source"]["verified"] and e["details"].get("verified") is True), None)
        for e in at("review_finding"):
            d = e["details"]
            if d.get("confirmed") is True and d.get("defect_id") and in_window(e["occurred_at"]):
                findings[d["defect_id"]] = {"category": d.get("category", "unknown"), "phase": d.get("phase", "unknown")}
        refined = next((e["occurred_at"] for e in history if e["event_type"] == "refined"), None)
        intake = next((e["occurred_at"] for e in history if e["event_type"] == "intake"), None)
        first_ready_time = first["occurred_at"]  # never substitute observation for occurrence
        status = "accepted" if accepted else "merged" if merged else "blocked" if blocked_since else "active" if active else "queued" if not starts else "stalled"
        if reopens:
            status = "reopened"
        if at("start_failed") and not starts:
            status = "failed-to-start"
        if at("authorization_withdrawn") and at("authorization_withdrawn")[-1]["observed_at"] > first["observed_at"] and not accepted:
            status = "withdrawn"
        if at("abandoned") and not accepted:
            status = "abandoned"
        rows.append(dict(issue_id=issue, work_type=first["details"]["scope"]["work_type"], complexity=first["details"]["scope"]["complexity"], risk=first["details"]["scope"]["risk"],
                         cycles=len(ready), ready=first_ready_time, ready_observed=first["observed_at"],
                         timing_uncertainty=first["details"].get("timing_uncertainty", "exact" if first_ready_time else "unknown"),
                         status=status, started=initial, merged=merged, accepted=accepted,
                         currently_accepted=bool(accepted and not reopens), unclaimed=not bool(at("claimed")),
                         timing_anomaly=bool(first_ready_time and initial and instant(initial) < instant(first_ready_time)),
                         intake_to_refined_minutes=delta(intake, refined), owner_prioritization_minutes=delta(refined, first_ready_time),
                         start_minutes=delta(first_ready_time, initial), merge_minutes=delta(first_ready_time, merged),
                         acceptance_minutes=delta(first_ready_time, accepted), download_minutes=delta(first_ready_time, download),
                         unfinished_age_minutes=delta(first_ready_time, end) if not accepted or reopens else None,
                         blocked_minutes=blocks, block_causes=sorted({e["details"].get("cause", "unknown") for e in at("blocked")}),
                         human_minutes=sum(e["details"]["value"] for e in work_effort) if work_effort else None,
                         effort_categories=sorted({e["details"].get("category", "unknown") for e in work_effort}),
                         setup_admin_minutes=sum(e["details"]["value"] for e in known if e["details"].get("category") in {"setup", "administration"}) if any(e["details"].get("category") in {"setup", "administration"} for e in known) else None,
                         intervention_requests=len(requests), request_categories=sorted({e["details"].get("category", "unknown") for e in requests.values()}),
                         interventions=len(interventions), unplanned_interventions=len(unplanned), intervention_records_complete=complete,
                         first_validation=first_validation, first_validation_at=validations[0]["occurred_at"] if validations else None,
                         attempts=len({e["attempt_id"] for e in scoped if e["attempt_id"]}),
                         failed_starts=len(at("start_failed")), retries=len(at("retry")), reopens_after_acceptance=len(all_reopens),
                         confirmed_fixes=len({e["details"]["fix_id"] for e in at("fix_applied") if e["details"].get("confirmed") is True and e["details"].get("fix_id")}),
                         rollbacks=len(at("rollback"))))
    eligible, first_pass, eventual, eventual_eligible, check_states = 0, 0, 0, 0, {}
    for p in prs.values():
        if not p["checks"]:
            check_states["unobserved"] = check_states.get("unobserved", 0) + 1
            continue
        opened = p["opened"]
        first_revision = opened["related"].get("revision") if opened else None
        first_attempt = [e for e in p["checks"] if e["related"].get("revision") == first_revision and e["details"].get("attempt") == 1]
        def passed(e):
            d = e["details"]
            checks = d.get("checks", {})
            required = d.get("required_checks", [])
            return type(d.get("attempt")) is int and bool(required) and all(checks.get(k) == "success" for k in required)
        if first_attempt:
            eligible += 1
            failed_first = any(any(v in {"failure", "timed_out", "cancelled", "skipped", "action_required"} for v in e["details"].get("checks", {}).values()) for e in first_attempt)
            first_pass += int(any(passed(e) for e in first_attempt) and not failed_first)
        else:
            check_states["first_attempt_unobserved"] = check_states.get("first_attempt_unobserved", 0) + 1
        eventual_eligible += 1
        eventual += int(any(passed(e) for e in p["checks"]))
        for e in p["checks"]:
            d = e["details"]
            states = [d.get("checks", {}).get(k, "missing") for k in d.get("required_checks", [])]
            if not states:
                states = ["required_set_unavailable"]
            for state in states:
                if state != "success":
                    check_states[state] = check_states.get(state, 0) + 1
    points = []
    for issue, a, b in intervals:
        a, b = max(begin, instant(a)), min(finish, instant(b))
        if a < b:
            points.extend([(a, 1, issue), (b, -1, issue)])
    running, peak = set(), 0
    for _, direction, issue in sorted(points):
        running.add(issue) if direction == 1 else running.discard(issue)
        peak = max(peak, len(running))
    authorized = [r for r in rows if in_window(r["ready"]) or (r["ready"] is None and in_window(r["ready_observed"]))]
    accepted = [r for r in rows if in_window(r["accepted"])]
    merged = [r for r in rows if in_window(r["merged"])]
    validations = [r for r in rows if r["first_validation"] and in_window(r["first_validation_at"])]
    complete = [r for r in accepted if r["intervention_records_complete"]]
    inventory = [e for e in events if e["event_type"] == "inventory" and e["details"].get("requirements")]
    coverage = {"inventory_id": None, "denominator": 0, "backlog": 0, "implemented": 0, "accepted": 0, "orphans": [], "multiple_links": []}
    if inventory:
        inv = inventory[-1]
        reqs = [r for r in inv["details"].get("requirements", []) if r.get("approved") is True and r.get("in_scope") is True]
        if len({r["id"] for r in reqs}) != len(reqs):
            raise ValueError("duplicate requirement ID in denominator")
        coverage.update(inventory_id=inv["event_id"], denominator=len(reqs),
                        backlog=sum(bool(r.get("backlog")) for r in reqs), implemented=sum(bool(r.get("implementation")) for r in reqs),
                        accepted=sum(bool(r.get("acceptance")) for r in reqs), orphans=[r["id"] for r in reqs if not r.get("backlog")],
                        multiple_links=[r["id"] for r in reqs if len(r.get("backlog", [])) > 1])
    costs = [e["details"] for e in events if e["event_type"] == "cost" and e["source"]["verified"] and in_window(e["occurred_at"])]
    cost_groups = {}
    for d in costs:
        key = d.get("category", "unknown") + ":" + d.get("basis", "unknown") + ":" + d.get("unit", "unknown")
        g = cost_groups.setdefault(key, {"known_value": 0, "known_records": 0, "missing_records": 0})
        if d.get("status") == "known":
            g["known_value"] += d["value"]
            g["known_records"] += 1
        else:
            g["missing_records"] += 1
    required_costs = {"subscription", "separately_billed_usage", "actions", "storage", "infrastructure"}
    complete_costs = [d for d in costs if d.get("coverage_complete") is True and d.get("window_start") == start and d.get("window_end") == end and d.get("basis") == "actual_incremental" and d.get("status") in {"known", "inapplicable"}]
    cost_per_accepted = None
    if len(complete_costs) == len(required_costs) and {d.get("category") for d in complete_costs} == required_costs and accepted:
        units = {d.get("unit") for d in complete_costs}
        if len(units) == 1 and all(isinstance(u, str) and len(u) == 3 and u.isalpha() and u.isupper() for u in units):
            cost_per_accepted = {"unit": units.pop(), "value": sum(d.get("value", 0) for d in complete_costs if d["status"] == "known") / len(accepted), "accepted_outcomes": len(accepted), "basis": "actual_incremental"}
    window_effort = [e for e in events if e["event_type"] == "effort" and in_window(e["occurred_at"]) and e["details"].get("status") == "known"]
    window_work_effort = [e for e in window_effort if e["details"].get("category") not in {"setup", "administration"}]
    return dict(schema_version=VERSION, mode=mode, window={"start": start, "end_exclusive": end},
                counts={"authorized_entering_window": len(authorized), "merged_in_window": len(merged), "accepted_in_window": len(accepted),
                        "unfinished": sum(not r["currently_accepted"] for r in rows), "peak_active_execution": peak,
                        "queued": sum(r["status"] == "queued" for r in rows), "failed_to_start": sum(r["status"] == "failed-to-start" for r in rows), "unclaimed": sum(r["unclaimed"] for r in rows),
                        "unverified_ready": sum(e["event_type"] == "ready" and not authorization(e) for e in events)},
                by_work_type={k: {"authorized": sum(r["work_type"] == k for r in authorized), "merged": sum(r["work_type"] == k for r in merged), "accepted": sum(r["work_type"] == k for r in accepted)} for k in sorted({r["work_type"] for r in rows})},
                times={k: distribution([r[k] for r in rows]) for k in ("intake_to_refined_minutes", "owner_prioritization_minutes", "start_minutes", "merge_minutes", "download_minutes", "acceptance_minutes")},
                cohort_times={name: {k: distribution([r[k] for r in cohort]) for k in ("start_minutes", "merge_minutes", "download_minutes", "acceptance_minutes")} for name, cohort in (("entered_ready", authorized), ("accepted_outcomes", accepted), ("merged_outcomes", merged))},
                first_pass_ci=ratio(first_pass, eligible), eventual_ci=ratio(eventual, eventual_eligible), check_missingness=check_states,
                first_validation_rejection=ratio(sum(r["first_validation"] == "rejected" for r in validations), len(validations)),
                human_effort={"known_minutes": sum(e["details"]["value"] for e in window_work_effort) if window_work_effort else None, "issues_with_report": sum(r["human_minutes"] is not None for r in rows), "issues": len(rows),
                              "setup_admin_known_minutes": sum(e["details"]["value"] for e in window_effort if e["details"].get("category") in {"setup", "administration"}) if any(e["details"].get("category") in {"setup", "administration"} for e in window_effort) else None,
                              "note": "Partial reported minutes only; missing effort is unknown, never zero."},
                autonomy=ratio(sum(r["unplanned_interventions"] == 0 for r in complete), len(complete)),
                quality=list(findings.values()), attribution={"ambiguous_events": sum(e["actor"]["kind"] == "ambiguous" for e in events), "unknown_events": sum(e["actor"]["kind"] == "unknown" for e in events)},
                requirements=coverage, costs={"records": cost_groups, "status": "complete_incremental" if cost_per_accepted else "partial" if costs else "unavailable", "cost_per_accepted": cost_per_accepted,
                         "reason": "Complete window/category coverage and comparable actual spend have not been certified."},
                gaps=[{"event_id": e["event_id"], "kind": e["details"].get("kind", "unknown")} for e in events if e["event_type"] == "gap"],
                issues=rows)


def markdown(report, sanitized=False):
    r = report
    lines = ["# Engineering pilot scorecard", "", f"Cohort: **{r['mode']}**. UTC window: {r['window']['start']} to {r['window']['end_exclusive']} (exclusive).", "",
             "Fixture results are demonstrations, not live throughput, savings or household acceptance." if r["mode"] == "dry_run" else "Observations retain the recorded source, timing and attribution limits.", "",
             f"Authorized entering window: {r['counts']['authorized_entering_window']}; merged outcomes: {r['counts']['merged_in_window']}; accepted outcomes: {r['counts']['accepted_in_window']}; unfinished: {r['counts']['unfinished']}; peak actual execution: {r['counts']['peak_active_execution']}.", "",
             f"First-pass CI: {r['first_pass_ci']['numerator']}/{r['first_pass_ci']['denominator']}; eventual CI: {r['eventual_ci']['numerator']}/{r['eventual_ci']['denominator']}. Missing/check states: {canonical(r['check_missingness'])}.", "",
             f"Known reported human minutes: {r['human_effort']['known_minutes'] if r['human_effort']['known_minutes'] is not None else 'unknown'}; reporting coverage: {r['human_effort']['issues_with_report']}/{r['human_effort']['issues']}. Missing effort remains unknown.", "",
             f"Autonomy: {r['autonomy']['numerator']}/{r['autonomy']['denominator']}; first-validation rejection: {r['first_validation_rejection']['numerator']}/{r['first_validation_rejection']['denominator']}.", "",
             "| Outcome | Type | State | Start min | Merge min | Accept min | Unfinished age min | Blocked min | Reported human min |", "|---|---|---|---:|---:|---:|---:|---:|---:|"]
    for i, row in enumerate(r["issues"], 1):
        label = f"Outcome {i}" if sanitized else row["issue_id"].replace("|", " ")
        vals = [row[k] if row[k] is not None else "inapplicable" if k == "unfinished_age_minutes" and row["currently_accepted"] else "unknown" for k in ("start_minutes", "merge_minutes", "acceptance_minutes", "unfinished_age_minutes", "blocked_minutes", "human_minutes")]
        lines.append("| " + " | ".join(map(str, [label, row["work_type"], row["status"], *vals])) + " |")
    lines.extend(["", "Timing distributions (all recorded authorized outcomes, including blocked time):", ""])
    for name, d in r["times"].items():
        lines.append(f"- {name}: n={d['n']}, median={d['median_minutes'] if d['median_minutes'] is not None else 'unavailable'}, p90={d['p90_minutes'] if d['p90_minutes'] is not None else 'unavailable'}, small-sample values={d['individual_minutes'] if d['individual_minutes'] is not None else 'inapplicable'}.")
    lines.extend(["", "Work types (kept separate): " + canonical(r["by_work_type"]), "", f"Distinct confirmed defects: {len(r['quality'])}. Failed checks alone are not defects.", "", f"Requirements inventory: {r['requirements']['denominator']}; backlog/implementation/accepted: {r['requirements']['backlog']}/{r['requirements']['implemented']}/{r['requirements']['accepted']}.", "", "Costs: " + r["costs"]["status"] + "; cost per accepted outcome " + (str(r["costs"]["cost_per_accepted"]["value"]) if r["costs"]["cost_per_accepted"] else "unavailable") + ". Fixed subscriptions, incremental usage and allocation estimates remain separate.", "", "Internal evidence IDs/links remain in the private event export. This view omits identities, prompts and internal URLs.", "", "Missing events and uncertain attribution limit conclusions. No absence of feedback, merge or issue closure is acceptance.", ""])
    return "\n".join(lines)


def write_private(path, data):
    fd = os.open(path, os.O_CREAT | os.O_TRUNC | os.O_WRONLY, 0o600)
    os.fchmod(fd, 0o600)
    with os.fdopen(fd, "w", encoding="utf-8") as f:
        f.write(data)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--db", required=True)
    sub = parser.add_subparsers(dest="command", required=True)
    ingest = sub.add_parser("ingest")
    ingest.add_argument("jsonl")
    export = sub.add_parser("export")
    export.add_argument("output")
    backup = sub.add_parser("backup")
    backup.add_argument("output")
    report = sub.add_parser("report")
    report.add_argument("--start", required=True)
    report.add_argument("--end", required=True)
    report.add_argument("--mode", choices=sorted(MODES), default="live")
    report.add_argument("--output", required=True)
    report.add_argument("--sanitized", action="store_true")
    args = parser.parse_args()
    ledger = Ledger(args.db)
    try:
        if args.command == "ingest":
            print(ledger.append([json.loads(line) for line in Path(args.jsonl).read_text().splitlines() if line.strip()]))
        elif args.command == "export":
            write_private(args.output, "".join(canonical(e) + "\n" for e in ledger.events()))
        elif args.command == "backup":
            ledger.backup(args.output)
        else:
            r = scorecard(ledger.events(), args.start, args.end, args.mode)
            out = Path(args.output)
            if args.sanitized and out.exists() and any(p.name != "scorecard.md" for p in out.iterdir()):
                raise ValueError("use a separate empty directory for sanitized output")
            out.mkdir(parents=True, exist_ok=True, mode=0o700)
            write_private(out / "scorecard.md", markdown(r, args.sanitized))
            # Sanitized output is an allowlist: no internal JSON/CSV or evidence IDs.
            if not args.sanitized:
                write_private(out / "scorecard.json", json.dumps(r, indent=2) + "\n")
                if r["issues"]:
                    import io
                    stream = io.StringIO()
                    writer = csv.DictWriter(stream, fieldnames=list(r["issues"][0]), lineterminator="\n")
                    writer.writeheader()
                    writer.writerows({k: ("inapplicable" if k == "unfinished_age_minutes" and row["currently_accepted"] else "unknown") if v is None else canonical(v) if isinstance(v, (dict, list)) else v for k, v in row.items()} for row in r["issues"])
                    write_private(out / "issues.csv", stream.getvalue())
    finally:
        ledger.close()


if __name__ == "__main__":
    main()
