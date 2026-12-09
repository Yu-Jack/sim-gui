set -eu
LC_ALL=C
export LC_ALL

input=$1
output=$2
if [ ! -r "$input" ]; then
  echo "OAuth configuration cannot be read" >&2
  exit 1
fi

cp "$input" "$output"
bytes=$(wc -c < "$output")
bytes_without_nul=$(tr -d '\000' < "$output" | wc -c)
if [ "$bytes" -ne "$bytes_without_nul" ]; then
  echo "OAuth configuration contains a NUL byte" >&2
  exit 1
fi

awk '
  function invalid() {
    print "Invalid OAuth allowlist configuration at line " NR > "/dev/stderr"
    exit 1
  }
  {
    sub(/#.*/, "")
    gsub(/^[ \t]+|[ \t]+$/, "")
    if ($0 == "") next
    if (state == 0) {
      if ($0 !~ /^github_users[ \t]*=[ \t]*\[$/) invalid()
      state = 1
      next
    }
    if (state != 1) invalid()
    if ($0 == "]") {
      state = 2
      next
    }
    if (no_comma || $0 !~ /^"[a-zA-Z0-9][a-zA-Z0-9-]*"[ \t]*,?$/) invalid()
    no_comma = $0 !~ /,$/
    sub(/[ \t]*,?$/, "")
    user = substr($0, 2, length($0) - 2)
    if (length(user) > 39 || user ~ /-$/) invalid()
    count++
  }
  END {
    if (state != 2 || count == 0) {
      print "OAuth configuration must contain a non-empty github_users array" > "/dev/stderr"
      exit 1
    }
  }
' "$output"
