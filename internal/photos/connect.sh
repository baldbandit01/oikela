set -euo pipefail
umask 077
cd /opt/oikela-household
test "$(cat operation)" = "$OIKELA_OPERATION"
exec 8>.photos-control.lock
flock -n 8
[[ ! -e .photos-owner-stop && ! -L .photos-owner-stop ]]
# A completed step must still have its prerequisites. Missing state after
# setup is not permission to bootstrap a new owner or replace credentials.
for record in .photos-admin.json photos-owner-confirmed photos-config.json compose.access.yaml identity/routes.before-photos.yaml; do
  [[ ! -L $record ]]
  if [[ -e $record ]]; then [[ -f $record && -s $record ]]; fi
done
if [[ -e identity/routes.before-photos.yaml ]]; then [[ -e compose.access.yaml ]]; fi
if [[ -e compose.access.yaml ]]; then [[ -e photos-config.json ]]; fi
if [[ -e photos-config.json ]]; then [[ -e photos-owner-confirmed ]]; fi
if [[ -e photos-owner-confirmed ]]; then
  [[ -e .photos-admin.json && $(cat photos-owner-confirmed) == "$OIKELA_OPERATION" ]]
fi
[[ -f identity/routes.yaml && ! -L identity/routes.yaml ]]
route_status=0
grep -Fq '    household-photos:' identity/routes.yaml || route_status=$?
if (( route_status > 1 )); then
  echo 'The household access routes could not be read. Check the saved access configuration before retrying Photos.' >&2
  printf '%s\n' 'OIKELA_PHOTOS_ROUTE_READ_ERROR' >&2
  exit 77
fi
if (( route_status == 0 )); then
  # The route may survive damaged access records. Reject that state before
  # recreating any record or starting Compose with incomplete sign-in.
  for record in .photos-admin.json photos-owner-confirmed photos-config.json compose.access.yaml identity/routes.before-photos.yaml; do
    [[ -e $record ]]
  done
fi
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
install -m 0644 identity/ca.pem oauth-ca.pem
docker compose -f compose.yaml -f compose.access.yaml up -d --wait --wait-timeout 240
curl -fsS --max-time 5 http://127.0.0.1:2283/api/server/features | "$OIKELA_CONNECT" photos-bootstrap features
cd identity
# Reconstruct the exact expected routes after a lost setup response.
# Never adopt a Photos route based only on its name.
[[ -f routes.yaml && ! -L routes.yaml && ! -L routes.before-photos.yaml ]]
stage=$(mktemp -d .photos-routes.XXXXXXXX)
trap 'rm -rf -- "$stage"' EXIT
if [[ -e routes.before-photos.yaml ]]; then
  [[ -f routes.before-photos.yaml ]]
  cp -p routes.before-photos.yaml "$stage/core"
else
  cp -p routes.yaml "$stage/core"
fi
if grep -Fq '    household-photos:' "$stage/core"; then exit 1; fi
"$OIKELA_CONNECT" photos-bootstrap routes "$OIKELA_DOMAIN" "$OIKELA_PORTAL" <"$stage/core" >"$stage/expected"
verify_proxy() {
  for attempt in $(seq 1 "${1:-25}"); do
    if curl -fsS --max-time 5 "${curl_trust[@]}" --resolve "photos.$OIKELA_DOMAIN:443:$OIKELA_ADDRESS" "https://photos.$OIKELA_DOMAIN/api/server/ping" | grep -q pong &&
       curl -fsS --max-time 5 "${curl_trust[@]}" --resolve "auth.$OIKELA_DOMAIN:443:$OIKELA_ADDRESS" "https://auth.$OIKELA_DOMAIN/.well-known/openid-configuration" >/dev/null &&
       { [ "$OIKELA_PORTAL" = false ] || curl -fsS --max-time 5 "${curl_trust[@]}" --resolve "$OIKELA_DOMAIN:443:$OIKELA_ADDRESS" "https://$OIKELA_DOMAIN/_health" >/dev/null; }; then
      return 0
    fi
    if [[ $attempt -lt ${1:-25} ]]; then sleep 2; fi
  done
  return 1
}
if cmp -s "$stage/expected" routes.yaml; then
  # A retry after success should leave the working sign-in proxy running.
  if verify_proxy 1; then
    cmp -s "$stage/expected" routes.yaml
    exit 0
  fi
else
  cmp -s "$stage/core" routes.yaml
  if [[ ! -e routes.before-photos.yaml ]]; then
    cp -p "$stage/core" "$stage/saved"
    mv -T "$stage/saved" routes.before-photos.yaml
  fi
  cp -p "$stage/expected" "$stage/next"
  mv -T "$stage/next" routes.yaml
fi
cmp -s "$stage/expected" routes.yaml
if ! docker compose up -d --no-deps --force-recreate proxy || ! verify_proxy; then
  # If another edit intervened, leave it in place for review.
  cmp -s "$stage/expected" routes.yaml
  cmp -s "$stage/core" routes.before-photos.yaml
  mv -T "$stage/core" routes.yaml
  docker compose up -d --no-deps --force-recreate proxy
  exit 1
fi
cmp -s "$stage/expected" routes.yaml
