"""Single-worker, synthetic lab teardown rehearsal. No infrastructure adapter."""
from contextlib import closing
from hashlib import sha256
import json
import re
import sqlite3
from uuid import uuid4

# Creation order for the replacement rehearsal. Each slot has a unique
# allocation ID which must also be recorded by the simulated provider.
SLOTS = ("network", "trust-root", "credential", "dns", "guest", "snapshot")


def digest(inventory):
    return sha256(json.dumps(inventory, sort_keys=True).encode()).hexdigest()


def plan(path, candidate, target, baseline):
    """Commit intent outside the worker before creating any fixture resource."""
    if not re.fullmatch("[0-9a-f]{40}", candidate) or target not in ("fixture-a", "fixture-b"):
        raise ValueError("expected a full revision and a synthetic target")
    if not baseline.get("support") or set(SLOTS).intersection(baseline):
        raise ValueError("missing support service or occupied fixture slot")
    allocations = {slot: uuid4().hex for slot in SLOTS}
    # One private file per operation. Never replace an earlier receipt.
    path.touch(mode=0o600, exist_ok=False)
    with closing(sqlite3.connect(path)) as db, db:
        db.execute("BEGIN")
        db.execute("CREATE TABLE scenario(revision TEXT, target TEXT, baseline TEXT)")
        db.execute("INSERT INTO scenario VALUES (?,?,?)", (candidate, target, digest(baseline)))
        db.execute("CREATE TABLE intent(slot TEXT PRIMARY KEY, allocation TEXT UNIQUE)")
        db.executemany("INSERT INTO intent VALUES (?,?)", allocations.items())
        db.execute("CREATE TABLE events(slot TEXT, outcome TEXT)")
    return allocations


def reconcile(path, candidate, target, fixture):
    """Compare fresh inventory and delete only by exact allocation identity.

    The fixture supplies an authoritative inventory and a conditional release.
    Quiesce creation before recovery. An interrupted release can be retried.
    """
    with closing(sqlite3.connect(path.resolve().as_uri() + "?mode=rw", uri=True)) as db:
        scenarios = db.execute("SELECT * FROM scenario").fetchall()
        allocations = dict(db.execute("SELECT * FROM intent"))
        if (len(scenarios) != 1 or scenarios[0][:2] != (candidate, target)
                or fixture.target != target or set(allocations) != set(SLOTS)):
            raise ValueError("fixture scope mismatch")

        def record(slot, outcome):
            with db:
                db.execute("INSERT INTO events VALUES (?,?)", (slot, outcome))

        for slot in reversed(SLOTS):
            observed = fixture.inventory()
            if slot not in observed:
                record(slot, "absent")
                continue
            if observed[slot] != allocations[slot]:
                record(slot, "stale")
                return False
            record(slot, "releasing")
            try:
                fixture.release(slot, allocations[slot])
            except PermissionError:
                record(slot, "denied")
                return False
            if slot in fixture.inventory():
                record(slot, "unresolved")
                return False
            record(slot, "removed")

        # Check the entire pre-run inventory and an independent service
        # probe, even when resuming after the last release committed.
        ok = digest(fixture.inventory()) == scenarios[0][2] and fixture.support_healthy()
        record("scenario", "verified" if ok else "changed")
        return ok
