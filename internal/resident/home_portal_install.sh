set -euo pipefail
umask 077
cd /opt/oikela-household
test "$(cat operation)" = "$OIKELA_WORKLOAD"
base=/opt/oikela-home-portal
unit=/etc/systemd/system/oikela-home-portal.service
stage=$(mktemp -d /var/tmp/oikela-home-install.XXXXXX)
trap 'rm -rf -- "$stage"' EXIT
tar -xf - -C "$stage" --no-same-owner --no-same-permissions oikela config.json
printf '%s  %s\n' "$OIKELA_BINARY_SHA" "$stage/oikela" | sha256sum -c --status
if [ ! -e "$base/operation" ]; then
  test ! -e "$base" && test ! -e "$unit" && ! getent passwd oikela-home >/dev/null
  install -d -m 0700 "$stage/owned"
  printf '%s\n' "$OIKELA_WORKLOAD" >"$stage/owned/operation"
  mv -T --no-clobber "$stage/owned" "$base"
fi
test "$(cat "$base/operation")" = "$OIKELA_WORKLOAD"
if ! getent passwd oikela-home >/dev/null; then
  useradd --system --user-group --home-dir /nonexistent --shell /usr/sbin/nologin oikela-home
fi
test "$(getent passwd oikela-home | cut -d: -f6-7)" = /nonexistent:/usr/sbin/nologin
chown root:oikela-home "$base"
chmod 0750 "$base"
if [ -e "$base/config.json" ]; then cmp "$stage/config.json" "$base/config.json"; fi
install -o root -g oikela-home -m 0750 "$stage/oikela" "$base/oikela.new"
mv "$base/oikela.new" "$base/oikela"
install -o root -g oikela-home -m 0640 "$stage/config.json" "$base/config.json.new"
mv "$base/config.json.new" "$base/config.json"
cat >"$stage/service" <<'UNIT'
[Unit]
Description=Oikela household home
After=network-online.target
Wants=network-online.target

[Service]
User=oikela-home
Group=oikela-home
ExecStart=/opt/oikela-home-portal/oikela household-home --config /opt/oikela-home-portal/config.json
NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
ProtectHome=yes
StateDirectory=oikela-home-portal
StateDirectoryMode=0700
Restart=on-failure

[Install]
WantedBy=multi-user.target
UNIT
if [ -e "$unit" ]; then cmp "$stage/service" "$unit"; else install -o root -g root -m 0644 "$stage/service" "$unit"; fi
systemctl daemon-reload
systemctl enable oikela-home-portal.service
systemctl restart oikela-home-portal.service
systemctl is-active --quiet oikela-home-portal.service
