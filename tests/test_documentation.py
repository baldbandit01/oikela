"""Check relative file links in maintained guides without contacting external sites."""
from pathlib import Path
import re
import unittest
from urllib.parse import unquote, urlsplit

ROOT = Path(__file__).resolve().parents[1]


class GuideLinks(unittest.TestCase):
    def test_alpha_download_paths(self):
        guide = (ROOT/"docs/prerelease.md").read_text(encoding="utf-8")
        details = (ROOT/"docs/prerelease-details.md").read_text(encoding="utf-8")
        setup = (ROOT/"cmd/oikela-setup/main.go").read_text(encoding="utf-8")
        notes = (ROOT/".github/alpha.md").read_text(encoding="utf-8")
        for name in ("Oikela-Setup.exe", "oikela-setup-linux-amd64"):
            for text in (guide, details, notes):
                self.assertIn(name, text)
        for label in ("Experimental", "Exact version", "Private development download?"):
            self.assertIn(label, guide)
            self.assertIn(label, setup)
        self.assertIn("prerelease-details.md", guide)
        self.assertIn("prerelease.md", details)
        self.assertIn("-public -verify-only", details)
        self.assertNotRegex(guide, r"v[0-9]+[.][0-9]+[.][0-9]+-alpha[.][0-9]+")
        self.assertNotIn("```", guide)
        self.assertIn("v@VERSION@/docs/prerelease.md", notes)

    def test_files(self):
        for guide in [*ROOT.glob("*.md"), *(ROOT / "docs").rglob("*.md")]:
            for url in re.findall(r'\]\(([^\s)]+)\)', guide.read_text()):
                link = urlsplit(url)
                if not link.scheme and link.path:
                    target = (guide.parent / unquote(link.path)).resolve()
                    self.assertTrue(target.is_relative_to(ROOT) and target.exists(), f"{guide}: {url}")
