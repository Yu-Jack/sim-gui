#!/usr/bin/env bash
set -euo pipefail

chart="$(cd "$(dirname "$0")/.." && pwd)"
manifest="$(helm template sim-gui "$chart" \
  --set ai.enabled=true \
  --set-string ai.provider=ollama \
  --set-string ai.image.repository=example/pi-agent \
  --set-string ai.image.tag=test \
  --set-string ai.ollamaURL=http://ollama.example.com:11434/v1 \
  --set-string ai.model=example-model)"
sidecar="$(awk '
  /^        - name: pi-agent$/ { in_sidecar = 1; next }
  in_sidecar && /^        - name:/ { exit }
  in_sidecar { print }
' <<< "$manifest")"

for setting in 'runAsNonRoot: true' 'runAsUser: 1000' 'runAsGroup: 1000' \
  'readOnlyRootFilesystem: true' 'allowPrivilegeEscalation: false'; do
  if ! grep -Fq "$setting" <<< "$sidecar"; then
    echo "Missing Pi sidecar security setting: $setting" >&2
    exit 1
  fi
done

if grep -Fq 'name: pi-auth' <<< "$manifest"; then
  echo "Ollama must not mount a Copilot credential volume" >&2
  exit 1
fi

copilot="$(helm template sim-gui "$chart" \
  --set ai.enabled=true \
  --set-string ai.provider=github-copilot \
  --set-string ai.model=gemini-3.8-flash \
  --set-string ai.ollamaURL=)"
sidecar="$(awk '
  /^        - name: pi-agent$/ { in_sidecar = 1; next }
  in_sidecar && /^        - name:/ { exit }
  in_sidecar { print }
' <<< "$copilot")"
for setting in 'name: PI_AUTH_PATH' 'mountPath: /var/lib/pi-auth'; do
  if ! grep -Fq "$setting" <<< "$sidecar"; then
    echo "Missing Copilot setting: $setting" >&2
    exit 1
  fi
done
auth_volume="$(awk '
  /^        - name: pi-auth$/ { in_volume = 1; next }
  in_volume && /^        - name:/ { exit }
  in_volume && /^---$/ { exit }
  in_volume { print }
' <<< "$copilot")"
for setting in 'emptyDir:' 'medium: Memory'; do
  if ! grep -Fq "$setting" <<< "$auth_volume"; then
    echo "Missing temporary Copilot volume setting: $setting" >&2
    exit 1
  fi
done
if grep -Fq 'name: sim-gui-pi-auth' <<< "$copilot" || \
   grep -Fq 'persistentVolumeClaim:' <<< "$auth_volume"; then
  echo "Copilot credentials must not use a persistent volume claim" >&2
  exit 1
fi
if grep -Fq 'PI_OLLAMA_URL' <<< "$sidecar"; then
  echo "Copilot sidecar should not require an Ollama URL" >&2
  exit 1
fi
server="$(awk '
  /^        - name: sim-gui$/ { in_server = 1; next }
  in_server && /^        - name:/ { exit }
  in_server { print }
' <<< "$copilot")"
if grep -Fq 'name: pi-auth' <<< "$server"; then
  echo "Copilot credential volume must not be mounted in the server" >&2
  exit 1
fi
disabled="$(helm template sim-gui "$chart" \
  --set ai.enabled=false --set-string ai.provider=github-copilot)"
if grep -Fq 'name: pi-auth' <<< "$disabled"; then
  echo "Disabled AI must not mount a Copilot credential volume" >&2
  exit 1
fi
service="$(helm template sim-gui "$chart" -s templates/service.yaml \
  --set ai.enabled=true \
  --set-string ai.image.repository=example/pi-agent \
  --set-string ai.image.tag=test \
  --set-string ai.ollamaURL=http://ollama.example.com:11434/v1 \
  --set-string ai.model=example-model)"
if grep -Fq 'traefik.ingress.kubernetes.io/service.sticky.cookie' <<< "$service"; then
  echo "AI sessions must not require sticky sessions" >&2
  exit 1
fi
if helm template sim-gui "$chart" \
    --set ai.enabled=true --set-string ai.provider=unknown >/dev/null 2>&1; then
  echo "Unknown AI providers must be rejected" >&2
  exit 1
fi

echo "Pi sidecar non-root security settings verified."
