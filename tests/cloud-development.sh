#!/usr/bin/env bash
# Seed and verify the source-only Cloud development environment.
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
go_version=1.27.5
go_sha256=174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91
cloud_cache=${OIKELA_CLOUD_CACHE:-"${XDG_CACHE_HOME:-$HOME/.cache}/oikela-cloud"}
go_bin=$cloud_cache/go-$go_version/bin/go

export GOENV=off GOTOOLCHAIN=local GOWORK=off GOMAXPROCS=4
export GOCACHE="$cloud_cache/go-build" GOMODCACHE="$cloud_cache/go-mod"
export GOSUMDB=sum.golang.org

case ${1:-} in
    setup)
        test "$(uname -sm)" = 'Linux x86_64'
        mkdir -p -- "$cloud_cache"
        if [[ ! -x $go_bin ]]; then
            stage=$(mktemp -d "$cloud_cache/go-stage.XXXXXXXX")
            trap 'rm -rf -- "$stage"' EXIT
            curl --fail --silent --show-error --location --proto '=https' \
                --proto-redir '=https' --output "$stage/go.tar.gz" \
                "https://dl.google.com/go/go$go_version.linux-amd64.tar.gz"
            printf '%s  %s\n' "$go_sha256" "$stage/go.tar.gz" | sha256sum --check
            tar -xzf "$stage/go.tar.gz" -C "$stage"
            mv -T -- "$stage/go" "$cloud_cache/go-$go_version"
        fi
        test "$("$go_bin" version)" = "go version go$go_version linux/amd64"
        export GOPROXY=https://proxy.golang.org
        "$go_bin" mod download
        "$go_bin" mod verify
        ;;
    build)
        [[ $# == 2 && -n $2 ]] || { printf 'Provide an output path for the development binary.\n' >&2; exit 2; }
        test "$("$go_bin" version)" = "go version go$go_version linux/amd64"
        export GOPROXY=off GOFLAGS=-mod=readonly
        "$go_bin" build -trimpath -buildvcs=false -o "$2" ./cmd/oikela
        ;;
    qualify)
        test "$("$go_bin" version)" = "go version go$go_version linux/amd64"
        export PATH="${go_bin%/*}:$PATH" GOPROXY=off
        python3 -B tests/qualify_release.py
        ;;
    research-management)
        test "$("$go_bin" version)" = "go version go$go_version linux/amd64"
        export GOPROXY=off GOFLAGS=-mod=readonly
        "$go_bin" test -tags oikela_management_research -race -count=1 -v \
            ./internal/proxmox ./cmd/oikela ./internal/resident ./internal/household \
            -run 'TestLakeCoordinator|TestLakeTestLegacy|TestManagementResearch|TestResearchPortal|TestLakeTestResearch|TestResearchPrivateAccess'
        ;;
    verify)
        test "$("$go_bin" version)" = "go version go$go_version linux/amd64"
        export GOPROXY=off GOFLAGS=-mod=readonly
        "$go_bin" test -count=1 -p 4 ./...
        "$go_bin" vet -p 4 ./...
        python3 -B -m unittest discover -s tests
        for script in bootstrap/*.sh tests/*.sh tests/lab/*.sh; do
            bash -n "$script"
        done
        ;;
    *)
        printf 'Usage: bash tests/cloud-development.sh setup|verify|qualify|research-management|build OUTPUT\n' >&2
        exit 2
        ;;
esac
