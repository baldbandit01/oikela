set -euo pipefail
umask 077
root=/opt/oikela-household
cd "$root"
test "$(cat operation)" = "$OIKELA_OPERATION"
install -d -m 0700 identity
cd identity
# Store only the operation's own keys and settings. Existing files must agree.
write_once() {
  path=$1
  if [ -e "$path" ]; then
    cmp "$path" "$path.new"
    rm "$path.new"
  else
    mv "$path.new" "$path"
  fi
}
write_once ca.pem
write_once tls.pem
write_once tls.key
curl_trust=(--cacert ca.pem)
if [ "$OIKELA_SYSTEM_TRUST" = true ]; then
  test "$(cat ca.pem)" = system
  curl_trust=()
fi
if [ ! -e .env ]; then
  # Compose reads this mode-0600 file; avoid printing it or any generated secret.
  db_password=$(openssl rand -hex 32)
  masterkey=$(openssl rand -hex 16)
  cookie_secret=$(openssl rand -hex 32)
  printf 'DOMAIN=%s\nADDRESS=%s\nOWNER_USERNAME=%s\nDB_PASSWORD=%s\nMASTERKEY=%s\nCOOKIE_SECRET=%s\nPROVISION_EXPIRATION=%s\nLOGIN_EXPIRATION=%s\n' "$OIKELA_DOMAIN" "$OIKELA_ADDRESS" "$OIKELA_OWNER_USERNAME" "$db_password" "$masterkey" "$cookie_secret" "$OIKELA_PROVISION_EXPIRATION" "$OIKELA_LOGIN_EXPIRATION" >.env.new
  printf 'OWNER_NAME=%s\nOWNER_ACTIVATION=%s\n' "$OIKELA_OWNER_NAME_ENV" "$OIKELA_ACTIVATION" >>.env.new
  mv .env.new .env
fi
grep -Fxq "DOMAIN=$OIKELA_DOMAIN" .env
grep -Fxq "ADDRESS=$OIKELA_ADDRESS" .env
grep -Fxq "OWNER_USERNAME=$OIKELA_OWNER_USERNAME" .env
cat >compose.yaml.new <<'COMPOSE'
name: oikela-identity
services:
  database:
    image: docker.io/postgres:17.11-alpine@sha256:e5d2edd28b1f8d40a0a6c0c9cdc545b19b56a0d5d88f94bc11a97d970d4700d0
    environment:
      POSTGRES_PASSWORD: ${DB_PASSWORD}
      POSTGRES_USER: zitadel
      POSTGRES_DB: zitadel
    volumes:
      - pgdata:/var/lib/postgresql/data
    restart: unless-stopped
    healthcheck:
      test: [CMD-SHELL, 'pg_isready -d zitadel -U zitadel']
      interval: 5s
      timeout: 5s
      retries: 24
  api:
    image: ghcr.io/zitadel/zitadel:v4.20.2@sha256:d7ffdecfe037940beeae24c8bb32a420b2adc67fab7bc51554bdae58f9624ef3
    user: '0'
    command: [start-from-init, --masterkey, '${MASTERKEY}']
    environment:
      ZITADEL_PORT: '8080'
      ZITADEL_EXTERNALDOMAIN: auth.${DOMAIN}
      ZITADEL_EXTERNALPORT: '443'
      ZITADEL_EXTERNALSECURE: 'true'
      ZITADEL_TLS_ENABLED: 'false'
      ZITADEL_DATABASE_POSTGRES_DSN: postgresql://zitadel:${DB_PASSWORD}@database:5432/zitadel?sslmode=disable
      ZITADEL_FIRSTINSTANCE_ORG_NAME: Household
      ZITADEL_FIRSTINSTANCE_ORG_HUMAN_USERNAME: ${OWNER_USERNAME}
      ZITADEL_FIRSTINSTANCE_ORG_HUMAN_FIRSTNAME: Home
      ZITADEL_FIRSTINSTANCE_ORG_HUMAN_LASTNAME: Owner
      ZITADEL_FIRSTINSTANCE_ORG_HUMAN_DISPLAYNAME: ${OWNER_NAME}
      ZITADEL_FIRSTINSTANCE_ORG_HUMAN_EMAIL_ADDRESS: ${OWNER_USERNAME}
      ZITADEL_FIRSTINSTANCE_ORG_HUMAN_EMAIL_VERIFIED: 'true'
      ZITADEL_FIRSTINSTANCE_ORG_HUMAN_PASSWORD: ${OWNER_ACTIVATION}
      ZITADEL_FIRSTINSTANCE_ORG_HUMAN_PASSWORDCHANGEREQUIRED: 'true'
      ZITADEL_FIRSTINSTANCE_PATPATH: /bootstrap/provision.pat
      ZITADEL_FIRSTINSTANCE_ORG_MACHINE_MACHINE_USERNAME: oikela-setup
      ZITADEL_FIRSTINSTANCE_ORG_MACHINE_MACHINE_NAME: Oikela initial setup
      ZITADEL_FIRSTINSTANCE_ORG_MACHINE_PAT_EXPIRATIONDATE: ${PROVISION_EXPIRATION}
      ZITADEL_FIRSTINSTANCE_LOGINCLIENTPATPATH: /bootstrap/login-client.pat
      ZITADEL_FIRSTINSTANCE_ORG_LOGINCLIENT_MACHINE_USERNAME: login-client
      ZITADEL_FIRSTINSTANCE_ORG_LOGINCLIENT_MACHINE_NAME: Household sign-in
      ZITADEL_FIRSTINSTANCE_ORG_LOGINCLIENT_PAT_EXPIRATIONDATE: ${LOGIN_EXPIRATION}
      ZITADEL_DEFAULTINSTANCE_FEATURES_LOGINV2_REQUIRED: 'true'
      ZITADEL_DEFAULTINSTANCE_FEATURES_LOGINV2_BASEURI: https://auth.${DOMAIN}/ui/v2/login/
      ZITADEL_OIDC_DEFAULTLOGINURLV2: https://auth.${DOMAIN}/ui/v2/login/login?authRequest=
      ZITADEL_OIDC_DEFAULTLOGOUTURLV2: https://auth.${DOMAIN}/ui/v2/login/logout?post_logout_redirect=
      ZITADEL_SAML_DEFAULTLOGINURLV2: https://auth.${DOMAIN}/ui/v2/login/login?samlRequest=
    volumes:
      - bootstrap:/bootstrap
    ports:
      - '127.0.0.1:8080:8080'
    depends_on:
      database:
        condition: service_healthy
    restart: unless-stopped
  login:
    image: ghcr.io/zitadel/zitadel-login:v4.20.2@sha256:09c1a6ea523818401f0740cca0991fc09166e5c2f15c6999f2806d2b5f4845eb
    user: '0'
    environment:
      ZITADEL_API_URL: http://api:8080
      NEXT_PUBLIC_BASE_PATH: /ui/v2/login
      ZITADEL_SERVICE_USER_TOKEN_FILE: /bootstrap/login-client.pat
      ZITADEL_SESSION_COOKIE_SECRET: ${COOKIE_SECRET}
      CUSTOM_REQUEST_HEADERS: Host:auth.${DOMAIN},X-Forwarded-Proto:https
    volumes:
      - bootstrap:/bootstrap:ro
    ports:
      - '127.0.0.1:3000:3000'
    restart: unless-stopped
  proxy:
    image: docker.io/traefik:v3.7.7@sha256:1cb3845d7a05e1473c9086351426597e911db49db382b6e4769f9b0744962ac8
    network_mode: host
    command:
      - --providers.file.filename=/etc/traefik/routes.yaml
      - --providers.file.watch=true
      - --entrypoints.websecure.address=${ADDRESS}:443
      - --entrypoints.websecure.forwardedheaders.insecure=false
      - --log.level=ERROR
    volumes:
      - ./routes.yaml:/etc/traefik/routes.yaml:ro
      - ./tls.pem:/etc/traefik/tls.pem:ro
      - ./tls.key:/etc/traefik/tls.key:ro
    restart: unless-stopped
