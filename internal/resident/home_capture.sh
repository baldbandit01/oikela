set -euo pipefail
umask 077
cd /opt/oikela-household
test "$(cat operation)" = "$OIKELA_WORKLOAD"
exec 9>.backup.lock
flock -n 9
scratch=$(mktemp -d /var/tmp/oikela-capture.XXXXXX)
paused=0
photos() { docker compose -f compose.yaml -f compose.access.yaml "$@"; }
identity() { docker compose --project-directory /opt/oikela-household/identity -f identity/compose.yaml "$@"; }
finish() {
  result=$?
  trap - EXIT HUP INT TERM
  if [ "$paused" = 1 ]; then
    photos start immich-server </dev/null >&2 || result=1
  fi
  rm -rf -- "$scratch"
  exit "$result"
}
trap finish EXIT
trap 'exit 1' HUP INT TERM
# Quiesce Photos while capturing matched database and original-file state.
# The trap restarts it on both successful and interrupted captures.
case "${OIKELA_ARCHIVE_PROFILE:-legacy-photos}" in
  legacy-photos|core-with-photos-v1)
    paused=1
    photos stop -t 20 immich-server </dev/null >&2
    photos exec -T database pg_dump -U postgres -d immich -Fc --no-owner --no-privileges </dev/null >"$scratch/photos.dump"
    photos exec -T database pg_restore --list <"$scratch/photos.dump" >/dev/null
    app=(-C "$scratch" photos.dump -C /opt/oikela-household compose.yaml compose.access.yaml .env .photos-admin.json photos-config.json oauth-ca.pem library)
    if [ "$OIKELA_ARCHIVE_PROFILE" = core-with-photos-v1 ]; then
      test -e /opt/oikela-home-portal/operation
      printf '%s\n' core-with-photos-v1 >"$scratch/archive-profile"
      app+=(-C "$scratch" archive-profile)
    fi
    ;;
  core-v1)
    # A core-only capture is intentionally selected by the reviewed operation,
    # not by failure or absence of an application capture.
    test -e /opt/oikela-home-portal/operation
    printf '%s\n' core-v1 >"$scratch/archive-profile"
    app=(-C "$scratch" archive-profile)
    ;;
  *) exit 1 ;;
esac
identity exec -T database pg_dump -U zitadel -d zitadel -Fc --no-owner --no-privileges </dev/null >"$scratch/identity.dump"
# Read both dump catalogs before handing the archive to the backup provider.
identity exec -T database pg_restore --list <"$scratch/identity.dump" >/dev/null
printf '%s\n' "$OIKELA_CAPTURE" >"$scratch/guest-capture"
portal=()
if [ -e /opt/oikela-home-portal/operation ]; then
  test "$(cat /opt/oikela-home-portal/operation)" = "$OIKELA_WORKLOAD"
  portal=(-C /opt oikela-home-portal/config.json oikela-home-portal/operation oikela-home-portal/oikela
          -C /etc/systemd/system oikela-home-portal.service)
fi
tar --numeric-owner -cf - \
  "${app[@]}" \
  -C "$scratch" identity.dump \
  -C /opt/oikela-household identity/compose.yaml identity/.env identity/routes.yaml identity/ca.pem identity/tls.pem identity/tls.key \
  -C /var/lib/docker/volumes/oikela-identity_bootstrap/_data login-client.pat \
  "${portal[@]}" \
  -C "$scratch" guest-capture
