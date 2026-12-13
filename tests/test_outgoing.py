import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

from engineering.check_outgoing import check


class OutgoingIdentity(unittest.TestCase):
    def test_full_range(self):
        profile = {"login": "fixture", "id": 42}
        safe = "42+fixture@users.noreply.github.com"
        other = "person@example.invalid"
        with tempfile.TemporaryDirectory() as folder, patch.dict(os.environ, {
            "GIT_AUTHOR_NAME": "Fixture", "GIT_COMMITTER_NAME": "Fixture",
            "GIT_AUTHOR_EMAIL": safe, "GIT_COMMITTER_EMAIL": safe,
            "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.devnull,
        }):
            previous = Path.cwd()
            try:
                os.chdir(folder)
                subprocess.run(["git", "init", "-q"], check=True)

                def commit(message):
                    subprocess.run(["git", "commit", "-qm", message, "--allow-empty"], check=True)

                commit("base")
                commit("safe")
                check(profile, "HEAD~1")
                with patch.dict(os.environ, GIT_COMMITTER_EMAIL=other):
                    with self.assertRaises(SystemExit):
                        check(profile, "HEAD~1")
                    commit("mixed")
                commit("safe tip")
                with self.assertRaises(SystemExit):
                    check(profile, "HEAD~3")
                commit(f"synthetic\n\nCo-authored-by: Fixture <{other}>")
                with self.assertRaises(SystemExit):
                    check(profile, "HEAD~1")
                with patch.dict(os.environ, GIT_AUTHOR_EMAIL=other):
                    commit("other author")
                with self.assertRaises(SystemExit):
                    check(profile, "HEAD~1")
            finally:
                os.chdir(previous)
