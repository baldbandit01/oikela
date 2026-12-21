"""Photos expansion with a synthetic CA and loopback HTTPS routes."""
import base64
import hashlib
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
import ssl
import subprocess
import tempfile
import threading
import unittest


SCRIPT = (Path(__file__).parents[1] / "internal/resident/home_certificate.sh").read_text()


class PhotosCertificate(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = self.root = Path(temp.name)
        (root / "operation").write_text("fixture")
        identity = self.identity = root / "identity"
        identity.mkdir()
        (identity / "routes.yaml").write_text("    household-home:\n")
        (identity / "ca.pem").write_text("system\n")

        def openssl(*args):
            subprocess.run(["openssl", *args], cwd=root, check=True,
                           capture_output=True, timeout=10)

        request = ["req", "-new", "-nodes", "-newkey", "ec",
                   "-pkeyopt", "ec_paramgen_curve:prime256v1"]
        openssl(*request, "-x509", "-days", "1", "-subj", "/CN=Test CA",
                "-addext", "keyUsage=critical,keyCertSign,cRLSign",
                "-out", "authority.pem", "-keyout", "authority.key")
        self.contexts = {}
        for version in ("old", "new"):
            names = "DNS:home.test,DNS:auth.home.test"
            if version == "new":
                names += ",DNS:photos.home.test"
            (root / "extensions").write_text(
                "basicConstraints=CA:FALSE\nkeyUsage=digitalSignature\n"
                f"extendedKeyUsage=serverAuth\nsubjectAltName={names}\n")
            openssl(*request, "-subj", "/CN=home.test", "-keyout", version+".key",
                    "-out", "leaf.csr")
            openssl("x509", "-req", "-in", "leaf.csr", "-days", "1",
                    "-CA", "authority.pem", "-CAkey", "authority.key",
                    "-CAcreateserial", "-extfile", "extensions", "-out", version+".pem")
            ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
            ctx.load_cert_chain(root / (version+".pem"), root / (version+".key"))
            self.contexts[version] = ctx
        self.install("old")
        (root / "docker").write_text("""#!/bin/bash
set -eu
test "$*" = "compose up -d --no-deps --force-recreate proxy"
if cmp -s tls.pem ../new.pem; then version=new; else version=old; fi
cmp tls.key "../$version.key"
if test "$version" != old || ! test -f ../freeze-rollback; then
  echo "$version" >../served
fi
""")
        (root / "docker").chmod(0o700)
        (root / "sleep").write_text("#!/bin/bash\nexit 0\n")
        (root / "sleep").chmod(0o700)
        self.outage = None
        self.probes = []
        fixture = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def do_GET(self):
                service = self.headers["Host"].split(":")[0]
                pair = (service, self.path)
                version = (root / "served").read_text().strip()
                fixture.probes.append((version, service))
                code = {("home.test", "/_health"): 204,
                        ("auth.home.test", "/.well-known/openid-configuration"): 200}.get(pair, 404)
                if (version == "new" or fixture.outage == "both") and fixture.outage in (service, "both"):
                    code = 302
                if fixture.outage == "home-while-new-on-disk" and service == "home.test" and (identity / "tls.pem").read_bytes() == (root / "new.pem").read_bytes():
                    code = 302
                self.send_response(code)
                self.send_header("Content-Length", "0")
                self.end_headers()

        def select_context(sock, name, initial):
            sock.context = fixture.contexts[(root / "served").read_text().strip()]

        server = self.server = HTTPServer(("127.0.0.1", 0), Handler)
        initial = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        initial.sni_callback = select_context
        server.socket = initial.wrap_socket(server.socket, server_side=True)
        self.addCleanup(server.server_close)
        threading.Thread(target=server.serve_forever, args=(0.02,), daemon=True).start()
        self.addCleanup(server.shutdown)

    def install(self, version):
        for ext in ("pem", "key"):
            (self.identity / ("tls."+ext)).write_bytes((self.root / (version+"."+ext)).read_bytes())
        (self.root / "served").write_text(version)

    def rotate(self, success, rollback_failed=False, expansion=True, stale_served=False):
        port = self.server.server_port
        env = dict(PATH=f"{self.root}:/usr/bin:/bin", SSL_CERT_FILE=str(self.root / "authority.pem"),
                   CURL_CA_BUNDLE=str(self.root / "authority.pem"),
                   OIKELA_WORKLOAD="fixture", OIKELA_DOMAIN="home.test",
                   OIKELA_ADDRESS="127.0.0.1", OIKELA_SYSTEM_TRUST="true",
                   OIKELA_PHOTOS_NAME="true", OIKELA_EXPANDING_PHOTOS=str(expansion).lower())
        for version, prefix in (("old", "PREVIOUS_"), ("new", "")):
            for ext, field, digest in (("pem", "LEAF", "CERT"), ("key", "KEY", "KEY")):
                data = (self.root / (version+"."+ext)).read_bytes()
                env["OIKELA_"+prefix+field] = base64.b64encode(data).decode()
                env["OIKELA_"+version.upper()+"_"+digest] = hashlib.sha256(data).hexdigest()
        script = SCRIPT.replace("/opt/oikela-household", str(self.root))
        script = script.replace(":443", f":{port}").replace("https://$1/", f"https://$1:{port}/")
        run = subprocess.run(["bash", "-c", script], env=env, timeout=20, capture_output=True)
        self.assertEqual(run.returncode == 0, success, self.probes[:4])
        self.assertEqual(run.returncode == 75, rollback_failed, (run.returncode, run.stderr.decode()))
        if expansion and not success and not rollback_failed:
            self.assertEqual(run.returncode, 74)
        expected = "new" if success else "old"
        for ext in ("pem", "key"):
            self.assertEqual((self.identity / ("tls."+ext)).read_bytes() ==
                             (self.root / (expected+"."+ext)).read_bytes(), True, ext)
        self.assertEqual((self.root / "served").read_text().strip(),
                         "new" if stale_served else expected)
        self.assertFalse(list(self.identity.glob(".certificate.*")))
        if expansion and not rollback_failed:
            self.assertIn((expected, "home.test"), self.probes)
        self.assertIn(("new" if stale_served else expected, "auth.home.test"), self.probes)

    def test_portal_redirect_blocks_expansion(self):
        self.outage = "home.test"
        self.rotate(False)
        self.assertIn(("new", "home.test"), self.probes)
        self.outage = None
        self.rotate(True)

    def test_resume_after_pair_installed(self):
        self.install("new")
        self.outage = "auth.home.test"
        self.rotate(False)
        self.assertIn(("new", "auth.home.test"), self.probes)
        self.outage = None
        self.rotate(True)

    def test_unconfirmed_rollback_is_distinct(self):
        self.outage = "both"
        self.rotate(False, rollback_failed=True)
        self.assertIn(("new", "auth.home.test"), self.probes)

    def test_rollback_files_do_not_prove_served_leaf(self):
        (self.root / "freeze-rollback").write_text("")
        self.outage = "home-while-new-on-disk"
        self.rotate(False, rollback_failed=True, stale_served=True)

    def test_interrupted_between_file_replacements(self):
        (self.identity / "tls.pem").write_bytes((self.root / "new.pem").read_bytes())
        self.outage = "home.test"
        self.rotate(False)
        self.outage = None
        self.rotate(True)

    def test_ordinary_renewal_before_portal_installation(self):
        self.outage = "home.test"
        self.rotate(True, expansion=False)
        self.assertNotIn(("new", "home.test"), self.probes)
