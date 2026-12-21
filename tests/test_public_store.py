import base64
import copy
import hashlib
import io
import json
from pathlib import Path
import sys
import tempfile
import unittest
from contextlib import redirect_stdout
from unittest.mock import patch

from engineering.evidence import canonical, event
from engineering.public_evidence import REPOSITORY, REPOSITORY_ID, project
from engineering.public_store import (HISTORICAL, LIMIT, MARKER, MARKER_FILE, PUBLIC_FILE,
                                      PublicAPI, append, main, read, replay, snapshot)
from engineering.retained_store import APIError

NOW = "2026-12-20T10:00:00Z"
REVISION = "a" * 40


def source(pr=170):
    row = event(REPOSITORY + f"#{pr}:merged", REPOSITORY + "#69", None,
                "merged", NOW, mode="historical",
                related={"pr": REPOSITORY + f"#{pr}", "revision": REVISION,
                         "raw": "private-secret-marker"},
                details={"raw": "private-secret-marker"})
    row["source"] = {"kind": "github_rest", "id": row["event_id"], "verified": True}
    return row


def gap_source(pr=None):
    if pr is None:
        identifier = REPOSITORY + ":project-gap"
        issue = "inventory:" + REPOSITORY
        related = {}
    else:
        identifier = REPOSITORY + f"#{pr}:check-gap:" + REVISION
        issue = REPOSITORY + "#69"
        related = {"pr": REPOSITORY + f"#{pr}", "revision": REVISION}
    row = event(identifier, issue, None, "gap", None, mode="historical",
                details={"kind": "synthetic gap"}, related=related)
    row["observed_at"] = NOW
    row["source"] = {"kind": "github_rest", "id": identifier, "verified": True}
    return row


def replace_blob(api, item, raw):
    sha = hashlib.sha1(b"blob " + str(len(raw)).encode() + b"\0" + raw).hexdigest()
    api.blobs[sha] = {"size": len(raw), "encoding": "base64", "content": base64.b64encode(raw).decode()}
    item["sha"] = sha


class MemoryPublic(PublicAPI):
    def __init__(self):
        self.repository = REPOSITORY
        self.meta = dict(id=REPOSITORY_ID, full_name=REPOSITORY,
                         private=False, fork=False, visibility="public")
        self.head = "h0"
        self.trees = {"t0": {"tree": [dict(path=path, type="blob", mode="100644", sha=sha)
                                      for path, sha in HISTORICAL.items()]}}
        self.commits = {"h0": {"tree": {"sha": "t0"}}}
        self.blobs = {}
        self.counter = 0
        self.writes = 0
        self.fail_after_update = False
        self.reject_updates = 0
        self.race = None

    def get(self, path):
        if path == "": return self.meta
        if path == "issues/69": return {"number": 69}
        if path in {"issues/170", "issues/171"}:
            return {"number": int(path.rsplit("/", 1)[1]), "pull_request": {}}
        if path == "commits/" + REVISION: return {"sha": REVISION}
        raise ValueError("unverified public reference")

    def identity(self):
        return {"name": "fixture", "email": "synthetic@users.noreply.github.com"}

    def request(self, method, path, body=None):
        if method == "GET":
            if path.startswith("git/ref/"):
                return {"ref": "refs/heads/ops/engineering-evidence", "object": {"sha": self.head, "type": "commit"}}
            if path.startswith("git/commits/"): return self.commits[path.rsplit("/", 1)[1]]
            if path.startswith("git/trees/"): return self.trees[path.rsplit("/", 1)[1]]
            if path.startswith("git/blobs/"): return self.blobs[path.rsplit("/", 1)[1]]
            raise AssertionError(path)
        self.writes += 1
        self.counter += 1
        name = "object" + str(self.counter)
        if path == "git/trees":
            base = copy.deepcopy(self.trees[body["base_tree"]]["tree"])
            files = {entry["path"]: entry for entry in base}
            for entry in body["tree"]:
                data = entry["content"].encode()
                sha = hashlib.sha1(b"blob " + str(len(data)).encode() + b"\0" + data).hexdigest()
                self.blobs[sha] = {"size": len(data), "encoding": "base64", "content": base64.b64encode(data).decode()}
                files[entry["path"]] = {"path": entry["path"], "type": "blob", "mode": "100644", "sha": sha}
            self.trees[name] = {"tree": list(files.values())}
            return {"sha": name}
        if path == "git/commits":
            self.commits[name] = {"tree": {"sha": body["tree"]}, "parents": body["parents"]}
            return {"sha": name}
        if method == "PATCH" and path == "git/refs/heads/ops/engineering-evidence":
            if self.reject_updates:
                self.reject_updates -= 1
                raise APIError()
            if self.race is not None:
                competitor = self.race
                self.race = None
                append(self, [competitor])
            if body["force"] is not False or self.commits[body["sha"]]["parents"] != [self.head]:
                raise APIError()
            self.head = body["sha"]
            if self.fail_after_update:
                self.fail_after_update = False
                raise APIError()
            return {"object": {"sha": self.head}}
        raise AssertionError((method, path))


