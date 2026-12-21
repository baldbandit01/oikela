"""Controlled public evidence store adapter; no dispatch or product branch writes.

Only versioned public projection records may be appended. The historical files
on this data-only ref are preserved by blob identity and never parsed or run.
"""
from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path

from .evidence import canonical
from .public_evidence import DATA_REF, REPOSITORY, REPOSITORY_ID, number, project, repository_guard, validate_record
from .retained_store import API as GitAPI, APIError, blob

PUBLIC_FILE = "public-v1.jsonl"
MARKER_FILE = "public-v1.metadata.json"
MARKER = {"kind": "sanitized-public-engineering-evidence", "schema_version": 1,
          "repository_id": REPOSITORY_ID, "dispatch": "paused"}
HISTORICAL = {"events.jsonl": "261f4e9d649feeb3639185f08eb13b27e33de46e",
              "metadata.json": "e26449ebb9412421cfd0060e6a47a36a3055349c"}
LIMIT = 16 * 1024 * 1024


class PublicAPI(GitAPI):
    def get(self, path):
        return self.request("GET", path)

    def public(self):
        repository_guard(self)


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError("duplicate public field")
        result[key] = value
    return result


def validate_stored(record, api, verified):
    validate_record(record)
    kind = record["event"]
    issue, pr, revision = record["issue"], record["pr"], record["revision"]
    if ((kind in {"intake", "issue_closed"} and (issue is None or pr is not None)) or
            (kind in {"pr_opened", "merged", "check"} and pr is None) or
            (kind == "inventory" and (issue is not None or pr is not None)) or
            (kind == "gap" and ((pr is None and (issue is not None or revision is not None)) or
                                 (pr is not None and revision is None))) or
            (kind == "check" and record["result"] not in {"success", "failure", "incomplete", "unknown"}) or
            (kind == "gap" and record["result"] != "unknown") or
            (kind not in {"check", "gap"} and record["result"] != "observed")):
        raise ValueError("public record shape or result mismatch")
    for ref_kind, value in (("issue", issue), ("pr", pr)):
        if value is not None and (ref_kind, value) not in verified:
            number(REPOSITORY + "#" + str(value), ref_kind, api)
            verified.add((ref_kind, value))
    if revision is not None and ("revision", revision) not in verified:
        commit = api.get("commits/" + revision)
        if commit.get("sha") != revision:
            raise ValueError("public revision identity mismatch")
        verified.add(("revision", revision))


def records_from_bytes(raw, api):
    if len(raw) > LIMIT:
        raise ValueError("public evidence exceeds reviewed size")
    rows = []
    verified = set()
    for line in raw.decode("utf-8").splitlines():
        if not line:
            continue
        record = json.loads(line, object_pairs_hook=unique_object)
        validate_stored(record, api, verified)
        if canonical(record) != line:
            raise ValueError("noncanonical public record")
        rows.append(record)
    if rows != sorted(rows, key=canonical) or len({canonical(row) for row in rows}) != len(rows):
        raise ValueError("public evidence order or identity conflict")
    if raw != "".join(canonical(row) + "\n" for row in rows).encode("utf-8"):
        raise ValueError("noncanonical public evidence line framing")
    return rows


def read(api):
    api.public()
    ref = api.request("GET", "git/ref/heads/" + DATA_REF)
    if ref.get("ref") != "refs/heads/" + DATA_REF or ref.get("object", {}).get("type") != "commit":
        raise ValueError("unexpected public data ref")
    head = ref["object"]["sha"]
    commit = api.request("GET", "git/commits/" + head)
    tree_sha = commit["tree"]["sha"]
    tree = api.request("GET", "git/trees/" + tree_sha)
    files = {item["path"]: item for item in tree["tree"]}
    allowed = set(HISTORICAL) | {PUBLIC_FILE, MARKER_FILE}
    if (tree.get("truncated") or len(files) != len(tree["tree"]) or
            not set(HISTORICAL) <= set(files) or not set(files) <= allowed or
            any(item.get("type") != "blob" or item.get("mode") != "100644" for item in files.values()) or
            any(files[path]["sha"] != sha for path, sha in HISTORICAL.items())):
        raise ValueError("public data tree or historical evidence changed")
    if (PUBLIC_FILE in files) != (MARKER_FILE in files):
        raise ValueError("incomplete public data pair")
    if PUBLIC_FILE not in files:
        return head, tree_sha, []
    marker = json.loads(blob(api, files[MARKER_FILE]["sha"]), object_pairs_hook=unique_object)
    if (type(marker) is not dict or set(marker) != set(MARKER) or
            type(marker["schema_version"]) is not int or
            type(marker["repository_id"]) is not int or marker != MARKER):
        raise ValueError("public data marker mismatch")
    return head, tree_sha, records_from_bytes(blob(api, files[PUBLIC_FILE]["sha"]), api)


