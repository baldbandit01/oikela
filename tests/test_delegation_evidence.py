"""Shadow decisions only. No credential, live claim, status change or executor."""
import sqlite3
import tempfile
import unittest
from concurrent.futures import ThreadPoolExecutor
from contextlib import closing
from threading import Barrier
from dataclasses import dataclass, replace

from engineering.dispatch_model import overlaps, standing_screen
from engineering.evidence import fingerprint


@dataclass(frozen=True)
class Work:
    issue: int
    risk: str
    path: str
    outcome: str
    base: str = "fixture-main"
    repository: str = "fixture/oikela"
    effect: str = "document"
    criteria: str = "fixture-criteria-v1"
    decision: str = "fixture-decision-v1"


EDITORIAL = Work(57, "A", "design-handoff/stitch/SCREENS.md", "Date historical claim")
FRESHNESS = Work(90, "B", "internal/resident", "Compare two recovery points", effect="fixture")
RESUME = Work(91, "B", "internal/resident", "Preserve owner stop", effect="fixture")


@dataclass(frozen=True)
class Grant:
    # Synthetic owner-approved envelope, deliberately narrower than a real mandate.
    records: tuple = tuple(fingerprint(vars(w)) for w in (EDITORIAL, FRESHNESS, RESUME))
    issuer: str = "owner"
    planner: str = "planner"
    executor: str = "engineer"
    authenticated: bool = True
    revoked: bool = False
    start: int = 10
    expiry: int = 20


def assess(work, grant, *, now, available, dependencies, claims, busy):
    if not isinstance(grant, Grant) or grant.authenticated is not True:
        return "unauthorized"
    if (grant.issuer, grant.planner, grant.executor) != ("owner", "planner", "engineer"):
        return "unauthorized"
    if grant.revoked is not False or not grant.start <= now < grant.expiry:
        return "stop and reconcile"
    if work.risk not in ("A", "B") or work.effect not in ("document", "fixture"):
        return "reserved"
    # Separate fixture policy from the submitted record and its declared risk.
    # A matching grant alone cannot turn activation into an editorial task.
    policy = {w.issue: w for w in (EDITORIAL, FRESHNESS, RESUME)}
    if fingerprint(vars(work)) not in grant.records:
        return "scope mismatch"
    if work.issue not in policy:
        return "reserved"
    if work != policy[work.issue]:
        return "scope mismatch"
    if work.issue in claims:
        return "duplicate"
    if dependencies is not True or available is not True or claims or overlaps([work.path], busy):
        return "hold"
    return "candidate only"


class ShadowDecisionTests(unittest.TestCase):
    def check(self, expected, work=EDITORIAL, grant=Grant(), **facts):
        defaults = dict(now=10, available=True, dependencies=True, claims=(), busy=())
        self.assertEqual(assess(work, grant, **(defaults | facts)), expected)

    def test_candidate_screening_without_claims(self):
        for item in (EDITORIAL, FRESHNESS, RESUME):
            self.check("candidate only", item, busy=("docs/status.md",))
        self.check("hold", busy=("design-handoff",))
        self.check("hold", RESUME, busy=("internal/resident/home_schedule.go",))
        self.check("hold", FRESHNESS, claims=(57,))
        self.check("duplicate", claims=(57,))
        self.check("hold", dependencies=False)
        self.check("hold", available=None)

    def test_refuse_status_self_grant_and_unknown_identity(self):
        for invalid in (None, "Ready", Grant(issuer="engineer"),
                        Grant(planner="engineer"), Grant(authenticated=False)):
            self.check("unauthorized", grant=invalid)

    def test_invalid_time_scope_and_revoked_claim(self):
        for when in (9, 20):
            self.check("stop and reconcile", now=when)
        self.check("stop and reconcile", grant=Grant(revoked=True), claims=(57,))
        for delta in (dict(path="docs/status.md"), dict(repository="other"),
                      dict(base="later"), dict(issue=58), dict(outcome="Change scope")):
            self.check("scope mismatch", replace(EDITORIAL, **delta))

    def test_reserved_even_if_listed(self):
        for work in (Work(67, "D", "engineering", "Activate", effect="dispatch"),
                     replace(RESUME, risk="C"), replace(FRESHNESS, risk="unknown"),
                     replace(RESUME, effect="live")):
            grant = Grant(records=(fingerprint(vars(work)),))
            self.check("reserved", work, grant)

    def test_policy_independent_of_grant(self):
        for work, expected in (
            (Work(67, "A", "engineering", "Activate"), "reserved"),
            (replace(EDITORIAL, outcome="Activate"), "scope mismatch"),
            (replace(FRESHNESS, risk="A"), "scope mismatch"),
        ):
            self.check(expected, work, Grant(records=(fingerprint(vars(work)),)))

    def test_ambiguous_locks_hold_even_with_free_slot(self):
        for busy in (None, ("./internal/resident/home_schedule.go",),
                     ("internal//resident",), ("a/../internal/resident",),
                     (r"internal\resident",), ("",), (None,)):
            self.check("hold", FRESHNESS, busy=busy)
        self.check("candidate only", FRESHNESS, busy=("docs/status.md",))

    def test_lake_draft_conflicts(self):
        # Relevant subset of PR #89 at 8043b80. Recompute before real selection.
        busy = ("docs/status.md", "internal/resident/home_schedule.go",
                "internal/resident/home_backup.go")
        self.check("candidate only", busy=busy)
        for item in (FRESHNESS, RESUME):
            self.check("hold", item, busy=busy)


