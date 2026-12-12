#!/usr/bin/env bash
# Exercise real kernel filtering entirely inside two fresh network namespaces.
set -euo pipefail
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
host_net=$(readlink /proc/self/ns/net)
exec unshare --user --map-root-user --net --fork bash -se -- "$host_net" "$root" <<'LAB'
host_net=$1 root=$2
[[ $(readlink /proc/self/ns/net) != "$host_net" ]]
nft=${OIKELA_NFT:-nft}
work=$(mktemp -d "${TMPDIR:-/tmp}/oikela-firewall-lab.XXXXXXXX")
peer= server= watchdog=
cleanup() {
    for pid in "$watchdog" "$server" "$peer"; do
        if [[ -n $pid ]]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi
    done
    rm -rf -- "$work"
}
trap cleanup EXIT
unshare --net sleep 120 &
peer=$!
for ((i=0; i<50; i++)); do
    [[ $(readlink "/proc/$peer/ns/net") != "$(readlink /proc/self/ns/net)" ]] && break
    sleep .1
done
[[ $(readlink "/proc/$peer/ns/net") != "$(readlink /proc/self/ns/net)" ]]
ip link add lab-guest type veth peer name lab-client
ip link set lab-client netns "$peer"
ip addr add 10.253.0.1/24 dev lab-guest
ip link set lab-guest up
nsenter -t "$peer" -n ip addr add 10.253.0.2/24 dev lab-client
nsenter -t "$peer" -n ip addr add 10.253.0.3/24 dev lab-client
nsenter -t "$peer" -n ip addr add 10.253.0.4/24 dev lab-client
nsenter -t "$peer" -n ip link set lab-client up
python3 - "$work/ready" <<'PY' &
import pathlib
import selectors
import socket
import sys

with selectors.DefaultSelector() as sockets:
    for port in (22, 8443):
        listener = socket.socket()
        listener.bind(("10.253.0.1", port))
        listener.listen()
        sockets.register(listener, selectors.EVENT_READ)
    pathlib.Path(sys.argv[1]).touch()
    while True:
        for key, _ in sockets.select():
            with key.fileobj.accept()[0] as client:
                client.sendall(b"ready")
PY
server=$!
for ((i=0; i<50; i++)); do [[ -f $work/ready ]] && break; sleep .1; done
[[ -f $work/ready ]]
probe() {
    nsenter -t "$peer" -n python3 - "$1" "$2" <<'PY'
import socket
import sys

try:
    with socket.create_connection(("10.253.0.1", int(sys.argv[2])),
                                  timeout=1, source_address=(sys.argv[1], 0)) as connection:
        assert connection.recv(5) == b"ready"
except TimeoutError:
    sys.exit(4)
PY
}
probe 10.253.0.2 22
probe 10.253.0.3 22
python3 -B "$root/bootstrap/controller-firewall.py" \
    --management-source 10.253.0.2/32 --management-source 10.253.0.3/32 > "$work/rules.nft"
"$nft" --check --file "$work/rules.nft"
"$nft" --file "$work/rules.nft"
probe 10.253.0.2 22
probe 10.253.0.3 22
probe 10.253.0.4 8443
denied=0
probe 10.253.0.4 22 || denied=$?
[[ $denied == 4 ]]
"$nft" delete table inet oikela_controller_ssh
probe 10.253.0.4 22
# Exercise the target-local watchdog with an intentionally incomplete allowlist.
python3 -B "$root/bootstrap/controller-firewall.py" \
    --management-source 10.253.0.2/32 > "$work/bad.nft"
(sleep 4; "$nft" delete table inet oikela_controller_ssh) &
watchdog=$!
"$nft" --file "$work/bad.nft"
denied=0
probe 10.253.0.3 22 || denied=$?
[[ $denied == 4 ]]
wait "$watchdog"
watchdog=
probe 10.253.0.3 22
printf 'PASS: real nftables, fresh operator and dev TCP access, denied unlisted source, unrelated port, and timeout rollback\n'
LAB
