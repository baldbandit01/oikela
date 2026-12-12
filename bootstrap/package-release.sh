#!/usr/bin/env bash
# Package an independently verified, already built Linux AMD64 executable.
set -euo pipefail
umask 077
usage() {
    echo 'Usage: package-release.sh --binary FILE --binary-sha256 HEX --version MAJOR.MINOR.PATCH --revision GIT_REVISION --output-dir NEW_DIRECTORY [--windows-binary FILE --windows-binary-sha256 HEX]'
}
die() { printf 'package-release: %s\n' "$*" >&2; exit 1; }

binary= binary_hash= version= revision= output= windows_binary= windows_hash=
while (( $# )); do
    case "$1" in
        -h|--help) usage; exit 0 ;;
        --binary|--binary-sha256|--version|--revision|--output-dir|--windows-binary|--windows-binary-sha256)
            (( $# >= 2 )) && [[ -n $2 && $2 != --* ]] || die "missing value for $1"
            case "$1" in
                --binary) binary=$2 ;;
                --binary-sha256) binary_hash=$2 ;;
                --version) version=$2 ;;
                --revision) revision=$2 ;;
                --output-dir) output=$2 ;;
                --windows-binary) windows_binary=$2 ;;
                --windows-binary-sha256) windows_hash=$2 ;;
            esac
            shift 2 ;;
        *) die "unknown option: $1" ;;
    esac
done
[[ -n $output && -f $binary && -r $binary ]] || die 'need a readable binary and new output directory'
[[ $binary_hash =~ ^[0-9a-f]{64}$ ]] || die 'expected lowercase SHA-256 for the binary'
[[ $revision =~ ^([0-9a-f]{40}|[0-9a-f]{64})$ ]] || die 'expected a full Git revision'

[[ $version =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || die 'expected a stable semantic version (MAJOR.MINOR.PATCH)'

repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
stage=$(mktemp -d "${TMPDIR:-/tmp}/oikela-package.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT

name=oikela-linux-amd64
install -m 755 -- "$binary" "$stage/$name"
actual=$(sha256sum < "$stage/$name")
[[ ${actual%% *} == "$binary_hash" ]] || die 'binary SHA-256 mismatch'
kind=$(LC_ALL=C file -b -- "$stage/$name")
[[ $kind == 'ELF 64-bit LSB executable, x86-64,'* && $kind == *'statically linked'* ]] ||
    die 'binary must be a static Linux AMD64 ELF executable'

install -m 755 -- "$repo/bootstrap/install-controller.sh" "$stage/install-controller.sh"
install -m 755 -- "$repo/bootstrap/setup-controller.sh" "$stage/setup-controller.sh"
helpers=(capture-controller-host-key.pl)
for helper in "${helpers[@]}"; do
    install -m 644 -- "$repo/bootstrap/$helper" "$stage/$helper"
done
install -m 644 -- "$repo/docs/install-controller.md" "$stage/INSTALL.md"
install -m 644 -- "$repo/inventory/examples/proxmox-controller-dev.json" "$stage/controller.example.json"
printf 'version=%s\nbinary_revision=%s\nbinary_sha256=%s\nplatform=linux/amd64\n' \
    "$version" "$revision" "$binary_hash" > "$stage/RELEASE"

archive="oikela-$version-linux-amd64.tar.gz"
assets=("$name" install-controller.sh setup-controller.sh "${helpers[@]}" INSTALL.md controller.example.json RELEASE)
(
    cd -- "$stage"
    sha256sum -- "${assets[@]}" > SHA256SUMS
    tar --sort=name --mtime='@0' --owner=0 --group=0 --numeric-owner \
        -cf - -- "${assets[@]}" SHA256SUMS | gzip -n > "$archive"
    sha256sum -- "$archive" > "$archive.sha256"
    # Generate the standalone launcher after creating the archive so its pin
    # can cover the complete archive. The launcher inside stays usable offline.
    read -r archive_hash _ < "$archive.sha256"
    sed -e "s/^bundled_release_version=$/bundled_release_version=$version/" \
        -e "s/^bundled_archive_sha256=$/bundled_archive_sha256=$archive_hash/" \
        setup-controller.sh > setup-controller.pinned
    grep -Fxq "bundled_release_version=$version" setup-controller.pinned ||
        die 'standalone launcher is missing its version pin'
    grep -Fxq "bundled_archive_sha256=$archive_hash" setup-controller.pinned ||
        die 'standalone launcher is missing its archive checksum pin'
    mv -- setup-controller.pinned setup-controller.sh
    sha256sum -- "${assets[@]}" > SHA256SUMS
    sha256sum -- setup-controller.sh > setup-controller.sh.sha256
)
windows_assets=()
if [[ -n $windows_binary || -n $windows_hash ]]; then
    [[ -f $windows_binary && $windows_hash =~ ^[0-9a-f]{64}$ ]] ||
        die 'supply a Windows executable and its expected SHA-256'
    install -m 755 -- "$windows_binary" "$stage/oikela-enroll.exe"
    actual=$(sha256sum < "$stage/oikela-enroll.exe")
    [[ ${actual%% *} == "$windows_hash" ]] || die 'Windows executable SHA-256 mismatch'
    kind=$(LC_ALL=C file -b -- "$stage/oikela-enroll.exe")
    [[ $kind == 'PE32+'* && $kind == *x86-64* ]] || die 'Windows executable must be AMD64 PE32+'
    windows_archive="oikela-$version-windows-amd64.zip"
    (
        cd "$stage"
        python3 - "$windows_archive" <<'PYZIP'
import pathlib
import sys
import zipfile

with zipfile.ZipFile(sys.argv[1], "w", compression=zipfile.ZIP_DEFLATED) as archive:
    for name in ("oikela-enroll.exe", "oikela-linux-amd64", "RELEASE"):
        info = zipfile.ZipInfo(name)
        info.compress_type = zipfile.ZIP_DEFLATED
        archive.writestr(info, pathlib.Path(name).read_bytes())
PYZIP
        sha256sum -- "$windows_archive" > "$windows_archive.sha256"
    )
    windows_assets=("$stage/$windows_archive" "$stage/$windows_archive.sha256")
fi
# Do not overwrite an existing package or copy arbitrary private inputs.
mkdir -- "$output"
install -m 755 -- "$stage/$name" "$stage/install-controller.sh" "$stage/setup-controller.sh" "$output/"
install -m 644 -- "$stage/INSTALL.md" "$stage/controller.example.json" "$stage/RELEASE" "${helpers[@]/#/$stage/}" \
    "$stage/SHA256SUMS" "$stage/$archive" "$stage/$archive.sha256" "$stage/setup-controller.sh.sha256" "${windows_assets[@]}" "$output/"
printf 'Packaged %s in %s\n' "$archive" "$output"
