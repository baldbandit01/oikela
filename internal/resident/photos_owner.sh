set -euo pipefail
umask 077
cd /opt/oikela-household
# Starting needs a quiet capture path. Stopping must work while paused.
if [[ $action == start || $action == confirm-offline ]]; then
  exec 9>.backup.lock
  flock -n 9
fi
exec 8>.photos-control.lock
flock -w 35 8
current() { timeout 10 docker compose -f compose.yaml -f compose.access.yaml ps -a -q immich-server; }
check() {
  test "$(cat operation)" = "$OIKELA_WORKLOAD"
  test "$(current)" = "$server"
}
policy() { timeout 10 docker inspect -f '{{.HostConfig.RestartPolicy.Name}}' "$server"; }
state() { timeout 10 docker inspect -f '{{.State.Status}}' "$server"; }
server=$(current)
[[ $server =~ ^[0-9a-f]{64}$ ]]
check
marker=.photos-owner-stop
token=none
if [[ -e $marker || -L $marker ]]; then
  [[ -f $marker && ! -L $marker ]]
  read -r workload target token <"$marker"
  [[ $workload == "$OIKELA_WORKLOAD" && $target == "$server" && $token =~ ^[0-9a-f]{32}$ ]]
fi
if [[ $action == status ]]; then
  if [[ $token == none ]]; then
    case "$(state)" in
      running)
        # Match the capture guard. Running alone does not establish that
        # Photos can resume after a backup or a host restart.
        status=restart-unknown
        if observed=$(policy); then
          case "$observed" in
            always) status=available ;;
            no|unless-stopped|on-failure) status=restart-changed ;;
          esac
        fi
        test "$(state)" = running
        ;;
      exited)
        # Never wait in reverse lock order. An active capture may still
        # restore Photos even if the controller lost its connection.
        exec 9>.backup.lock
        if flock -n 9; then status=offline; else status=busy; fi ;;
      *) exit 1 ;;
    esac
    check
  else
    status=pending
    if [[ $(policy) == no && $(state) == exited ]]; then status=stopped; fi
  fi
  printf '%s %s %s\n' "$server" "$token" "$status"
  exit 0
fi
[[ $expected == "$server" ]]
trap '' HUP PIPE
case "$action" in
  stop|confirm-offline)
    # A stale offline page must never stop a recovered service or replace
    # a newer owner decision. Both locks remain held through confirmation.
    if [[ $action == confirm-offline ]]; then
      [[ $token == none && $(state) == exited ]]
    fi
    # Rotate even for an already stopped service to fence older start forms.
    new=$(openssl rand -hex 16)
    [[ $new =~ ^[0-9a-f]{32}$ ]]
    printf '%s %s %s\n' "$OIKELA_WORKLOAD" "$server" "$new" >"$marker.new"
    sync "$marker.new"
    mv -T "$marker.new" "$marker"
    sync .
    check
    timeout 15 docker update --restart=no "$server" </dev/null >&2
    test "$(policy)" = no
    if [[ $action == stop ]]; then
      timeout 30 docker stop -t 20 "$server" </dev/null >&2
    fi
    check
    test "$(state)" = exited
    test "$(policy)" = no
    ;;
  start)
    [[ $token != none && $release == "$token" ]]
    test "$(policy)" = no
    test "$(state)" = exited
    [[ -d library && ! -L library && -d database && ! -L database ]]
    timeout 20 docker start "$server" </dev/null >&2
    check
    test "$(state)" = running
    timeout 15 docker update --restart=always "$server" </dev/null >&2
    test "$(policy)" = always
    check
    rm -- "$marker"
    sync .
    ;;
  *) exit 1 ;;
esac
