"""Check each choice independently in the offline setup rehearsal."""

import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

from lab import access_walkthrough as exercise


@patch("builtins.print")
class Walkthrough(unittest.TestCase):
    def test_independent_choices(self, _print):
        for initial, public in [(["1"], False), (["2", ""], False), (["2", "OPEN"], True)]:
            for choice, expected in enumerate(["home network", "approved devices", "sign-in"], 1):
                with self.subTest(initial=initial, choice=choice), TemporaryDirectory() as root:
                    record = Path(root) / "progress.json"
                    with patch("builtins.input", side_effect=initial):
                        exercise.start(record)
                    saved = json.loads(record.read_text())
                    self.assertEqual("internet" in saved["route"], public)
                    with patch("builtins.input", side_effect=["2"]):
                        self.assertFalse(exercise.resume(record))
                    self.assertEqual(json.loads(record.read_text()), dict(saved, route="Closed"))
                    with patch("builtins.input", side_effect=["1", str(choice)]):
                        self.assertTrue(exercise.resume(record))
                    final = json.loads(record.read_text())
                    self.assertEqual(final["route"], "Closed")
                    self.assertEqual(final["step"], "Complete")
                    self.assertIn(expected, final["home"])
