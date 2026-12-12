"""Batched private GitHub data store; no product branches or dispatch authority.

The JSONL contract is provider-neutral. This optional adapter uses a separate
data-only ref and fast-forward updates to preserve competing batches. Archive
it privately before any repository visibility change. Never execute its files.
"""
import argparse
import base64
import hashlib
import json
from pathlib import Path
import subprocess
import tempfile

from .capture import GitHub
from .evidence import Ledger, canonical

BRANCH = "ops/engineering-evidence"
LIMIT = 16 * 1024 * 1024
MARKER = {"kind": "private-engineering-evidence", "schema_version": 1, "dispatch": "paused",
          "retention": "Retain pilot and review history. Archive privately before visibility changes; no automatic deletion."}


class APIError(RuntimeError):
    def __init__(self, missing=False):
        super().__init__("GitHub evidence store request failed; no authority or visibility changes attempted")
        self.missing = missing


class API:
    def __init__(self, repository):
        GitHub(repository)  # shared syntax validation
        if any(p in {".", ".."} for p in repository.split("/")):
            raise ValueError("invalid repository")
        self.repository = repository

    def request(self, method, path, body=None):
        args = ["gh", "api", "-X", method, "repos/" + self.repository + ("/" + path if path else "")]
        with tempfile.TemporaryDirectory() as tmp:
            if body is not None:
                payload = Path(tmp) / "request.json"
                payload.write_text(canonical(body))
                payload.chmod(0o600)
                args.extend(["--input", str(payload)])
            result = subprocess.run(args, text=True, capture_output=True)
        if result.returncode:
            raise APIError(missing="HTTP 404" in result.stderr)
        return json.loads(result.stdout)

    def private(self):
        meta = self.request("GET", "")
        if meta.get("private") is not True or meta.get("fork") is not False:
            raise ValueError("retained evidence requires the private, non-fork repository")

    def identity(self):
        raw = subprocess.check_output(["gh", "api", "user"], text=True, stderr=subprocess.PIPE)
        profile = json.loads(raw)
        return {"name": profile["login"], "email": f'{profile["id"]}+{profile["login"]}@users.noreply.github.com'}


def blob(api, sha):
    value = api.request("GET", "git/blobs/" + sha)
    if value.get("encoding") != "base64" or type(value.get("size")) is not int or not 0 <= value["size"] <= LIMIT:
        raise ValueError("bounded base64 evidence blob required")
    data = base64.b64decode("".join(value["content"].split()), validate=True)
    if len(data) != value["size"] or hashlib.sha1(b"blob " + str(len(data)).encode() + b"\0" + data).hexdigest() != sha:
        raise ValueError("evidence blob identity mismatch")
    return data


def read(api):
    api.private()
    try:
        ref = api.request("GET", "git/ref/heads/" + BRANCH)
    except APIError as error:
        if error.missing:
            return None, []
        raise
    if ref["object"]["type"] != "commit":
        raise ValueError("data ref must point to a commit")
    head = ref["object"]["sha"]
    commit = api.request("GET", "git/commits/" + head)
    tree = api.request("GET", "git/trees/" + commit["tree"]["sha"])
    files = {v["path"]: v for v in tree["tree"]}
    if tree.get("truncated") or set(files) != {"events.jsonl", "metadata.json"} or any(v["type"] != "blob" or v["mode"] != "100644" for v in files.values()):
        raise ValueError("unexpected content in data-only ref; preserve it for review")
    if json.loads(blob(api, files["metadata.json"]["sha"])) != MARKER:
        raise ValueError("evidence branch marker mismatch")
    data = blob(api, files["events.jsonl"]["sha"])
    entries = [json.loads(line) for line in data.decode().splitlines() if line.strip()]
    return head, entries


def merge(remote, local):
    with tempfile.TemporaryDirectory() as tmp:
        ledger = Ledger(Path(tmp) / "merged.sqlite")
        try:
            ledger.append(remote)
            ledger.append(local)
            return ledger.events()
        finally:
            ledger.close()


def push(api, entries):
    identity = None
    for _ in range(3):
        previous, remote = read(api)
        combined = merge(remote, entries)
        if combined == remote and previous:
            return previous
        payload = "".join(canonical(e) + "\n" for e in combined)
        if len(payload.encode()) > LIMIT:
            raise ValueError("retained batch exceeds reviewed size; archive/partition before continuing")
        # Recheck immediately before writes. A future visibility change remains
        # an owner operation requiring prior private archival, not just a guard.
        api.private()
        identity = identity or api.identity()
        tree = api.request("POST", "git/trees", {"tree": [
            {"path": "events.jsonl", "mode": "100644", "type": "blob", "content": payload},
            {"path": "metadata.json", "mode": "100644", "type": "blob", "content": canonical(MARKER) + "\n"}]})
        commit = api.request("POST", "git/commits", {"message": "Record private engineering evidence batch", "tree": tree["sha"], "parents": [previous] if previous else [], "author": identity, "committer": identity})
        try:
            if previous:
                api.request("PATCH", "git/refs/heads/" + BRANCH, {"sha": commit["sha"], "force": False})
            else:
                api.request("POST", "git/refs", {"ref": "refs/heads/" + BRANCH, "sha": commit["sha"]})
        except APIError:
            # Includes an unknown response: readback before any retry. A sibling
            # commit cannot be fast-forwarded over another writer's batch.
            continue
        confirmed, retained = read(api)
        if confirmed == commit["sha"] and retained == combined:
            return confirmed
    raise ValueError("concurrent or ambiguous evidence update; reconcile before retry")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--db", required=True)
    p.add_argument("--repository", required=True)
    p.add_argument("command", choices=["pull", "push"])
    args = p.parse_args()
    api = API(args.repository)
    ledger = Ledger(args.db)
    try:
        if args.command == "pull":
            head, entries = read(api)
            ledger.append(entries)
            print("Restored retained evidence: " + (head or "empty"))
        else:
            print("Retained private evidence: " + push(api, ledger.events()))
    finally:
        ledger.close()


if __name__ == "__main__":
    main()
