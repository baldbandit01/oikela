import base64
import copy
import hashlib
import json
import unittest

from engineering.demo import arithmetic
from engineering.evidence import event
from engineering.retained_store import APIError, MARKER, push, read


class MemoryGit:
    def __init__(self):
        self.head = None
        self.trees = {}
        self.commits = {}
        self.blobs = {}
        self.is_private = True
        self.fail_after_update = False
        self.counter = 0
        self.writes = 0

    def private(self):
        if not self.is_private:
            raise ValueError("public")

    def identity(self):
        return {"name": "fixture", "email": "synthetic@users.noreply.github.com"}

    def request(self, method, path, body=None):
        if method == "GET":
            if path.startswith("git/ref/"):
                if not self.head: raise APIError(missing=True)
                return {"object": {"sha": self.head, "type": "commit"}}
            if path.startswith("git/commits/"): return self.commits[path.rsplit("/", 1)[1]]
            if path.startswith("git/trees/"): return self.trees[path.rsplit("/", 1)[1]]
            if path.startswith("git/blobs/"): return self.blobs[path.rsplit("/", 1)[1]]
        self.writes += 1
        self.counter += 1
        name = str(self.counter)
        if path == "git/trees":
            tree = []
            for value in body["tree"]:
                data = value["content"].encode()
                sha = hashlib.sha1(b"blob " + str(len(data)).encode() + b"\0" + data).hexdigest()
                self.blobs[sha] = {"size": len(data), "encoding": "base64", "content": base64.b64encode(data).decode()}
                tree.append({"path": value["path"], "type": "blob", "mode": "100644", "sha": sha})
            self.trees[name] = {"tree": tree}
            return {"sha": name}
        if path == "git/commits":
            self.commits[name] = {"tree": {"sha": body["tree"]}, "parents": body["parents"]}
            return {"sha": name}
        if path.startswith("git/refs"):
            if method == "PATCH":
                assert body["force"] is False
                if self.commits[body["sha"]]["parents"] != [self.head]: raise APIError()
            elif self.head: raise APIError()
            self.head = body["sha"]
            if self.fail_after_update:
                self.fail_after_update = False
                raise APIError()
            return {"object": {"sha": self.head}}
        raise AssertionError((method, path))


class RetainedEvidenceTests(unittest.TestCase):
    def test_private_round_trip_and_replay_without_new_commit(self):
        api = MemoryGit()
        entries = arithmetic()
        head = push(api, entries)
        self.assertEqual(read(api), (head, entries))
        count = api.writes
        self.assertEqual(push(api, entries), head)
        self.assertEqual(api.writes, count)

    def test_ambiguous_success_is_read_back_without_duplicate_batch(self):
        api = MemoryGit(); api.fail_after_update = True
        head = push(api, arithmetic())
        self.assertEqual(read(api), (head, arithmetic()))
        self.assertEqual(len(api.commits), 1)

    def test_competing_batch_is_preserved_and_collision_rejected(self):
        api = MemoryGit()
        entries = arithmetic()
        push(api, entries[:5])
        push(api, entries[5:])
        self.assertEqual(read(api)[1], entries)
        changed = copy.deepcopy(entries[0]); changed["actor"]["kind"] = "automation"
        head = api.head
        with self.assertRaises(ValueError): push(api, [changed])
        self.assertEqual(api.head, head)

    def test_public_repository_and_wrong_marker_fail_closed(self):
        api = MemoryGit(); api.is_private = False
        with self.assertRaises(ValueError): push(api, arithmetic())
        self.assertEqual(api.writes, 0)
        api.is_private = True
        push(api, arithmetic())
        tree = api.trees[api.commits[api.head]["tree"]["sha"]]["tree"]
        tree[0]["path"] = "executable.py"
        with self.assertRaises(ValueError): read(api)

    def test_racing_sibling_update_is_merged_without_force(self):
        class RacingGit(MemoryGit):
            race = False
            def request(self, method, path, body=None):
                if method == "PATCH" and self.race:
                    self.race = False
                    push(self, [event("competing-gap", "ledger", None, "gap", "2026-12-12T09:00:00Z", details={"kind": "competing fixture writer"})])
                return super().request(method, path, body)
        api = RacingGit()
        entries = arithmetic()
        push(api, entries[:3]); api.race = True
        push(api, entries)
        retained = read(api)[1]
        self.assertEqual({e["event_id"] for e in retained}, {e["event_id"] for e in entries} | {"competing-gap"})
        self.assertEqual(len(retained), len(entries) + 1)


if __name__ == "__main__":
    unittest.main()
