"""Isolated dispatch protocol model. It cannot start a process or contact a service.

All principals/authorization assertions here are fixtures. A live adapter must
authenticate a human owner separately from the engineering principal. Passing
these tests does not qualify that unavailable adapter or activate any backlog.
"""
import json
import posixpath
import sqlite3
from .evidence import authorization, canonical, fingerprint


class Ineligible(ValueError):
    pass


def paths(scope):
    values = scope.get("paths") or ["*"]
    if not isinstance(values, list) or not values:
        raise Ineligible("component locks required")
    for value in values:
        if value == "*":
            continue
        if (not isinstance(value, str) or value.startswith("/")
                or posixpath.normpath(value) != value
                or any(p in {"", ".", ".."} for p in value.split("/"))
                or any(c in value for c in "*?[]\\:\x00")):
            raise Ineligible("locks must be explicit relative paths or global")
    return values


def overlaps(left, right):
    # Missing change inventory is different from a verified empty inventory.
    for group in (left, right):
        if not isinstance(group, (list, tuple)):
            return True
        if group:
            try:
                paths({"paths": list(group)})
            except Ineligible:
                return True
    return any(a == "*" or b == "*" or a == b or a.startswith(b + "/") or b.startswith(a + "/") for a in left for b in right)


def standing_screen(work, mandate, current, *, now, dependencies, claims, busy):
    """Screen a synthetic in-turn A/B choice; never authorize or launch it.

    ``current`` is an independently supplied issue snapshot. A standing mandate
    covers a class and repository, not a preapproved list of issue fingerprints.
    All authentication assertions here are fixture inputs, not live proof.
    """
    if not isinstance(mandate, dict) or mandate.get("owner_verified") is not True:
        return "unauthorized"
    if (mandate.get("owner"), mandate.get("planner"), mandate.get("executor")) != (
            "owner", "planner", "engineer"):
        return "unauthorized"
    start, expiry = mandate.get("start"), mandate.get("expiry")
    if (mandate.get("revoked") is not False or type(now) is not int
            or type(start) is not int or type(expiry) is not int
            or not start <= now < expiry):
        return "stop and reconcile"
    if not isinstance(work, dict) or not isinstance(current, dict):
        return "scope mismatch"
    repository = mandate.get("repository")
    if (not isinstance(repository, str) or not repository.strip()
            or work.get("repository") != repository
            or current.get("repository") != repository
            or fingerprint(work) != fingerprint(current)):
        return "scope mismatch"
    if work.get("risk") not in {"A", "B"} or work.get("effect") not in {"document", "fixture"}:
        return "reserved"
    classes, effects = mandate.get("classes"), mandate.get("effects")
    if (not isinstance(classes, (list, tuple, set))
            or not isinstance(effects, (list, tuple, set))
            or work.get("risk") not in classes or work.get("effect") not in effects):
        return "reserved"
    if not work.get("issue") or not work.get("criteria") or not work.get("base"):
        return "scope mismatch"
    if not work.get("paths"):
        return "hold"
    try:
        locks = paths({"paths": work.get("paths")})
    except Ineligible:
        return "hold"
    if not isinstance(claims, (list, tuple, set)):
        return "hold"
    if work["issue"] in claims:
        return "duplicate"
    if dependencies is not True or claims or overlaps(locks, busy):
        return "hold"
    return "candidate only"


