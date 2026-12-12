"""Run the real Go inspection CLI against a disposable TLS provider fixture."""

import http.server
import json
from pathlib import Path
import ssl
import subprocess
import sys
import tempfile
import threading

TOKEN = "audit@pve!lab=fictional"
RESPONSES = {
    "/nodes": [{"node": "lab", "status": "online"}],
    "/cluster/resources?type=vm": [{"type": "qemu", "vmid": 9912}],
    "/nodes/lab/status": {"memory": {"available": 4294967296}},
    "/nodes/lab/network": [{"address": "10.253.0.1", "netmask": "255.255.255.0"}],
    "/nodes/lab/storage": [
        {"storage": "lab", "active": 1, "enabled": True, "avail": 107374182400, "content": "images"}
    ],
}


class ProviderFixture(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.server.calls.append(self.path)
        key = self.path.removeprefix("/api2/json")
        if self.headers.get("Authorization") != f"PVEAPIToken={TOKEN}":
            self.send_error(403)
            return
        if key not in RESPONSES:
            self.send_error(404)
            return
        payload = json.dumps({"data": RESPONSES[key]}).encode()
        self.send_response(200)
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def log_message(self, *_):
        pass


def main(binary):
    with tempfile.TemporaryDirectory(prefix="oikela-api-lab.") as directory:
        work = Path(directory)
        cert, key, claims = (work / name for name in ("cert.pem", "key.pem", "claims.json"))
        subprocess.run(
            ["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
             "-subj", "/CN=localhost", "-addext", "subjectAltName=IP:127.0.0.1",
             "-keyout", key, "-out", cert], check=True, capture_output=True,
        )
        claims.write_text(json.dumps({"allocated_ipv4": [], "allocated_ipv4_networks": []}))
        with http.server.HTTPServer(("127.0.0.1", 0), ProviderFixture) as server:
            server.calls = []
            tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
            tls.load_cert_chain(cert, key)
            server.socket = tls.wrap_socket(server.socket, server_side=True)
            worker = threading.Thread(target=server.serve_forever)
            worker.start()
            cmd = [binary, "provider", "inspect", "--url", f"https://127.0.0.1:{server.server_port}",
                   "--node", "lab", "--claims", str(claims)]

            def inspect(token, trusted):
                args = cmd + (["--ca-file", str(cert)] if trusted else [])
                result = subprocess.run(args, input=token + "\n", timeout=20, text=True, capture_output=True)
                assert token not in result.stdout + result.stderr
                return result

            try:
                untrusted = inspect(TOKEN, False)
                assert untrusted.returncode and not server.calls, untrusted
                denied = inspect("audit@pve!lab=wrong", True)
                assert denied.returncode and "403" in denied.stderr, denied.stderr
                assert server.calls == ["/api2/json/nodes"]
                server.calls.clear()
                accepted = inspect(TOKEN, True)
                assert accepted.returncode == 0, accepted.stderr
                assert json.loads(accepted.stdout)["cluster_guest_ids"] == [9912]
                assert server.calls == ["/api2/json" + endpoint for endpoint in RESPONSES]
            finally:
                server.shutdown()
                worker.join()
    print("PASS: real TLS transport, trusted audit enrollment, denied credential and untrusted certificate")


if __name__ == "__main__":
    main(sys.argv[1])
