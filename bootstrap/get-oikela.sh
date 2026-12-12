#!/bin/sh
# Release construction pins this template to one immutable archive.
set -eu
umask 077

version=@VERSION@
archive_sha256=@SHA256@
archive=oikela-$version-linux-amd64.tar.gz

die() {
    printf 'Oikela: %s\n' "$*" >&2
    exit 1
}

case "$archive_sha256" in
    *[!0123456789abcdef]*) die 'The release archive checksum is invalid.' ;;
esac
[ "${#archive_sha256}" -eq 64 ] || die 'This launcher has no verified release archive yet.'
[ "$(uname -s)/$(uname -m)" = 'Linux/x86_64' ] ||
    die 'This installer needs a Linux AMD64 workstation.'
staged=
if [ "${1:-}" = --archive ]; then
    [ "$#" -ge 2 ] && [ -f "$2" ] || die 'Provide a staged release file after --archive.'
    staged=$2
    shift 2
fi
if [ "$(id -u)" = 0 ]; then
    command -v pveversion >/dev/null 2>&1 && [ -d /etc/pve ] ||
        die 'Use root only on the Proxmox node. On a workstation, run as your regular user.'
    set -- --proxmox-host "$@"
fi
for command in sha256sum tar ssh ssh-keygen; do
    command -v "$command" >/dev/null 2>&1 || die "Install $command on your workstation first."
done

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

if [ -n "$staged" ]; then
    cp -- "$staged" "$work/$archive"
else
    command -v curl >/dev/null || die 'Install curl or provide --archive.'
    printf 'Downloading Oikela %s from the approved release channel…\n' "$version"
    curl --disable --globoff --disallow-username-in-url --fail --silent --show-error \
        --location --max-redirs 3 --proto '=https' --proto-redir '=https' --max-time 600 \
        --output "$work/$archive" --url "https://github.com/baldbandit01/oikela/releases/download/v$version/$archive"
fi
printf '%s  %s\n' "$archive_sha256" "$work/$archive" | sha256sum -c -
tar -xzf "$work/$archive" -C "$work"
(cd "$work" && sha256sum -c SHA256SUMS)
grep -Fxq "version=$version" "$work/RELEASE" || die 'Unexpected release version.'
"$work/oikela-linux-amd64" enroll "$@"
