"""Isolated #94 accounting experiment. No product or service connections."""
from concurrent.futures import ThreadPoolExecutor
from contextlib import closing, contextmanager
from pathlib import Path
import sqlite3
import tempfile
import threading
import unittest


# Integer blocks, files and work slots. Capacities exclude the synthetic
# core reserve. Each role's costs include delayed effects of that write.
LIMITS = dict(pool=60, files=20, filesystem=50, quota=40, work=10)
COSTS = {
    "phone": (6, 2, 5, 4, 1),  # original, temporary file and snapshot growth
    "import": (6, 2, 5, 4, 1),
    "transcode": (6, 1, 5, 4, 1),
    "log": (3, 1, 2, 0, 1),
}


class UploadPressure(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.limits = LIMITS.copy()
        self.path = Path(temp.name) / "synthetic.sqlite"
        with self.transaction() as db:
            db.execute("""CREATE TABLE jobs (
                member INTEGER, item INTEGER, kind TEXT, state TEXT,
                PRIMARY KEY(member, item))""")

    @contextmanager
    def transaction(self):
        with closing(sqlite3.connect(self.path, timeout=10)) as db, db:
            db.execute("BEGIN IMMEDIATE")
            yield db

    def remaining(self, db):
        left = self.limits.copy()
        for kind, state in db.execute("SELECT kind,state FROM jobs WHERE state IN ('held','stored')"):
            for resource, units in zip(LIMITS, COSTS[kind], strict=True):
                # Keep all byte and inode charges until independent reconciliation.
                if resource != "work" or state == "held":
                    left[resource] -= units
        return left

    def request(self, member, item, kind, *, retry=False, verified=True):
        with self.transaction() as db:
            old = db.execute("SELECT kind,state FROM jobs WHERE member=? AND item=?",
                             (member, item)).fetchone()
            if old:
                if old[0] != kind:
                    return "conflict"
                if old[1] != "queued" or not retry:
                    return old[1]
            if not verified:
                return "unavailable"
            left = self.remaining(db)
            fits = all(cost <= available for cost, available in
                       zip(COSTS[kind], left.values(), strict=True))
            state = "held" if fits else "queued"
            db.execute("""INSERT INTO jobs VALUES (?,?,?,?)
                          ON CONFLICT(member,item) DO UPDATE SET state=excluded.state""",
                       (member, item, kind, state))
            return state

    def reconcile(self, member, item, outcome):
        # Unknown outcomes keep their full charge. No lease expires on time alone.
        if outcome not in ("stored", "failed"):
            return
        with self.transaction() as db:
            db.execute("UPDATE jobs SET state=? WHERE member=? AND item=? AND state='held'",
                       (outcome, member, item))

    def summary(self):
        with self.transaction() as db:
            return dict(db.execute("SELECT state,count(*) FROM jobs GROUP BY state")), self.remaining(db)

    def burst(self, members):
        start = threading.Barrier(members, timeout=10)

        def phone(member):
            start.wait()
            kind = "phone" if member % 2 else "import"
            for item in range(12 if member == 1 else 1):
                state = self.request(member, item, kind)
                self.assertEqual(state, self.request(member, item, kind))

        with ThreadPoolExecutor(max_workers=members) as pool:
            list(pool.map(phone, range(1, members+1)))

    def test_bursts_and_retries(self):
        for count in (8, 15, 20):
            with self.subTest(members=count):
                with self.transaction() as db:
                    db.execute("DELETE FROM jobs")
                self.assertEqual(self.request(0, 0, "transcode"), "held")
                self.assertEqual(self.request(0, 1, "log"), "held")
                self.burst(count)
                states, left = self.summary()
                self.assertEqual(states, {"held": 10, "queued": count+3})
                self.assertEqual(left, dict(pool=3, files=2, filesystem=3, quota=4, work=0))
                self.assertEqual(self.request(1, 0, "log"), "conflict")
                self.assertEqual(self.summary(), (states, left))

    def test_restart_unknown_outcome_and_verified_retry(self):
        # Every operation reopens the database. No process-local counter survives.
        for member in range(10):
            self.assertEqual(self.request(member, 0, "phone"), "held")
        self.assertEqual(self.request(10, 0, "phone"), "queued")
        self.reconcile(0, 0, "unknown")
        self.assertEqual(self.request(10, 0, "phone", retry=True), "queued")
        self.reconcile(0, 0, "stored")
        self.reconcile(0, 0, "failed")  # stale callback must not release stored bytes
        self.assertEqual(self.request(10, 0, "phone", retry=True), "queued")
        self.reconcile(1, 0, "failed")
        self.assertEqual(self.request(10, 0, "phone", retry=True, verified=False), "unavailable")
        self.assertEqual(self.request(10, 0, "phone"), "queued")
        with ThreadPoolExecutor(max_workers=8) as workers:
            results = list(workers.map(lambda _: self.request(10, 0, "phone", retry=True), range(8)))
        self.assertEqual(results, ["held"]*8)
        states, left = self.summary()
        self.assertEqual(states, {"stored": 1, "failed": 1, "held": 9})
        self.assertEqual(left, dict(pool=0, files=0, filesystem=0, quota=0, work=1))

    def test_free_space_check_alone_and_untracked_writer(self):
        # A reproducible counterexample. Everyone observes the same snapshot.
        reads = threading.Barrier(20, timeout=10)

        def unchecked(_):
            _, left = self.summary()
            reads.wait()
            return COSTS["phone"][0] if left["pool"] >= COSTS["phone"][0] else 0

        with ThreadPoolExecutor(max_workers=20) as workers:
            demand = sum(workers.map(unchecked, range(20)))
        self.assertEqual(demand, 2*LIMITS["pool"])
        for member in range(10):
            self.request(member, 0, "phone")
        _, left = self.summary()
        self.assertLess(left["pool"] - COSTS["log"][0], 0,
                        "an untracked writer must invalidate the model's safety claim")

    def test_each_constraint_can_stop_admission(self):
        for index, resource in enumerate(LIMITS):
            with self.subTest(resource=resource):
                self.limits = LIMITS.copy()
                self.limits[resource] = COSTS["phone"][index] - 1
                self.assertEqual(self.request(index, 0, "phone"), "queued")
                self.assertEqual(self.summary()[1], self.limits)

    def test_rollback_before_commit(self):
        with self.assertRaises(InterruptedError):
            with self.transaction() as db:
                db.execute("INSERT INTO jobs VALUES (1,0,'phone','held')")
                raise InterruptedError
        self.assertEqual(self.summary(), ({}, LIMITS))
        self.assertEqual(self.request(1, 0, "phone"), "held")

    def test_capacity_alone_does_not_guarantee_fairness(self):
        # An allowed schedule in which the first uploader runs uninterrupted.
        for item in range(10):
            self.assertEqual(self.request(1, item, "phone"), "held")
        for member in range(2, 21):
            self.assertEqual(self.request(member, 0, "phone"), "queued")
        self.assertEqual(self.summary()[0], {"held": 10, "queued": 19})
