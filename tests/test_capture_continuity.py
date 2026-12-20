"""Synthetic guest. No Docker daemon, household or external network."""
import hashlib
import json
import random
from http.client import HTTPConnection
from http.server import BaseHTTPRequestHandler, HTTPServer
import threading
import io
import os
from pathlib import Path
import signal
import subprocess
import tarfile
import tempfile
import time
import unittest


SCRIPT = (Path(__file__).parents[1] / "internal/resident/home_capture.sh").read_text()
CONTAINER = "a" * 64
DOCKER = r"""#!/bin/bash
set -eu
echo "$*" >>events
case "$*" in
  *"ps -a -q immich-server") cat container;;
  inspect*RestartPolicy*) cat policy;;
  inspect*StartedAt*) echo "$(cat state) $(cat generation)";;
  inspect*) cat state;;
  "update --restart="*)
    test "$3" = "$(cat container)"
    test ! -e update-failed
    echo "${2#--restart=}" >policy;;
  "stop -t 20 "*)
    test "$4" = "$(cat container)"
    echo exited >state
    if test -e ambiguous; then exit 1; fi;;
  "start "*)
    test "$2" = "$(cat container)"
    if test -e unavailable; then exit 1; fi
    if test -e fail-once; then rm fail-once; exit 1; fi
    echo running >state;;
  *"pg_dump -U postgres"*)
    if test -e broken; then exit 1; fi
    if test -e stall; then touch paused; while test -e stall; do sleep 0.1; done; fi
    echo PGDMP;;
  *"pg_dump -U zitadel"*) echo PGDMP;;
  *"pg_restore --list") grep -q PGDMP;;
  *) exit 2;;
esac
"""


