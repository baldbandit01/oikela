import hashlib
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[1]


def script(name):
    spec = importlib.util.spec_from_file_location(name, ROOT / ".github/scripts" / (name+".py"))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


rc = script("prerelease")


class Policy(unittest.TestCase):
    def test_allocation_and_retry(self):
        releases = [{"body": "<!-- oikela-run 10 -->", "tag_name": "v0.3.0-rc.10"}]
        self.assertEqual(rc.allocate([], [], "1"), "v0.3.0-rc.1")
        self.assertEqual(rc.allocate(["v0.3.0-rc.9"], releases, "11"), "v0.3.0-rc.11")
        self.assertEqual(rc.allocate(["v0.3.0-rc.11"], releases, "10"), "v0.3.0-rc.10")
        with self.assertRaises(SystemExit):
            rc.allocate(["v0.3.0"], [], "1")
        with self.assertRaises(SystemExit):
            rc.notes("0.3.0")

    def test_private_main_only(self):
        with patch.dict(os.environ, GITHUB_REPOSITORY=rc.REPO, GITHUB_EVENT_NAME="push",
                        GITHUB_REF="refs/heads/main"), patch.object(rc, "RUN", "1"), patch.object(
                            rc, "SHA", "a"*40), patch.object(rc, "api", return_value={"visibility":"public"}):
            with self.assertRaisesRegex(SystemExit, "Private"):
                rc.guard()
            os.environ["GITHUB_REF"] = "refs/heads/other"
            with self.assertRaisesRegex(SystemExit, "integrated"):
                rc.guard()

    def test_reconcile(self):
        item = {"name": "one", "state": "uploaded", "digest": "sha256:x"}
        release = {"assets": [item]}
        hashes = {"one":"x", "two":"y"}
        self.assertEqual(rc.validate_assets(release, hashes, True), {"one"})
        with self.assertRaises(SystemExit):
            rc.validate_assets(release, hashes)
        for change in ({"name":"extra"}, {"state":"starter"}, {"digest":"sha256:z"}, {}):
            with self.assertRaises(SystemExit):
                rc.validate_assets({"assets":[item, dict(item, **change)]}, hashes, True)

    def test_credentials(self):
        scan = script("scan")
        for data in (b"ghp_"+b"a"*36, b"-----BEGIN "+b"OPENSSH PRIVATE KEY-----"):
            with self.assertRaises(SystemExit):
                scan.check("fixture", data)

    def test_selector(self):
        with tempfile.TemporaryDirectory() as temp:
            work = Path(temp)
            gh = work/"gh"
            gh.write_text(r"""#!/bin/bash
case "${!#}" in
*/releases/latest) cat latest ;;
*/releases\?*) cat list ;;
*/releases/tags/*) cat exact ;;
*/assets/1) cat launcher ;;
*/assets/2) cat archive ;;
*) exit 1 ;;
esac
""")
            gh.chmod(0o700)
            launcher = b'test -z "$GH_TOKEN" && test "$1" = --archive && test "$3" = --verify-only && touch ran'
            (work/"launcher").write_bytes(launcher)
            (work/"archive").write_bytes(b"kit")

            def release(tag, pre):
                return dict(tag_name=tag, published_at="today", draft=False, prerelease=pre,
                            assets=[dict(name=name, id=i, state="uploaded",
                                         digest="sha256:"+hashlib.sha256(payload).hexdigest())
                                    for i, (name, payload) in enumerate([
                                        ("get-oikela.sh", launcher),
                                        ("oikela-"+tag[1:]+"-linux-amd64.tar.gz", b"kit")], 1)])

            def run(*args):
                result = subprocess.run(["bash", ROOT/"bootstrap/select.sh", *args], cwd=work,
                                        env=dict(os.environ, PATH=temp+":"+os.environ["PATH"],
                                                 GH_TOKEN="fixture", OIKELA_PUBLIC="0"), capture_output=True)
                return result.returncode

            new = release("v0.3.0-rc.10", True)
            (work/"list").write_text(json.dumps([release("v0.3.0-rc.9", True), new, dict(new, draft=True, tag_name="v0.4.0-rc.1")]))
            (work/"exact").write_text(json.dumps(new))
            (work/"latest").write_text(json.dumps(new))
            self.assertNotEqual(run(), 0)
            self.assertNotEqual(run("v0.3.0-rc.01"), 0)
            self.assertFalse((work/"ran").exists())
            for selection in ("prerelease", new["tag_name"]):
                self.assertEqual(run(selection, "--verify-only"), 0)
                (work/"ran").unlink()
            (work/"latest").write_text(json.dumps(release("v0.2.0", False)))
            self.assertEqual(run("stable", "--verify-only"), 0)
            (work/"ran").unlink()
            (work/"archive").write_bytes(b"damaged")
            self.assertNotEqual(run("prerelease", "--verify-only"), 0)
            self.assertFalse((work/"ran").exists())
