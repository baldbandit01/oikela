#!/usr/bin/env bash
# Qualify a disposable managed segment using the nested host's real kernel
# and systemd. The service owns a private network namespace and its watchdog.
set -euo pipefail

if [[ ${1:-} == worker ]]; then
    state=$2 timeout=$3
    [[ $(readlink /proc/self/ns/net) != "$(readlink /proc/1/ns/net)" ]]
    [[ -z $(ip -4 route show table main) ]]
    deadline=$((SECONDS + timeout))
    unshare --net sleep infinity &
    peer=$!
    trap 'kill "$peer" 2>/dev/null || true; wait "$peer" 2>/dev/null || true' EXIT
    trap 'exit 1' HUP INT TERM
    for ((i=0; i<50; i++)); do
        if [[ $(readlink "/proc/$peer/ns/net") != "$(readlink /proc/self/ns/net)" ]]; then break; fi
        sleep .1
    done
    [[ $(readlink "/proc/$peer/ns/net") != "$(readlink /proc/self/ns/net)" ]]
    ip link add household type bridge
    ip addr add 192.0.2.1/28 dev household
    ip link set household up
    ip link add household-tap type veth peer name household-peer
    ip link set household-tap master household
    ip link set household-tap up
    ip link set household-peer netns "$peer"
    nsenter -t "$peer" -n ip addr add 192.0.2.2/28 dev household-peer
    nsenter -t "$peer" -n ip link set household-peer up
    printf '%s\n' "$peer" > "$state/peer.new"
    mv "$state/peer.new" "$state/peer"
    while (( SECONDS < deadline )); do
        if [[ -f $state/confirm ]]; then
            touch "$state/confirmed"
            wait "$peer"
            exit
        fi
        sleep .2
    done
    touch "$state/expired"
    exit
fi

[[ $(hostname -s) == "${OIKELA_QUALIFICATION_HOST:?Set the allocated disposable host name}" && $EUID == 0 ]]
script=$(realpath "$0")
root=$(mktemp -d /run/oikela-segment.XXXXXXXX)
declare -a units=()
cleanup() {
    for unit in "${units[@]}"; do systemctl stop "$unit" 2>/dev/null || true; done
    rm -rf -- "$root"
}
trap cleanup EXIT
snapshot() {
    ip -j -4 route show table main
    ip -j -4 addr show
}
snapshot > "$root/before"
exercise() {
    local mode=$1 state="$root/$1" unit pid peer
    unit="oikela-segment-${root##*.}-$mode.service"
    mkdir "$state"
    units+=("$unit")
    systemd-run --quiet --collect --unit="$unit" --property=PrivateNetwork=yes \
        --property=RuntimeMaxSec=60s /bin/bash "$script" worker "$state" 10
    for ((i=0; i<50; i++)); do
        [[ ! -f $state/peer ]] || break
        sleep .1
    done
    pid=$(systemctl show -p MainPID --value "$unit")
    read -r peer < "$state/peer"
    [[ $pid != 0 && -z $(nsenter -t "$pid" -n ip -4 route show default) ]]
    [[ -z $(nsenter -t "$peer" -n ip -4 route show default) ]]
    nsenter -t "$peer" -n ping -q -c 1 -W 2 192.0.2.1 >/dev/null
    if [[ $mode == confirm ]]; then
        touch "$state/confirm"
        for ((i=0; i<30; i++)); do
            [[ ! -f $state/confirmed ]] || break
            sleep .1
        done
        [[ -f $state/confirmed ]]
        sleep 10
        systemctl is-active --quiet "$unit"
        nsenter -t "$peer" -n ping -q -c 1 -W 2 192.0.2.1 >/dev/null
        systemctl stop "$unit"
    else
        for ((i=0; i<60; i++)); do
            if ! systemctl is-active --quiet "$unit"; then break; fi
            sleep .25
        done
        [[ -f $state/expired ]]
        ! systemctl is-active --quiet "$unit"
    fi
    [[ ! -e /proc/$pid && ! -e /proc/$peer ]]
    printf 'Passed managed segment %s and namespace teardown\n' "$mode"
}
exercise confirm
exercise timeout
snapshot > "$root/after"
cmp "$root/before" "$root/after"
printf 'Existing management and household bridge addresses and routes matched before and after\n'
