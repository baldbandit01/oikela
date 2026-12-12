#!/bin/sh
# Stable workstation enrollment entry point. Advance the version and digest
# together after verifying the corresponding Forgejo package and source tag.
set -eu
umask 077

version=0.2.20
archive_sha256=d99e43dcd44d53455e53dd2c537e0709387b49e334e99910e44129c2557e0661
registry=${OIKELA_RELEASE_PACKAGE_BASE:-}
archive=oikela-$version-linux-amd64.tar.gz

die() {
    printf 'Oikela: %s\n' "$*" >&2
    exit 1
}

case "$registry" in
    https://?*) ;;
    *) die 'Set OIKELA_RELEASE_PACKAGE_BASE to the approved HTTPS package base.' ;;
esac
case "$registry" in
    *[@?#]*) die 'The release package base must have no credentials, query, or fragment.' ;;
esac
registry=${registry%/}

case "$archive_sha256" in
    *[!0123456789abcdef]*) die 'The release archive checksum is invalid.' ;;
esac
[ "${#archive_sha256}" -eq 64 ] || die 'This launcher has no verified release archive yet.'
[ "$(uname -s)/$(uname -m)" = 'Linux/x86_64' ] ||
    die 'This installer needs a Linux AMD64 workstation.'
if [ "$(id -u)" = 0 ]; then
    command -v pveversion >/dev/null 2>&1 && [ -d /etc/pve ] ||
        die 'Use root only on the Proxmox node. On a workstation, run as your regular user.'
    set -- --proxmox-host "$@"
fi
for command in curl sha256sum tar ssh ssh-keygen; do
    command -v "$command" >/dev/null 2>&1 || die "Install $command on your workstation first."
done

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

printf 'Downloading Oikela %s from the approved release channel…\n' "$version"
curl --disable --fail --silent --show-error --proto '=https' \
    --output "$work/$archive" "$registry/$version/$archive"
printf '%s  %s\n' "$archive_sha256" "$work/$archive" | sha256sum -c -
tar -xzf "$work/$archive" -C "$work"
(cd "$work" && sha256sum -c SHA256SUMS)
"$work/oikela-linux-amd64" enroll "$@"
