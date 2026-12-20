"""Offline #43 application drill. Requires Docker Compose and locally cached images."""
import base64
from contextlib import contextmanager
import hashlib
import io
import json
import os
from pathlib import Path
import re
import secrets
import subprocess
import sys
import tarfile
import tempfile


def images():
    prepare = (Path(__file__).resolve().parents[2] / "internal/photos/prepare.sh").read_text()
    app, cache, db = re.findall(r"^    image: (\S+@sha256:[a-f0-9]{64})$", prepare, re.M)
    return app, cache, db


@contextmanager
def stack():
    app, cache, db = images()
    password = secrets.token_hex(20)
    project = "replay43-" + secrets.token_hex(8)
    spec = {
        "networks": {"default": {"internal": True}},
        "volumes": {"library": {}, "pg": {}},
        "services": {
            "database": {"image": db, "environment": {
                "POSTGRES_PASSWORD": password, "POSTGRES_DB": "immich",
                "POSTGRES_INITDB_ARGS": "--data-checksums"},
                "shm_size": "128mb", "volumes": ["pg:/var/lib/postgresql/data"]},
            "redis": {"image": cache},
            "archive": {"image": cache, "volumes": ["library:/data"], "entrypoint": ["tar"]},
            "photos": {"image": app, "environment": {
                "DB_PASSWORD": password, "DB_USERNAME": "postgres",
                "DB_DATABASE_NAME": "immich", "DB_HOSTNAME": "database"},
                "volumes": ["library:/data"]},
        },
    }
    with tempfile.TemporaryDirectory() as root:
        env = {"HOME": root, "PATH": os.environ["PATH"], "DOCKER_HOST": "unix:///var/run/docker.sock"}
        for service in spec["services"].values():
            service.update(platform="linux/amd64", pull_policy="never")
            arch = subprocess.check_output(["docker", "image", "inspect", "--format",
                                            "{{.Os}}/{{.Architecture}}", service["image"]], env=env)
            if arch.strip() != b"linux/amd64":
                raise RuntimeError("Expected a native Linux AMD64 image")
        Path(root, "compose.json").write_text(json.dumps(spec))

        def compose(*args, data=b""):
            return subprocess.run(["docker", "compose", "-f", "compose.json", "-p", project, *args],
                                  input=data, stdout=subprocess.PIPE, cwd=root, env=env,
                                  check=True, timeout=150).stdout
        try:
            compose("up", "-d", "database", "redis")
            compose("exec", "-T", "database", "sh", "-ec",
                    "until pg_isready -q -h 127.0.0.1 -U postgres -d immich; do sleep 1; done")
            yield compose
        finally:
            compose("down", "-v", "-t", "10")


def sql(compose, statement):
    return compose("exec", "-T", "database", "psql", "-XAt", "-v", "ON_ERROR_STOP=1",
                   "-U", "postgres", "-d", "immich", "-c", statement).decode().strip()


def start(compose):
    compose("up", "-d", "photos")
    compose("exec", "-T", "photos", "sh", "-ec",
            "until curl -fs http://127.0.0.1:2283/api/server/ping | grep -q pong; do sleep 1; done")