class FixtureCoordinator:
    def __init__(self, path, limit=2):
        if type(limit) is not int or not 1 <= limit <= 2:
            raise ValueError("initial repository limit is one or two")
        self.db = sqlite3.connect(path, timeout=30, isolation_level=None)
        self.db.executescript("""
          PRAGMA synchronous=FULL;
          CREATE TABLE IF NOT EXISTS claims (
            key TEXT PRIMARY KEY, repository TEXT, issue TEXT, cycle TEXT,
            scope TEXT, phase TEXT, execution_id TEXT, revoked INTEGER DEFAULT 0);
        """)
        self.limit = limit
        self.paused = True

    def claim(self, repository, approval, current_scope, status, *, dependencies=None, measurement_ready=False, decisions_complete=False):
        if self.paused:
            raise Ineligible("paused")
        if not measurement_ready:
            raise Ineligible("durable measurement not ready")
        if not authorization(approval):
            raise Ineligible("unverified human-owner Ready authorization")
        scope = approval["details"]["scope"]
        if scope.get("repository") != repository:
            raise Ineligible("authorization is bound to another repository")
        if scope.get("risk") == "unknown" or scope.get("work_type") == "unknown":
            raise Ineligible("refine work and decision classification before claiming")
        if fingerprint(current_scope) != approval["details"]["scope_fingerprint"]:
            raise Ineligible("scope changed; renewed owner authorization required")
        if scope["risk"] in {"C", "D", "mixed"} and not decisions_complete:
            raise Ineligible("Class C/D authority incomplete")
        for dep in scope.get("dependencies", []):
            if (dependencies or {}).get(dep) != "accepted":
                raise Ineligible("dependency not accepted")
        locks = paths(scope)
        key = canonical([repository, approval["issue_id"], approval["cycle_id"]])
        self.db.execute("BEGIN IMMEDIATE")
        try:
            existing = self.db.execute("SELECT phase,execution_id,revoked FROM claims WHERE key=?", (key,)).fetchone()
            if existing:
                if existing[2] != 0:
                    raise Ineligible("authorization withdrawn")
                if existing[0] == "released":
                    raise Ineligible("finished cycle cannot be relaunched")
                self.db.execute("COMMIT")
                return {"key": key, "created": False, "phase": existing[0], "execution_id": existing[1]}
            if status != "Ready":
                raise Ineligible("qualifying status absent")
            active = self.db.execute("SELECT issue,scope FROM claims WHERE repository=? AND phase != 'released'", (repository,)).fetchall()
            if any(issue == approval["issue_id"] for issue, _ in active):
                raise Ineligible("another cycle for this issue is unresolved")
            if len(active) >= self.limit:
                raise Ineligible("repository concurrency limit")
            if any(overlaps(locks, paths(json.loads(s))) for _, s in active):
                raise Ineligible("component overlap")
            # Claim precedes any possible launch in a future adapter. Unknown
            # outcomes retain this slot; elapsed time never frees it.
            self.db.execute("INSERT INTO claims(key,repository,issue,cycle,scope,phase) VALUES(?,?,?,?,?,'claimed')", (key, repository, approval["issue_id"], approval["cycle_id"], canonical(scope)))
            self.db.execute("COMMIT")
            return {"key": key, "created": True, "phase": "claimed", "execution_id": None}
        except BaseException:
            if self.db.in_transaction:
                self.db.execute("ROLLBACK")
            raise

    def reconcile(self, key, result, execution_id=None):
        if result not in {"unknown", "running", "absent", "stopped", "accepted"}:
            raise ValueError("explicit executor readback required")
        self.db.execute("BEGIN IMMEDIATE")
        try:
            row = self.db.execute("SELECT phase,execution_id,revoked FROM claims WHERE key=?", (key,)).fetchone()
            if not row:
                raise Ineligible("claim missing")
            if row[0] == "released":
                self.db.execute("COMMIT")
                return "released"
            bound = row[1]
            if execution_id is not None and (
                not isinstance(execution_id, str) or not execution_id.strip()
                or (bound is not None and execution_id != bound)
            ):
                raise Ineligible("executor identity mismatch")
            # Only a running observation establishes a binding. An unknown
            # observation cannot substitute an identity or free a slot.
            if result == "running":
                if execution_id is None:
                    raise Ineligible("executor identity missing")
                bound = execution_id
            if result in {"stopped", "accepted"}:
                if bound is None or execution_id != bound:
                    raise Ineligible("terminal observation requires bound executor")
                if result == "accepted" and row[2] != 0:
                    raise Ineligible("withdrawn or unknown authority")
                phase = "released"
            elif result == "absent":
                # Exact-key proof of a failed launch only, never proof of stop.
                if bound is not None or execution_id is not None:
                    raise Ineligible("require confirmed stop for known executor")
                phase = "released"
            elif row[2] != 0:
                phase = "cancel-required"
            else:
                phase = "in-progress" if result == "running" else "launch-unknown"
            self.db.execute("UPDATE claims SET phase=?, execution_id=? WHERE key=?", (phase, bound, key))
            self.db.execute("COMMIT")
            return phase
        except BaseException:
            if self.db.in_transaction:
                self.db.execute("ROLLBACK")
            raise

    def withdraw(self, key):
        self.db.execute("UPDATE claims SET revoked=1,phase=CASE WHEN phase='released' THEN phase ELSE 'cancel-required' END WHERE key=?", (key,))

    def close(self):
        self.db.close()
