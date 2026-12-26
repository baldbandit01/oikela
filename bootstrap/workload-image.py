#!/usr/bin/env python3
"""Resolve approved Debian image metadata and stage verified bytes on Proxmox."""
import argparse
import gzip
import hashlib
import io
import json
import os
import re
import stat
import signal
import subprocess
import tempfile
from pathlib import Path
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler, build_opener

DEBIAN = "https://cdimage.debian.org/images/cloud/trixie/"
PROXMOX = "https://download.proxmox.com/images/system/"
APL_INDEX = "https://download.proxmox.com/images/aplinfo-pve-9.dat"
APL_KEYRING = "/usr/share/doc/pve-manager/trustedkeys.gpg"
METADATA_LIMIT = 4 * 1024 * 1024
VM_NAME = r"debian-13-genericcloud-amd64-([0-9]{8}-[0-9]+)\.qcow2"
CT_NAME = r"debian-13-standard_(13\.[0-9]+-[0-9]+)_amd64\.tar\.zst"


class PublisherRedirect(HTTPRedirectHandler):
    def __init__(self, allow_mirror=False):
        self.allow_mirror = allow_mirror

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        old, new = urlsplit(req.full_url), urlsplit(newurl)
        mirror = (self.allow_mirror and old.netloc == "cdimage.debian.org"
                  and new.path == old.path and not new.query and not new.fragment)
        if (new.scheme != "https" or new.username or new.password
                or (new.netloc != old.netloc and not mirror)):
            raise ValueError("publisher redirected outside trusted HTTPS origin")
        return super().redirect_request(req, fp, code, msg, headers, newurl)


def open_url(url, allow_mirror=False):
    return build_opener(PublisherRedirect(allow_mirror)).open(url, timeout=60)


def metadata_bytes(url):
    with open_url(url) as response:
        data = response.read(METADATA_LIMIT + 1)
    if len(data) > METADATA_LIMIT:
        raise ValueError("publisher metadata exceeds size limit")
    return data


def metadata(url):
    return metadata_bytes(url).decode("utf-8")


def lxc_catalog():
    with tempfile.TemporaryDirectory(prefix="oikela-aplinfo-") as directory:
        index = Path(directory) / "index"
        signature = Path(directory) / "index.asc"
        signature.write_bytes(metadata_bytes(APL_INDEX + ".asc"))
        with gzip.GzipFile(fileobj=io.BytesIO(metadata_bytes(APL_INDEX + ".gz"))) as compressed:
            data = compressed.read(METADATA_LIMIT + 1)
        if len(data) > METADATA_LIMIT:
            raise ValueError("publisher index exceeds size limit")
        index.write_bytes(data)
        subprocess.run(["/usr/bin/sqv", "--keyring", APL_KEYRING, signature, index],
                       check=True, stdout=subprocess.DEVNULL)
    entries = {}
    for record in re.split(r"\r?\n\r?\n", data.decode("utf-8")):
        locations = re.findall(r"(?im)^location: system/(" + CT_NAME + r")\s*$", record)
        if not locations:
            continue
        if len(locations) != 1:
            raise ValueError("ambiguous archive location in signed index")
        name, version = locations[0]
        digests = re.findall(r"(?im)^sha512sum: ([a-f0-9]{128})[ \t]*$", record)
        if len(digests) != 1 or name in entries:
            raise ValueError("missing or ambiguous SHA-512 in signed index")
        entries[name] = (tuple(map(int, re.split(r"[.-]", version))), digests[0])
    return entries


def manifest(text):
    entries = []
    for line in text.splitlines():
        fields = line.split()
        if len(fields) < 2:
            continue
        name = fields[1].removeprefix("*")
        if name != "debian-13-genericcloud-amd64.qcow2" and not re.fullmatch(VM_NAME, name):
            continue
        if len(fields) != 2 or not re.fullmatch(r"[a-f0-9]{128}", fields[0]):
            raise ValueError("invalid Debian candidate checksum")
        entries.append((fields[0], name))
    return entries


def exact_checksum(kind, url):
    name = urlsplit(url).path.rsplit("/", 1)[-1]
    if kind == "qemu":
        entries = manifest(metadata(url.rsplit("/", 1)[0] + "/SHA512SUMS"))
        matches = [digest for digest, filename in entries if filename == name]
        if len(matches) == 1:
            return matches[0]
    else:
        entry = lxc_catalog().get(name)
        if entry is not None:
            return entry[1]
    raise ValueError("exact image is missing or ambiguous in publisher metadata")


def resolve(kind):
    if kind == "qemu":
        latest = manifest(metadata(DEBIAN + "latest/SHA512SUMS"))
        dated = [(digest, name) for digest, name in latest if re.fullmatch(VM_NAME, name)]
        alias = [digest for digest, name in latest if name == "debian-13-genericcloud-amd64.qcow2"]
        if dated:
            if len(dated) != 1 or (alias and alias != [dated[0][0]]):
                raise ValueError("ambiguous or conflicting Debian candidates")
            digest, name = dated[0]
            url = DEBIAN + re.fullmatch(VM_NAME, name)[1] + "/" + name
            if exact_checksum(kind, url) != digest:
                raise ValueError("dated publisher manifest could not confirm the candidate")
        else:
            if len(alias) != 1:
                raise ValueError("missing unique latest Debian image checksum")
            builds = sorted(set(re.findall(r'href="([0-9]{8}-[0-9]+)/"', metadata(DEBIAN))),
                            key=lambda value: tuple(map(int, value.split("-"))), reverse=True)
            if len({tuple(map(int, build.split("-"))) for build in builds}) != len(builds):
                raise ValueError("ambiguous Debian build revisions")
            for build in builds[:10]:
                filename = f"debian-13-genericcloud-amd64-{build}.qcow2"
                dated = [(digest, name) for digest, name in manifest(metadata(DEBIAN + build + "/SHA512SUMS"))
                         if name == filename]
                if len(dated) != 1:
                    raise ValueError("missing or ambiguous dated Debian candidate")
                if dated[0][0] == alias[0]:
                    break
                dated = []
        if len(dated) != 1:
            raise ValueError("expected exactly one dated Debian cloud image")
        digest, name = dated[0]
        return {"image_url": DEBIAN + re.fullmatch(VM_NAME, name)[1] + "/" + name,
                "image_checksum": digest}
    entries = lxc_catalog()
    if not entries:
        raise ValueError("no Debian 13 AMD64 container archive found")
    name = max(entries, key=lambda name: entries[name][0])
    return {"image_url": PROXMOX + name, "image_checksum": entries[name][1]}


