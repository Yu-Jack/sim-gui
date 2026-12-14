#!/usr/bin/env bash
set -euo pipefail

chart="$(cd "$(dirname "$0")/../.." && pwd)"
base=(template sim-gui "$chart" --namespace sim-gui --set-string domain=example.com)
oauth=(--set oauth.enabled=true --set oauth.allowUnauthenticatedMCP=false --set 'oauth.githubUsers={user-a,User-B}')

document() {
  awk -v kind="$1" -v name="$2" '
    function emit() { if (k == kind && n == name) printf "%s", doc }
    /^---$/ { emit(); doc = ""; k = ""; n = ""; next }
    {
      doc = doc $0 ORS
      if ($0 == "kind: " kind) k = kind
      if ($0 == "  name: " name) n = name
    }
    END { emit() }
  '
}

contains() {
  if ! grep -Fq -- "$2" <<< "$1"; then
    echo "Expected $2" >&2
    exit 1
  fi
}

reject() {
  if helm "${base[@]}" "${oauth[@]}" "$@" >/dev/null 2>&1; then
    echo "Unexpectedly accepted invalid OAuth settings: $*" >&2
    exit 1
  fi
}

disabled="$(helm "${base[@]}" --set oauth.enabled=false)"
if grep -Fq 'name: sim-gui-oauth' <<< "$disabled"; then
  echo "OAuth resources exist when disabled" >&2
  exit 1
fi
if grep -Fq 'kind: ConfigMap' <<< "$disabled"; then
  echo "OAuth allowlist ConfigMap exists when OAuth is disabled" >&2
  exit 1
fi
if [ -n "$(document Ingress sim-gui-editor <<< "$disabled")" ] ||
   grep -Fq 'SIM_GUI_CODE_SERVER_BASE_PATH' <<< "$disabled"; then
  echo "Editor must not be exposed or enabled without OAuth" >&2
  exit 1
fi

enabled="$(helm "${base[@]}" "${oauth[@]}")"
main="$(document Ingress sim-gui <<< "$enabled")"
editor="$(document Ingress sim-gui-editor <<< "$enabled")"
api="$(document Ingress sim-gui-oauth-api <<< "$enabled")"
callback="$(document Ingress sim-gui-oauth <<< "$enabled")"
server="$(document Service sim-gui <<< "$enabled")"
server_deployment="$(document Deployment sim-gui <<< "$enabled")"
proxy="$(document Deployment sim-gui-oauth <<< "$enabled")"
api_middleware="$(document Middleware sim-gui-oauth-api <<< "$enabled")"
contains "$main" 'sim-gui-sim-gui-oauth-browser@kubernetescrd'
contains "$main" 'traefik.ingress.kubernetes.io/router.tls: "true"'
contains "$editor" 'sim-gui-sim-gui-oauth-browser@kubernetescrd,sim-gui-sim-gui-editor@kubernetescrd'
contains "$api" 'sim-gui-sim-gui-oauth-api@kubernetescrd'
contains "$api" 'path: /api'
contains "$api" 'path: /mcp'
if [ -n "$(document Ingress sim-gui-oauth-mcp <<< "$enabled")" ]; then
  echo "Unauthenticated MCP ingress exists when bypass is disabled" >&2
  exit 1
fi
contains "$callback" 'path: /oauth2'
contains "$callback" 'traefik.ingress.kubernetes.io/router.tls: "true"'
if grep -Fq 'oauth-browser@kubernetescrd' <<< "$callback"; then
  echo "OAuth callback must not require an existing session" >&2
  exit 1
fi
contains "$server" $'selector:\n    app.kubernetes.io/name: sim-gui\n'
contains "$proxy" 'app.kubernetes.io/name: sim-gui-oauth'
contains "$proxy" '--config=/generated/oauth2-proxy.cfg'
contains "$proxy" '--set-xauthrequest=true'
contains "$proxy" '--pass-access-token=true'
contains "$api_middleware" 'X-Auth-Request-User'
contains "$server_deployment" 'name: SIM_GUI_AUTH_MODE'
contains "$server_deployment" 'value: "oauth"'
contains "$server_deployment" 'name: SIM_GUI_OAUTH_AUTH_URL'
contains "$server_deployment" $'name: SIM_GUI_CODE_SERVER_BASE_PATH\n              value: /editor/'
if grep -Fq 'SIM_GUI_CODE_SERVER_SECRET' <<< "$enabled" ||
   grep -Fq 'resources: ["secrets"]' <<< "$enabled"; then
  echo "Editor password configuration and Secret access must not be required" >&2
  exit 1
