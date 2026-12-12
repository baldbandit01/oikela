#!/usr/bin/env bash
# Explicit offline repair for an inspected, stopped, claimed controller.
set -euo pipefail
umask 077
die() { printf '%s\n' "$*" >&2; exit 1; }
[[ $# == 3 && $2 =~ ^[0-9a-f]{64}$ && $3 =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z][A-Za-z0-9-]*\.[0-9]+)?$ ]] ||
    die 'Usage: bash recover-controller.sh STAGED_BINARY TRUSTED_BINARY_SHA256 TRUSTED_VERSION'
(( EUID != 0 )) || die 'Run as the enrolled controller service account.'
base=$HOME/.local/share/oikela/controller
state=$base/state
unit=oikela-controller.service
[[ -d $base && ! -L $base && -d $state && ! -L $state && -f $state/recovery.sha256 &&
   ! -L $state/recovery.sha256 && ! -L $base/enroll.lock ]] || die 'Review the installed controller and administrator state.'
exec 9>"$base/enroll.lock"
flock -n 9 || die 'Enrollment is active.'
for service in "$unit" oikela-controller-update.service; do
    status=$(systemctl --user show -p ActiveState --value "$service") || die 'Cannot confirm service status.'
    [[ $status == inactive || $status == failed ]] || die 'Inspect active operations and stop the controller before recovery.'
done
saved=$(mktemp -d "$base/.recovery.XXXXXXXX")
printf 'Keep this private recovery record: %s\n' "$saved"
install -m 0700 -- "$1" "$saved/candidate"
actual=$(sha256sum < "$saved/candidate")
[[ ${actual%% *} == "$2" ]] || die 'Incorrect staged executable checksum.'
[[ $("$saved/candidate" resident --state "$state" version) == "$3" ]] || die 'Incorrect staged version.'
"$saved/candidate" resident --state "$state" refresh-idle
for path in "$base/oikela" "$base/oikela.previous-update" "$state/controller-update.json" "$state/controller-release-check.json"; do
    [[ ! -L $path && ( ! -e $path || -f $path ) ]] || die 'Unexpected recovery file type.'
done
# Preserve evidence even if power fails between operations. A retry uses a new directory.
if [[ -f $base/oikela ]]; then ln -- "$base/oikela" "$saved/installed"; fi
for path in "$base/oikela.previous-update" "$state/controller-update.json" "$state/controller-release-check.json"; do
    if [[ -f $path ]]; then mv -- "$path" "$saved/"; fi
done
mv -T -- "$saved/candidate" "$base/oikela"
systemctl --user start "$unit"
"$base/oikela" resident --state "$state" verify-running
printf 'Verified controller %s. Confirm administrator sign-in and inspect prior operations.\n' "$3"
