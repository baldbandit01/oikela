"""Construct a complete local release set from one reviewed Git checkout."""
import argparse
import gzip
import hashlib
import io
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tarfile
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
NUMBER = r"(?:0|[1-9][0-9]{0,8})"
STABLE = rf"{NUMBER}\.{NUMBER}\.{NUMBER}"
VERSION = rf"{STABLE}(?:-[A-Za-z][A-Za-z0-9-]*\.{NUMBER})?"
LINUX = "oikela-linux-amd64"
WINDOWS = "oikela-enroll.exe"
SETUP_LINUX = "oikela-setup-linux-amd64"
SETUP_WINDOWS = "Oikela-Setup.exe"
INPUTS = """go.mod go.sum cmd internal LICENSE LICENSES TRADEMARKS.md
docs/licensing.md docs/install-controller.md docs/releases.md
brand/assets.go brand/generate.py brand/requirements.txt brand/tokens.json
brand/source/soft-spiral.svg brand/source/wordmark.json brand/source/icons.json
brand/dist/logos/horizontal-color.svg brand/dist/logos/horizontal-dark.svg
brand/dist/css/tokens.css brand/dist/fonts/outfit.woff2 brand/dist/fonts/dm-sans.woff2
brand/dist/fonts/outfit-OFL.txt brand/dist/fonts/dm-sans-OFL.txt
inventory/examples/proxmox-controller-dev.json bootstrap""".split()


def run(*args, cwd=ROOT):
    return subprocess.check_output(args, cwd=cwd, text=True).strip()


def digest(data):
    return hashlib.sha256(data).hexdigest()


def checksums(files):
    return "".join(f"{digest(files[k])}  {k}\n" for k in sorted(files)).encode()


def archive(files, windows=False):
    buf = io.BytesIO()
    if windows:
        with zipfile.ZipFile(buf, "w") as out:
            for name, data in sorted(files.items()):
                out.writestr(zipfile.ZipInfo(name), data, compress_type=zipfile.ZIP_DEFLATED)
    else:
        with tarfile.open(fileobj=buf, mode="w") as out:
            for name, data in sorted(files.items()):
                info = tarfile.TarInfo(name)
                info.size = len(data)
                info.mode = 0o755 if name == LINUX or name.endswith(".sh") else 0o644
                out.addfile(info, io.BytesIO(data))
        return gzip.compress(buf.getvalue(), compresslevel=6, mtime=0)
    return buf.getvalue()


def prepare_source(src, version, revision):
    if run("git", "rev-parse", "HEAD") != revision or run("git", "status", "--porcelain"):
        raise SystemExit("Use a clean checkout of the exact requested revision")
    tree = subprocess.check_output(["git", "archive", revision, "--", *INPUTS], cwd=ROOT)
    with tarfile.open(fileobj=io.BytesIO(tree)) as git:
        for member in git:
            if member.isdir():
                continue
            if not member.isfile():
                raise SystemExit("Unexpected non-file source input")
            dest = src / member.name
            dest.parent.mkdir(parents=True, exist_ok=True)
            dest.write_bytes(git.extractfile(member).read())
    run("go", "mod", "verify", cwd=src)
    run("go", "mod", "vendor", cwd=src)
    vendor = src / "vendor"
    modules = (vendor / "modules.txt").read_text()
    for mod in re.findall(r"^# (\S+) ", modules, re.M):
        if not (vendor / mod / "LICENSE").is_file():
            raise SystemExit(f"Review missing license for {mod}")
    goroot = Path(run("go", "env", "GOROOT"))
    notices = ["Go runtime and standard library", run("go", "version"), modules]
    for root in (goroot, goroot / "src/vendor", vendor):
        paths = [root / "LICENSE", root / "PATENTS"] if root == goroot else sorted(root.rglob("*"))
        for path in paths:
            if path.name.upper().startswith(("LICENSE", "NOTICE", "COPYING", "PATENTS", "AUTHORS")) and path.is_file():
                notices.extend([str(path.relative_to(src if root == vendor else goroot)), path.read_text()])
    (src / "THIRD-PARTY.txt").write_text("\n\n".join(notices))
    (src / "BUILD.json").write_text(json.dumps(dict(version=version, revision=revision,
        toolchain=run("go", "version"), rebuild="python3 -I bootstrap/package_release.py --rebuild --output-dir NEW_DIR"))+"\n")


def build(src, version, source):
    # The source archive precedes the generated embed so there is no recursion.
    pkg = src / "internal/distribution"
    (pkg / "source.tar.gz").write_bytes(source)
    (pkg / "embedded.go").write_text('''package distribution
import _ "embed"
//go:embed source.tar.gz
var bundled []byte
func init() { source = bundled }
''')
    flags = f"-X main.releaseVersion={version}"
    if re.fullmatch(STABLE, version):
        flags += " -X oikela/internal/resident.releaseChannel=github"
    binaries = {}
    for system, name, command in (("linux", LINUX, "oikela"), ("windows", WINDOWS, "oikela"),
                                  ("linux", SETUP_LINUX, "oikela-setup"), ("windows", SETUP_WINDOWS, "oikela-setup")):
        path = src.parent / name
        # Private engineering experiment only. Rebuild the exact tagged source.
        demo = ["-tags=oikela_photos_demo"] if version == "0.4.0-photosdemo.2" else []
        subprocess.run(["go", "build", *demo, "-mod=vendor", "-trimpath", "-buildvcs=false",
                        "-ldflags", flags, "-o", path, "./cmd/"+command], check=True, cwd=src,
                       env=dict(os.environ, GOOS=system, GOARCH="amd64", CGO_ENABLED="0"))
        kind = run("file", "-b", path)
        if "x86-64" not in kind or (system == "linux" and not (
                kind.startswith("ELF 64-bit LSB executable") and "statically linked" in kind)) or (
                system == "windows" and not kind.startswith("PE32+")):
            raise SystemExit(f"Unexpected executable format for {name}")
        binaries[name] = path.read_bytes()
    if run(src.parent / LINUX, "resident", "--state", src.parent / "state", "version") != version:
        raise SystemExit("Built version mismatch")
    return binaries


