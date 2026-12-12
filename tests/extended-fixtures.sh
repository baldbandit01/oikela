#!/usr/bin/env bash
# Run isolated browser and replacement checks on a Linux qualification runner.
set -euo pipefail
umask 077
cache=${OIKELA_CLOUD_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/oikela-cloud}
export GOCACHE="$cache/go-build" GOMODCACHE="$cache/go-mod" GOENV=off GOTOOLCHAIN=local GOWORK=off GOPROXY=off
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
(
    cd "$work"
    curl -qfsSL --proto '=https' https://registry.npmjs.org/playwright-core/-/playwright-core-1.62.1.tgz -o browser.tgz
    curl -qfsSL --proto '=https' https://github.com/kopia/kopia/releases/download/v0.23.1/kopia-0.23.1-linux-x64.tar.gz -o kopia.tar.gz
    echo '954be1e183d0ddb9748fe0d2d08b0b66a9210c74dd75c397aeb70303b9f08a00  browser.tgz' | sha256sum -c
    echo '416d0f84a3dbb321a8b2d8f0997b1a0a6e915babe79ee76fa6e4d2bd1e1c5178  kopia.tar.gz' | sha256sum -c
    tar -xzf browser.tgz
    tar -xzf kopia.tar.gz kopia-0.23.1-linux-x64/kopia
    echo 'e306c3d48b47756912928738241baffe68d1a8a16ab804ab3fbabd725a61df7f  kopia-0.23.1-linux-x64/kopia' | sha256sum -c
)
browser=$(command -v google-chrome || command -v chromium)
export OIKELA_GUIDED_BROWSER="$browser" OIKELA_PLAYWRIGHT_MODULE="$work/package/index.mjs"
export OIKELA_TEST_KOPIA="$work/kopia-0.23.1-linux-x64/kopia"
"$cache/go-1.27.5/bin/go" test -count=1 -v ./internal/resident -run '^(TestGuidedSetupConnectsPreparedHardware|TestReplacementRecoversFromDisposableKopia)$'
