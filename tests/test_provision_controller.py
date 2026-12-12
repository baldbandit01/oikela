import hashlib
import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

from bootstrap.provision_controller import apply, review


ROOT = Path(__file__).resolve().parents[1]
KEY = "ssh-ed25519 AAAA example\n"
IMAGE = b"synthetic image bytes"


class ProvisionControllerTest(unittest.TestCase):
    def setUp(self):
        self.inventory = json.loads((ROOT / "inventory/examples/proxmox-controller.json").read_text())
        self.inventory["seed_image_sha512"] = hashlib.sha512(IMAGE).hexdigest()
        snapshot = json.loads((ROOT / "tests/fixtures/proxmox-snapshot.json").read_text())
        with patch("bootstrap.provision_controller.subprocess.run") as check_key:
            check_key.return_value.returncode = 0
            self.reviewed = review(self.inventory, "a" * 40, snapshot, KEY)
        self.calls = []

    def run_command(self, command, **kwargs):
        self.calls.append(command)
        output = ""
        if command[:2] == ["qemu-img", "info"]:
            output = json.dumps({"format": "qcow2", "virtual-size": 3 * 1024**3})
            self.assertEqual(Path(command[-1]).read_bytes(), IMAGE)
        if command[:2] == ["qm", "status"]:
            output = "status: stopped\n"
        return subprocess.CompletedProcess(command, 0, stdout=output)

    def perform(self, image, approval=None):
        with tempfile.TemporaryDirectory() as work:
            path = Path(work) / "seed.qcow2"
            path.write_bytes(image)
            apply(self.reviewed, self.inventory, KEY, path,
                  approval or self.reviewed["approval_sha256"],
                  run=self.run_command, hostname=lambda: "example-pve")

    def test_creates_one_stopped_vm_without_template(self):
        self.assertEqual(self.reviewed["commands"][0][3:5], ["--name", "oikela-controller"])
        self.perform(IMAGE)
        self.assertEqual([command[:2] for command in self.calls], [
            ["qemu-img", "info"], ["pvesh", "get"], ["qm", "create"],
            ["qm", "set"], ["qm", "set"], ["qm", "set"], ["qm", "disk"], ["qm", "status"],
        ])
        self.assertTrue(all(command[2] == "110" for command in self.calls if command[0] == "qm" and command[1] != "disk"))
        self.assertEqual(self.calls[-2], ["qm", "disk", "resize", "110", "scsi0", "16G"])

    def test_bad_approval_and_wrong_image_fail_before_proxmox_calls(self):
        with self.assertRaisesRegex(ValueError, "approval digest"):
            self.perform(IMAGE, "wrong")
        with self.assertRaisesRegex(ValueError, "reviewed SHA-512"):
            self.perform(b"different image")
        self.assertEqual(self.calls, [])

    def test_failed_live_id_check_stops_before_create(self):
        original_run = self.run_command

        def fail_collision(command, **kwargs):
            if command[0] == "pvesh":
                raise subprocess.CalledProcessError(1, command)
            return original_run(command, **kwargs)

        self.run_command = fail_collision
        with self.assertRaises(subprocess.CalledProcessError):
            self.perform(IMAGE)
        self.assertEqual([command[0] for command in self.calls], ["qemu-img"])
