"""Reject common credentials in tracked inputs and the final vendored source."""
import re
import subprocess
import sys
import tarfile
from pathlib import Path

PATTERN = re.compile(
    rb"-----BEGIN (?:[A-Z0-9 ]+ )?PRIVATE KEY-----|(?:gh[pousr]_|github_pat_)[A-Za-z0-9_]{30,}"
    rb"|(?:AKIA|ASIA)[A-Z0-9]{16}|https?://[^/\s:@]+:[^/\s@]+@github\.com"
    rb"|xox[baprs]-[A-Za-z0-9-]{24,}|AIza[A-Za-z0-9_-]{35}"
)


def check(name, data):
    if PATTERN.search(data) or Path(name).name in (".env", "id_rsa", "id_ed25519", ".netrc"):
        raise SystemExit(f"Possible credential in {name}. Review before distribution.")


if __name__ == "__main__":
    for path in subprocess.check_output(["git", "ls-files", "-z"]).decode().split("\0")[:-1]:
        check(path, Path(path).read_bytes())
    with tarfile.open(sys.argv[1]) as archive:
        for member in archive:
            if member.isfile():
                check(member.name, archive.extractfile(member).read())
