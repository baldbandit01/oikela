"""Optional Photos setup retries using the guest script and local stand-ins."""
from pathlib import Path
import subprocess
import tempfile
import unittest


SCRIPT = (Path(__file__).parents[1] / "internal/photos/connect.sh").read_text()
PREPARE = (Path(__file__).parents[1] / "internal/photos/prepare.sh").read_text()
CORE = "identity and portal\n"
PHOTOS = CORE + "    household-photos:\n"


class PhotosRetry(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        for directory in ("database", "library", "identity"):
            (self.root / directory).mkdir()
        for name in ("operation", "identity/ca.pem", "compose.yaml", ".env", "library/original"):
            (self.root / name).write_text("fixture")
        self.routes = self.root / "identity/routes.yaml"
        self.routes.write_text(CORE)
        self.saved = self.root / "identity/routes.before-photos.yaml"
        self.events = self.root / "events"
        self.events.touch()

        # The Go configuration tests exercise the actual renderer. This
        # double makes the script's input and output easy to compare.
        for name, body in {
            "df": "echo 5000000000",
            "configure": """
case "$2" in
  features) cat >/dev/null;;
  routes) cat; echo '    household-photos:';;
  *) exit 1;;
esac""",
            "docker": """
echo "$*" >>"$SITE/events"
if [[ -e $SITE/docker-77 ]]; then exit 77; fi
if [[ $* == *proxy && -e $SITE/fail-once ]]; then
  rm "$SITE/fail-once"
  if [[ -e $SITE/change ]]; then echo 'new owner edit' >>routes.yaml; fi
  exit 1
fi""",
            "curl": """
echo "$*" >>"$SITE/events"
case "$*" in
  *ping*)
    if [[ -e $SITE/missed ]]; then rm "$SITE/missed"; exit 1; fi
    echo pong;;
  *) echo ok;;
esac""",
            "grep": """
if [[ ${1:-} == -Fq && ${2:-} == '    household-photos:' && ${3:-} == identity/routes.yaml && -e $SITE/route-read-error ]]; then
  echo blocked >>"$SITE/read-error-hit"
  exit 2
fi
exec /usr/bin/grep "$@"
""",
        }.items():
            tool = self.root / name
            tool.write_text("#!/bin/bash\nset -eu\n" + body)
            tool.chmod(0o700)

    def connect(self, success=True, include_error=False):
        for name in (".photos-admin.json.new", "photos-config.json.new"):
            (self.root / name).write_text("fixture")
        self.events.write_text("")
        result = subprocess.run(
            ["bash", "-c", SCRIPT.replace("/opt/oikela-household", str(self.root))],
            cwd=self.root, capture_output=True, timeout=10,
            env=dict(PATH=f"{self.root}:/usr/bin:/bin", SITE=str(self.root),
                     OIKELA_CONNECT=str(self.root / "configure"), OIKELA_OPERATION="fixture",
                     OIKELA_DOMAIN="home.example.test", OIKELA_ADDRESS="192.0.2.1",
                     OIKELA_PORTAL="true", OIKELA_SYSTEM_TRUST="false"))
        self.assertEqual(result.returncode == 0, success, result.stderr)
        self.assertEqual((self.root / "library/original").read_text(), "fixture")
        events = self.events.read_text()
        return (events, result.stderr.decode(), result.returncode) if include_error else events

    def prepare(self, success=True, include_error=False):
        self.events.write_text("")
        result = subprocess.run(
            ["bash", "-c", PREPARE.replace("/opt/oikela-household", str(self.root))],
            cwd=self.root, capture_output=True, timeout=10,
            env=dict(PATH=f"{self.root}:/usr/bin:/bin", SITE=str(self.root),
                     OIKELA_OPERATION="fixture"))
        self.assertEqual(result.returncode == 0, success, result.stderr)
        events = self.events.read_text()
        return (events, result.stderr.decode(), result.returncode) if include_error else events

    def established(self):
        # Render the pinned deployment once, then add original data.
        for name in ("compose.yaml", ".env", "library/original"):
            (self.root / name).unlink()
        self.assertIn("compose up", self.prepare())
        (self.root / "library/original").write_text("fixture")
        (self.root / "database/record").write_text("fixture row")
        self.connect()

    def test_complete_retry_keeps_household_sign_in(self):
        self.established()
        saved = {name: (self.root / name).read_bytes() for name in
                 (".env", ".photos-admin.json", "photos-config.json", "compose.access.yaml",
                  "identity/routes.yaml", "database/record", "library/original")}
        self.assertEqual(self.prepare(), "")
        events = self.connect()
        self.assertIn("compose -f compose.yaml -f compose.access.yaml up", events)
        self.assertNotIn("admin-sign-up", events)
        self.assertNotIn("force-recreate proxy", events)
        for name, value in saved.items():
            self.assertEqual((self.root / name).read_bytes(), value)

    def test_missing_access_state_requires_review(self):
        self.established()
        for name in (".photos-admin.json", "photos-owner-confirmed", "photos-config.json",
                     "compose.access.yaml"):
            with self.subTest(name=name):
                original = self.root / name
                held = original.rename(self.root / "held")
                self.assertEqual(self.prepare(False), "")
                self.assertEqual(self.connect(False), "")
                self.assertFalse(original.exists())
                held.rename(original)
                self.assertEqual(self.routes.read_text(), PHOTOS)
                self.assertEqual((self.root / "database/record").read_text(), "fixture row")

    def test_interrupted_after_owner_confirmation(self):
        self.established()
        # Reconstruct the checkpoint just after signup, before applying OAuth.
        self.routes.write_text(CORE)
        self.saved.unlink()
        for name in ("compose.access.yaml", "photos-config.json", "oauth-ca.pem"):
            (self.root / name).unlink()
        self.assertEqual(self.prepare(), "")
        events = self.connect()
        self.assertNotIn("admin-sign-up", events)
        self.assertIn("compose -f compose.yaml -f compose.access.yaml up", events)
        self.assertEqual(self.routes.read_text(), PHOTOS)

    def test_changed_access_or_version_preserves_existing_data(self):
        self.established()
        for name in ("photos-config.json", "compose.access.yaml", "photos-owner-confirmed",
                     "compose.yaml"):
            with self.subTest(name=name):
                record = self.root / name
                saved = record.read_bytes()
                record.write_text("different deployment")
                try:
                    if name in ("compose.yaml", "photos-owner-confirmed"):
                        self.assertEqual(self.prepare(False), "")
                    else:
                        self.assertEqual(self.prepare(), "")
                        self.assertEqual(self.connect(False), "")
                    self.assertEqual(record.read_text(), "different deployment")
                    self.assertEqual((self.root / "database/record").read_text(), "fixture row")
                    self.assertEqual((self.root / "library/original").read_text(), "fixture")
                    self.assertEqual(self.routes.read_text(), PHOTOS)
                finally:
                    record.write_bytes(saved)

    def test_lost_success_response(self):
        self.assertIn("--force-recreate proxy", self.connect())
        retry = self.connect()
        self.assertNotIn("--force-recreate proxy", retry)
        for endpoint in ("/api/server/ping", "/.well-known/openid-configuration", "/_health"):
            self.assertIn(endpoint, retry)
        self.assertEqual(self.routes.read_text(), PHOTOS)
        self.assertEqual(self.saved.read_text(), CORE)

    def test_unhealthy_proxy_still_recovers(self):
        self.connect()
        (self.root / "missed").touch()
        events = self.connect()
        self.assertEqual(events.count("--force-recreate proxy"), 1)
        self.assertEqual(events.count("/api/server/ping"), 2)
        self.assertEqual(self.routes.read_text(), PHOTOS)

    def test_missing_baseline(self):
        self.established()
        self.saved.unlink()
        self.assertEqual(self.prepare(False), "")
        self.assertEqual(self.connect(False), "")
        self.assertEqual(self.routes.read_text(), PHOTOS)
        self.assertFalse(self.saved.exists())
        self.assertEqual((self.root / "library/original").read_text(), "fixture")
        self.assertEqual((self.root / "database/record").read_text(), "fixture row")

    def test_route_survives_all_access_records(self):
        self.established()
        records = (".photos-admin.json", "photos-owner-confirmed", "photos-config.json",
                   "compose.access.yaml", "identity/routes.before-photos.yaml")
        held = self.root / "held-records"
        held.mkdir()
        for name in records:
            (self.root / name).rename(held / Path(name).name)
        self.assertEqual(self.prepare(False), "")
        self.assertEqual(self.connect(False), "")
        for name in records:
            self.assertFalse((self.root / name).exists())
        self.assertEqual(self.routes.read_text(), PHOTOS)
        self.assertEqual((self.root / "library/original").read_text(), "fixture")
        self.assertEqual((self.root / "database/record").read_text(), "fixture row")

    def test_route_read_error_stops_prepare_and_connect(self):
        self.established()
        protected = {name: (self.root / name).read_bytes() for name in
                     (".env", ".photos-admin.json", "photos-config.json", "compose.access.yaml",
                      "identity/routes.yaml", "database/record", "library/original")}
        (self.root / "route-read-error").touch()
        events, error, code = self.prepare(False, include_error=True)
        self.assertEqual(events, "")
        self.assertEqual(code, 77)
        self.assertIn("access routes could not be read", error)
        self.assertIn("OIKELA_PHOTOS_ROUTE_READ_ERROR", error)
        events, error, code = self.connect(False, include_error=True)
        self.assertEqual(events, "")
        self.assertEqual(code, 77)
        self.assertIn("access routes could not be read", error)
        self.assertIn("OIKELA_PHOTOS_ROUTE_READ_ERROR", error)
        self.assertEqual((self.root / "read-error-hit").read_text().splitlines(),
                         ["blocked", "blocked"])
        for name, data in protected.items():
            self.assertEqual((self.root / name).read_bytes(), data, name)
        (self.root / "route-read-error").unlink()
        self.assertEqual(self.prepare(), "")
        self.assertIn("compose -f compose.yaml -f compose.access.yaml up", self.connect())
        for name, data in protected.items():
            self.assertEqual((self.root / name).read_bytes(), data, name)

    def test_other_status_77_does_not_claim_route_error(self):
        for name in ("compose.yaml", ".env", "library/original"):
            (self.root / name).unlink()
        (self.root / "docker-77").touch()
        events, error, code = self.prepare(False, include_error=True)
        self.assertEqual(code, 77)
        self.assertIn("compose pull", events)
        self.assertNotIn("OIKELA_PHOTOS_ROUTE_READ_ERROR", error)
        (self.root / "docker-77").unlink()
        (self.root / "library/original").write_text("fixture")
        self.established()
        (self.root / "docker-77").touch()
        events, error, code = self.connect(False, include_error=True)
        self.assertEqual(code, 77)
        self.assertIn("compose -f compose.yaml -f compose.access.yaml up", events)
        self.assertNotIn("OIKELA_PHOTOS_ROUTE_READ_ERROR", error)

    def test_failure_then_retry(self):
        (self.root / "fail-once").touch()
        self.assertEqual(self.connect(False).count("--force-recreate proxy"), 2)
        self.assertEqual(self.routes.read_text(), CORE)
        self.connect()
        self.assertEqual(self.routes.read_text(), PHOTOS)

    def test_changed_route_before_retry(self):
        self.connect()
        self.routes.write_text(PHOTOS + "new owner edit\n")
        self.assertNotIn("--force-recreate proxy", self.connect(False))
        self.assertEqual(self.routes.read_text(), PHOTOS + "new owner edit\n")

    def test_changed_route_during_failure(self):
        (self.root / "fail-once").touch()
        (self.root / "change").touch()
        self.assertEqual(self.connect(False).count("--force-recreate proxy"), 1)
        self.assertEqual(self.routes.read_text(), PHOTOS + "new owner edit\n")
        self.assertEqual(self.saved.read_text(), CORE)
