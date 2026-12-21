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
  # A published Photos route is proof of prior access setup even when its
  # marker files have disappeared. Never restart base Compose in that case.
  for record in .photos-admin.json photos-owner-confirmed photos-config.json compose.access.yaml identity/routes.before-photos.yaml; do
    [[ -e $record ]]
  done
fi
test "$(df -B1 --output=avail / | tail -1)" -ge 3000000000 || test -e compose.yaml
# Once Compose has been prepared, a missing path may mean lost storage.
# Never create a replacement library, database or password on retry.
[[ ! -L compose.yaml && ! -L library && ! -L database && ! -L .env ]]
if [[ -e compose.yaml ]]; then
  [[ -f compose.yaml && -d library && -d database && -s .env && -f .env ]]
else
  [[ ! -e compose.access.yaml && ! -e .photos-admin.json ]]
  for dir in library database; do
    if [[ -e $dir ]]; then
      [[ -d $dir ]]
      contents=$(find "$dir" -mindepth 1 -maxdepth 1 -print -quit)
      [[ -z $contents ]]
    fi
  done
  install -d -m 0700 library database
fi
# The official application images are pinned to their release manifest digests.
if [ ! -e .env ]; then
  secret=$(openssl rand -hex 32)
  printf 'DB_PASSWORD=%s\nDB_USERNAME=postgres\nDB_DATABASE_NAME=immich\n' "$secret" >.env.new
  mv .env.new .env
fi
# The service remains loopback-only during bootstrap. Household access is
# enabled separately after the owner account and trusted access are verified.
cat >compose.yaml.new <<'COMPOSE'
name: oikela-photos
services:
  immich-server:
    image: ghcr.io/immich-app/immich-server:v3.4.2@sha256:fc880c1bf665b4aab1e74c15e56ab871225989cd546536e6b77e771869af06bd
    env_file: .env
    volumes:
      - ./library:/data
      - /etc/localtime:/etc/localtime:ro
    ports:
      - '127.0.0.1:2283:2283'
    depends_on:
      - redis
      - database
    restart: always
  redis:
    image: docker.io/valkey/valkey:9@sha256:418652cfb58ef879d4978c33553735d7147016032d5aefaa14c828e611eb9dfd
    healthcheck:
      test: redis-cli ping | grep -q PONG || exit 1
    restart: always
  database:
    image: ghcr.io/immich-app/postgres:14-vectorchord0.4.3-pgvectors0.2.0@sha256:bcf63357191b76a916ae5eb93464d65c07511da41e3bf7a8416db519b40b1c23
    environment:
      POSTGRES_PASSWORD: ${DB_PASSWORD}
      POSTGRES_USER: ${DB_USERNAME}
      POSTGRES_DB: ${DB_DATABASE_NAME}
      POSTGRES_INITDB_ARGS: '--data-checksums'
    volumes:
      - ./database:/var/lib/postgresql/data
    shm_size: 128mb
    restart: always
COMPOSE
if [ -e compose.yaml ]; then
  cmp compose.yaml.new compose.yaml
  rm compose.yaml.new
else
  mv compose.yaml.new compose.yaml
fi
# Once the owner has been confirmed, only connect.sh may start the
# application. It compares the reviewed configuration and applies both
# Compose files together. Base-only startup would drop household sign-in.
if [[ -e photos-owner-confirmed ]]; then exit 0; fi
docker compose pull --quiet
docker compose up -d --wait --wait-timeout 240
for attempt in $(seq 1 60); do
  if curl -fsS --max-time 5 http://127.0.0.1:2283/api/server/ping | grep -q 'pong'; then
    exit 0
  fi
  sleep 2
done
exit 1
