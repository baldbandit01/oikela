"""Verify the published standalone program before executing it on a workstation.

Maintainer/CI helper only. Consumers download the executable in their browser.
"""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys


def verify(version, destination):
    if not re.fullmatch(r"0\.4\.0-alpha\.[1-9][0-9]{0,8}", version):
        raise SystemExit("Unexpected active-line version")
    # Original immutable inventory predates standalone setup. The caller still
    # runs the original selector and full inventory verifier for historical kits.
    if version == "0.4.0-alpha.1":
        print("Historical kit verified by the original workstation selector.")
        return
    repo = "baldbandit01/oikela"
    tag = "v"+version
    name = "Oikela-Setup.exe" if os.name == "nt" else "oikela-setup-linux-amd64"
    release = json.loads(subprocess.check_output(["gh", "api", f"repos/{repo}/releases/tags/{tag}"]))
    assets = [a for a in release["assets"] if a["name"] == name]
    if (release["tag_name"] != tag or release["draft"] or not release["prerelease"] or
            not release["immutable"] or not release["published_at"] or len(assets) != 1 or
            assets[0]["state"] != "uploaded" or
            not re.fullmatch(r"sha256:[a-f0-9]{64}", assets[0].get("digest", ""))):
        raise SystemExit("Unexpected published setup asset")
    destination.mkdir(mode=0o700, parents=True)
    subprocess.run(["gh", "release", "download", tag, "--repo", repo,
                    "--pattern", name, "--dir", destination], check=True)
    path = destination/name
    if "sha256:"+hashlib.sha256(path.read_bytes()).hexdigest() != assets[0]["digest"]:
        raise SystemExit("Setup executable digest mismatch")
    path.chmod(0o700)
    subprocess.run([path, "-channel", tag, "-verify-only"], check=True)


if __name__ == "__main__":
    verify(os.environ["VERSION"], Path(os.environ["RUNNER_TEMP"])/"published setup")
