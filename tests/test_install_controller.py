import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[1]
WRAPPER = ROOT / "bootstrap/install-controller.sh"
APPROVAL = "e" * 64


class InstallControllerTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory(prefix="oikela-wrapper-test-")
        self.addCleanup(temp.cleanup)
        self.directory = Path(temp.name)
        self.binary = self.directory / "fixture binary"
        self.binary.write_text(
            '#!/bin/bash\n'
            'printf "%s\\n" "$*" >> "$TEST_CALLS"\n'
            'if [[ " $* " == *" --approve "* ]]; then echo "mock create stopped"; exit; fi\n'
            'printf \'{\\n  "seed_image_sha512": "%s",\\n  "approval_sha256": "%s"\\n}\\n\' '
            '"$TEST_SEED_HASH" "$TEST_APPROVAL"\n'
        )
        self.image = self.directory / "fixture seed"
        self.image.write_bytes(b"mock seed, not a real disk image")
        self.calls = self.directory / "calls"
        self.curls = self.directory / "curls"
        curl = self.directory / "curl"
        curl.write_text(
            '#!/bin/bash\nset -eu\n'
            'printf "%s\\n" "$*" >> "$TEST_CURLS"\n'
            'while (( $# )); do\n'
            '  case "$1" in --output) path=$2; shift;; --url) url=$2; shift;; esac\n'
            '  shift\n'
            'done\n'
            'case "$url" in\n'
            '  https://forgejo.test/oikela) cp -- "$TEST_BINARY" "$path";;\n'
            '  https://debian.test/seed) cp -- "$TEST_IMAGE" "$path";;\n'
            '  *) exit 99;;\n'
            'esac\n'
        )
        curl.chmod(0o700)
        self.binary_hash = self.hash(self.binary, "sha256")
        self.image_hash = self.hash(self.image, "sha512")
        self.env = dict(os.environ, PATH=f"{self.directory}:{os.environ['PATH']}",
                        TMPDIR=str(self.directory), TEST_CALLS=str(self.calls),
                        TEST_CURLS=str(self.curls), TEST_BINARY=str(self.binary),
                        TEST_IMAGE=str(self.image), TEST_SEED_HASH=self.image_hash,
                        TEST_APPROVAL=APPROVAL)
        self.inputs = []
        for flag in ("inventory", "snapshot", "public-key"):
            path = self.directory / flag
            path.touch()
            self.inputs += [f"--{flag}", str(path)]

    @staticmethod
    def hash(path, algorithm):
        return hashlib.new(algorithm, path.read_bytes()).hexdigest()

    def run_install(self, *extra, binary=None, image=None, binary_hash=None, seed_hash=None):
        return subprocess.run([
            "bash", str(WRAPPER), *(binary or ["--binary", str(self.binary)]),
            *(image or ["--image", str(self.image)]),
            "--binary-sha256", binary_hash or self.binary_hash,
            "--image-sha512", seed_hash or self.image_hash,
            "--revision", "a" * 40, *self.inputs, *extra,
        ], env=self.env, capture_output=True, text=True, check=False)

    def test_staged_preview_does_not_download_or_apply(self):
        result = self.run_install()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(json.loads(result.stdout)["approval_sha256"], APPROVAL)
        self.assertFalse(self.curls.exists())
        self.assertNotIn("--approve", self.calls.read_text())
        self.assertEqual(list(self.directory.glob("oikela-install.*")), [])

    def test_bad_binary_is_never_executed(self):
        result = self.run_install(binary_hash="b" * 64)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("sha256sum mismatch", result.stderr)
        self.assertFalse(self.calls.exists())

    def test_bad_image_stops_before_preview(self):
        result = self.run_install(seed_hash="c" * 128)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("sha512sum mismatch", result.stderr)
        self.assertFalse(self.calls.exists())

    def test_mismatched_inventory_seed_stops_before_apply(self):
        self.env["TEST_SEED_HASH"] = "c" * 128
        result = self.run_install("--approve", APPROVAL)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("inventory plan", result.stderr)
        self.assertNotIn("--approve", self.calls.read_text())

    def test_wrong_approval_stops_before_apply(self):
        result = self.run_install("--approve", "d" * 64)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("does not match the current plan", result.stderr)
        self.assertNotIn("--approve", self.calls.read_text())

    def test_explicit_matching_approval_delegates_once_to_mock(self):
        result = self.run_install("--approve", APPROVAL)
        self.assertEqual(result.returncode, 0, result.stderr)
        preview, apply = self.calls.read_text().splitlines()
        self.assertNotIn("--approve", preview)
        self.assertEqual(apply, f"{preview} --approve {APPROVAL} --image {self.image}")

    def test_https_downloads_with_stub_then_checks_digest(self):
        result = self.run_install(binary=["--binary-url", "https://forgejo.test/oikela"],
                                  image=["--image-url", "https://debian.test/seed"])
        self.assertEqual(result.returncode, 0, result.stderr)
        curl_calls = self.curls.read_text().splitlines()
        self.assertEqual(len(curl_calls), 2)
        self.assertTrue(all("--proto =https --proto-redir =https" in c for c in curl_calls))

    def test_non_https_is_rejected_without_curl(self):
        result = self.run_install(binary=["--binary-url", "http://forgejo.test/oikela"])
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("require HTTPS", result.stderr)
        self.assertFalse(self.curls.exists())


if __name__ == "__main__":
    unittest.main()