def verify_staged(review, destination):
    expected = review["target"]["image_checksum"]
    algorithm = "sha512" if len(expected) == 128 else "sha256"
    fd = os.open(destination, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(fd, "rb") as source:
        info = os.fstat(source.fileno())
        if not stat.S_ISREG(info.st_mode) or info.st_size > 4 * 1024 ** 3:
            raise ValueError("expected a regular staged image of at most 4 GiB")
        digest = hashlib.new(algorithm)
        while chunk := source.read(1024 * 1024):
            digest.update(chunk)
    if digest.hexdigest() != expected:
        raise ValueError("staged image checksum mismatch")


def stage(review, destination):
    target = review["target"]
    expected = target["image_checksum"]
    algorithm = "sha512" if len(expected) == 128 else "sha256"
    # The verified plan has a fixed publisher URL and a job-specific volume.
    # Never replace any existing image, even if its digest is identical.
    destination = Path(destination)
    if destination.exists() or destination.is_symlink():
        raise FileExistsError(f"staging destination already exists: {destination}")
    if exact_checksum(target["kind"], target["image_url"]) != expected:
        raise ValueError("approved image checksum differs from publisher metadata")
    fd, temporary = tempfile.mkstemp(prefix=f".partial-{destination.name}.", dir=destination.parent)
    try:
        digest = hashlib.new(algorithm)
        with os.fdopen(fd, "wb") as output, open_url(target["image_url"], allow_mirror=True) as source:
            total = 0
            while chunk := source.read(1024 * 1024):
                total += len(chunk)
                if total > 4 * 1024 ** 3:
                    raise ValueError("image exceeds 4 GiB staging limit")
                digest.update(chunk)
                output.write(chunk)
            output.flush()
            os.fsync(output.fileno())
        if digest.hexdigest() != expected:
            raise ValueError("upstream image checksum mismatch")
        # Atomic no-overwrite publication on the same filesystem.
        os.link(temporary, destination)
    finally:
        os.unlink(temporary)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--resolve", choices=("qemu", "lxc"))
    parser.add_argument("--binary")
    parser.add_argument("--plan")
    parser.add_argument("--approve")
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--assert-absent", action="store_true")
    modes.add_argument("--remove-staged", action="store_true")
    modes.add_argument("--resume-staged", action="store_true")
    modes.add_argument("--verify-staged", action="store_true",
                        help="check an existing approved volume offline")
    args = parser.parse_args()
    if args.resolve:
        if args.verify_staged or args.remove_staged or args.resume_staged or args.assert_absent:
            parser.error("--verify-staged requires a reviewed plan")
        print(json.dumps(resolve(args.resolve), indent=2))
        return
    if not all((args.binary, args.plan, args.approve)):
        parser.error("stage requires --binary, --plan and --approve")
    review = json.loads(subprocess.check_output(
        [args.binary, "provider", "workload", "--plan", args.plan], text=True))
    if review["approval_sha256"] != args.approve:
        raise ValueError("approval does not match workload plan")
    volume = review["image_volume"]
    target = review["target"]
    storage = json.loads(subprocess.check_output(
        ["pvesh", "get", f"/nodes/{target['node']}/storage/{target['image_storage']}/status",
         "--output-format", "json"], text=True))
    content = volume.split(":", 1)[1].split("/", 1)[0]
    if not storage.get("active") or content not in storage.get("content", "").split(","):
        raise ValueError(f"image storage must be active and support {content}")
    destination = subprocess.check_output(["pvesm", "path", volume], text=True).strip()
    if not Path(destination).is_absolute() or Path(destination).name != volume.rsplit("/", 1)[1]:
        raise ValueError("unexpected provider storage path")
    if args.assert_absent:
        if os.path.lexists(destination):
            raise FileExistsError(f"staging volume already exists: {volume}")
        return
    if args.verify_staged or args.remove_staged or args.resume_staged:
        try:
            verify_staged(review, destination)
        except FileNotFoundError:
            if args.resume_staged:
                stage(review, destination)
                return
            if args.remove_staged:
                return
            raise
        if args.remove_staged:
            Path(destination).unlink()
            return
        print(f"Staged image matches approval: {volume}")
    else:
        stage(review, destination)
        print(f"Verified image staged: {volume}")


def interrupt(_signum, _frame):
    raise KeyboardInterrupt


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, interrupt)
    try:
        main()
    except KeyboardInterrupt:
        raise SystemExit("workload-image: interrupted") from None
    except (OSError, ValueError, KeyError, subprocess.CalledProcessError) as error:
        raise SystemExit(f"workload-image: {error}") from None