class StandingSelectionTests(unittest.TestCase):
    """A/B selection in an authorized turn needs no per-ticket owner record."""

    def setUp(self):
        self.mandate = dict(owner_verified=True, owner="owner", planner="planner",
                            executor="engineer", repository="fixture/oikela",
                            classes=("A", "B"), effects=("document", "fixture"),
                            revoked=False, start=10, expiry=20)
        self.work = dict(issue=162, repository="fixture/oikela", risk="B",
                         effect="fixture", paths=["internal/resident"],
                         criteria="fixture-criteria", base="fixture-main")

    def screen(self, work=None, mandate=None, current=None, **facts):
        work = self.work if work is None else work
        mandate = self.mandate if mandate is None else mandate
        current = work if current is None else current
        return standing_screen(work, mandate, current, **(
            dict(now=12, dependencies=True, claims=(), busy=()) | facts))

    def test_select_two_distinct_ab_issues_without_per_ticket_owner_record(self):
        self.assertEqual(self.screen(), "candidate only")
        another = self.work | dict(issue=57, risk="A", effect="document",
                                   paths=["docs/household.md"])
        self.assertEqual(self.screen(another), "candidate only")
        self.assertEqual(self.screen(another, busy=("internal/resident",)), "candidate only")

    def test_changed_scope_reserved_work_and_missing_owner_proof(self):
        self.assertEqual(self.screen(), "candidate only")
        self.assertEqual(self.screen(current=self.work | dict(criteria="changed")), "scope mismatch")
        self.assertEqual(self.screen(self.work | dict(repository="other")), "scope mismatch")
        for missing in ({}, {"repository": None}, {"repository": ""}, {"repository": " "}):
            mandate = (self.mandate | missing) if missing else {k: v for k, v in self.mandate.items() if k != "repository"}
            work = (self.work | missing) if missing else {k: v for k, v in self.work.items() if k != "repository"}
            self.assertEqual(self.screen(work, mandate, current=work), "scope mismatch")
        self.assertEqual(self.screen(current=self.work | dict(repository="")), "scope mismatch")
        self.assertEqual(self.screen(self.work | dict(risk="mixed")), "reserved")
        self.assertEqual(self.screen(self.work | dict(effect="dispatch")), "reserved")
        self.assertEqual(self.screen(mandate=self.mandate | dict(owner_verified=False)), "unauthorized")
        self.assertEqual(self.screen(mandate=self.mandate | dict(planner="engineer")), "unauthorized")

    def test_interruption_withdrawal_and_duplicate_prevention(self):
        self.assertEqual(self.screen(claims=(162,)), "duplicate")
        self.assertEqual(self.screen(claims=(57,)), "hold")
        self.assertEqual(self.screen(claims=None), "hold")
        self.assertEqual(self.screen(busy=None), "hold")
        self.assertEqual(self.screen(busy=("internal/resident/home.go",)), "hold")
        self.assertEqual(self.screen(dependencies=None), "hold")
        self.assertEqual(self.screen(mandate=self.mandate | dict(revoked=True)), "stop and reconcile")
        self.assertEqual(self.screen(now=20), "stop and reconcile")
        self.assertEqual(self.screen(self.work | dict(paths=[])), "hold")


