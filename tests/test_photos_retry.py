"""Optional Photos setup retries using the guest script and local stand-ins."""
from pathlib import Path
import subprocess
import tempfile
import unittest


SCRIPT = (Path(__file__).parents[1] / "internal/photos/connect.sh").read_text()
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
            "configure": """
case "$2" in
  features) cat >/dev/null;;
  routes) cat; echo '    household-photos:';;
  *) exit 1;;
esac""",
            "docker": """
echo "$*" >>"$SITE/events"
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
        }.items():
            tool = self.root / name
            tool.write_text("#!/bin/bash\nset -eu\n" + body)
            tool.chmod(0o700)

    def connect(self, success=True):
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
        return self.events.read_text()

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
        self.connect()
        self.saved.unlink()
        self.assertNotIn("--force-recreate proxy", self.connect(False))
        self.assertEqual(self.routes.read_text(), PHOTOS)
        self.assertFalse(self.saved.exists())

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
