"""Synthetic guest. No Docker daemon, household or external network."""
import hashlib
from http.client import HTTPConnection
from http.server import BaseHTTPRequestHandler, HTTPServer
import threading
import io
import os
from pathlib import Path
import re
import shlex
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
    if test -f photos.sample; then cat photos.sample; else echo PGDMP; fi;;
  *"pg_dump -U zitadel"*)
    if test -f identity.sample; then cat identity.sample; else echo PGDMP; fi;;
  *" pg_restore "*)
    while [[ $1 != pg_restore ]]; do shift; done
    if test -x ./pg_restore; then exec "$@"; fi
    test "$*" = "pg_restore --exit-on-error --file=/dev/null"
    grep -q PGDMP;;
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

        def read(path, auth=True):
            client = HTTPConnection(*server.server_address, timeout=2)
            try:
                headers = {"Authorization": "Bearer synthetic"} if auth else {}
                client.request("GET", path, headers=headers)
                response = client.getresponse()
                return response.status, response.read()
            finally:
                client.close()
        return read

    @unittest.skipUnless(os.getenv("OIKELA_TEST_POSTGRES"), "requires local PostgreSQL tools")
    def test_dump_payload_before_publication(self):
        # Use an isolated Unix socket, with no network listener. Supply real
        # custom archives to the guest script through the Docker stand-in.
        tools = Path(os.environ["OIKELA_TEST_POSTGRES"]).resolve()
        db = self.root / "db"
        env = dict(PGHOST=str(self.root), PGUSER="fixture", PGDATABASE="postgres",
                   PATH="/usr/bin:/bin", LC_ALL="C")

        def run(tool, *args, **kwargs):
            return subprocess.check_output([tools / tool, *args], env=env, timeout=30, **kwargs)

        run("initdb", "-D", db, "-U", "fixture", "-A", "trust", "--locale=C")
        run("pg_ctl", "-D", db, "-l", self.root / "log", "-o",
            f"-h '' -k {shlex.quote(str(self.root))}", "-w", "start")
        try:
            run("psql", "-X", "-v", "ON_ERROR_STOP=1", "-c",
                "CREATE TABLE samples AS SELECT n FROM generate_series(1,50000) n")
            good = run("pg_dump", "-Fc", "--no-owner", "--no-privileges")
        finally:
            run("pg_ctl", "-D", db, "-m", "fast", "-w", "stop")
        damaged = good[:len(good)//2]
        self.assertIn(b"TABLE DATA", run("pg_restore", "--list", input=damaged))
        (self.home / "pg_restore").symlink_to(tools / "pg_restore")
        for profile, target in (("core-v1", "identity"), ("core-with-photos-v1", "photos"),
                                ("core-with-photos-v1", "identity")):
            with self.subTest(profile=profile, target=target):
                for name in ("identity", "photos"):
                    (self.home / (name + ".sample")).write_bytes(good)
                sample = self.home / (target + ".sample")
                sample.write_bytes(damaged)
                with self.start(profile) as proc:
                    data, _ = proc.communicate(timeout=15)
                    self.assertNotEqual(proc.returncode, 0)
                    self.assertEqual(len(data), 0)
                self.assertEqual((self.home / "state").read_text().strip(), "running")
                self.assertEqual((self.home / "policy").read_text().strip(), "always")
                self.assertFalse(list(self.root.glob("oikela-capture.*")))
                sample.write_bytes(good)
                self.assertEqual(self.run_capture(profile)[target + ".dump"], good)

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
        self.assertEqual(self.control("status"), [CONTAINER, "none", "offline"])
        self.write("library/new", "Saturday")
        read = self.member_fixture()
        self.assertEqual(read("/new")[0], 503)
        self.assertEqual(read("/core"), (200, b"original"))
        self.assert_core_after_failure()
        (self.home / "unavailable").unlink()
        # A failed guard's record alone cannot authorize an owner start.
        self.control("start", "a" * 32, success=False)
        self.assertEqual(read("/new")[0], 503)
        self.control("confirm-offline")
        self.assertNotIn("stop -t", (self.home / "events").read_text())
        _, token, state = self.control("status")
        self.control("confirm-offline", success=False)
        self.assertEqual(self.control("status")[1], token)
        self.assertEqual(state, "stopped")
        self.control("start", token)
        self.assertEqual(read("/new", False)[0], 401)
        self.assertEqual(read("/new"), (200, b"Saturday"))
        self.assertEqual(self.run_capture()["library/new"], b"Saturday")
        self.assertFalse((self.home / ".backup-resume").exists())

    def test_confirm_offline_after_recovery(self):
        self.write("state", "exited")
        self.assertEqual(self.control("status")[2], "offline")
        self.write("state", "running")
        self.control("confirm-offline", success=False)
        self.assertEqual(self.control("status")[2], "available")
        self.assertNotIn("stop -t", (self.home / "events").read_text())
        self.assertFalse((self.home / ".photos-owner-stop").exists())

    def test_unconfirmed_service_state(self):
        self.write("state", "restarting")
        self.control("status", success=False)
        self.assertNotIn("start ", (self.home / "events").read_text())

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
                self.assertEqual(self.control("status")[2], "busy")
                self.control("confirm-offline", success=False)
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
        for name in ("compose.yaml", "compose.access.yaml", ".env", "library/old", ".photos-admin.json", "photos-config.json"):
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

    def test_library_replaced_only_while_archiving(self):
        # A transient replacement evades checks before and after tar.
        # Keep both paths local. The alternate tree must never enter stdout.
        self.write("alternate/old", "unrelated")
        photo = self.write("library/nested/with spaces", "kept")
        photo.chmod(0o640)
        self.write("library/.hidden", "hidden")
        (self.home / "library/link").symlink_to("./old")
        os.link(self.home / "library/old", self.home / "library/nested/hard")
        self.write("tar", """#!/bin/bash
set -eu
mv library original
mv alternate library
trap 'mv library alternate; mv original library' EXIT
/usr/bin/tar "$@"
""").chmod(0o700)
        for profile in ("core-with-photos-v1", "legacy-photos"):
            with self.subTest(profile=profile):
                with self.start(profile) as worker:
                    data, error = worker.communicate(timeout=15)
                    self.assertEqual(worker.returncode, 0, error)
                restored = self.root / profile
                with tarfile.open(fileobj=io.BytesIO(data)) as archive:
                    names = archive.getnames()
                    self.assertEqual(len(names), len(set(names)))
                    self.assertTrue(archive.getmember("library").isdir())
                    entry = archive.getmember("library/nested/with spaces")
                    self.assertEqual((entry.uid, entry.gid, entry.mode),
                                     (photo.stat().st_uid, photo.stat().st_gid, 0o640))
                    self.assertEqual(archive.getmember("library/link").linkname, "./old")
                    pair = (archive.getmember("library/old"),
                            archive.getmember("library/nested/hard"))
                    links = [member for member in pair if member.islnk()]
                    self.assertEqual(len(links), 1)
                    self.assertEqual(links[0].linkname,
                                     next(member.name for member in pair if not member.islnk()))
                    archive.extractall(restored, filter="data")
                self.assertEqual((restored / "library/old").read_text(), "original")
                self.assertEqual((restored / "library/nested/with spaces").read_text(), "kept")
                self.assertEqual((restored / "library/.hidden").read_text(), "hidden")
                self.assertEqual((restored / "library/link").readlink(), Path("./old"))
                self.assertEqual((restored / "library/nested/hard").read_text(), "original")
                self.assertEqual((restored / "library/nested/hard").stat().st_ino,
                                 (restored / "library/old").stat().st_ino)
                self.assertEqual((restored / ".env").read_text(), "original")
                self.assertNotIn(b"unrelated", data)
                self.assertEqual((self.home / "alternate/old").read_text(), "unrelated")
                self.assertEqual((self.home / "state").read_text().strip(), "running")
        self.assert_core_after_failure()

    def test_archive_links_with_either_tar_order(self):
        # Directory traversal order varies across filesystems and runners.
        transform = re.search(r"--transform='([^']+)'", SCRIPT)
        self.assertIsNotNone(transform)
        source = self.root / "link-order"
        (source / "nested").mkdir(parents=True)
        (source / "old").write_text("original")
        os.link(source / "old", source / "nested/hard")
        (source / "link").symlink_to("./old")
        for order in (("./old", "./nested/hard"),
                      ("./nested/hard", "./old")):
            with self.subTest(order=order):
                proc = subprocess.run(
                    ["tar", "--transform=" + transform.group(1), "-C", str(source),
                     "-cf", "-", *order, "./link"], check=True, capture_output=True)
                with tarfile.open(fileobj=io.BytesIO(proc.stdout)) as archive:
                    pair = (archive.getmember("library/old"),
                            archive.getmember("library/nested/hard"))
                    links = [member for member in pair if member.islnk()]
                    self.assertEqual(len(links), 1)
                    self.assertEqual(links[0].linkname,
                                     next(member.name for member in pair if not member.islnk()))
                    self.assertEqual(archive.getmember("library/link").linkname, "./old")
                    restored = self.root / ("restore-old-first" if order[0] == "./old"
                                            else "restore-hard-first")
                    archive.extractall(restored, filter="data")
                self.assertTrue((restored / "library/old").samefile(
                    restored / "library/nested/hard"))
                self.assertEqual((restored / "library/link").readlink(), Path("./old"))

    @unittest.skipUnless(Path("/dev/full").is_char_device(), "needs Linux full device")
    def test_archive_write_full_allows_new_core_capture(self):
        # Real ENOSPC on tar output, without exhausting the host disk.
        read = self.member_fixture()
        self.write("library/new", "still readable")
        self.write("tar", """#!/bin/bash
touch attempted
exec /usr/bin/tar "$@" >/dev/full
""").chmod(0o700)
        with self.start() as worker:
            data, error = worker.communicate(timeout=15)
            self.assertNotEqual(worker.returncode, 0)
            self.assertTrue((self.home / "attempted").exists())
            self.assertIn(b"No space left on device", error)
            self.assertEqual(data, b"")
        self.assertFalse((self.home / ".backup-resume").exists())
        self.assertEqual(read("/core", auth=False)[0], 401)
        self.assertEqual(read("/core"), (200, b"original"))
        self.assertEqual(read("/new"), (200, b"still readable"))
        (self.home / "tar").unlink()
        self.assert_core_after_failure()
        self.assertEqual(self.run_capture()["library/new"], b"still readable")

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
