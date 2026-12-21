set -euo pipefail
umask 077
cd /opt/oikela-household
test "$(cat operation)" = "$OIKELA_WORKLOAD"
exec 9>.backup.lock
flock -n 9
scratch=$(mktemp -d /var/tmp/oikela-capture.XXXXXX)
guard_pid=
photos() { docker compose -f compose.yaml -f compose.access.yaml "$@"; }
identity() { docker compose --project-directory /opt/oikela-household/identity -f identity/compose.yaml "$@"; }
# Hold the same flock in a separate session. The guard alone stops and
# resumes the exact container. EOF on its private pipe means worker loss.
current_server() { timeout 10 docker compose -f compose.yaml -f compose.access.yaml ps -a -q immich-server; }
server_state() { timeout 10 docker inspect -f '{{.State.Status}} {{.State.StartedAt}}' "$server"; }
same_server() {
  test "$(cat operation)" = "$OIKELA_WORKLOAD" &&
    test "$(current_server)" = "$server"
}
owner_stopped() { [[ -e .photos-owner-stop || -L .photos-owner-stop ]]; }
photo_storage() {
  [[ -d library && ! -L library && -d database && ! -L database ]] || return 1
  stat -c '%d:%i' library database
}
same_storage() {
  local observed
  observed=$(photo_storage) && [[ $observed == "$storage" ]]
}
automatic_restart() {
  test "$(timeout 10 docker inspect -f '{{.HostConfig.RestartPolicy.Name}}' "$server")" = always
}
resume_server() {
  local state
  for attempt in 1 2 3; do
    flock -w 60 8 || return 1
    if owner_stopped; then return 76; fi
    same_server && automatic_restart && same_storage || return 1
    state=$(server_state) || return 1
    if [ "$state" = "exited $generation" ]; then
      same_storage || return 1
      timeout 20 docker start "$server" </dev/null >&2 || { flock -u 8 || return 1; sleep 1; continue; }
    elif [[ $state != running\ * ]]; then
      return 1
    fi
    flock -u 8 || return 1
    # Liveness is weaker than a member sign-in. Never start again after
    # observing a running service, even if the probe fails.
    for probe in {1..20}; do
      if curl -fsS --max-time 2 http://127.0.0.1:2283/api/server/ping | grep -q pong; then
        same_server && same_storage && [[ $(server_state) = running\ * ]] || return 1
        return 0
      fi
      sleep 1
    done
    return 1
  done
  return 1
}
release_server() {
  result=$?
  trap - EXIT HUP INT TERM
  if [ "$intent" = 1 ]; then
    # Preserve a distinct failure for an unconfirmed service recovery.
    if resume_server; then
      rm -f -- .backup-resume
    else
      if [[ $? == 76 ]]; then result=76; else result=75; fi
    fi
  fi
  rm -rf -- "$scratch"
  exit "$result"
}
guard_server() {
  set -euo pipefail
  trap '' PIPE
  intent=0
  trap release_server EXIT
  trap 'exit 1' HUP INT TERM
  exec 8>.photos-control.lock
  flock -w 60 8
  if owner_stopped; then exit 76; fi
  same_storage
  server=$(current_server)
  [[ $server =~ ^[0-9a-f]{64}$ ]]
  automatic_restart
  prior=$(server_state)
  [[ $prior = running\ * ]]
  generation=${prior#running }
  printf '%s\n' "$OIKELA_WORKLOAD" "$OIKELA_CAPTURE" "$server" "$prior" stop-and-resume >"$scratch/intent"
  # Keep only identity and intent after a failed restart. A stale record
  # is evidence, never authority to override an intervening owner stop.
  sync "$scratch/intent"
  install -m 0600 "$scratch/intent" .backup-resume.new
  mv -T .backup-resume.new .backup-resume
  sync .backup-resume .
  same_server
  test "$(server_state)" = "$prior"
  intent=1
  timeout 30 docker stop -t 20 "$server" </dev/null >&2
  test "$(server_state)" = "exited $generation"
  flock -u 8
  printf 'paused\n'
  read -r -t 2700 outcome
  test "$outcome" = complete
  same_storage
  same_server
  test "$(server_state)" = "exited $generation"
}
finish() {
  result=$?
  trap - EXIT HUP INT TERM
  if [ -n "$guard_pid" ]; then
    trap '' PIPE
    echo complete >&"$guard_in" || result=1
    wait "$guard_pid" || result=$?
  else
    rm -rf -- "$scratch"
  fi
  exit "$result"
}
trap finish EXIT
trap 'exit 1' HUP INT TERM
case "${OIKELA_ARCHIVE_PROFILE:-legacy-photos}" in
  legacy-photos|core-with-photos-v1)
    storage=$(photo_storage)
    # The path can change and return between the guard's checks. Keep
    # the reviewed directory open through tar, including delayed reads.
    exec 7<library
    [[ -d /proc/self/fd/7 ]]
    test "$(stat -Lc '%d:%i' /proc/self/fd/7)" = "${storage%%$'\n'*}"
    same_storage
    export OIKELA_WORKLOAD OIKELA_CAPTURE scratch storage
    coproc GUARD { exec setsid bash -c "$(declare -f owner_stopped photo_storage same_storage automatic_restart current_server server_state same_server resume_server release_server guard_server); guard_server"; }
    guard_pid=$GUARD_PID
    guard_in=${GUARD[1]}
    read -r message <&"${GUARD[0]}"
    test "$message" = paused
    photos exec -T database pg_dump -U postgres -d immich -Fc --no-owner --no-privileges </dev/null >"$scratch/photos.dump"
    photos exec -T database pg_restore --exit-on-error --file=/dev/null <"$scratch/photos.dump" >/dev/null
    same_storage
    app=(-C "$scratch" photos.dump -C /opt/oikela-household compose.yaml compose.access.yaml .env .photos-admin.json photos-config.json oauth-ca.pem
         --transform='flags=rh;s|^\./|library/|;s|^\.$|library|' -C /proc/self/fd/7 .)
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
# Decode the dump payloads without executing SQL. Listing the catalog alone
# can succeed even if a table data block was cut short.
identity exec -T database pg_restore --exit-on-error --file=/dev/null <"$scratch/identity.dump" >/dev/null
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
