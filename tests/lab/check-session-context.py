#!/usr/bin/env python3
"""Report local Codex session prerequisites without contacting any remote host."""

import os
from pathlib import Path
import socket
import subprocess
import sys


def git(*args):
    return subprocess.check_output(["git", *args], text=True).strip()


def main():
    print(f"Executor hostname: {socket.gethostname().partition('.')[0]}")
    print(f"Working directory: {Path.cwd()}")
    try:
        root = Path(git("rev-parse", "--show-toplevel")).resolve()
        if root != Path(__file__).resolve().parents[2]:
            print("Run this check from its owning Oikela checkout.", file=sys.stderr)
            return 1
        branch = git("rev-parse", "--abbrev-ref", "HEAD")
        revision = git("rev-parse", "--short", "HEAD")
        git_dir = Path(git("rev-parse", "--absolute-git-dir"))
        common_dir = Path(git("rev-parse", "--path-format=absolute", "--git-common-dir"))
    except (OSError, subprocess.CalledProcessError):
        print("Could not identify the owning Git checkout.", file=sys.stderr)
        return 1

    print(f"Owning checkout: {root}")
    print(f"Git branch and revision: {branch} {revision}")
    for path in dict.fromkeys((git_dir, common_dir)):
        access = "writable" if os.access(path, os.W_OK) else "read-only for this command"
        print(f"Git metadata: {path} ({access})")

    try:
        with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as probe:
            probe.bind(("127.0.0.1", 0))
    except OSError as error:
        print(f"Loopback bind: unavailable ({error.strerror})")
    else:
        print("Loopback bind: available")
    return 0


if __name__ == "__main__":
    sys.exit(main())
