"""Deterministic synthetic traces; never starts engineering work."""
from pathlib import Path
import argparse
import json
from .evidence import Ledger, canonical, event, fingerprint, markdown, scorecard, write_private

DAY = "2026-12-12T"
START = DAY + "09:00:00Z"
END = DAY + "11:00:00Z"


def scope(kind="implementation", path="component-a"):
    return {"repository": "fixture/repo", "requirements": ["DEMO-001"], "work_type": kind, "complexity": "M", "risk": "B", "acceptance": ["Verified synthetic outcome"], "paths": [path], "dependencies": []}


def ready(name, at="09:00:00", path=None):
    s = scope(path=path or "component-" + name)
    return event(name + "-ready", name, name + "-cycle", "ready", DAY + at + "Z", actor="human", details={"owner_authenticated": True, "scope": s, "scope_fingerprint": fingerprint(s)})


def arithmetic():
    a, b = ready("A"), ready("B")
    make = lambda eid, typ, t, **kw: event(eid, "A", "A-cycle", typ, DAY + t + "Z", **kw)
    return [a, b,
            make("A-claim", "claimed", "09:01:00", attempt_id="A-1"),
            make("A-start", "execution_started", "09:05:00", attempt_id="A-1"),
            make("A-pr", "pr_opened", "09:20:00", related={"pr": "demo-pr-1", "revision": "demo-revision-1"}),
            make("A-ci-1", "check", "09:25:00", related={"pr": "demo-pr-1", "revision": "demo-revision-1"}, details={"attempt": 1, "required_checks": ["source"], "checks": {"source": "failure"}}),
            make("A-retry", "retry", "09:30:00", attempt_id="A-2"),
            make("A-ci-2", "check", "09:45:00", related={"pr": "demo-pr-1", "revision": "demo-revision-2"}, details={"attempt": 1, "required_checks": ["source"], "checks": {"source": "success"}}),
            make("A-merge", "merged", "10:00:00", related={"pr": "demo-pr-1", "revision": "demo-revision-2"}),
            make("A-publish", "candidate_available", "10:05:00", related={"release": "demo-release"}),
            make("A-download", "download_verified", "10:07:00", related={"release": "demo-release"}, details={"verified": True}),
            make("A-validation", "validation_requested", "10:10:00"),
            make("A-effort", "effort", "10:25:00", actor="human", details={"status": "known", "value": 12, "unit": "minutes", "category": "validation"}),
            make("A-accept", "accepted", "10:30:00", actor="human", details={"criteria_verified": True, "scope_fingerprint": a["details"]["scope_fingerprint"], "acceptance_mode": "human"}),
            make("A-interventions", "intervention_record", "10:30:00", actor="human", details={"complete": True})]


def extended():
    values = arithmetic()
    c = ready("C", "09:10:00")
    c["details"]["required_prs"] = ["demo-pr-2", "demo-pr-3"]
    values.append(c)
    def add(eid, typ, t, **kw):
        values.append(event(eid, "C", "C-cycle", typ, DAY + t + "Z", **kw))
    add("C-claim", "claimed", "09:11:00", attempt_id="C-1")
    add("C-failed-start", "start_failed", "09:12:00", attempt_id="C-1")
    add("C-start", "execution_started", "09:15:00", attempt_id="C-2")
    add("C-pr-2", "pr_opened", "09:20:00", related={"pr": "demo-pr-2", "revision": "c1"})
    add("C-block", "blocked", "09:25:00", details={"cause": "fixture dependency"})
    add("C-resume", "resumed", "09:40:00")
    add("C-pr-3", "pr_opened", "09:50:00", related={"pr": "demo-pr-3", "revision": "c2"})
    add("C-merge-2", "merged", "10:00:00", related={"pr": "demo-pr-2"})
    add("C-merge-3", "merged", "10:15:00", related={"pr": "demo-pr-3"})
    add("C-reject", "rejected", "10:20:00", actor="human")
    add("C-request", "intervention_requested", "10:21:00", details={"request_id": "rescue-1", "category": "rescue"})
    add("C-reminder", "intervention_requested", "10:22:00", details={"request_id": "rescue-1", "category": "rescue"})
    add("C-rescue", "intervention", "10:25:00", actor="human", details={"intervention_id": "rescue-1", "planned": False})
    add("C-defect", "review_finding", "10:25:00", details={"defect_id": "defect-1", "confirmed": True, "category": "product", "phase": "acceptance"})
    add("C-unavailable-effort", "effort", "10:30:00", actor="human", details={"status": "unknown", "category": "rework"})
    add("C-rework", "retry", "10:30:00", attempt_id="C-3")
    add("C-accept", "accepted", "10:40:00", actor="human", details={"criteria_verified": True, "scope_fingerprint": c["details"]["scope_fingerprint"]})
    add("C-complete-record", "intervention_record", "10:40:00", actor="human", details={"complete": True})
    add("C-reopen", "reopened", "10:50:00", actor="human")
    add("C-rollback", "rollback", "10:55:00")
    withdrawn = ready("D", "09:20:00")
    values.extend([withdrawn, event("D-withdraw", "D", "D-cycle", "authorization_withdrawn", DAY + "09:25:00Z", actor="human")])
    bad = ready("UNVERIFIED", "09:25:00")
    bad["source"]["verified"] = False
    values.append(bad)
    values.append(event("gap-1", "ledger", None, "gap", DAY + "10:59:00Z", details={"kind": "fixture missed event discovered on reconciliation"}))
    return values


def main():
    p = argparse.ArgumentParser()
    p.add_argument("output")
    args = p.parse_args()
    out = Path(args.output)
    out.mkdir(parents=True, exist_ok=True, mode=0o700)
    for name, entries in (("arithmetic", arithmetic()), ("extended", extended())):
        with_path = out / (name + ".sqlite")
        if with_path.exists():
            raise ValueError("use a fresh demo directory")
        ledger = Ledger(with_path)
        ledger.append(entries)
        initial = scorecard(ledger.events(), START, END, "dry_run")
        assert ledger.append(entries) == 0
        assert scorecard(ledger.events(), START, END, "dry_run") == initial
        write_private(out / (name + "-scorecard.md"), markdown(initial, sanitized=True))
        write_private(out / (name + "-scorecard.json"), json.dumps(initial, indent=2) + "\n")
        write_private(out / (name + "-events.jsonl"), "".join(canonical(e) + "\n" for e in ledger.events()))
        ledger.backup(out / (name + "-backup.sqlite"))
        ledger.close()
    print("Created deterministic dry-run evidence; replay started zero assignments.")


if __name__ == "__main__":
    main()
