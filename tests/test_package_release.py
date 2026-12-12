"""Guard version policy and fail closed before building or overwriting assets."""
import importlib.util
from pathlib import Path
import re
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location("packaging_script", ROOT / "bootstrap/package_release.py")
packager = importlib.util.module_from_spec(spec)
spec.loader.exec_module(packager)


class ReleaseTest(unittest.TestCase):
    def test_stable_and_numbered_prerelease(self):
        for version in ("0.10.0", "1.2.3", "0.10.0-rc.1", "1.0.0-beta.0", "0.4.0-alpha.10"):
            self.assertTrue(re.fullmatch(packager.VERSION, version))
            self.assertEqual(bool(re.fullmatch(packager.STABLE, version)), "-" not in version)
        for version in ("01.2.3", "v1.2.3", "1.2.3-rc.01", "1.2.3/untrusted", "1.2", "latest", "1.0.0\n"):
            self.assertFalse(re.fullmatch(packager.VERSION, version))

    def test_refuse_replacement_and_wrong_revision(self):
        with tempfile.TemporaryDirectory() as tmp:
            target = Path(tmp) / "assets"
            notes = Path(tmp) / "notes"
            notes.write_text("fixture")
            cmd = ["bash", ROOT / "bootstrap/package-release.sh", "--version", "0.90.1",
                   "--revision", "0"*40, "--notes", notes, "--output-dir", target]
            failed = subprocess.run(cmd, capture_output=True)
            self.assertNotEqual(failed.returncode, 0)
            self.assertFalse(target.exists())
            target.mkdir()
            (target / "keep").write_text("immutable")
            failed = subprocess.run(cmd, capture_output=True)
            self.assertIn(b"new output directory", failed.stderr)
            self.assertEqual((target / "keep").read_text(), "immutable")
