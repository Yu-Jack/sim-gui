#!/usr/bin/env bash
set -euo pipefail

chart="$(cd "$(dirname "$0")/.." && pwd)"
disabled="$(helm template sim-gui "$chart" --set redis.enabled=false)"
if grep -Fq 'app.kubernetes.io/name: sim-gui-redis' <<< "$disabled"; then
  echo "Disabled Redis must not create resources" >&2
  exit 1
fi

enabled="$(helm template sim-gui "$chart" -s templates/redis.yaml \
  --set redis.enabled=true \
  --set redis.cacheMaxMemoryMB=64 \
  --set redis.stateMaxMemoryMB=32)"
for setting in \
  'name: sim-gui-redis-cache' \
  'name: sim-gui-redis-state' \
  'app.kubernetes.io/name: sim-gui-redis' \
  'app.kubernetes.io/name: sim-gui' \
  'NetworkPolicy' \
  '"allkeys-lru"' \
  '"noeviction"' \
  '"64mb"' \
  '"32mb"'; do
  if ! grep -Fq "$setting" <<< "$enabled"; then
    echo "Missing Redis resource setting: $setting" >&2
    exit 1
  fi
done

deployment="$(helm template sim-gui "$chart" -s templates/deployment.yaml --set redis.enabled=true)"
if ! grep -Fq 'value: "sim-gui-redis-state:6379"' <<< "$deployment"; then
  echo "Server must use the Redis state Service" >&2
  exit 1
fi
if ! grep -Fq 'value: "sim-gui-redis-cache:6379"' <<< "$deployment"; then
  echo "Server must use the Redis cache Service" >&2
  exit 1
fi

for setting in redis.cacheMaxMemoryMB redis.stateMaxMemoryMB; do
  if helm template sim-gui "$chart" --set redis.enabled=true --set "$setting=0" >/dev/null 2>&1; then
    echo "$setting must reject zero" >&2
    exit 1
  fi
done

echo "Redis chart resources verified."