# Run inside the app container. No host ports, external accounts or real media.
CLIENT = r"""
const f = JSON.parse(require('fs').readFileSync(0, 'utf8'));
const { createHash } = require('node:crypto');
async function run() {
  let token;
  async function send(path, body, method=body ? 'POST' : 'GET') {
    const headers = {};
    if (token) headers.Authorization = 'Bearer ' + token;
    if (body && !(body instanceof FormData)) {
      headers['content-type'] = 'application/json';
      body = JSON.stringify(body);
    }
    return fetch('http://127.0.0.1:2283/api/' + path, {
      method, headers, body,
      redirect: 'error', signal: AbortSignal.timeout(15000)
    });
  }
  async function request(path, body, raw=false) {
    const response = await send(path, body);
    if (!response.ok) throw Error(path.split('/')[0] + ' HTTP ' + response.status);
    return raw ? Buffer.from(await response.arrayBuffer()) : response.json();
  }
  const credentials = { email: 'fixture@example.test', password: f.password };
  if (!f.id) await request('auth/admin-sign-up', {...credentials, name: 'Test owner'});
  token = (await request('auth/login', credentials)).accessToken;
  if (!token) throw Error('No session');
  const version = await request('server/version');
  if (!f.id) {
    const data = new FormData();
    const date = '2025-01-02T03:04:05.000Z';
    data.set('assetData', new Blob([Buffer.from(f.png, 'base64')], {type:'image/png'}), 'orchard.png');
    data.set('deviceAssetId', 'orchard');
    data.set('deviceId', 'fixture');
    data.set('fileCreatedAt', date);
    data.set('fileModifiedAt', date);
    f.id = (await request('assets', data)).id;
    f.album = (await request('albums', {albumName:'Garden',assetIds:[f.id]})).id;
  }
  const anonymous = await fetch('http://127.0.0.1:2283/api/assets/' + f.id + '/original',
    {redirect:'error', signal:AbortSignal.timeout(15000)});
  if (![401,403].includes(anonymous.status)) throw Error('Expected anonymous access denial');
  const expectedName = f.expectedName || 'Garden';
  const albums = await request('albums?assetId=' + f.id);
  const asset = await request('assets/' + f.id);
  const content = await request('assets/' + f.id + '/original', null, true);
  if (!albums.some(a => a.albumName === expectedName && a.id === f.album) ||
      asset.id !== f.id || asset.originalFileName !== 'orchard.png') throw Error('Changed metadata');
  // Use independent, synthetic Immich accounts. Local login deliberately
  // remains possible so a failed login cannot count as an album denial.
  const owner = token;
  const albumPath = 'albums/' + f.album;
  const originalPath = 'assets/' + f.id + '/original';
  const viewers = f.viewers;
  if (f.access) viewers.forEach((v, i) => Object.assign(v, f.access[i]));
  async function login(viewer) {
    token = null;
    const session = await request('auth/login', viewer.credentials);
    if (!session.accessToken) throw Error('Missing viewer session');
    return session.accessToken;
  }
  async function denied(path) {
    const response = await send(path);
    // Immich hides the original with 404. Count it only when the
    // identical URL still returns the exact bytes to the other viewer.
    if (response.status === 404 && path === originalPath) {
      const removed = token;
      token = viewers[0].session;
      const control = await request(originalPath, null, true);
      token = removed;
      if (!control.equals(content)) throw Error('Missing positive control');
      return;
    }
    // A generic bad request or server error cannot establish denial.
    if (response.status === 403) return;
    if (response.status === 400 &&
        /^Not found or no [\w.:-]+ access$/.test((await response.json()).message)) return;
    throw Error('Expected denial for ' + path.split('/')[0] + ', got ' + response.status);
  }
  async function check(viewer, session, shared) {
    token = session;
    const me = await request('users/me');
    if (me.id !== viewer.id || me.isAdmin !== false) throw Error('Wrong viewer identity');
    await denied('admin/users');
    if (shared) {
      const album = await request(albumPath);
      const original = await request(originalPath, null, true);
      if (album.id !== f.album || album.albumName !== expectedName || !original.equals(content)) throw Error('Viewer read failed');
    } else {
      await denied(albumPath);
      await denied(originalPath);
    }
  }
  await request('admin/users');
  if (f.png) {
    for (const viewer of viewers) {
      const user = await request('admin/users', {...viewer.credentials,
        name:'Fixture viewer', shouldChangePassword:false});
      viewer.id = user.id;
    }
    if (!viewers[0].id || !viewers[1].id || viewers[0].id === viewers[1].id)
      throw Error('Expected distinct viewers');
    const share = await send(albumPath + '/users', {
      albumUsers:viewers.map(v => ({userId:v.id,role:'viewer'}))
    }, 'PUT');
    if (!share.ok) throw Error('Could not share fixture album');
    for (const viewer of viewers) {
      viewer.session = await login(viewer);
      await check(viewer, viewer.session, true);
    }
    token = owner;
  }
  if ((f.png && !f.beforeRemoval) || f.removeNow) {
    const removal = await send(albumPath + '/user/' + viewers[1].id, null, 'DELETE');
    if (!removal.ok) throw Error('Could not remove viewer');
  }
  const membership = (await request(albumPath)).albumUsers;
  if (!membership.some(m => m.user.id === viewers[0].id && m.role === 'viewer') ||
      membership.some(m => m.user.id === viewers[1].id) !== Boolean(f.beforeRemoval)) throw Error('Wrong membership');
  for (const [index, viewer] of viewers.entries()) {
    const shared = index === 0 || f.beforeRemoval;
    await check(viewer, viewer.session, shared);
    const fresh = await login(viewer);
    if (fresh === viewer.session) throw Error('Expected a new session');
    await check(viewer, fresh, shared);
  }
  if (f.rename) {
    token = owner;
    const changed = await send(albumPath, {albumName:f.rename}, 'PATCH');
    if (!changed.ok || (await request(albumPath)).albumName !== f.rename)
      throw Error('Replacement album change was not saved');
  }
  // Only the parent test process receives the original sessions for replay.
  const access = viewers.map(({id,session}) => ({id,session}));
  process.stdout.write(JSON.stringify({access,exported:f.rename ? content.toString('base64') : undefined,
    id:f.id,album:f.album,owner:asset.ownerId,
    version:[version.major,version.minor,version.patch].join('.'),
    hash:createHash('sha256').update(content).digest('hex')}));
}
run().catch(error => { console.error(error.message); process.exitCode=1; });
"""


