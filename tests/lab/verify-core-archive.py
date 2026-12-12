#!/usr/bin/env python3
"""Verify a disposable core capture and replay its identity dump in isolated PostgreSQL.

Input: the independently held archive SHA-256 on the first line, then the
unchanged tar bytes streamed from the verified backup destination.
Only the synthetic identity database dump is extracted; other recovery material
is never written to disk. The scratch database has no TCP listener.
"""
import argparse
import hashlib
import os
from pathlib import Path
import re
import subprocess
import sys
import tarfile
import tempfile
import time


def verify(stream, directory):
    expected = stream.readline().decode().strip()
    if not re.fullmatch(r"[a-f0-9]{64}", expected):
        raise ValueError("invalid recovery receipt digest")

    class HashingReader:
        digest = hashlib.sha256()

        def read(self, size=-1):
            data = stream.read(size)
            self.digest.update(data)
            return data

    source = HashingReader()
    names = set()
    dump = directory / "identity.dump"
    with tarfile.open(fileobj=source, mode="r|") as archive:
        for entry in archive:
            name = entry.name.rstrip("/")
            if name in names:
                raise ValueError("duplicate archive entry")
            names.add(name)
            if name == "guest/archive-profile":
                if not entry.isfile() or entry.size != len(b"core-v1\n") or archive.extractfile(entry).read() != b"core-v1\n":
                    raise ValueError("not an explicit core-only archive")
            elif name == "guest/identity.dump":
                if not entry.isfile() or not 1024 < entry.size < 100 * 1024 * 1024:
                    raise ValueError("unexpected identity dump")
                with dump.open("xb") as output:
                    reader = archive.extractfile(entry)
                    while block := reader.read(65536):
                        output.write(block)
                if dump.stat().st_size != entry.size:
                    raise ValueError("identity dump extraction incomplete")
    while source.read(65536):
        pass
    if source.digest.hexdigest() != expected:
        raise ValueError("archive digest differs from the recovery receipt")
    required = {"guest/archive-profile", "guest/identity.dump", "guest/oikela-home-portal/config.json", "capture-complete"}
    if not required <= names or any(name.startswith("guest/library") or name == "guest/photos.dump" for name in names):
        raise ValueError("core archive is incomplete or includes Photos data")
    return dump


def replay(bin_dir, directory, dump, owner):
    if not re.fullmatch(r"[A-Za-z0-9._+-]+@[A-Za-z0-9.-]+", owner):
        raise ValueError("expected a synthetic lab owner address")
    data, socket = directory / "data", directory / "socket"
    socket.mkdir()
    env = dict(os.environ, LC_ALL="C", PGHOST=str(socket), PGPORT="5432", PGUSER="fixture", PGDATABASE="postgres")

    def call(name, *args, capture=False):
        return subprocess.run([str(bin_dir / name), *args], env=env, check=True,
                              stdout=subprocess.PIPE if capture else subprocess.DEVNULL,
                              stderr=subprocess.PIPE, text=True)

    call("initdb", "-D", str(data), "-U", "fixture", "-A", "trust", "--locale=C",
         "--encoding=UTF8", "--no-instructions")
    with (directory / "postgres.log").open("w") as log:
        server = subprocess.Popen([str(bin_dir / "postgres"), "-D", str(data), "-h", "", "-k", str(socket)],
                                  env=env, stdout=log, stderr=log)
        try:
            for _ in range(50):
                if subprocess.run([str(bin_dir / "pg_isready")], env=env, stdout=subprocess.DEVNULL,
                                  stderr=subprocess.DEVNULL).returncode == 0:
                    break
                time.sleep(.2)
            else:
                raise RuntimeError("isolated PostgreSQL did not become ready")
            call("createdb", "zitadel")
            call("pg_restore", "--exit-on-error", "--no-owner", "--no-privileges", "--dbname=zitadel", str(dump))
            query = f"select count(*) from projections.users14 u where to_jsonb(u)::text like '%{owner}%';"
            if call("psql", "-d", "zitadel", "-At", "-c", query, capture=True).stdout.strip() != "1":
                raise ValueError("recorded owner did not uniquely match the restored database")
        finally:
            server.terminate()
            server.wait(timeout=15)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--postgres", type=Path, required=True, help="PostgreSQL 17 binary directory")
    parser.add_argument("--owner", required=True, help="synthetic owner account address")
    args = parser.parse_args()
    os.umask(0o077)
    with tempfile.TemporaryDirectory(prefix="oikela-core-restore-") as scratch:
        directory = Path(scratch)
        dump = verify(sys.stdin.buffer, directory)
        print("Archive digest and core-only contents verified.", flush=True)
        replay(args.postgres, directory, dump, args.owner)
        print("Isolated PostgreSQL replay verified the owner.", flush=True)
    print("Temporary restore material removed.", flush=True)


if __name__ == "__main__":
    main()
