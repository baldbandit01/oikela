set -euo pipefail
umask 077
cd /opt/oikela-household
test "$(cat operation)" = "$OIKELA_OPERATION"
if ! command -v wg >/dev/null || ! command -v nft >/dev/null; then
  export DEBIAN_FRONTEND=noninteractive
  apt-get -q update
  apt-get -qy --no-install-recommends install wireguard-tools nftables
fi
base=/opt/oikela-household/private-relay
unit=/etc/systemd/system/oikela-private-relay.service
stage=$(mktemp -d /opt/oikela-household/.private-relay.XXXXXX)
trap 'rm -rf -- "$stage"' EXIT
printf '%s' "$OIKELA_RELAY_SETTINGS" | base64 -d >"$stage/settings"
printf '%s' "$OIKELA_RELAY_CONFIG" | base64 -d >"$stage/peer.conf"
printf '%s\n' "$OIKELA_OPERATION" >"$stage/operation"
cat >"$stage/interface" <<'INTERFACE'
#!/bin/bash
set -euo pipefail
umask 077
cd /opt/oikela-household/private-relay
source ./settings
test "$(cat ../operation)" = "$OIKELA_OPERATION"
test "$(cat operation)" = "$OIKELA_OPERATION"
iface=oikela-relay
table=oikela_private_relay
if [ "$1" = stop ]; then
  if ip link show dev "$iface" >/dev/null 2>&1; then
    test "$(ip -d link show dev "$iface" | sed -n "s/^ *alias //p")" = "oikela:$OIKELA_OPERATION"
  fi
  if nft list table inet "$table" >/dev/null 2>&1; then
    nft list table inet "$table" | grep -Fq "comment \"oikela:$OIKELA_OPERATION\""
  fi
  if ip link show dev "$iface" >/dev/null 2>&1; then ip link del dev "$iface"; fi
  if nft list table inet "$table" >/dev/null 2>&1; then nft delete table inet "$table"; fi
  exit 0
fi
test "$1" = start
if ip link show dev "$iface" >/dev/null 2>&1 || nft list table inet "$table" >/dev/null 2>&1; then
  echo 'Existing private relay resources require reconciliation' >&2
  exit 1
fi
for peer in $OIKELA_RELAY_ADDRESS $OIKELA_RELAY_DEVICES; do
  routes=$(ip -4 route show table all match "$peer/32")
  test -z "$(printf '%s\n' "$routes" | awk 'NF && $1 != "default"')"
done
created_link=0
created_policy=0
cleanup() {
  result=$?
  if [ "$result" != 0 ]; then
    if [ "$created_link" = 1 ]; then ip link del dev "$iface" || true; fi
    if [ "$created_policy" = 1 ]; then nft delete table inet "$table" || true; fi
  fi
  exit "$result"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
ip link add dev "$iface" type wireguard
created_link=1
ip link set dev "$iface" alias "oikela:$OIKELA_OPERATION"
wg setconf "$iface" peer.conf
ip -4 addr add "$OIKELA_RELAY_ADDRESS/32" dev "$iface"
devices=$(printf '%s\n' "$OIKELA_RELAY_DEVICES" | sed 's/ /, /g')
nft -f - <<POLICY
table inet $table {
  comment "oikela:$OIKELA_OPERATION"
  counter household_https {}
  chain only_household_https {
    type filter hook prerouting priority mangle; policy accept;
    iifname "$iface" ip saddr { $devices } ip daddr $OIKELA_HOME_ADDRESS tcp dport 443 counter name household_https accept
    iifname "$iface" drop
  }
}
POLICY
created_policy=1
ip link set dev "$iface" up
for peer in $OIKELA_RELAY_DEVICES; do
  ip -4 route add "$peer/32" dev "$iface"
done
INTERFACE
chmod 0700 "$stage/interface"
cat >"$stage/service" <<'UNIT'
[Unit]
Description=Oikela private household relay
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/opt/oikela-household/private-relay/interface start
ExecStop=/opt/oikela-household/private-relay/interface stop

[Install]
WantedBy=multi-user.target
UNIT
if [ ! -e "$base" ]; then
  install -d -m 0700 "$stage/owned"
  mv "$stage/operation" "$stage/settings" "$stage/peer.conf" "$stage/interface" "$stage/owned/"
  mv -T --no-clobber "$stage/owned" "$base"
else
  for file in operation settings peer.conf interface; do cmp -s "$stage/$file" "$base/$file"; done
fi
test "$(cat "$base/operation")" = "$OIKELA_OPERATION"
if [ -e "$unit" ]; then
  cmp -s "$stage/service" "$unit"
else
  install -m 0644 "$stage/service" "$unit"
fi
test "$(cat /opt/oikela-home-portal/operation)" = "$OIKELA_OPERATION"
source "$base/settings"
printf '%s\n' "$OIKELA_RELAY_DEVICES" >"$stage/relay-devices"
allowlist=/opt/oikela-home-portal/relay-devices
systemctl daemon-reload
if systemctl is-active --quiet oikela-private-relay.service; then
  cmp -s "$stage/relay-devices" "$allowlist"
  systemctl is-enabled --quiet oikela-private-relay.service
  exit 0
fi
if [ -e "$allowlist" ]; then cmp -s "$stage/relay-devices" "$allowlist"; fi
rollback_install() {
  result=$?
  if [ "$result" != 0 ]; then
    systemctl disable --now oikela-private-relay.service || true
    rm -f -- "$allowlist"
  fi
  rm -rf -- "$stage"
  exit "$result"
}
trap rollback_install EXIT
install -o root -g oikela-home -m 0640 "$stage/relay-devices" "$stage/relay-devices.ready"
mv -T "$stage/relay-devices.ready" "$allowlist"
systemctl start oikela-private-relay.service
systemctl is-active --quiet oikela-private-relay.service
systemctl enable oikela-private-relay.service