def snapshot(api):
    """Return only validated, canonical public rows for a local read-only copy."""
    head, _, records = read(api)
    payload = "".join(canonical(row) + "\n" for row in records).encode("utf-8")
    return head, payload


def replay(api, saved):
    """Compare a saved public copy with the current ref without any mutation."""
    head, current = snapshot(api)
    records_from_bytes(saved, api)
    if saved != current:
        raise ValueError("saved public evidence differs from current data ref")
    return head, len(saved.splitlines()), hashlib.sha256(saved).hexdigest()


def merge(remote, proposed):
    for row in proposed:
        validate_record(row)
    combined = {canonical(row): row for row in remote}
    for row in proposed:
        combined[canonical(row)] = row
    return [combined[key] for key in sorted(combined)]


def append(api, private_entries):
    """Project first, then fast-forward append with ambiguous-response readback."""
    proposed = project(private_entries, api)
    if not proposed:
        raise ValueError("no public records to append")
    verified = set()
    for row in proposed:
        validate_stored(row, api, verified)  # never commit a row readback would reject
    for _ in range(4):
        head, tree_sha, remote = read(api)
        combined = merge(remote, proposed)
        if combined == remote:
            return head
        payload = "".join(canonical(row) + "\n" for row in combined)
        if len(payload.encode()) > LIMIT:
            raise ValueError("public evidence exceeds reviewed size")
        api.public()  # recheck visibility/identity immediately before mutation
        tree = api.request("POST", "git/trees", {"base_tree": tree_sha, "tree": [
            {"path": PUBLIC_FILE, "mode": "100644", "type": "blob", "content": payload},
            {"path": MARKER_FILE, "mode": "100644", "type": "blob", "content": canonical(MARKER) + "\n"}]})
        identity = api.identity()
        commit = api.request("POST", "git/commits", {"message": "Append sanitized public engineering evidence",
            "tree": tree["sha"], "parents": [head], "author": identity, "committer": identity})
        try:
            api.request("PATCH", "git/refs/heads/" + DATA_REF, {"sha": commit["sha"], "force": False})
        except APIError:
            continue  # uncertain response: read the ref again before retrying
        confirmed, _, retained = read(api)
        if confirmed == commit["sha"] and retained == combined:
            return confirmed
    # The final PATCH may have succeeded even when its response was lost.
    confirmed, _, retained = read(api)
    if merge(retained, proposed) == retained:
        return confirmed
    raise ValueError("concurrent or ambiguous public update; reconcile before retry")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repository", required=True)
    parser.add_argument("command", choices=["inspect", "snapshot", "replay", "append"])
    parser.add_argument("--input", help="local JSONL source for replay or controlled append")
    parser.add_argument("--output", help="new local sanitized JSONL file for snapshot")
    args = parser.parse_args()
    api = PublicAPI(args.repository)
    if args.command == "inspect":
        if args.input or args.output:
            parser.error("inspect does not accept an input or output")
        head, _, records = read(api)
        print(f"Public evidence ref {head}: {len(records)} sanitized records (read-only)")
        return
    if args.command == "snapshot":
        if args.input or not args.output:
            parser.error("snapshot requires only --output")
        head, payload = snapshot(api)
        with Path(args.output).open("xb") as file:
            file.write(payload)
        print(f"Saved {len(payload.splitlines())} sanitized records from public evidence ref {head} (read-only)")
        return
    if args.command == "replay":
        if not args.input or args.output:
            parser.error("replay requires only --input")
        path = Path(args.input)
        if path.stat().st_size > LIMIT:
            raise ValueError("saved public evidence exceeds reviewed size")
        head, count, digest = replay(api, path.read_bytes())
        print(f"Saved public evidence matches ref {head}: {count} sanitized records, canonical JSONL SHA-256 {digest} (read-only)")
        return
    if args.output:
        parser.error("append does not accept an output")
    if not args.input:
        parser.error("append requires a selected local input")
    raw = Path(args.input).read_bytes()
    if len(raw) > LIMIT:
        raise ValueError("source export exceeds reviewed size")
    entries = [json.loads(line, object_pairs_hook=unique_object)
               for line in raw.decode("utf-8").splitlines() if line.strip()]
    head = append(api, entries)
    print("Read back sanitized public evidence at " + head)


if __name__ == "__main__":
    main()
