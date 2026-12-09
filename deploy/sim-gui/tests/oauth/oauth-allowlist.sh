#!/usr/bin/env bash
set -euo pipefail

script="$(cd "$(dirname "$0")/../.." && pwd)/files/oauth/oauth-allowlist.sh"
input="$(mktemp)"
output="$(mktemp)"
trap 'rm -f "$input" "$output"' EXIT

printf '# allowlist\ngithub_users = [\n  "user-a",\n  "User-B" # last user\n]\n' > "$input"
sh "$script" "$input" "$output"
if ! cmp -s "$input" "$output"; then
  echo "Validated configuration was not copied unchanged" >&2
  exit 1
fi
printf 'github_users = [\n  "user-a",\n  "user-b",\n]\n' > "$input"
sh "$script" "$input" "$output"
cmp -s "$input" "$output"

reject() {
  printf '%s' "$1" > "$input"
  if sh "$script" "$input" "$output" >/dev/null 2>&1; then
    echo "Invalid allowlist configuration was accepted" >&2
    exit 1
  fi
}

reject ''
reject $'github_users = [\n]\n'
reject $'github_users = [\n  "valid-user",\n  "bad_user",\n]\n'
reject $'github_users = [\n  "-bad",\n]\n'
reject $'github_users = [\n  "bad-",\n]\n'
reject $'github_users = [\n  "1234567890123456789012345678901234567890",\n]\n'
reject $'github_users = [\n  "user-a"\n  "user-b",\n]\n'
reject $'github_users = [\n  "user-a",\n'
reject $'github_users = [\n  "user-a",\n]\ngithub_users = []\n'
reject $'github_users = [\n  "user-a",\n]\nemail_domains = ["*"]\n'
reject $'github_users = [\r\n  "user-a",\r\n]\r\n'
printf 'github_users = [\n  "user\0name",\n]\n' > "$input"
if sh "$script" "$input" "$output" >/dev/null 2>&1; then
  echo "Configuration containing a NUL byte was accepted" >&2
  exit 1
fi
if sh "$script" "$input.missing" "$output" >/dev/null 2>&1; then
  echo "Missing configuration was accepted" >&2
  exit 1
fi

echo "OAuth allowlist validation tests passed"
