import importlib.util
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

spec = importlib.util.spec_from_file_location(
    "enrollment", Path(__file__).parents[1] / "bootstrap/enroll-workload.py"
)
enrollment = importlib.util.module_from_spec(spec)
spec.loader.exec_module(enrollment)


class EnrollmentTest(unittest.TestCase):
    def test_enrollment_and_permission_failure(self):
        review = {
            "approval_sha256": "approved",
            "target": {"vmid": 9913},
            "grants": [{"path": "/vms/9913", "privileges": ["VM.Audit"]}],
        }
        for bad_permissions in (False, True):
            calls = []

            def fake(*args):
                calls.append(args)
                if args[0] == "pvesh":
                    return "9913"
                if args[1:4] == ("user", "token", "add"):
                    return json.dumps({"full-tokenid": "oikela-job-9913@pve!workload", "value": "synthetic"})
                if args[1:4] == ("user", "token", "permissions"):
                    return json.dumps({"/vms/9913": {"VM.Audit": 1},
                                       **({"/": {"Sys.Modify": 1}} if bad_permissions else {})})
                return ""

            with tempfile.TemporaryDirectory() as directory, patch.object(enrollment, "run", fake):
                destination = Path(directory) / "credential"
                if bad_permissions:
                    with self.assertRaises(RuntimeError):
                        enrollment.enroll(review, "approved", destination)
                    self.assertFalse(destination.exists())
                    self.assertIn(("pveum", "user", "delete", "oikela-job-9913@pve"), calls)
                else:
                    enrollment.enroll(review, "approved", destination)
                    self.assertEqual(destination.stat().st_mode & 0o777, 0o600)
                    self.assertEqual(destination.read_text(), "oikela-job-9913@pve!workload=synthetic\n")

    def test_wrong_approval(self):
        with patch.object(enrollment, "run") as command:
            with self.assertRaises(ValueError):
                enrollment.enroll({"approval_sha256": "approved"}, "wrong", None)
            command.assert_not_called()

    def test_revoke_removes_only_confirmed_job_resources_and_is_retryable(self):
        review = {
            "target": {"vmid": 9913},
            "grants": [{"path": "/vms/9913", "privileges": ["VM.Audit"]}],
        }
        user = "oikela-job-9913@pve"
        token = f"{user}!workload"
        role = "OikelaJob9913Scope0"
        rows = [
            {"path": "/vms/9913", "roleid": role, "type": "user", "ugid": user},
            {"path": "/vms/9913", "roleid": role, "type": "token", "ugid": token},
            {"path": "/vms/9999", "roleid": "Unrelated", "type": "user", "ugid": "other@pve"},
        ]
        users = {user, "other@pve"}
        roles = {role, "Unrelated"}
        tokens = {"workload"}
        fail_once = True

        def fake(*args):
            nonlocal fail_once
            if args[1:3] == ("acl", "list"):
                return json.dumps(rows)
            if args[1:3] == ("acl", "delete"):
                rows[:] = [row for row in rows if row["ugid"] != args[5]]
            elif args[1:3] == ("user", "list"):
                return json.dumps([{"userid": name} for name in users])
            elif args[1:4] == ("user", "token", "list"):
                return json.dumps([{"tokenid": name} for name in tokens])
            elif args[1:4] == ("user", "token", "remove"):
                tokens.remove(args[5])
            elif args[1:3] == ("user", "delete"):
                users.remove(args[3])
            elif args[1:3] == ("role", "list"):
                return json.dumps([{"roleid": name} for name in roles])
            elif args[1:3] == ("role", "delete"):
                if fail_once:
                    fail_once = False
                    raise RuntimeError("interrupted")
                roles.remove(args[3])
            else:
                self.fail(f"unexpected command {args}")
            return ""

        with tempfile.TemporaryDirectory() as directory, patch.object(enrollment, "run", fake):
            destination = Path(directory) / "credential"
            destination.write_text(f"{token}=synthetic\n")
            with self.assertRaises(RuntimeError):
                enrollment.revoke(review, destination)
            self.assertTrue(destination.exists())
            enrollment.revoke(review, destination)
            self.assertFalse(destination.exists())
        self.assertEqual(users, {"other@pve"})
        self.assertEqual(roles, {"Unrelated"})
        self.assertEqual([row["ugid"] for row in rows], ["other@pve"])
        self.assertEqual(tokens, set())