class CaptureContinuity(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.script = SCRIPT
        for prefix in ["/opt", "/var/tmp", "/etc/systemd/system",
                       "/var/lib/docker/volumes/oikela-identity_bootstrap/_data"]:
            self.script = self.script.replace(prefix, temp.name)
        self.home = self.root / "oikela-household"
        self.home.mkdir()
        for name in ("compose.yaml compose.access.yaml .env .photos-admin.json "
                     "photos-config.json oauth-ca.pem library/old identity/compose.yaml "
                     "identity/.env identity/routes.yaml identity/ca.pem identity/tls.pem "
                     "identity/tls.key ../login-client.pat ../oikela-home-portal/config.json "
                     "../oikela-home-portal/oikela ../oikela-home-portal.service").split():
            self.write(name, "original")
        for name in ["operation", "../oikela-home-portal/operation"]:
            self.write(name, "workload")
        (self.home / "database").mkdir()
        self.write("state", "running")
        self.write("container", CONTAINER)
        self.write("policy", "always")
        self.write("generation", "first")
        self.write("docker", DOCKER).chmod(0o700)
        self.write("curl", '#!/bin/bash\ngrep -q running state && echo pong\n').chmod(0o700)
        self.write("../unrelated", "preserve")

    def write(self, name, value=""):
        path = self.home / name
        path.parent.mkdir(exist_ok=True, parents=True)
        path.write_text(value)
        return path

    def start(self, profile="core-with-photos-v1"):
        return subprocess.Popen(
            ["bash", "-c", self.script], cwd=self.home, start_new_session=True,
            stdout=subprocess.PIPE, stderr=subprocess.PIPE,
            env=dict(PATH=f"{self.home}:/usr/bin:/bin", OIKELA_WORKLOAD="workload",
                     OIKELA_CAPTURE="b"*24, OIKELA_ARCHIVE_PROFILE=profile))

    def run_capture(self, profile="core-with-photos-v1", success=True):
        with self.start(profile) as proc:
            data, error = proc.communicate(timeout=15)
            self.assertEqual(proc.returncode == 0, success, error)
            if success:
                with tarfile.open(fileobj=io.BytesIO(data)) as archive:
                    return {f.name: archive.extractfile(f).read()
                            for f in archive if f.isfile()}

    def wait_for(self, condition):
        end = time.monotonic() + 8
        while not condition():
            if time.monotonic() >= end:
                self.fail("guest state did not converge")
            time.sleep(.02)

    def member_fixture(self):
        home = self.home

        class Member(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def do_POST(self):
                if self.headers.get("Authorization") != "Bearer synthetic":
                    self.send_error(401)
                    return
                if self.path != "/new" or (home / "state").read_text().strip() != "running":
                    self.send_error(503)
                    return
                (home / "library/new").write_bytes(b"modified")
                self.send_response(204)
                self.end_headers()

            def do_GET(self):
                if self.headers.get("Authorization") != "Bearer synthetic":
                    self.send_error(401)
                    return
                if self.path == "/core":
                    data = (home / "identity/routes.yaml").read_bytes()
                elif self.path == "/new" and (home / "state").read_text().strip() == "running":
                    data = (home / "library/new").read_bytes()
                else:
                    self.send_error(503)
                    return
                self.send_response(200)
                self.end_headers()
                self.wfile.write(data)

        server = HTTPServer(("127.0.0.1", 0), Member)
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)

        def read(path, auth=True, method="GET"):
            client = HTTPConnection(*server.server_address, timeout=2)
            try:
                headers = {"Authorization": "Bearer synthetic"} if auth else {}
                client.request(method, path, headers=headers)
                response = client.getresponse()
                return response.status, response.read()
            finally:
                client.close()
        return read

    def test_worker_group_loss(self):
        read = self.member_fixture()
        a = self.run_capture()
        self.write("library/new", "Saturday")
        stall = self.write("stall")
        self.write("fail-once")
        started = time.monotonic()
        with self.start() as worker:
            try:
                self.wait_for((self.home / "paused").exists)
                self.assertEqual((self.home / "state").read_text().strip(), "exited")
                self.assertEqual(read("/core"), (200, b"original"))
                self.assertEqual(read("/new")[0], 503)
                intent = self.home / ".backup-resume"
                self.assertEqual(intent.read_text().splitlines(),
                                 ["workload", "b"*24, CONTAINER, "running first", "stop-and-resume"])
                self.run_capture(success=False)
            finally:
                lost = time.monotonic()
                os.killpg(worker.pid, signal.SIGKILL)
                worker.communicate(timeout=12)
        self.wait_for(lambda: (self.home / "state").read_text().strip() == "running")
        self.wait_for(lambda: not list(self.root.glob("oikela-capture.*")))
        self.assertFalse((self.home / ".backup-resume").exists())
        self.assertEqual((self.root / "unrelated").read_text(), "preserve")
        self.assertEqual(read("/new", False)[0], 401)
        self.assertEqual(read("/new"), (200, b"Saturday"))
        recovered = time.monotonic()
        self.assertLess(recovered - lost, 120)
        if os.getenv("OIKELA_TIMING"):
            print(f"Synthetic capture through authenticated read {recovered-started:.3f}s, "
                  f"worker loss through read {recovered-lost:.3f}s, pipe EOF with no lease wait")
        self.assertNotIn("library/new", a)
        self.assertEqual(a["library/old"], b"original")
        stall.unlink()
        c = self.run_capture()
        for key, expected in [("library/old", b"original"), ("library/new", b"Saturday")]:
            self.assertEqual(hashlib.sha256(c[key]).digest(), hashlib.sha256(expected).digest())

    def test_replacement_upgrade_and_later_owner_stop(self):
        for field, value in [("container", "d"*64), ("generation", "new-start"),
                             ("operation", "replacement")]:
            with self.subTest(field=field):
                self.write("state", "running")
                self.write("container", CONTAINER)
                self.write("operation", "workload")
                self.write("generation", "first")
                self.write("events")
                self.write("stall")
                (self.home / "paused").unlink(missing_ok=True)
                with self.start() as worker:
                    try:
                        self.wait_for((self.home / "paused").exists)
                        self.write(field, value)
                    finally:
                        os.killpg(worker.pid, signal.SIGKILL)
                        worker.communicate(timeout=12)
                self.wait_for(lambda: not list(self.root.glob("oikela-capture.*")))
                self.assertNotIn("start ", (self.home / "events").read_text())

    def test_failed_recovery_is_distinct(self):
        self.write("unavailable")
        with self.start() as worker:
            worker.communicate(timeout=12)
            self.assertEqual(worker.returncode, 75)
        self.assertEqual((self.home / "state").read_text().strip(), "exited")

        self.assertIn(CONTAINER, (self.home / ".backup-resume").read_text())
        self.assert_core_after_failure()

    def control(self, action, token="", success=True):
        source = Path(__file__).parents[1] / "internal/resident/photos_owner.sh"
        script = source.read_text().replace("/opt/oikela-household", str(self.home))
        result = subprocess.run(
            ["bash", "-s"], cwd=self.home, input=script, text=True,
            capture_output=True, timeout=12,
            env=dict(PATH=f"{self.home}:/usr/bin:/bin", OIKELA_WORKLOAD="workload",
                     action=action, release=token, expected=CONTAINER))
        self.assertEqual(result.returncode == 0, success, result.stderr)
        return result.stdout.split()

    def test_durable_stop_during_pause(self):
        stall = self.write("stall")
        with self.start() as worker:
            try:
                self.wait_for((self.home / "paused").exists)
                self.control("stop")
                server, token, state = self.control("status")
                self.assertEqual((server, state), (CONTAINER, "stopped"))
                self.control("start", token, success=False)
            finally:
                os.killpg(worker.pid, signal.SIGKILL)
                worker.communicate(timeout=12)
        stall.unlink()
        self.wait_for(lambda: not list(self.root.glob("oikela-capture.*")))
        self.assertNotIn("start ", (self.home / "events").read_text())
        # A new process reads durable intent. Model daemon boot from policy.
        self.assertEqual((self.home / "policy").read_text().strip(), "no")
        self.run_capture(success=False)
        self.assertEqual(self.control("status"), [CONTAINER, token, "stopped"])
        self.control("stop")
        fresh = self.control("status")[1]
        self.assertNotEqual(fresh, token)
        self.control("start", token, success=False)
        self.write("unavailable")
        self.control("start", fresh, success=False)
        self.assertEqual(self.control("status")[2], "stopped")
        (self.home / "unavailable").unlink()
        self.control("start", fresh)
        self.assertEqual((self.home / "policy").read_text().strip(), "always")
        self.assertEqual(self.control("status"), [CONTAINER, "none", "available"])
        self.run_capture()

    def test_stop_fences_normal_completion(self):
        stall = self.write("stall")
        with self.start() as worker:
            try:
                self.wait_for((self.home / "paused").exists)
                self.control("stop")
            finally:
                stall.unlink()
                worker.communicate(timeout=12)
            self.assertEqual(worker.returncode, 76)
        self.assertEqual(self.control("status")[2], "stopped")
        self.assert_core_after_failure()

    def test_incomplete_stop_and_replacement(self):
        broken = self.write("update-failed")
        self.control("stop", success=False)
        self.assertEqual(self.control("status")[2], "pending")
        self.run_capture(success=False)
        broken.unlink()
        self.control("stop")
        token = self.control("status")[1]
        self.write("container", "d"*64)
        self.control("start", token, success=False)
        self.control("stop", success=False)
        self.assertNotIn("start ", (self.home / "events").read_text())

    def test_damaged_intent_never_grants_restart(self):
        self.write(".photos-owner-stop", "truncated")
        self.control("status", success=False)
        self.control("start", "a"*32, success=False)
        self.run_capture(success=False)
        self.assertNotIn("start ", (self.home / "events").read_text())
        self.assertNotIn("stop -t", (self.home / "events").read_text())

    def test_setup_retry_requires_existing_storage(self):
        script = (Path(__file__).parents[1] / "internal/photos/prepare.sh").read_text()
        script = script.replace("/opt/oikela-household", str(self.home))
        self.write("docker", "#!/bin/bash\necho \"$*\" >>events\n").chmod(0o700)
        self.write("df", "#!/bin/bash\necho 5000000000\n").chmod(0o700)
        for name in ("compose.yaml", "compose.access.yaml", ".env", "library/old", ".photos-admin.json"):
            (self.home / name).unlink()
        (self.home / "library").rmdir()
        (self.home / "database").rmdir()
        self.write("state", "running")

        def prepare(success):
            events = self.write("events")
            result = subprocess.run(["bash", "-c", script], cwd=self.home,
                                    capture_output=True, timeout=10,
                                    env=dict(PATH=f"{self.home}:/usr/bin:/bin", OIKELA_OPERATION="workload"))
            self.assertEqual(result.returncode == 0, success, result.stderr)
            if success:
                self.assertIn("compose up", events.read_text())
            else:
                self.assertEqual(events.read_text(), "")

        prepare(True)
        self.write("library/old", "untouched")
        for name in ("library", "database", ".env"):
            with self.subTest(name=name):
                path = self.home / name
                offline = path.rename(self.home / ("offline-" + name))
                prepare(False)
                self.assertFalse(path.exists())
                path.symlink_to(offline)
                prepare(False)
                path.unlink()
                offline.rename(path)
                prepare(True)
                self.assertEqual((self.home / "library/old").read_text(), "untouched")
        (self.home / "compose.yaml").unlink()
        prepare(False)
        self.assertFalse((self.home / "compose.yaml").exists())

    def test_connect_checks_storage_before_owner_setup(self):
        script = (Path(__file__).parents[1] / "internal/photos/connect.sh").read_text()
        script = script.replace("/opt/oikela-household", str(self.home))
        new = self.write(".photos-admin.json.new", "unused")
        (self.home / "database").rename(self.home / "offline")
        result = subprocess.run(["bash", "-c", script], cwd=self.home,
                                capture_output=True, timeout=10,
                                env=dict(PATH=f"{self.home}:/usr/bin:/bin", OIKELA_OPERATION="workload"))
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(new.read_text(), "unused")
        self.assertFalse((self.home / "events").exists())

    def test_storage_loss_during_capture_blocks_restart(self):
        stall = self.write("stall")
        with self.start() as worker:
            try:
                self.wait_for((self.home / "paused").exists)
                (self.home / "library").rename(self.home / "offline")
                (self.home / "library").mkdir()
            finally:
                stall.unlink()
                worker.communicate(timeout=12)
            self.assertEqual(worker.returncode, 75)
        self.assertNotIn("start ", (self.home / "events").read_text())
        self.assertIn(CONTAINER, (self.home / ".backup-resume").read_text())
        self.assertEqual(list((self.home / "library").iterdir()), [])
        self.assertEqual((self.home / "offline/old").read_text(), "original")
        self.assert_core_after_failure()

    def test_missing_storage_allows_stop_but_denies_start(self):
        library = self.home / "library"
        offline = library.rename(self.home / "offline")
        events = self.write("events")
        self.run_capture(success=False)
        self.assertNotIn("stop -t", events.read_text())
        self.control("stop")
        token = self.control("status")[1]
        self.control("start", token, success=False)
        library.symlink_to(offline)
        self.control("start", token, success=False)
        self.assertEqual(self.control("status")[2], "stopped")
        library.unlink()
        offline.rename(library)
        self.control("start", token)
        self.assertEqual(self.run_capture()["library/old"], b"original")

    def test_setup_retry_respects_owner_stop(self):
        self.control("stop")
        for name in ("prepare.sh", "connect.sh"):
            source = Path(__file__).parents[1] / "internal/photos" / name
            script = source.read_text().replace("/opt/oikela-household", str(self.home))
            # Only execute the prefix before the first application mutation.
            prefix = script.split("if [ ! -e", 1)[0]
            self.assertIn("photos-owner-stop", prefix)
            result = subprocess.run(["bash", "-c", prefix], cwd=self.home,
                                    env=dict(PATH="/usr/bin:/bin", OIKELA_OPERATION="workload"))
            self.assertNotEqual(result.returncode, 0)

    def test_owner_stop(self):
        self.write("state", "exited")
        self.run_capture(success=False)
        self.assertNotIn("start ", (self.home / "events").read_text())

    def test_guard_timeout_denies_late_success(self):
        # Shorten only the clock for the synthetic lease. The original
        # producer remains alive after the guard has recovered the service.
        self.script = self.script.replace("read -r -t 2700", "read -r -t 1")
        stall = self.write("stall")
        with self.start() as worker:
            try:
                self.wait_for((self.home / "paused").exists)
                self.wait_for(lambda: (self.home / "state").read_text().strip() == "running")
                self.assertIsNone(worker.poll())
                self.wait_for(lambda: not (self.home / ".backup-resume").exists())
                self.run_capture(success=False)
            finally:
                stall.unlink()
                worker.communicate(timeout=12)
            self.assertNotEqual(worker.returncode, 0)

    def test_ambiguous_stop(self):
        self.write("ambiguous")
        self.run_capture(success=False)
        self.assertEqual((self.home / "state").read_text().strip(), "running")

    def test_explicit_core_after_photos_failure(self):
        self.write("broken")
        self.run_capture(success=False)
        self.assert_core_after_failure()

    def test_restart_failure_still_allows_explicit_core(self):
        self.write("unavailable")
        self.write("sleep", "#!/bin/bash\nexit 0\n").chmod(0o700)
        self.run_capture(success=False)
        intent = self.home / ".backup-resume"
        before = intent.read_bytes()
        self.assert_core_after_failure()
        self.assertEqual(intent.read_bytes(), before)
        self.assertEqual((self.home / "state").read_text().strip(), "exited")

    def test_stall_at_next_core_request(self):
        # #92 research. Compare lock scope only in this disposable script.
        read = self.member_fixture()
        stall = self.write("stall")
        with self.start() as worker:
            try:
                self.wait_for((self.home / "paused").exists)
                self.write("identity/routes.yaml", "changed while stalled")
                self.assertEqual(read("/core"), (200, b"changed while stalled"))
                self.assertEqual(read("/core", False)[0], 401)
                self.run_capture("core-v1", success=False)
                self.assertIsNone(worker.poll())
                intent = self.home / ".backup-resume"
                before = intent.read_bytes()
                self.assertEqual(self.script.count("exec 9>.backup.lock"), 1)
                self.script = self.script.replace("exec 9>.backup.lock", "exec 9>.core.lock")
                core = self.run_capture("core-v1")
                self.assertEqual(core["identity/routes.yaml"], b"changed while stalled")
                self.assertEqual(core["archive-profile"], b"core-v1\n")
                self.assertNotIn("photos.dump", core)
                self.assertIsNone(worker.poll())
                self.assertEqual(intent.read_bytes(), before)
                self.assertEqual((self.home / "state").read_text().strip(), "exited")
            finally:
                stall.unlink()
                worker.communicate(timeout=12)
            self.assertEqual(worker.returncode, 0)
        self.assertEqual((self.home / "state").read_text().strip(), "running")

    def test_storage_failure(self):
        (self.home / "library").rename(self.home / "missing")
        self.run_capture(success=False)
        self.assert_core_after_failure()

    def test_unresponsive_photos(self):
        self.write("curl", "#!/bin/bash\nexit 1\n").chmod(0o700)
        self.write("sleep", "#!/bin/bash\nexit 0\n").chmod(0o700)
        self.run_capture(success=False)
        self.assert_core_after_failure()

    def assert_core_after_failure(self):
        self.write("identity/routes.yaml", "new config")
        self.write("events")
        core = self.run_capture("core-v1")
        self.assertEqual(core["identity/routes.yaml"], b"new config")
        self.assertNotIn("photos.dump", core)
        self.assertNotIn("immich", (self.home / "events").read_text())

    # #96. Compare the real guest stream under backpressure with a
    # test-only spool. The spool is private, local and never a backup.
    def transfer_trial(self, read, staged, delay, limit, keep=False):
        self.write("library/new", "original")
        digest = hashlib.sha256()
        count = 0

        def transfer(source, sink):
            nonlocal count
            while chunk := source.read(256 * 1024):
                if count + len(chunk) > limit:
                    raise BufferError("staging allowance exhausted")
                if sink is not None:
                    sink.write(chunk)
                digest.update(chunk)
                count += len(chunk)

        def resumed():
            self.assertEqual(read("/new"), (200, b"original"))
            self.assertEqual(read("/new", method="POST")[0], 204)
            self.assertEqual(read("/new"), (200, b"modified"))
            return time.monotonic()

        with tempfile.TemporaryFile(dir=self.root) as spool, self.start() as worker:
            try:
                # Start at the first denied read, before consuming tar bytes.
                self.wait_for(lambda: read("/new")[0] == 503)
                unavailable = time.monotonic()
                self.assertEqual(read("/new", method="POST")[0], 503)
                self.assertEqual(read("/core"), (200, b"original"))
                first = worker.stdout.read(1024)
                self.assertEqual(len(first), 1024)
                if not staged:
                    time.sleep(delay)
                    self.assertEqual(read("/new")[0], 503)
                if len(first) > limit:
                    raise BufferError("staging allowance exhausted")
                if staged:
                    spool.write(first)
                digest.update(first)
                count += len(first)
                transfer(worker.stdout, spool if staged else None)
                self.assertEqual(worker.wait(timeout=12), 0)
                ready = resumed()
                if staged:
                    spool.flush()
                    os.fsync(spool.fileno())
                    spool.seek(0)
                    time.sleep(delay)
                    self.assertEqual(read("/new"), (200, b"modified"))
                    # A full second read represents the transfer input.
                    # No network or repository traffic is inferred here.
                    if hashlib.file_digest(spool, "sha256").digest() != digest.digest():
                        self.fail("private spool changed")
                    if keep:
                        spool.seek(0)
                        with tarfile.open(fileobj=spool, mode="r:") as archive:
                            self.assertEqual(archive.extractfile("library/new").read(), b"original")
                            self.assertEqual(archive.extractfile("archive-profile").read(),
                                             b"core-with-photos-v1\n")
                return {"staged": staged, "bytes": count,
                        "pause": ready - unavailable,
                        "elapsed": time.monotonic() - unavailable}
            finally:
                worker.stdout.close()
                worker.wait(timeout=12)

    def test_backpressure_and_private_staging(self):
        read = self.member_fixture()
        self.assertEqual(read("/new", False, "POST")[0], 401)
        self.write("library/payload").write_bytes(random.Random(96).randbytes(2 << 20))
        direct = self.transfer_trial(read, False, 0.1, 3 << 20)
        staged = self.transfer_trial(read, True, 0.1, 3 << 20, keep=True)
        self.assertEqual(direct["bytes"], staged["bytes"])
        self.assertGreaterEqual(direct["pause"], 0.1)
        self.assertGreaterEqual(staged["elapsed"] - staged["pause"], 0.1)
        with self.assertRaisesRegex(BufferError, "allowance exhausted"):
            self.transfer_trial(read, True, 0, 64 << 10)
        self.assertEqual(read("/new"), (200, b"original"))
        self.assertFalse((self.home / ".backup-resume").exists())
        self.assertFalse(list(self.root.glob("oikela-capture.*")))
        self.transfer_trial(read, True, 0, 3 << 20, keep=True)

    @unittest.skipUnless(os.getenv("OIKELA_TEST_PAUSE_TRIAL") == "1",
                         "opt-in local transfer comparison")
    def test_transfer_trials(self):
        read = self.member_fixture()
        for mib, rounds in [(16, 30), (64, 3), (128, 3)]:
            rng = random.Random(96)
            with (self.home / "library/payload").open("wb") as out:
                for _ in range(mib):
                    out.write(rng.randbytes(1 << 20))
            for run in range(rounds):
                for staged in (bool(run % 2), not bool(run % 2)):
                    result = self.transfer_trial(read, staged, 0.2, (mib + 1) << 20)
                    print(json.dumps(dict(result, mib=mib, run=run)), flush=True)