volumes:
  pgdata:
  bootstrap:
COMPOSE
write_once compose.yaml
cat >routes.yaml.new <<ROUTES
http:
  routers:
    identity-root:
      rule: 'Host(\`auth.$OIKELA_DOMAIN\`) && Path(\`/\`)'
      priority: 400
      service: login
      middlewares: [login-root]
      tls: {}
    identity-login:
      rule: 'Host(\`auth.$OIKELA_DOMAIN\`) && PathPrefix(\`/ui/v2/login\`)'
      priority: 250
      service: login
      tls: {}
    identity-api-alias:
      rule: 'Host(\`auth.$OIKELA_DOMAIN\`) && PathPrefix(\`/api\`)'
      priority: 200
      service: identity
      middlewares: [api-prefix]
      tls: {}
    identity-api:
      rule: 'Host(\`auth.$OIKELA_DOMAIN\`)'
      priority: 100
      service: identity
      tls: {}
  middlewares:
    login-root:
      replacePath:
        path: /ui/v2/login/
    api-prefix:
      stripPrefix:
        prefixes: [/api]
  services:
    login:
      loadBalancer:
        servers: [{url: 'http://127.0.0.1:3000'}]
    identity:
      loadBalancer:
        servers: [{url: 'h2c://127.0.0.1:8080'}]
tls:
  certificates:
    - certFile: /etc/traefik/tls.pem
      keyFile: /etc/traefik/tls.key
  options:
    default:
      minVersion: VersionTLS12
      sniStrict: true
ROUTES
if [ "$OIKELA_CORE_ONLY" = true ]; then
  # The core home has its own route, independent of any application.
  # The endpoint is not published until the portal is installed and checked.
  sed -i "/^  routers:$/a\\    household-home:\\n      rule: 'Host(\`$OIKELA_DOMAIN\`)'\\n      service: home\\n      tls: {}" routes.yaml.new
  sed -i "/^  services:$/a\\    home:\\n      loadBalancer:\\n        servers: [{url: 'http://127.0.0.1:17882'}]" routes.yaml.new
fi
write_once routes.yaml
docker compose pull --quiet
docker compose up -d database api
for attempt in $(seq 1 90); do
  if curl -fsS --max-time 5 -H "Host: auth.$OIKELA_DOMAIN" http://127.0.0.1:8080/.well-known/openid-configuration >/dev/null; then break; fi
  sleep 2
done
curl -fsS --max-time 5 -H "Host: auth.$OIKELA_DOMAIN" http://127.0.0.1:8080/.well-known/openid-configuration >/dev/null
docker compose up -d login proxy
for attempt in $(seq 1 90); do
  if curl -fsS --max-time 5 "${curl_trust[@]}" --resolve "auth.$OIKELA_DOMAIN:443:$OIKELA_ADDRESS" "https://auth.$OIKELA_DOMAIN/ui/v2/login/healthy" >/dev/null; then break; fi
  sleep 2
done
curl -fsS --max-time 5 "${curl_trust[@]}" --resolve "auth.$OIKELA_DOMAIN:443:$OIKELA_ADDRESS" "https://auth.$OIKELA_DOMAIN/ui/v2/login/healthy" >/dev/null
curl -fsS --max-time 5 "${curl_trust[@]}" --resolve "auth.$OIKELA_DOMAIN:443:$OIKELA_ADDRESS" "https://auth.$OIKELA_DOMAIN/.well-known/openid-configuration" >/dev/null
