#!/usr/bin/env bash
# Build once. Inspect a separate copy, leaving the output ready for upload.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
version=${2:-0.4.0-alpha.1}
out=${1:?New output directory required}
cache=${OIKELA_CLOUD_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/oikela-cloud}
export PATH="$cache/go-1.27.5/bin:$PATH" GOCACHE="$cache/go-build" GOMODCACHE="$cache/go-mod"
export GOENV=off GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOMAXPROCS=4
notes=$(mktemp)
trap 'rm -f "$notes"' EXIT
python3 -I .github/scripts/prerelease.py notes "$version" >"$notes"
go mod verify
go test -count=1 -tags oikela_lab ./cmd/oikela
bash bootstrap/package-release.sh --version "$version" --revision "$(git rev-parse HEAD)" \
    --notes "$notes" --output-dir "$out"
python3 -I .github/scripts/scan.py "$out/oikela-$version-source.tar.gz"
python3 -I .github/scripts/prerelease.py check "$out" "$version"
python3 -B tests/qualify_release.py "$version" "$out"
(cd "$out" && cat RELEASE && sha256sum SHA256SUMS)