class PublicStoreTests(unittest.TestCase):
    def test_read_only_snapshot_replays_from_independent_bytes(self):
        api = MemoryPublic()
        head = append(api, [source()])
        writes = api.writes
        saved_head, saved = snapshot(api)
        self.assertEqual(saved_head, head)
        self.assertNotIn(b"private-secret-marker", saved)
        self.assertEqual((api.head, api.writes), (head, writes))

        # Reconstruct the public Git objects from serialized bytes, not a live
        # reference to the writer's in-memory dictionaries.
        isolated = MemoryPublic()
        for key in ("meta", "head", "trees", "commits", "blobs"):
            setattr(isolated, key, json.loads(json.dumps(getattr(api, key))))
        self.assertEqual(replay(isolated, bytes(saved)),
                         (head, 1, hashlib.sha256(saved).hexdigest()))
        self.assertEqual((isolated.head, isolated.writes), (head, 0))

        framing = (saved + b"\n", saved.replace(b"\n", b"\r\n"), saved[:-1])
        for changed in (*framing, saved.replace(b'"count":1', b'"count":2'),
                        saved.replace(b'"count":1', b'"private_marker":"secret","count":1')):
            with self.assertRaises(ValueError):
                replay(isolated, changed)
            self.assertEqual((isolated.head, isolated.writes), (head, 0))

        tree = isolated.trees[isolated.commits[head]["tree"]["sha"]]["tree"]
        payload = next(item for item in tree if item["path"] == PUBLIC_FILE)
        original_blob = payload["sha"]
        for changed in framing:
            replace_blob(isolated, payload, changed)
            with self.assertRaisesRegex(ValueError, "line framing"):
                replay(isolated, saved)
            self.assertEqual((isolated.head, isolated.writes), (head, 0))
        payload["sha"] = original_blob
        self.assertEqual(replay(isolated, saved)[0], head)

        append(api, [source(171)])
        advanced_head, advanced_writes = api.head, api.writes
        with self.assertRaisesRegex(ValueError, "differs from current data ref"):
            replay(api, saved)
        self.assertEqual((api.head, api.writes), (advanced_head, advanced_writes))

        isolated.meta["private"] = True
        with self.assertRaises(ValueError):
            replay(isolated, saved)
        self.assertEqual((isolated.head, isolated.writes), (head, 0))

    def test_snapshot_refuses_overwrite_and_replay_rejects_oversized_copy(self):
        api = MemoryPublic()
        head = append(api, [source()])
        writes = api.writes
        with tempfile.TemporaryDirectory() as tmp:
            output = Path(tmp) / "public-v1.jsonl"
            output.write_bytes(b"existing")
            with (patch("engineering.public_store.PublicAPI", return_value=api),
                  patch.object(sys, "argv", ["public_store", "--repository", REPOSITORY,
                                            "snapshot", "--output", str(output)]),
                  redirect_stdout(io.StringIO())):
                with self.assertRaises(FileExistsError):
                    main()
            self.assertEqual(output.read_bytes(), b"existing")
            oversized = Path(tmp) / "oversized.jsonl"
            with oversized.open("wb") as file:
                file.truncate(LIMIT + 1)
            with (patch("engineering.public_store.PublicAPI", return_value=api),
                  patch.object(sys, "argv", ["public_store", "--repository", REPOSITORY,
                                            "replay", "--input", str(oversized)]),
                  redirect_stdout(io.StringIO())):
                with self.assertRaisesRegex(ValueError, "reviewed size"):
                    main()
        self.assertEqual((api.head, api.writes), (head, writes))

    def test_append_readback_idempotence_and_independent_restore(self):
        api = MemoryPublic()
        self.assertEqual(read(api)[2], [])
        head = append(api, [source()])
        self.assertEqual(read(api)[0], head)
        self.assertEqual(read(api)[2], project([source()], api))
        self.assertEqual(append(api, [source()]), head)
        tree = api.trees[api.commits[head]["tree"]["sha"]]["tree"]
        self.assertEqual({item["path"]: item["sha"] for item in tree if item["path"] in HISTORICAL}, HISTORICAL)
        payload_sha = next(item["sha"] for item in tree if item["path"] == PUBLIC_FILE)
        payload = base64.b64decode(api.blobs[payload_sha]["content"])
        self.assertNotIn(b"private-secret-marker", payload)
        restored = copy.deepcopy(api)
        self.assertEqual(read(restored)[2], read(api)[2])
        self.assertEqual(canonical(read(restored)[2]), canonical(read(api)[2]))

    def test_wrong_destination_or_historical_blob_refuses_writes(self):
        api = MemoryPublic()
        for change in ({"id": 1}, {"private": True}, {"fork": True}):
            api.meta.update(change)
            with self.assertRaises(ValueError): append(api, [source()])
            self.assertEqual(api.writes, 0)
            api.meta = MemoryPublic().meta
        api.trees["t0"]["tree"][0]["sha"] = "0" * 40
        with self.assertRaises(ValueError): append(api, [source()])
        self.assertEqual(api.writes, 0)

    def test_ambiguous_write_and_competing_fast_forward(self):
        api = MemoryPublic()
        api.fail_after_update = True
        first = append(api, [source()])
        self.assertEqual(read(api)[0], first)
        self.assertEqual(len(api.commits), 2)
        api.race = source(171)
        append(api, [source()])  # already present, no unnecessary write
        self.assertIsNotNone(api.race)
        additional = source(171)
        additional["observed_at"] = "2026-12-20T10:00:01Z"
        api.race = source(171)
        append(api, [additional])
        self.assertEqual(len(read(api)[2]), 3)
        self.assertEqual({row["pr"] for row in read(api)[2]}, {170, 171})
        self.assertTrue(all(commit["parents"][0] in api.commits
                            for head, commit in api.commits.items() if head != "h0"))

    def test_unexpected_public_tree_or_record_refuses_replay(self):
        api = MemoryPublic()
        head = append(api, [source()])
        tree = api.trees[api.commits[head]["tree"]["sha"]]["tree"]
        tree.append(dict(path="unexpected.txt", type="blob", mode="100644", sha="0" * 40))
        with self.assertRaises(ValueError): read(api)
        tree.pop()
        payload = next(item for item in tree if item["path"] == PUBLIC_FILE)
        raw = b'{"schema_version":1,"schema_version":1}\n'
        replace_blob(api, payload, raw)
        with self.assertRaises(ValueError): read(api)

    def test_invalid_stored_reference_and_boolean_marker_stop_before_writes(self):
        api = MemoryPublic()
        head = append(api, [source()])
        tree = api.trees[api.commits[head]["tree"]["sha"]]["tree"]
        payload = next(item for item in tree if item["path"] == PUBLIC_FILE)
        marker = next(item for item in tree if item["path"] == MARKER_FILE)
        original_payload = payload["sha"]
        record = read(api)[2][0]
        writes = api.writes
        for bad in (dict(record, pr=None), dict(record, pr=69),
                    dict(record, revision="b" * 40)):
            replace_blob(api, payload, (canonical(bad) + "\n").encode())
            with self.assertRaises(ValueError): append(api, [source(171)])
            self.assertEqual((api.head, api.writes), (head, writes))
        payload["sha"] = original_payload
        wrong_type = dict(MARKER, schema_version=True)
        replace_blob(api, marker, (canonical(wrong_type) + "\n").encode())
        with self.assertRaises(ValueError): append(api, [source(171)])
        self.assertEqual((api.head, api.writes), (head, writes))

    def test_final_ambiguous_update_is_reconciled_without_extra_write(self):
        api = MemoryPublic()
        api.reject_updates = 3
        api.fail_after_update = True
        head = append(api, [source()])
        self.assertEqual(read(api)[0], head)
        self.assertEqual(read(api)[2], project([source()], api))
        self.assertEqual(api.head, head)

    def test_project_and_pr_gap_shapes_match_projector(self):
        api = MemoryPublic()
        sources = [gap_source(), gap_source(170)]
        expected = project(sources, api)
        head = append(api, sources)
        self.assertEqual(read(api)[2], expected)
        self.assertEqual({row["pr"] for row in expected}, {None, 170})
        self.assertEqual(api.head, head)

        tree = api.trees[api.commits[head]["tree"]["sha"]]["tree"]
        payload = next(item for item in tree if item["path"] == PUBLIC_FILE)
        original = payload["sha"]
        project_gap = next(row for row in expected if row["pr"] is None)
        pr_gap = next(row for row in expected if row["pr"] == 170)
        for bad in (dict(project_gap, issue=69), dict(pr_gap, revision=None)):
            rows = sorted([bad, pr_gap if bad["pr"] is None else project_gap], key=canonical)
            replace_blob(api, payload, ("".join(canonical(row) + "\n" for row in rows)).encode())
            writes = api.writes
            with self.assertRaises(ValueError): read(api)
            with self.assertRaises(ValueError): append(api, [source(171)])
            self.assertEqual((api.head, api.writes), (head, writes))
        payload["sha"] = original

    def test_invalid_projected_gap_cannot_poison_populated_ref(self):
        api = MemoryPublic()
        head = append(api, [source()])
        previous = read(api)[2]
        invalid = gap_source()
        invalid["related"]["revision"] = REVISION
        self.assertEqual(project([invalid], api)[0]["revision"], REVISION)
        writes = api.writes
        with self.assertRaises(ValueError): append(api, [source(171), invalid])
        self.assertEqual((api.head, api.writes), (head, writes))
        self.assertEqual(read(api)[2], previous)

    def test_interrupted_update_keeps_prior_ref_and_no_partial_batch(self):
        api = MemoryPublic()
        api.reject_updates = 4
        with self.assertRaises(ValueError): append(api, [source()])
        self.assertEqual(api.head, "h0")
        self.assertEqual(read(api)[2], [])
        self.assertEqual({item["path"]: item["sha"] for item in api.trees["t0"]["tree"]}, HISTORICAL)


if __name__ == "__main__":
    unittest.main()