fi
contains "$server_deployment" 'name: SIM_GUI_SIMULATOR_DOMAIN'
contains "$server_deployment" 'name: SIM_GUI_SIMULATOR_ENTRYPOINT'
contains "$server_deployment" $'name: SIM_GUI_SIMULATOR_INGRESS_CLASS\n              value: "traefik"'
contains "$proxy" 'name: "sim-gui-oauth-users"'
contains "$proxy" 'key: oauth2-proxy.cfg'
contains "$proxy" '/allowlist/oauth2-proxy.cfg'
contains "$proxy" 'name: validate-allowlist'
contains "$proxy" 'type: RuntimeDefault'
contains "$proxy" 'runAsNonRoot: true'
contains "$proxy" 'allowPrivilegeEscalation: false'
contains "$proxy" 'readOnlyRootFilesystem: true'
contains "$proxy" 'drop: ["ALL"]'
contains "$proxy" 'cpu: 50m'
contains "$proxy" 'memory: 64Mi'
contains "$proxy" 'memory: 256Mi'
contains "$enabled" 'kind: ConfigMap'
contains "$enabled" '      "user-a",'
contains "$enabled" '      "User-B",'

managed="$(helm "${base[@]}" "${oauth[@]}" --set-string oauth.configMapName=managed-users)"
contains "$managed" 'kind: ConfigMap'
contains "$managed" 'name: "managed-users"'
contains "$managed" '  oauth2-proxy.cfg: |'
contains "$managed" '      "user-a",'
contains "$managed" '      "User-B",'
managed_proxy="$(document Deployment sim-gui-oauth <<< "$managed")"
contains "$managed_proxy" 'name: "managed-users"'
contains "$managed_proxy" 'checksum/allowlist:'
changed="$(helm "${base[@]}" "${oauth[@]}" \
  --set 'oauth.githubUsers={user-a}' --set-string oauth.configMapName=managed-users)"
changed_proxy="$(document Deployment sim-gui-oauth <<< "$changed")"
if [ "$(grep 'checksum/allowlist:' <<< "$managed_proxy")" = "$(grep 'checksum/allowlist:' <<< "$changed_proxy")" ]; then
  echo "Changing the allowlist did not update the deployment checksum" >&2
  exit 1
fi
reject --set 'oauth.githubUsers={}'
reject --set 'oauth.githubUsers={bad_user}'
reject --set 'oauth.githubUsers={-bad}'

unprotected="$(helm "${base[@]}" "${oauth[@]}" --set oauth.allowUnauthenticatedMCP=true)"
unprotected_api="$(document Ingress sim-gui-oauth-api <<< "$unprotected")"
unprotected_mcp="$(document Ingress sim-gui-oauth-mcp <<< "$unprotected")"
contains "$(document Deployment sim-gui <<< "$unprotected")" $'name: SIM_GUI_ALLOW_UNAUTHENTICATED_MCP\n              value: "true"'
contains "$unprotected_api" 'path: /api'
contains "$unprotected_api" 'sim-gui-sim-gui-oauth-api@kubernetescrd'
if grep -Fq 'path: /mcp' <<< "$unprotected_api"; then
  echo "MCP must not be routed through the OAuth API ingress when explicitly unprotected" >&2
  exit 1
fi
contains "$unprotected_mcp" 'path: /mcp'
contains "$unprotected_mcp" $'name: sim-gui\n            port:\n              number: 8080'
contains "$unprotected_mcp" 'traefik.ingress.kubernetes.io/router.tls: "true"'
if grep -Fq 'oauth-api@kubernetescrd' <<< "$unprotected_mcp" ||
   grep -Fq 'oauth-browser@kubernetescrd' <<< "$unprotected_mcp"; then
  echo "MCP ingress unexpectedly requires OAuth" >&2
  exit 1
fi
contains "$(document Ingress sim-gui <<< "$unprotected")" 'sim-gui-sim-gui-oauth-browser@kubernetescrd'
contains "$(document Ingress sim-gui-editor <<< "$unprotected")" 'sim-gui-sim-gui-oauth-browser@kubernetescrd'
reject --set-string oauth.configMapName=
reject --set-string oauth.existingSecret=
reject --set-string oauth.allowUnauthenticatedMCP=true
reject --set service.type=NodePort
reject --set ingress.enabled=false

echo "OAuth chart tests passed"