PNG = ("iVBORw0KGgoAAAANSUhEUgAAACAAAAAgCAIAAAD8GO2jAAAALUlEQVR4nGNkVY1joCVgoqnp"
       "oxaMWjBqwagFoxaMWjBqwagFoxaMWjBqARUBAAAvAMjS9s4AAAAAAElFTkSuQmCC")
PG = ("exec", "-T", "database")
ROLES = ("-U", "postgres", "-d", "immich")


def verify(compose, fixture):
    obj = json.loads(compose("exec", "-T", "photos", "node", "-e", CLIENT,
                             data=json.dumps(fixture).encode()))
    if (obj["version"] != "3.4.2" or not obj.get("owner") or
            obj["hash"] != hashlib.sha256(base64.b64decode(PNG)).hexdigest()):
        raise RuntimeError(f"Check application {obj['version']}, owner and original")
    if fixture.get("rename"):
        Path("export.png").write_bytes(base64.b64decode(obj.pop("exported"), validate=True))
    return obj


def schema(compose):
    versions = sql(compose, "SELECT extname, extversion FROM pg_extension ORDER BY 1")
    if (sql(compose, "SELECT current_setting('server_version_num')::int / 10000") != "14" or
            not {"vchord|0.4.3", "vector|0.8.1"} <= set(versions.splitlines())):
        raise RuntimeError("Unexpected PostgreSQL or vector extension version")
    migrations = sql(compose, "SELECT name FROM public.kysely_migrations ORDER BY name")
    if not migrations:
        raise RuntimeError("No application migrations")
    return versions, migrations


def library(compose, data=None):
    # Keep the app stopped for transfer. Only this fixture produces the tar stream.
    return compose("run", "--rm", "--no-deps", "-T", "archive", "-C", "/data",
                   *(("-cf", "-", ".") if data is None else ("-xf", "-")), data=data or b"")


def original_path(compose, before):
    row = sql(compose, 'SELECT id, "ownerId", "originalPath" FROM public.asset')
    asset, owner, path = row.split("|")
    if (asset != before["id"] or owner != before["owner"] or
            not path.startswith(("/data/upload/", "/data/library/"))):
        raise RuntimeError("Unexpected original record")
    return path.removeprefix("/data/")


def check_original(files, path):
    # This fixture has one uploaded original, no sidecars and no external libraries.
    found = []
    with tarfile.open(fileobj=io.BytesIO(files)) as archive:
        for member in archive:
            if member.isdir():
                continue
            name = member.name.removeprefix("./")
            if not member.isfile() or ".." in name.split("/") or name.startswith("/"):
                raise ValueError("Unexpected library entry")
            if name.startswith(("upload/", "library/")) and not name.endswith("/.immich"):
                found.append(name)
                if archive.extractfile(member).read() != base64.b64decode(PNG):
                    raise ValueError("Original bytes changed")
    if found != [path]:
        raise ValueError("Database and stored originals disagree")


def checkpoint(event, reply):
    print(event, flush=True)
    if input() != reply:
        raise RuntimeError("Unexpected recovery stage")


def capture(app, before):
    app("stop", "photos")
    app("rm", "-f", "photos")
    expected = schema(app)
    dump = app(*PG, "pg_dump", *ROLES, "-Fc", "--no-owner", "--no-privileges")
    app(*PG, "pg_restore", "--exit-on-error", "--file=/dev/null", data=dump)
    path = original_path(app, before)
    files = library(app)
    check_original(files, path)
    return expected, path, dump, files