def assemble(src, version, revision, notes):
    files = {p.relative_to(src).as_posix(): p.read_bytes() for p in sorted(src.rglob("*")) if p.is_file()}
    source = archive(files)
    binaries = build(src, version, source)
    source_name = f"oikela-{version}-source.tar.gz"
    assets = {source_name: source, "RELEASE-NOTES.md": notes,
              SETUP_LINUX: binaries[SETUP_LINUX], SETUP_WINDOWS: binaries[SETUP_WINDOWS]}
    common = {n: files[n] for n in ("LICENSE", "TRADEMARKS.md", "THIRD-PARTY.txt", "docs/licensing.md",
                                    "brand/dist/fonts/outfit-OFL.txt", "brand/dist/fonts/dm-sans-OFL.txt")}
    common.update({k: v for k, v in files.items() if k.startswith("LICENSES/")})
    common.update({LINUX: binaries[LINUX], "INSTALL.md": files["docs/install-controller.md"],
                   source_name: source, "RELEASE-NOTES.md": notes})
    metadata = (f"version={version}\nbinary_revision={revision}\nbinary_sha256={digest(binaries[LINUX])}\n"
                f"source_sha256={digest(source)}\n")
    linux = dict(common, RELEASE=(metadata+"platform=linux/amd64\n").encode())
    for name in ("install-controller.sh", "setup-controller.sh", "capture-controller-host-key.pl", "recover-controller.sh"):
        linux[name] = files["bootstrap/"+name]
    linux["controller.example.json"] = files["inventory/examples/proxmox-controller-dev.json"]
    windows = {**common, WINDOWS: binaries[WINDOWS], "RELEASE": (metadata+
        f"platform=windows/amd64\nwindows_sha256={digest(binaries[WINDOWS])}\n").encode()}
    for content, suffix, launcher in ((linux, "linux-amd64.tar.gz", "get-oikela.sh"),
                                      (windows, "windows-amd64.zip", "get-oikela.ps1")):
        name = f"oikela-{version}-{suffix}"
        content["SHA256SUMS"] = checksums(content)
        assets[name] = archive(content, content is windows)
        pin = digest(assets[name])
        template = files["bootstrap/"+launcher].decode()
        if template.count("@VERSION@") != 1 or template.count("@SHA256@") != 1:
            raise SystemExit("Missing launcher pins")
        assets[launcher] = template.replace("@VERSION@", version).replace("@SHA256@", pin).encode()
        if content is linux:
            host = linux["setup-controller.sh"].decode()
            for key, value in (("bundled_release_version", version), ("bundled_archive_sha256", pin)):
                if host.count(key+"=\n") != 1:
                    raise SystemExit("Missing host pin")
                host = host.replace(key+"=\n", f"{key}={value}\n")
            assets["setup-controller.sh"] = host.encode()
            assets["RELEASE"] = linux["RELEASE"]
            if re.fullmatch(STABLE, version):
                assets["controller-release.json"] = (json.dumps(dict(version=version, archive_sha256=pin,
                    notes=notes.decode()), ensure_ascii=False, indent=2)+"\n").encode()
    for name, data in list(assets.items()):
        assets[name+".sha256"] = checksums({name: data})
    assets["SHA256SUMS"] = checksums(assets)
    return assets


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version")
    parser.add_argument("--revision")
    parser.add_argument("--notes", type=Path)
    parser.add_argument("--output-dir", required=True, type=Path)
    parser.add_argument("--rebuild", action="store_true", help="Rebuild binaries from unpacked corresponding source")
    args = parser.parse_args()
    os.umask(0o077)
    os.environ.update(GOENV="off", GOWORK="off", GOTOOLCHAIN="local", GOFLAGS="", GOAMD64="v1", GOPROXY="off")
    out = args.output_dir.resolve()
    if out.exists() or out.is_relative_to(ROOT):
        parser.error("Use a new output directory outside the source tree")
    with tempfile.TemporaryDirectory(dir=out.parent) as temp:
        src = Path(temp) / "src"
        if args.rebuild:
            info = json.loads((ROOT / "BUILD.json").read_text())
            if run("go", "version") != info["toolchain"]:
                parser.error("Use "+info["toolchain"])
            shutil.copytree(ROOT, src)
            source = archive({p.relative_to(src).as_posix(): p.read_bytes() for p in src.rglob("*") if p.is_file()})
            assets = build(src, info["version"], source)
        else:
            if not re.fullmatch(VERSION, args.version or "") or not re.fullmatch("[0-9a-f]{40}", args.revision or ""):
                parser.error("Supply an unprefixed stable or numbered prerelease version and full commit")
            if not args.notes or not 1 <= len(notes := args.notes.read_text().strip().encode()) <= 12000:
                parser.error("Supply reviewed UTF-8 notes of 1–12000 bytes")
            prepare_source(src, args.version, args.revision)
            assets = assemble(src, args.version, args.revision, notes)
        stage = Path(temp) / "assets"
        stage.mkdir()
        for name, data in assets.items():
            (stage / name).write_bytes(data)
            if name.endswith(".sh") or name in (LINUX, SETUP_LINUX):
                (stage / name).chmod(0o700)
        stage.rename(out)


if __name__ == "__main__":
    main()
