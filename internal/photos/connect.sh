set -euo pipefail
umask 077
cd /opt/oikela-household
test "$(cat operation)" = "$OIKELA_OPERATION"
exec 8>.photos-control.lock
flock -n 8
[[ ! -e .photos-owner-stop && ! -L .photos-owner-stop ]]
[[ -d library && ! -L library && -d database && ! -L database ]]
[[ -f compose.yaml && ! -L compose.yaml && -f .env && ! -L .env && -s .env ]]
if [ ! -e .photos-admin.json ]; then
  mv .photos-admin.json.new .photos-admin.json
else
  rm .photos-admin.json.new
fi
if [ ! -e photos-owner-confirmed ]; then
  if ! curl -fsS --max-time 15 -H 'Content-Type: application/json' --data-binary @.photos-admin.json http://127.0.0.1:2283/api/auth/admin-sign-up >/dev/null; then
    # Reconcile a lost creation response before changing access configuration.
    # A different existing admin account is never adopted.
    "$OIKELA_CONNECT" photos-bootstrap login <.photos-admin.json |
      curl -fsS --max-time 15 -H 'Content-Type: application/json' --data-binary @- http://127.0.0.1:2283/api/auth/login >/dev/null
  fi
  printf '%s\n' "$OIKELA_OPERATION" >photos-owner-confirmed
fi
test "$(cat photos-owner-confirmed)" = "$OIKELA_OPERATION"
install -m 0644 identity/ca.pem oauth-ca.pem
ca_environment='      NODE_EXTRA_CA_CERTS: /run/oikela/ca.pem'
ca_volume='      - ./oauth-ca.pem:/run/oikela/ca.pem:ro'
curl_trust=(--cacert ca.pem)
if [ "$OIKELA_SYSTEM_TRUST" = true ]; then
  test "$(cat identity/ca.pem)" = system
  ca_environment=''
  ca_volume=''
  curl_trust=()
fi
if [ -e photos-config.json ]; then
  cmp photos-config.json.new photos-config.json
  rm photos-config.json.new
else
  mv photos-config.json.new photos-config.json
fi
cat >compose.access.yaml.new <<COMPOSE
services:
  immich-server:
    environment:
      IMMICH_CONFIG_FILE: /run/oikela/immich.json
$ca_environment
    volumes:
      - ./photos-config.json:/run/oikela/immich.json:ro
$ca_volume
    extra_hosts:
      - 'auth.$OIKELA_DOMAIN:$OIKELA_ADDRESS'
COMPOSE
if [ -e compose.access.yaml ]; then
  cmp compose.access.yaml.new compose.access.yaml
  rm compose.access.yaml.new
else
  mv compose.access.yaml.new compose.access.yaml
fi
docker compose -f compose.yaml -f compose.access.yaml up -d --wait --wait-timeout 240
curl -fsS --max-time 5 http://127.0.0.1:2283/api/server/features | "$OIKELA_CONNECT" photos-bootstrap features
cd identity
# The proxy owns its configuration. A failed new route restores the exact
# previous file and keeps the already verified sign-in endpoint available.
if ! grep -Fq '    household-photos:' routes.yaml; then
  test ! -e routes.before-photos.yaml || cmp routes.yaml routes.before-photos.yaml
  cp -p routes.yaml routes.before-photos.yaml
  "$OIKELA_CONNECT" photos-bootstrap routes "$OIKELA_DOMAIN" "$OIKELA_PORTAL" <routes.yaml >routes.yaml.new
  mv routes.yaml.new routes.yaml
fi
verify_proxy() {
  for attempt in $(seq 1 25); do
    if curl -fsS --max-time 5 "${curl_trust[@]}" --resolve "photos.$OIKELA_DOMAIN:443:$OIKELA_ADDRESS" "https://photos.$OIKELA_DOMAIN/api/server/ping" | grep -q pong &&
       curl -fsS --max-time 5 "${curl_trust[@]}" --resolve "auth.$OIKELA_DOMAIN:443:$OIKELA_ADDRESS" "https://auth.$OIKELA_DOMAIN/.well-known/openid-configuration" >/dev/null &&
       { [ "$OIKELA_PORTAL" = false ] || curl -fsS --max-time 5 "${curl_trust[@]}" --resolve "$OIKELA_DOMAIN:443:$OIKELA_ADDRESS" "https://$OIKELA_DOMAIN/_health" >/dev/null; }; then
      return 0
    fi
    sleep 2
  done
  return 1
}
if ! docker compose up -d --no-deps --force-recreate proxy || ! verify_proxy; then
  test -f routes.before-photos.yaml
  cp -p routes.before-photos.yaml routes.yaml.new
  mv routes.yaml.new routes.yaml
  docker compose up -d --no-deps --force-recreate proxy
  exit 1
fi