class SingleSlotTests(unittest.TestCase):
    """One synthetic mandate and one unit of budget. No external effects.

    The database represents trusted fixture inputs and a single-use claim.
    A committed effect is just a counter. No transport or live cancellation.
    """

    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.path = temp.name + "/shadow.db"
        with closing(sqlite3.connect(self.path)) as db, db:
            db.execute("""CREATE TABLE state (
                current_version INTEGER, revoked INTEGER, budget INTEGER,
                claim TEXT, phase TEXT, effects INTEGER)""")
            db.execute("INSERT INTO state VALUES (1, 0, 1, NULL, 'free', 0)")

    def change(self, sql):
        with closing(sqlite3.connect(self.path)) as db, db:
            db.execute(sql)

    def state(self):
        with closing(sqlite3.connect(self.path)) as db:
            return db.execute("SELECT phase, effects, budget FROM state").fetchone()

    def step(self, action, work=EDITORIAL, *, version=1, now=12, review=True,
             dependencies=True, busy=()):
        with closing(sqlite3.connect(self.path)) as db, db:
            db.execute("BEGIN IMMEDIATE")
            current, revoked, budget, key, phase, _ = db.execute(
                "SELECT * FROM state").fetchone()
            token = fingerprint([version, vars(work)])
            if phase == "done" and token == key:
                return "already recorded"
            if action == "claim" and phase != "free":
                return "duplicate" if key == token else "busy"
            if action == "record" and phase != "claimed":
                return "blocked"
            verdict = assess(work, Grant(revoked=(revoked != 0)), now=now,
                             available=review, dependencies=dependencies,
                             claims=(), busy=busy)
            if (version != current or budget < 1 or verdict != "candidate only"
                    or (action == "record" and key != token)):
                if phase == "claimed":
                    db.execute("UPDATE state SET phase='reconcile'")
                return "blocked"
            if action == "claim":
                db.execute("UPDATE state SET claim=?, phase='claimed'", (token,))
                return "claimed"
            self.assertEqual(action, "record")
            db.execute("UPDATE state SET phase='done', effects=effects+1, budget=budget-1")
            return "recorded"

    def test_race_and_lost_acknowledgment(self):
        barrier = Barrier(2)

        def claim():
            barrier.wait(timeout=5)
            return self.step("claim")

        with ThreadPoolExecutor(max_workers=2) as pool:
            results = [pool.submit(claim) for _ in range(2)]
            self.assertCountEqual([r.result() for r in results], ["claimed", "duplicate"])
        self.assertEqual(self.step("claim", FRESHNESS), "busy")
        self.step("record")  # discard acknowledgment, reopen and retry
        self.assertEqual(self.step("record"), "already recorded")
        self.assertEqual(self.step("claim"), "already recorded")
        self.assertEqual(self.state(), ("done", 1, 0))

    def assert_stopped(self, update=None, **changes):
        self.assertEqual(self.step("claim"), "claimed")
        if update:
            self.change(update)
        self.assertEqual(self.step("record", **changes), "blocked")
        self.assertEqual(self.step("record"), "blocked")
        self.assertEqual(self.step("claim", FRESHNESS), "busy")
        self.assertEqual(self.state()[:2], ("reconcile", 0))

    def test_unknown_revocation_after_claim(self):
        self.assert_stopped("UPDATE state SET revoked=NULL")

    def test_revoked_after_claim(self):
        self.assert_stopped("UPDATE state SET revoked=1")

    def test_expired_after_claim(self):
        self.assert_stopped(now=20)

    def test_old_mandate_replay(self):
        self.assert_stopped("UPDATE state SET current_version=2")

    def test_changed_criteria(self):
        self.assert_stopped(work=replace(EDITORIAL, criteria="changed"))

    def test_changed_decision(self):
        self.assert_stopped(work=replace(EDITORIAL, decision="changed"))

    def test_budget_exhausted(self):
        self.assert_stopped("UPDATE state SET budget=0")

    def test_review_capacity_missing(self):
        self.assert_stopped(review=None)

    def test_dependency_withdrawn(self):
        self.assert_stopped(dependencies=False)

    def test_new_overlap(self):
        self.assert_stopped(busy=("design-handoff",))
