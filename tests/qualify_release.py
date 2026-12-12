"""Run two real release builds through an isolated HTTPS fixture and local controller."""
import hashlib
import http.client
import http.server
import json
import os
from pathlib import Path
import re
import shutil
import socket
import ssl
import subprocess
import sys
import tempfile
import tarfile
import threading
import time
import urllib.parse
import zipfile

ROOT = Path(__file__).resolve().parents[1]
BINARY = "oikela-linux-amd64"
OLD, NEW = "0.90.1", "0.90.2"  # disposable versions only
PORT = 18794


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def check(*cmd, **kwargs):
    return subprocess.run(cmd, check=True, stdout=subprocess.PIPE, **kwargs).stdout


def package(work, version):
    out = work / version
    revision = check("git", "rev-parse", "HEAD", cwd=ROOT).decode().strip()
    notes = work / "notes"
    notes.write_text("Synthetic release qualification.")
    check("bash", ROOT / "bootstrap/package-release.sh", "--version", version, "--revision",
          revision, "--notes", notes, "--output-dir", out)
    return inspect_package(out, version, revision)


def inspect_package(out, version, revision):
    check("sha256sum", "-c", "SHA256SUMS", cwd=out)
    linux = out / "linux"
    linux.mkdir()
    archive = out / f"oikela-{version}-linux-amd64.tar.gz"
    check("tar", "xzf", archive, cwd=linux)
    check("sha256sum", "-c", "SHA256SUMS", cwd=linux)
    assert f"binary_revision={revision}" in (linux / "RELEASE").read_text()
    with tarfile.open(archive) as kit:
        assert not {"oikela-setup-linux-amd64", "Oikela-Setup.exe"}.intersection(kit.getnames())
    assert sha(archive) in (out / "get-oikela.sh").read_text()
    assert sha(archive) in (out / "setup-controller.sh").read_text()
    windows = out / f"oikela-{version}-windows-amd64.zip"
    with zipfile.ZipFile(windows) as kit:
        assert not {"oikela-setup-linux-amd64", "Oikela-Setup.exe"}.intersection(kit.namelist())
    assert sha(windows) in (out / "get-oikela.ps1").read_text()
    with zipfile.ZipFile(windows) as z:
        z.extractall(out / "windows")
    check("sha256sum", "-c", "SHA256SUMS", cwd=out / "windows")
    for name in (BINARY, "LICENSE", "THIRD-PARTY.txt", "brand/dist/fonts/outfit-OFL.txt",
                 "brand/dist/fonts/dm-sans-OFL.txt", f"oikela-{version}-source.tar.gz"):
        assert sha(linux / name) == sha(out / "windows" / name)
    assert "CoreOS Project" in (linux / "THIRD-PARTY.txt").read_text()
    return out


class GitHub(http.server.BaseHTTPRequestHandler):
    """Terminate CONNECT locally. Never forward traffic to the Internet."""
    truncated = False
    downloads = 0

    def log_message(self, *args):
        pass

    def do_CONNECT(self):
        if self.path not in ("github.com:443", "api.github.com:443", "release-assets.githubusercontent.com:443"):
            return self.send_error(403)
        self.send_response_only(200)
        self.end_headers()
        with self.server.tls.wrap_socket(self.connection, server_side=True) as tls:
            GitHub(tls, self.client_address, self.server)

    def do_GET(self):
        if any(self.headers.get(k) for k in ("Cookie", "Authorization", "Proxy-Authorization")):
            return self.send_error(403)
        host = self.headers["Host"]
        if host == "api.github.com" and self.path == "/repos/baldbandit01/oikela/releases/latest":
            data = self.server.latest
        elif host == "github.com" and self.path.startswith(f"/baldbandit01/oikela/releases/download/v{NEW}/"):
            self.send_response(302)
            self.send_header("Location", "https://release-assets.githubusercontent.com/" +
                             self.path.split("/")[-1] + "?signature=synthetic")
            self.end_headers()
            return
        elif host == "release-assets.githubusercontent.com" and self.path in self.server.routes:
            data = self.server.routes[self.path]
            if ".tar.gz" in self.path:
                GitHub.downloads += 1
                if GitHub.truncated:
                    data = data[:2048]
        else:
            return self.send_error(404)
        self.send_response(200)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)


def fixture(work, release):
    key, cert = work / "fixture.key", work / "fixture.pem"
    check("openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1", "-subj",
          "/CN=fixture", "-addext", "subjectAltName=DNS:github.com,DNS:api.github.com,DNS:release-assets.githubusercontent.com",
          "-keyout", key, "-out", cert, stderr=subprocess.DEVNULL)
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), GitHub)
    server.tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    server.tls.load_cert_chain(cert, key)
    assets = [release / "controller-release.json", release / f"oikela-{NEW}-linux-amd64.tar.gz"]
    server.routes = {"/"+a.name+"?signature=synthetic": a.read_bytes() for a in assets}
    server.latest = json.dumps(dict(tag_name="v"+NEW, draft=False, prerelease=False,
        assets=[dict(name=a.name, state="uploaded", digest="sha256:"+sha(a)) for a in assets])).encode()
    threading.Thread(target=server.serve_forever, daemon=True).start()
    proxy = f"http://127.0.0.1:{server.server_port}"
    env = dict(HOME=str(work), PATH=f"{work}:/usr/bin:/bin", HTTPS_PROXY=proxy, https_proxy=proxy,
               SSL_CERT_FILE=str(cert), CURL_CA_BUNDLE=str(cert), TMPDIR=str(work))
    return server, env


