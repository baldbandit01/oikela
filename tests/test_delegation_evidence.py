"""Shadow decisions only. No credential, live claim, status change or executor."""
import unittest
from dataclasses import dataclass, replace

from engineering.dispatch_model import overlaps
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
    if fingerprint(vars(work)) not in grant.records:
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

    def test_select_with_one_free_slot(self):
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

    def test_revalidate_even_after_claim(self):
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
