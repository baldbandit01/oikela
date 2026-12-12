#!/bin/bash
set -euo pipefail
umask 077
export DEBIAN_FRONTEND=noninteractive
# All files and services are inside the operation-owned fresh workload.
root=/opt/oikela-household
install -d -m 0700 "$root"
cd "$root"
if [ ! -e operation ]; then
  test -z "$(find . -mindepth 1 -maxdepth 1 -print -quit)"
  printf '%s\n' "$OIKELA_OPERATION" >operation
fi
test "$(cat operation)" = "$OIKELA_OPERATION"
# Require the reviewed guest to have actually expanded its filesystem.
test "$(awk '/MemTotal:/ {print $2}' /proc/meminfo)" -ge 5600000
test "$(df -B1 --output=size / | tail -1)" -ge 7000000000
test "$(df -B1 --output=avail / | tail -1)" -ge 1000000000 || command -v docker >/dev/null
apt-get -q update
apt-get -qy --no-install-recommends install docker.io docker-cli docker-compose curl ca-certificates openssl
systemctl enable --now docker.service
