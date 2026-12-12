"""Check relative file links in maintained guides without contacting external sites."""
from pathlib import Path
import re
import unittest
from urllib.parse import unquote, urlsplit

ROOT = Path(__file__).resolve().parents[1]


class GuideLinks(unittest.TestCase):
    def test_files(self):
        for guide in [*ROOT.glob("*.md"), *(ROOT / "docs").rglob("*.md")]:
            for url in re.findall(r'\]\(([^\s)]+)\)', guide.read_text()):
                link = urlsplit(url)
                if not link.scheme and link.path:
                    target = (guide.parent / unquote(link.path)).resolve()
                    self.assertTrue(target.is_relative_to(ROOT) and target.exists(), f"{guide}: {url}")
