#!/usr/bin/env bash
set -euo pipefail
umask 077

test "$(hostname -s)" = "${OIKELA_QUALIFICATION_HOST:?Set the allocated disposable host name}"
test "$(id -u)" = 0
relay_source=${1:-internal/household/private_relay.sh}
test -f "$relay_source"
work=$(mktemp -d /var/tmp/oikela-private-access.XXXXXXXX)
suffix=${work##*.}
home="oikela-home-$suffix"
nat="oikela-nat-$suffix"
relay="oikela-relay-$suffix"
device="oikela-device-$suffix"
rogue="oikela-rogue-$suffix"

declare -a owned=()
declare -A identities=()
pending=""
namespace_id() {
  stat -Lc '%d:%i' -- "/run/netns/$1"
}

cleanup() {
  local result=$? namespace current i pid
  trap - EXIT
  trap '' HUP INT TERM
  # Only the two fixture servers run in the background. Never signal
  # arbitrary processes found through a reused namespace name.
  for pid in $(jobs -p); do
    kill "$pid" 2>/dev/null || true
  done
  if [[ -n $pending ]]; then
    printf 'Cleanup unresolved for %s. Verify ownership before retrying.\n' "$pending" >&2
    result=1
  fi
  for ((i=${#owned[@]}-1; i>=0; i--)); do
    namespace=${owned[i]}
    if ! current=$(namespace_id "$namespace") ||
       [[ -z $current || $current != "${identities[$namespace]:-}" ]] ||
       ! ip netns del "$namespace"; then
      printf 'Cleanup unresolved for %s. Verify ownership before retrying.\n' "$namespace" >&2
      result=1
    fi
  done
  rm -rf -- "$work" || result=1
  exit "$result"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

for namespace in "$home" "$nat" "$relay" "$device" "$rogue"; do
  pending=$namespace
  ip netns add "$namespace"
  identities[$namespace]=$(namespace_id "$namespace")
  owned+=("$namespace")
  pending=""
  ip -n "$namespace" link set lo up
done
link() {
  local first=$1 first_if=$2 first_addr=$3 second=$4 second_if=$5 second_addr=$6
  ip -n "$first" link add "$first_if" type veth peer name "$second_if" netns "$second"
  ip -n "$first" addr add "$first_addr" dev "$first_if"
  ip -n "$second" addr add "$second_addr" dev "$second_if"
  ip -n "$first" link set "$first_if" up
  ip -n "$second" link set "$second_if" up
}
link "$home" wan 100.64.10.2/24 "$nat" inside 100.64.10.1/24
link "$nat" outside 198.51.100.2/24 "$relay" relay-home 198.51.100.1/24
link "$device" wan 203.0.113.2/24 "$relay" relay-device 203.0.113.1/24
link "$rogue" wan 192.0.2.2/24 "$relay" relay-rogue 192.0.2.1/24
ip -n "$home" route add default via 100.64.10.1
ip -n "$relay" route add 100.64.10.0/24 via 198.51.100.2
ip netns exec "$nat" sysctl -qw net.ipv4.ip_forward=1
ip netns exec "$relay" sysctl -qw net.ipv4.ip_forward=1
ip netns exec "$nat" nft -f - <<'NFT'
table inet oikela_nat {
  chain forward {
    type filter hook forward priority filter; policy drop;
    ct state established,related accept
    iifname "inside" oifname "outside" ip daddr 198.51.100.1 udp dport 51820 accept
  }
  chain outbound {
    type nat hook postrouting priority srcnat; policy accept;
    oifname "outside" ip saddr 100.64.10.0/24 masquerade
  }
}
NFT
ip netns exec "$relay" nft -f - <<'NFT'
table inet oikela_relay {
  chain forward {
    type filter hook forward priority filter; policy drop;
    ct state established,related accept
    iifname "wg0" oifname "wg0" ip saddr 10.241.3.3 ip daddr 100.64.10.2 accept
  }
}
NFT
ip netns exec "$home" nft -f - <<'NFT'
table inet oikela_home {
  chain input {
    type filter hook input priority filter; policy drop;
    iifname "lo" accept
    ct state established,related accept
    iifname "oikela-relay" accept
  }
}
NFT

for role in home relay device rogue; do
  wg genkey >"$work/$role.key"
  wg pubkey <"$work/$role.key" >"$work/$role.pub"
done
wireguard() {
  local namespace=$1 address=$2 role=$3
  ip -n "$namespace" link add wg0 type wireguard
  ip -n "$namespace" addr add "$address/32" dev wg0
  ip netns exec "$namespace" wg set wg0 private-key "$work/$role.key"
  ip -n "$namespace" link set wg0 up
}
wireguard "$relay" 10.241.3.1 relay
wireguard "$device" 10.241.3.3 device
wireguard "$rogue" 10.241.3.4 rogue
ip netns exec "$relay" wg set wg0 listen-port 51820 \
  peer "$(cat "$work/home.pub")" allowed-ips 10.241.3.2/32,100.64.10.2/32 \
  peer "$(cat "$work/device.pub")" allowed-ips 10.241.3.3/32
mkdir -p "$work/opt/private-relay"
printf '%s\n' test-private-relay >"$work/opt/operation"
cp "$work/opt/operation" "$work/opt/private-relay/operation"
sed "s@/opt/oikela-household@$work/opt@g" "$relay_source" | sed -n "/^#!\/bin\/bash$/,/^INTERFACE$/{/^INTERFACE$/d;p;}" >"$work/opt/private-relay/interface"
cat >"$work/opt/private-relay/settings" <<'SETTINGS'
OIKELA_OPERATION=test-private-relay
OIKELA_HOME_ADDRESS=100.64.10.2
OIKELA_RELAY_ADDRESS=10.241.3.2
OIKELA_RELAY_DEVICES=10.241.3.3
SETTINGS
printf '[Interface]\nPrivateKey = %s\n[Peer]\nPublicKey = %s\nEndpoint = 198.51.100.1:51820\nAllowedIPs = 10.241.3.3/32\nPersistentKeepalive = 2\n' "$(cat "$work/home.key")" "$(cat "$work/relay.pub")" >"$work/opt/private-relay/peer.conf"
ip netns exec "$home" bash "$work/opt/private-relay/interface" start
ip netns exec "$device" wg set wg0 peer "$(cat "$work/relay.pub")" endpoint 203.0.113.1:51820 \
  allowed-ips 100.64.10.2/32 persistent-keepalive 5
ip netns exec "$rogue" wg set wg0 peer "$(cat "$work/relay.pub")" endpoint 192.0.2.1:51820 \
  allowed-ips 100.64.10.2/32
ip -n "$relay" route replace 100.64.10.2/32 dev wg0
ip -n "$relay" route add 10.241.3.3/32 dev wg0
ip -n "$device" route add 100.64.10.2/32 dev wg0
ip -n "$rogue" route add 100.64.10.2/32 dev wg0

openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 1 \
  -keyout "$work/ca.key" -out "$work/ca.pem" -subj '/CN=Oikela isolated trust fixture' >/dev/null 2>&1
openssl req -new -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes \
  -keyout "$work/home-tls.key" -out "$work/home.csr" -subj '/CN=home.example' >/dev/null 2>&1
printf '%s\n' 'subjectAltName=DNS:home.example,DNS:auth.home.example' 'extendedKeyUsage=serverAuth' >"$work/tls.ext"
openssl x509 -req -in "$work/home.csr" -CA "$work/ca.pem" -CAkey "$work/ca.key" -CAcreateserial \
  -days 1 -extfile "$work/tls.ext" -out "$work/home.pem" >/dev/null 2>&1
ip netns exec "$home" openssl s_server -quiet -www -accept 100.64.10.2:443 \
  -cert "$work/home.pem" -key "$work/home-tls.key" >"$work/service.log" 2>&1 &
ip netns exec "$home" python3 -m http.server 2222 --bind 100.64.10.2 >"$work/management.log" 2>&1 &
for i in $(seq 1 25); do
  if ip netns exec "$home" curl --noproxy '*' -fsS --max-time 1 http://100.64.10.2:2222/ >/dev/null 2>&1; then break; fi
  sleep 1
done
ip netns exec "$home" curl --noproxy '*' -fsS --max-time 2 http://100.64.10.2:2222/ >/dev/null
for name in home.example auth.home.example; do
  for i in $(seq 1 20); do
    if ip netns exec "$device" curl --noproxy '*' -fsS --max-time 2 --cacert "$work/ca.pem" \
      --resolve "$name:443:100.64.10.2" "https://$name/" >/dev/null 2>&1; then break; fi
    sleep 1
  done
  ip netns exec "$device" curl --noproxy '*' -fsS --max-time 2 --cacert "$work/ca.pem" \
    --resolve "$name:443:100.64.10.2" "https://$name/" >/dev/null
done

deny() {
  if "$@" >/dev/null 2>&1; then
    echo "Unexpected access to an unapproved endpoint" >&2
    exit 1
  fi
}
deny ip netns exec "$device" curl --noproxy '*' -fsS --max-time 2 http://100.64.10.2:2222/
deny ip netns exec "$relay" curl --noproxy '*' -fsS --max-time 2 https://100.64.10.2/
deny ip netns exec "$rogue" curl --noproxy '*' -fsS --max-time 2 --cacert "$work/ca.pem" \
  --resolve home.example:443:100.64.10.2 https://home.example/
deny ip netns exec "$device" curl --noproxy '*' -fsS --max-time 2 --cacert "$work/ca.pem" \
  --resolve wrong.example:443:100.64.10.2 https://wrong.example/
ip netns exec "$home" nft -j list counter inet oikela_private_relay household_https | python3 -c 'import json, sys; assert any(item.get("counter", {}).get("packets", 0) > 0 for item in json.load(sys.stdin)["nftables"])'
# Revoking only the device peer leaves local HTTPS and management available.
ip netns exec "$relay" wg set wg0 peer "$(cat "$work/device.pub")" remove
deny ip netns exec "$device" curl --noproxy '*' -fsS --max-time 2 --cacert "$work/ca.pem" \
  --resolve home.example:443:100.64.10.2 https://home.example/
ip netns exec "$home" curl --noproxy '*' -fsS --max-time 2 --cacert "$work/ca.pem" \
  --resolve home.example:443:100.64.10.2 https://home.example/ >/dev/null
echo "Outbound-only home tunnel verified HTTPS from an enrolled device behind simulated carrier NAT"
echo "Denied management, direct inbound access, unenrolled device, wrong TLS name and revoked peer"
ip netns exec "$home" bash "$work/opt/private-relay/interface" stop
deny ip -n "$home" link show oikela-relay
deny ip netns exec "$home" nft list table inet oikela_private_relay
ip netns exec "$home" curl --noproxy '*' -fsS --max-time 2 --cacert "$work/ca.pem" --resolve home.example:443:100.64.10.2 https://home.example/ >/dev/null
echo "Product interface and owned policy stopped; local HTTPS remained available"