def request(path, cookie="", **fields):
    conn = http.client.HTTPConnection("127.0.0.1", PORT, timeout=8)
    headers = {"Cookie": cookie, "Origin": f"http://127.0.0.1:{PORT}",
               "Content-Type": "application/x-www-form-urlencoded"}
    conn.request("POST" if fields else "GET", path, urllib.parse.urlencode(fields), headers)
    response = conn.getresponse()
    data = response.read()
    conn.close()
    return response, data


def login(password):
    _, form = request("/auth/local")
    csrf = re.search(rb'name="csrf" value="([^"]+)"', form)[1].decode()
    response, _ = request("/auth/local", csrf=csrf, password=password)
    assert response.status == 303
    return response.getheader("Set-Cookie").split(";")[0], csrf


def simulate(work, old, new, server, env, candidate=None):
    for truncated in (() if candidate else (True, False)):
        GitHub.truncated = truncated
        result = subprocess.run(["sh", new / "get-oikela.sh", "--help"], env=env, capture_output=True)
        assert (b"Usage of enroll" in result.stderr) == (not truncated), result.stderr
        assert b"FAILED" in result.stdout if truncated else b"RELEASE: OK" in result.stdout
    version = candidate or NEW
    archive = new / f"oikela-{version}-linux-amd64.tar.gz"
    staged = work / "private download.tar.gz"
    for damaged in (True, False):
        staged.write_bytes(archive.read_bytes()[:2048] if damaged else archive.read_bytes())
        result = subprocess.run(["sh", new / "get-oikela.sh", "--archive", staged, "--help"],
                                cwd=work, env=env, capture_output=True, timeout=30)
        assert (b"Usage of enroll" in result.stderr) == (not damaged), result.stderr
        assert b"FAILED" in result.stdout if damaged else b"RELEASE: OK" in result.stdout
    print("Verified launcher integrity failure and staged retry.", flush=True)
    base = work / ".local/share/oikela/controller"
    active, state = base / "oikela", base / "state"
    command = [active, "resident", "--state", state]
    for name, script in {
        "loginctl": 'echo yes',
        "ssh": """[[ ${!#} == 'sh -c '* ]] || exit 9
sh -c "${!#}" > "$HOME/claim"
exit 77""",  # Disconnect immediately after the guest writes the claim.
        "systemd-run": 'test "${!#}" = apply-update\ntouch "$HOME/queued"',
        "systemctl": '''case "$2" in
daemon-reload|enable|is-active) exit 0;;
show) echo inactive;;
restart|start)
  if [[ -f $HOME/fail-once ]]; then unlink "$HOME/fail-once"; exit 1; fi
  touch "$HOME/restart"
  while [[ -e $HOME/restart ]]; do sleep 0.05; done;;
*) exit 2;;
esac''',
    }.items():
        (work / name).write_text("#!/bin/bash\nset -eu\n"+script+"\n")
        (work / name).chmod(0o700)
    # Run the actual guest installer twice after a dropped SSH handoff.
    claims = []
    for attempt in range(2):
        install = subprocess.run([old / "linux" / BINARY, "enroll", "--controller", "fixture"],
                                 env=env, capture_output=True, timeout=20)
        assert install.returncode and b"exit status 77" in install.stderr, install.stderr
        claims.append((work / "claim").read_text().strip())
        assert sha(active) == sha(old / "linux" / BINARY)
    assert claims[0] and claims[0] != claims[1]
    service = None

    def stop():
        if service and service.poll() is None:
            service.terminate()
            service.wait(timeout=10)

    def start(action="verify-running"):
        nonlocal service
        stop()
        service = subprocess.Popen([*command, "serve"], env=env, stdout=subprocess.DEVNULL)
        check(*command, action, env=env)

    def supervise(args, success):
        proc = subprocess.Popen(args, env=env, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
        try:
            deadline = time.monotonic()+55
            while proc.poll() is None:
                if (work / "restart").exists():
                    start()
                    (work / "restart").unlink()
                assert time.monotonic() < deadline
                time.sleep(0.04)
            assert (proc.returncode == 0) == success, proc.stderr.read()
        finally:
            if proc.poll() is None:
                proc.kill()
                proc.wait()

    try:
        start("refresh-http-200")
        assert request("/claim", code=claims[0])[0].status == 403
        response, page = request("/claim", code=claims[1])
        assert response.status == 200
        password = re.search(rb'id="setup-recovery-password"><code>([^<]+)', page)[1].decode()
        verifier = sha(state / "recovery.sha256")
        assert request("/claim", code=claims[1])[0].status == 401
        assert sha(state / "recovery.sha256") == verifier
        assert request("/auth/source.tar.gz")[0].status == 401
        print("Verified fresh installation, dropped handoff, claim rotation and replay denial.", flush=True)
        GitHub.downloads = 0
        for failure in (() if candidate else ("truncate", "restart", None)):
            cookie, csrf = login(password)
            path = "/auth/updates"
            assert request(path, cookie, csrf=csrf, action="check")[0].status == 303
            page = request(path, cookie)[1]
            assert b"Synthetic release qualification" in page and b"Install version" in page, page[-1400:]
            if failure == "truncate":
                assert GitHub.downloads == 0
                assert request(path, cookie, csrf=csrf, action="install", version=NEW, sha256="0"*64)[0].status == 409
            GitHub.truncated = failure == "truncate"
            if failure == "restart":
                (work / "fail-once").touch()
            digest = sha(new / f"oikela-{NEW}-linux-amd64.tar.gz")
            assert request(path, cookie, csrf=csrf, action="install", version=NEW, sha256=digest)[0].status == 303
            (work / "queued").unlink()
            supervise([*command, "apply-update"], not failure)
            record = json.loads((state / "controller-update.json").read_text())
            assert record["Status"] == ("failed" if failure else "ready"), record
            if failure == "restart":
                assert "previous release was restored" in record["Message"], record
            expected = old if failure else new
            assert sha(active) == sha(expected / "linux" / BINARY)
            assert sha(state / "recovery.sha256") == verifier
            print("Verified", failure or "upgrade", flush=True)
        cookie, _ = login(password)
        assert request("/auth/source.tar.gz", cookie)[1] == (new / f"oikela-{version}-source.tar.gz").read_bytes()
        stop()
        if server:
            server.shutdown()
            server.server_close()
        # Simulate losing power after the swap, before the journal is finalized.
        (state / "controller-update.json").write_text('{"Status":"installing"}')
        staged = old / "linux" / BINARY
        shutil.copy(staged, base / "oikela.previous-update")
        if candidate:
            active.unlink()  # Restore a missing executable from the verified kit.
        repair = ["bash", old / "linux/recover-controller.sh", staged]
        supervise([*repair, "0"*64, candidate or OLD], False)
        assert not active.exists() if candidate else sha(active) == sha(new / "linux" / BINARY)
        supervise([*repair, sha(staged), candidate or OLD], True)
        assert sha(active) == sha(staged) and sha(state / "recovery.sha256") == verifier
        assert not (state / "controller-update.json").exists()
        assert list(base.glob(".recovery.*/controller-update.json"))
        login(password)
        print("Verified offline recovery and sign-in.", flush=True)
    finally:
        stop()


def main():
    if not __debug__ or os.geteuid() == 0:
        raise SystemExit("Use an unprivileged Linux account with assertions enabled")
    with socket.socket() as probe:
        probe.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        probe.bind(("127.0.0.1", PORT))
        probe.listen()
    with tempfile.TemporaryDirectory() as temp:
        work = Path(temp)
        if len(sys.argv) == 3:
            version, assets = sys.argv[1:]
            assert re.fullmatch(r"(?:0|[1-9][0-9]{0,8})(?:\.(?:0|[1-9][0-9]{0,8})){2}-(alpha|beta|rc)\.[1-9][0-9]{0,8}", version)
            copied = shutil.copytree(Path(assets).resolve(), work / version)
            assert not (copied / "controller-release.json").exists()
            old = new = inspect_package(copied, version, check("git", "rev-parse", "HEAD", cwd=ROOT).decode().strip())
        else:
            assert len(sys.argv) == 1
            version = NEW
            old, new = (package(work, v) for v in (OLD, NEW))
        check(sys.executable, "-B", ROOT / "tests/lab/api.py", new / "linux" / BINARY)
        src = work / "source"
        src.mkdir()
        check("tar", "xzf", new / f"oikela-{version}-source.tar.gz", cwd=src)
        check(sys.executable, "-I", "bootstrap/package_release.py", "--rebuild",
              "--output-dir", work / "rebuilt", cwd=src)
        for name in (BINARY, "oikela-enroll.exe"):
            assert sha(work / "rebuilt" / name) == sha(new / "windows" / name)
        for name in ("oikela-setup-linux-amd64", "Oikela-Setup.exe"):
            assert sha(work / "rebuilt" / name) == sha(new / name)
        print("Rebuilt all four executables byte for byte from corresponding source.", flush=True)
        if version != NEW:
            env = dict(HOME=str(work), PATH=f"{work}:/usr/bin:/bin", TMPDIR=str(work),
                       HTTPS_PROXY="http://127.0.0.1:1")
            simulate(work, old, new, None, env, version)
            return
        server, env = fixture(work, new)
        try:
            simulate(work, old, new, server, env)
        finally:
            server.shutdown()
            server.server_close()


if __name__ == "__main__":
    main()