def recovered_files(digest, path):
    checkpoint("offline", "recovered")
    if Path("capture").exists():
        raise RuntimeError("Source staging still present")
    guest = Path("recovered/guest")
    dump = (guest / "photos.dump").read_bytes()
    if hashlib.sha256(dump).digest() != digest:
        raise RuntimeError("Recovered Photos dump differs")
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w") as archive:
        archive.add(guest / "library", arcname=".")
    files = buf.getvalue()
    check_original(files, path)
    return dump, files


def offline_grants(point, record):
    """Inspect this one-album fixture without starting the restored application."""
    expected, path, dump, files = point
    with stack() as restored:
        restored(*PG, "pg_restore", *ROLES, "--exit-on-error", "--single-transaction", data=dump)
        if schema(restored) != expected or original_path(restored, record) != path:
            raise RuntimeError("Restored schema or original path changed")
        library(restored, files)
        check_original(library(restored), path)
        grants = sql(restored, 'SELECT "albumId", "userId", role FROM public.album_user')
        sessions = sql(restored, 'SELECT DISTINCT "userId" FROM public.session')
        if restored("ps", "-a", "-q", "photos").strip():
            raise RuntimeError("Expected no application container during offline review")
        return frozenset(tuple(line.split("|")) for line in grants.splitlines()), set(sessions.splitlines())


def older_point(auth):
    # Capture before removal, restart the original source, then actually
    # remove the viewer there. Neither recovered point serves requests.
    with stack() as source:
        start(source)
        record = verify(source, {**auth, "png": PNG, "beforeRemoval": True})
        older = capture(source, record)
        start(source)
        after = verify(source, {**auth, **record, "removeNow": True})
        if after != record:
            raise RuntimeError("Source account, session or album changed during the drill")
        current = capture(source, after)
    album = record["album"]
    first, second = (v["id"] for v in record["access"])
    retained = {(album, record["owner"], "owner"), (album, first, "viewer")}
    removed = (album, second, "viewer")
    # The test knows the two expected outcomes from the source API. The
    # historical database alone cannot tell us what happened afterwards.
    new_grants, new_sessions = offline_grants(current, record)
    old_grants, old_sessions = offline_grants(older, record)
    if new_grants != retained or old_grants != retained | {removed}:
        raise RuntimeError("Unexpected membership in the two restored points")
    if second not in old_sessions or second not in new_sessions:
        raise RuntimeError("Expected separate local session records in both points")
    print("Earlier restore contains the removed viewer grant. Later restore excludes it.")
    print("Both contain local session records. Neither restored app was started.")


def main():
    kopia = sys.argv[1:] == ["--kopia"]
    password = secrets.token_urlsafe(32)
    viewers = [{"credentials": {"email": name + "@example.test",
                                "password": secrets.token_urlsafe(32) + "Aa9!"}}
               for name in ("current", "removed")]
    auth = {"password": password, "viewers": viewers}
    if sys.argv[1:] == ["--older-point"]:
        return older_point(auth)
    if sys.argv[1:] and not kopia:
        raise SystemExit("Unknown Photos replay mode")
    renamed = "Garden after recovery"
    # The standalone drill stops after one restore. With Kopia, make a
    # change on the replacement and require it on a second clean restore.
    for generation in range(3 if kopia else 2):
        with stack() as app:
            if generation == 0:
                start(app)
                before = verify(app, {**auth, "png": PNG})
            else:
                app(*PG, "pg_restore", *ROLES, "--exit-on-error", "--single-transaction", data=dump)
                if schema(app) != expected or original_path(app, before) != path:
                    raise RuntimeError("Restored extensions or original path differ")
                library(app, files)
                del dump, files
                start(app)
                change = kopia and generation == 1
                after = verify(app, {**auth, **before, "rename": renamed if change else None,
                                     "expectedName": renamed if generation == 2 else "Garden"})
                if before != after or schema(app) != expected:
                    raise RuntimeError("Changed application data or schema after startup")
                if not change:
                    print("Restored owner, album, metadata, original and migration history matched")
                    return
            if kopia:
                Path("capture").mkdir(mode=0o700)
                checkpoint("renamed" if generation else "removed", "capture")
            expected, path, dump, files = capture(app, before)
            if kopia:
                Path("capture/photos.dump").write_bytes(dump)
                Path("capture/library.tar").write_bytes(files)
                digest = hashlib.sha256(dump).digest()
                del dump, files
                checkpoint("staged", "saved")
            else:
                print("Source upload and archive checks passed", flush=True)
        if kopia:
            dump, files = recovered_files(digest, path)


if __name__ == "__main__":
    main()
