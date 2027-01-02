#!/usr/bin/env bash
# Loads a built plugin into a real CPA and checks who gets in.
#
#   loadtest.sh <zip> <CPA version, optionally with @sha256:digest>
#   loadtest.sh dist/gateway-identity_0.1.0_linux_arm64.zip v8.1.43
#
# It needs Docker, curl, jq and unzip, and uses only an image that is
# already on the machine. PULL=missing downloads it. SECRET_IN=environment gives the
# plugin its secret in GATEWAY_IDENTITY_SECRET and not in its settings.
set -euo pipefail

zip=${1:-}
cpa=${2:-}
if ! [[ ${zip##*/} =~ ^gateway-identity_(.+)_linux_(amd64|arm64)\.zip$ ]]; then
  echo "usage: $0 <gateway-identity_VERSION_linux_ARCH.zip> <CPA version>" >&2
  exit 2
fi
version=${BASH_REMATCH[1]}
arch=${BASH_REMATCH[2]}
if ! [[ $cpa =~ ^(v[0-9]+\.[0-9]+\.[0-9]+)(@sha256:[0-9a-f]{64})?$ ]]; then
  echo "the CPA version must look like v8.1.43 or v8.1.43@sha256:<digest>" >&2
  exit 2
fi
cpa_version=${BASH_REMATCH[1]}

work=$(mktemp -d)
name=gateway-identity-loadtest-${work##*.}
failed=1
cleanup() {
  if [ "$failed" -ne 0 ]; then
    docker logs --tail 20 "$name" >&2 || true
  fi
  docker rm --force --volumes "$name" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

random() { od -An -N16 -tx1 /dev/urandom | tr -d ' \n'; }
client_key=client-$(random)
secret=secret-$(random)
management_key=management-$(random)
case ${SECRET_IN:-settings} in
  settings) setting=", secret: $secret" variable='' ;;
  environment) setting='' variable=$secret ;;
  *)
    echo "SECRET_IN must be settings or environment" >&2
    exit 2
    ;;
esac

mkdir "$work/plugins"
unzip -q "$zip" gateway-identity.so -d "$work/plugins"
# The plugin's settings stay on one line: CPA passes them on as written.
cat > "$work/config.yaml" <<YAML
config-version: 8
server: {port: 8317, server-id: 00000000-0000-4000-8000-000000000001}
management: {allow-remote: true, secret-key: $management_key, disable-control-panel: true}
access: {api-keys: [$client_key]}
plugins:
  enabled: true
  dir: plugins
  configs:
    gateway-identity: {enabled: true$setting}
YAML

echo "gateway-identity $version on CPA $cpa, linux/$arch, secret in the ${SECRET_IN:-settings}"
docker create --name "$name" --pull "${PULL:-never}" --platform "linux/$arch" \
  --env GATEWAY_IDENTITY_SECRET="$variable" --publish 127.0.0.1::8317 "eceasy/cli-proxy-api:$cpa" >/dev/null
docker cp --quiet "$work/config.yaml" "$name:/CLIProxyAPI/config.yaml"
docker cp --quiet "$work/plugins" "$name:/CLIProxyAPI/"
docker start "$name" >/dev/null
url=http://$(docker port "$name" 8317/tcp)

# status prints the HTTP status, or 000 without an answer.
status() {
  curl --silent --max-time 5 --output /dev/null --write-out '%{http_code}' "$@" 2>/dev/null || true
}

deadline=$((SECONDS + 30))
until [ "$(status "$url/healthz")" = 200 ]; do
  if [ "$SECONDS" -ge "$deadline" ]; then
    echo "CPA did not start" >&2
    exit 1
  fi
  sleep 0.5
done

mismatches=0
check() {
  local result=ok
  if [ "$2" != "$3" ]; then
    result=FAIL
    mismatches=$((mismatches + 1))
  fi
  printf '%-4s  %-30s  expected %s, got %s\n' "$result" "$1" "$2" "$3"
}

models=$url/v1/models
plugins=$url/v8/management/plugins
token="x-gateway-token: $secret"
email='x-claude-gateway-user-email: jane@example.com'
management="Authorization: Bearer $management_key"

registered=$(curl --silent --max-time 5 --header "$management" "$plugins" |
  jq -r '.plugins[] | select(.id == "gateway-identity" and .registered) | .metadata.version') || true
check 'registered version' "$version" "${registered:-none}"
check 'client key' 200 "$(status --header "Authorization: Bearer $client_key" "$models")"
check 'nothing' 401 "$(status "$models")"
check 'secret and email' 200 "$(status --header "$token" --header "$email" "$models")"
check 'wrong secret and email' 401 "$(status --header 'x-gateway-token: wrong' --header "$email" "$models")"
check 'secret alone' 401 "$(status --header "$token" "$models")"

logged() { docker logs "$name" 2>&1 | grep -cF -- "$1" || true; }
check 'warning: wrong secret' 1 "$(logged 'gateway-identity: a request carried an x-gateway-token that is not')"
check 'warning: no identity' 1 "$(logged 'gateway-identity: a request with the right secret named nobody')"
check 'email alone' 401 "$(status --header "$email" "$models")"
check 'warning: no token' 1 "$(logged 'gateway-identity: a request named a person but carried no x-gateway-token')"
check 'lines with the secret' 0 "$(logged "$secret")"
check 'lines with the email' 0 "$(logged jane@example.com)"

# CPA can refresh a plugin's models from v8.1.42 on.
if [ "$(printf '%s\n' "$cpa_version" v8.1.42 | sort -V | head -n 1)" = v8.1.42 ]; then
  check 'refresh of the models' 200 "$(status --request POST --header "$management" "$plugins/gateway-identity/models/refresh")"
  check 'secret and email, again' 200 "$(status --header "$token" --header "$email" "$models")"
fi

[ "$mismatches" -eq 0 ] || exit 1
failed=0
