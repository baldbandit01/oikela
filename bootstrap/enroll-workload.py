#!/usr/bin/env python3
"""Owner-side, short-lived workload identity enrollment for a reviewed profile."""
import argparse
import json
import os
import signal
import subprocess
import sys
import time
from pathlib import Path


def run(*args):
    result = subprocess.run(args, capture_output=True, text=True, check=False)
    if result.returncode:
        # Token output and provider diagnostics may contain secret material.
        raise RuntimeError(f"{args[0]} {args[1]} failed (exit {result.returncode})")
    return result.stdout


def enroll(review, approval, destination):
    if review["approval_sha256"] != approval:
        raise ValueError("approval does not match workload review")
    target = review["target"]
    vmid = target["vmid"]
    if run("pvesh", "get", "/cluster/nextid", "--vmid", str(vmid)).strip() != str(vmid):
        raise RuntimeError("workload ID is not available")
    user = f"oikela-job-{vmid}@pve"
    token = "workload"
    token_id = f"{user}!{token}"
    expires = str(int(time.time()) + 3600)
    grants = review["grants"]
    roles = [f"OikelaJob{vmid}Scope{i}" for i in range(len(grants))]
    # A new private file is reserved before any provider writes.
    fd = os.open(destination, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    created_roles = []
    created_user = False
    try:
        run("pveum", "user", "add", user, "--expire", expires)
        created_user = True
        for grant, role in zip(grants, roles):
            run("pveum", "role", "add", role, "--privs", " ".join(grant["privileges"]))
            created_roles.append(role)
            run("pveum", "acl", "modify", grant["path"], "--users", user, "--roles", role)
        result = json.loads(run("pveum", "user", "token", "add", user, token,
                                "--privsep", "1", "--expire", expires, "--output-format", "json"))
        for grant, role in zip(grants, roles):
            run("pveum", "acl", "modify", grant["path"], "--tokens", token_id, "--roles", role)
        permissions = json.loads(run("pveum", "user", "token", "permissions", user, token,
                                     "--output-format", "json"))
        expected = {grant["path"]: set(grant["privileges"]) for grant in grants}
        actual = {path: set(privileges) for path, privileges in permissions.items() if privileges}
        if actual != expected:
            raise RuntimeError("effective permissions differ from approved scope")
        secret = result["value"]
        if result["full-tokenid"] != token_id or not isinstance(secret, str) or not secret:
            raise RuntimeError("unexpected token response")
        with os.fdopen(fd, "w") as output:
            fd = None
            output.write(f"{token_id}={secret}\n")
        print(f"Enrolled {token_id}; private credential written to {destination}")
    except BaseException:
        if fd is not None:
            os.close(fd)
        Path(destination).unlink(missing_ok=True)
        # Only remove resources whose creation was confirmed. Ambiguous results
        # require operator reconciliation rather than deleting existing state.
        if created_user:
            try:
                run("pveum", "user", "delete", user)
            except RuntimeError:
                print(f"Inspect and revoke {user} before retrying", file=sys.stderr)
        for role in reversed(created_roles):
            try:
                run("pveum", "role", "delete", role)
            except RuntimeError:
                print(f"Inspect role {role} before retrying", file=sys.stderr)
        raise


def revoke(review, destination):
    vmid = review["target"]["vmid"]
    user = f"oikela-job-{vmid}@pve"
    token = "workload"
    token_id = f"{user}!{token}"
    if not destination.read_text().startswith(f"{token_id}="):
        raise ValueError("private credential does not identify the reviewed job")
    grants = review["grants"]
    roles = [f"OikelaJob{vmid}Scope{i}" for i in range(len(grants))]
    acl = json.loads(run("pveum", "acl", "list", "--output-format", "json"))
    for grant, role in zip(grants, roles):
        for kind, identifier, flag in (("token", token_id, "--tokens"), ("user", user, "--users")):
            if any((row["path"], row["roleid"], row["type"], row["ugid"]) ==
                   (grant["path"], role, kind, identifier) for row in acl):
                run("pveum", "acl", "delete", grant["path"], flag, identifier, "--roles", role)
    users = json.loads(run("pveum", "user", "list", "--output-format", "json"))
    if any(row["userid"] == user for row in users):
        tokens = json.loads(run("pveum", "user", "token", "list", user, "--output-format", "json"))
        if any(row["tokenid"] == token for row in tokens):
            run("pveum", "user", "token", "remove", user, token)
        run("pveum", "user", "delete", user)
    existing = json.loads(run("pveum", "role", "list", "--output-format", "json"))
    for role in roles:
        if any(row["roleid"] == role for row in existing):
            run("pveum", "role", "delete", role)
    users = json.loads(run("pveum", "user", "list", "--output-format", "json"))
    acl = json.loads(run("pveum", "acl", "list", "--output-format", "json"))
    existing = json.loads(run("pveum", "role", "list", "--output-format", "json"))
    if (any(row["userid"] == user for row in users)
            or any(row["ugid"] in (user, token_id) or row["roleid"] in roles for row in acl)
            or any(row["roleid"] in roles for row in existing)):
        raise RuntimeError("temporary enrollment resources remain")
    destination.unlink()


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--binary", required=True, help="verified local Oikela binary")
    parser.add_argument("--plan", required=True)
    parser.add_argument("--approve")
    parser.add_argument("--credential-file", type=Path)
    parser.add_argument("--revoke", action="store_true")
    args = parser.parse_args()
    review = json.loads(run(args.binary, "provider", "workload", "--plan", args.plan))
    if not args.approve:
        print(json.dumps(review, indent=2))
        return
    if args.credential_file is None:
        parser.error("--credential-file is required for enrollment")
    if args.revoke:
        if review["approval_sha256"] != args.approve:
            raise ValueError("approval does not match workload review")
        revoke(review, args.credential_file)
    else:
        enroll(review, args.approve, args.credential_file)


def interrupt(_signum, _frame):
    raise KeyboardInterrupt


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, interrupt)
    try:
        main()
    except KeyboardInterrupt:
        sys.exit("enroll-workload: interrupted")
    except (RuntimeError, ValueError, OSError, KeyError, TypeError) as error:
        sys.exit(f"enroll-workload: {error}")
