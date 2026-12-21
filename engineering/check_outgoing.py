"""Preflight a direct assignment branch before upload. Never rewrite attribution."""
import json
import re
import subprocess
import sys


def git(*args):
    return subprocess.check_output(["git", *args], text=True).strip()


def check(profile, base="origin/main"):
    expected = f'{profile["id"]}+{profile["login"]}@users.noreply.github.com'
    for role in ("GIT_AUTHOR_IDENT", "GIT_COMMITTER_IDENT"):
        if f"<{expected}>" not in git("var", role):
            raise SystemExit("Review the active Git identity privately before committing.")
    if git("rev-parse", "--is-shallow-repository") != "false":
        raise SystemExit("Fetch complete history before checking the outgoing range.")
    commits = git("rev-list", f"{base}..HEAD").splitlines()
    if not commits:
        raise SystemExit("No outgoing commits found.")
    for commit in commits:
        author, committer, message = git("show", "-s", "--format=%ae%x00%ce%x00%B", commit).split("\0", 2)
        addresses = re.findall(r"<([^<>\s]+@[^<>\s]+)>", message)
        if any(value != expected for value in [author, committer, *addresses]):
            raise SystemExit("Review outgoing identities and trailers privately. Preserve external attribution.")
    print(f"Verified author, committer and bracketed addresses in {len(commits)} outgoing commits.")


if __name__ == "__main__":
    if len(sys.argv) != 1:
        raise SystemExit("Run without arguments after fetching origin/main.")
    check(json.loads(subprocess.check_output(["gh", "api", "user"])))
