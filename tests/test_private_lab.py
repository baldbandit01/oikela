"""Exercise the actual Bash allocation and EXIT trap with no host tools."""
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[1]
STUB = """#!/bin/bash
set -eu
case ${0##*/} in
  hostname) echo worker ;;
  id) echo 0 ;;
  mktemp) echo "$state/work.fixture" ;;
  rm) [[ $2 == -- && $3 == "$state/work.fixture" ]] && echo cleared >> "$state/events" ;;
  stat)
    name=${!#}
    name=${name##*/}
    if [[ $mode == unreadable && $name == oikela-nat-fixture ]]; then exit 1; fi
    read -r identity < "$state/$name"
    echo "$identity" ;;
  ip)
    case "$1 $2" in
      'netns add')
        set -C
        echo new > "$state/$3"
        if [[ $mode == add-interrupted && $3 == oikela-nat-fixture ]]; then kill -TERM "$PPID"; fi ;;
      'netns del')
        echo "delete $3" >> "$state/events"
        if [[ ( $mode == denied || $mode == cleanup ) && $3 == oikela-nat-fixture ]]; then exit 1; fi
        echo deleted > "$state/$3" ;;
      '-n oikela-nat-fixture')
        if [[ $mode == interrupted ]]; then kill -TERM "$PPID"; fi ;;
      '-n oikela-relay-fixture')
        if [[ $mode == reused ]]; then echo foreign > "$state/oikela-nat-fixture"; fi
        if [[ $mode != complete && $mode != cleanup ]]; then exit 7; fi ;;
      '-n oikela-home-fixture'|'-n oikela-device-fixture'|'-n oikela-rogue-fixture') ;;
      *) exit 80 ;;
    esac ;;
  *) exit 81 ;;
esac
"""


@unittest.skipUnless(shutil.which("bash") and Path("/bin/bash").exists(), "requires Bash")
class PrivateLab(unittest.TestCase):
    def exercise(self, mode, expected):
        with tempfile.TemporaryDirectory() as tmp:
            state = Path(tmp)
            for name in ("ip", "id", "stat", "hostname", "mktemp", "rm"):
                tool = state / name
                tool.write_text(STUB)
                tool.chmod(0o700)
            support = state / "support"
            support.write_text("support\n")
            nat = state / "oikela-nat-fixture"
            if mode == "collision":
                nat.write_text("foreign\n")
            script = ROOT / "tests/lab/private-remote-access.sh"
            # Stop before link configuration to exercise a successful EXIT.
            if mode in ("complete", "cleanup"):
                setup, marker, _ = script.read_text().partition("\nlink() {")
                self.assertTrue(marker)
                script = state / "setup.sh"
                script.write_text(setup + "\nexit 0\n")
            result = subprocess.run(
                ["/bin/bash", script], cwd=ROOT,
                env={"PATH": tmp, "state": tmp, "mode": mode, "OIKELA_QUALIFICATION_HOST": "worker"},
                capture_output=True, text=True, timeout=10,
            )
            self.assertEqual(result.returncode == 0, mode == "complete", result.stderr)
            self.assertEqual((state / "events").read_text().splitlines(),
                             [f"delete oikela-{name}-fixture" for name in expected] + ["cleared"])
            self.assertEqual(support.read_text(), "support\n")
            self.assertEqual((state / "oikela-home-fixture").read_text(), "deleted\n")
            if mode in ("collision", "reused"):
                self.assertEqual(nat.read_text(), "foreign\n")
            if mode in ("cleanup", "denied", "unreadable", "add-interrupted"):
                self.assertEqual(nat.read_text(), "new\n")
            if mode in ("cleanup", "denied", "unreadable", "reused", "add-interrupted", "collision"):
                self.assertIn("Cleanup unresolved for oikela-nat-fixture", result.stderr)
            if mode == "failure":
                self.assertEqual(result.returncode, 7)

    def test_partial_allocation(self):
        self.exercise("failure", ["relay", "nat", "home"])

    def test_existing_namespace(self):
        self.exercise("collision", ["home"])

    def test_replaced_namespace(self):
        self.exercise("reused", ["relay", "home"])

    def test_failed_identity_read(self):
        self.exercise("unreadable", ["home"])

    def test_denied_cleanup_continues(self):
        self.exercise("denied", ["relay", "nat", "home"])

    def test_term_during_setup(self):
        self.exercise("interrupted", ["nat", "home"])

    def test_term_immediately_after_add(self):
        self.exercise("add-interrupted", ["home"])

    def test_successful_setup_and_cleanup(self):
        self.exercise("complete", ["rogue", "device", "relay", "nat", "home"])

    def test_cleanup_failure_overrides_success(self):
        self.exercise("cleanup", ["rogue", "device", "relay", "nat", "home"])
