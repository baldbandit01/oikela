set -euo pipefail
umask 077
cd /opt/oikela-household
test "$(cat operation)" = "$OIKELA_WORKLOAD"
cd identity
stage=$(mktemp -d .certificate.XXXXXX)
replaced=0
finish() {
  result=$?
  trap - EXIT HUP INT TERM
  if [ "$replaced" = 1 ]; then
    # Keep an unconfirmed rollback distinct from a failed update.
    if ! mv "$stage/old.pem" tls.pem ||
       ! mv "$stage/old.key" tls.key ||
       ! docker compose up -d --no-deps --force-recreate proxy >&2; then
      result=75
    elif [ "$OIKELA_EXPANDING_PHOTOS" = true ]; then
      if wait_for_core && served_leaf_matches tls.pem; then
        result=74
      else
        result=75
      fi
    fi
  fi
  rm -rf -- "$stage"
  exit "$result"
}
trap finish EXIT
trap 'exit 1' HUP INT TERM
base64 -d <<<"$OIKELA_LEAF" >"$stage/new.pem"
base64 -d <<<"$OIKELA_KEY" >"$stage/new.key"
names=("$OIKELA_DOMAIN" "auth.$OIKELA_DOMAIN")
curl_trust=(--cacert ca.pem)
openssl_trust=(-CAfile ca.pem)
chain=()
if [ "$OIKELA_SYSTEM_TRUST" = true ]; then
  test "$(cat ca.pem)" = system
  curl_trust=()
  openssl_trust=()
  chain=(-untrusted "$stage/new.pem")
fi
if [ "$OIKELA_PHOTOS_NAME" = true ]; then
  names+=("photos.$OIKELA_DOMAIN")
fi
for name in "${names[@]}"; do
  openssl verify -x509_strict "${openssl_trust[@]}" "${chain[@]}" -verify_hostname "$name" "$stage/new.pem" >/dev/null
done
sha256sum -c --status <<<"$OIKELA_NEW_CERT  $stage/new.pem"
sha256sum -c --status <<<"$OIKELA_NEW_KEY  $stage/new.key"
probe() {
  local status
  status=$(curl -fsS --max-time 5 --noproxy '*' "${curl_trust[@]}" --resolve "$1:443:$OIKELA_ADDRESS" \
    --output /dev/null --write-out '%{http_code}' "https://$1/$2") || return 1
  test "$status" = "$3"
}
wait_for_core() {
  local attempt
  for attempt in {1..30}; do
    if probe "auth.$OIKELA_DOMAIN" .well-known/openid-configuration 200 &&
      { [ "$OIKELA_EXPANDING_PHOTOS" != true ] || probe "$OIKELA_DOMAIN" _health 204; }; then
      return 0
    fi
    sleep 1
  done
  return 1
}
served_leaf_matches() {
  local deployed expected
  deployed=$(openssl s_client -connect "$OIKELA_ADDRESS:443" -servername "auth.$OIKELA_DOMAIN" -verify_hostname "auth.$OIKELA_DOMAIN" -verify_return_error "${openssl_trust[@]}" </dev/null 2>/dev/null | openssl x509 -outform DER | sha256sum) || return 1
  expected=$(openssl x509 -in "$1" -outform DER | sha256sum) || return 1
  test "$deployed" = "$expected"
}

# After a lost acknowledgement the new pair can already be on disk.
# Expansion still has to preserve the working core until both routes pass.
installed=0
if sha256sum -c --status <<<"$OIKELA_NEW_CERT  tls.pem" && sha256sum -c --status <<<"$OIKELA_NEW_KEY  tls.key"; then
  installed=1
else
  sha256sum -c --status <<<"$OIKELA_OLD_CERT  tls.pem" || sha256sum -c --status <<<"$OIKELA_NEW_CERT  tls.pem"
  sha256sum -c --status <<<"$OIKELA_OLD_KEY  tls.key" || sha256sum -c --status <<<"$OIKELA_NEW_KEY  tls.key"
fi
if [ "$installed" = 0 ] || [ "$OIKELA_EXPANDING_PHOTOS" = true ]; then
  base64 -d <<<"$OIKELA_PREVIOUS_LEAF" >"$stage/old.pem"
  base64 -d <<<"$OIKELA_PREVIOUS_KEY" >"$stage/old.key"
  sha256sum -c --status <<<"$OIKELA_OLD_CERT  $stage/old.pem"
  sha256sum -c --status <<<"$OIKELA_OLD_KEY  $stage/old.key"
  replaced=1
fi
if [ "$installed" = 0 ]; then
  mv "$stage/new.pem" tls.pem
  mv "$stage/new.key" tls.key
fi
docker compose up -d --no-deps --force-recreate proxy >&2
wait_for_core
served_leaf_matches tls.pem
if grep -Fq '    household-photos:' routes.yaml; then
  curl -fsS --max-time 5 "${curl_trust[@]}" --resolve "photos.$OIKELA_DOMAIN:443:$OIKELA_ADDRESS" "https://photos.$OIKELA_DOMAIN/api/server/ping" >/dev/null
fi
replaced=0
