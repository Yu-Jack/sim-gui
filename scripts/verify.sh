#!/usr/bin/env bash
set -euo pipefail

# sim-gui pre-commit verification script
# Usage:
#   scripts/verify.sh [--ui|--backend-only|--ui-only] [--skip-deadcode]

ROOT_DIR="$(git rev-parse --show-toplevel 2>/dev/null || pwd)"
cd "$ROOT_DIR"

RUN_UI=false
RUN_BACKEND=true
UI_ONLY=false
BACKEND_ONLY=false
SKIP_DEADCODE=false

for arg in "$@"; do
  case "$arg" in
    --ui) RUN_UI=true ;;
    --backend-only) BACKEND_ONLY=true ;;
    --ui-only) UI_ONLY=true ;;
    --skip-deadcode) SKIP_DEADCODE=true ;;
    -h|--help)
      echo "Usage: $0 [--ui|--backend-only|--ui-only] [--skip-deadcode]"
      exit 0
      ;;
    *)
      echo "Unknown option: $arg" >&2
      exit 2
      ;;
  esac
done

if [[ "$BACKEND_ONLY" == "true" && ( "$UI_ONLY" == "true" || "$RUN_UI" == "true" ) ]]; then
  echo "ERROR: --backend-only cannot be combined with --ui or --ui-only." >&2
  exit 2
fi
if [[ "$UI_ONLY" == "true" ]]; then
  RUN_BACKEND=false
  RUN_UI=true
fi

MODULE="github.com/Yu-Jack/sim-gui"

if [[ "$RUN_BACKEND" == "true" ]]; then
echo "==> [1/5] Checking package dependency boundaries..."
BOUNDARY_ERR=0
PACKAGE_IMPORTS="$(go list -f '{{.ImportPath}}{{"\t"}}{{range .Imports}}{{.}} {{end}}' . ./pkg/...)"
while IFS=$'\t' read -r pkg imports; do
  for imp in $imports; do
    case "$pkg" in
      "${MODULE}/pkg/docker"*)
        if [[ "$imp" == "${MODULE}/pkg/server"* ]]; then
          echo "ERROR: $pkg must not import $imp (pkg/docker must stay server-agnostic)"
          BOUNDARY_ERR=1
        fi
        ;;
      "${MODULE}/pkg/server/mcp"*)
        if [[ "$imp" == "${MODULE}/pkg/server/api"* ]]; then
          echo "ERROR: $pkg must not import $imp (mcp must depend on service, not api)"
          BOUNDARY_ERR=1
        fi
        ;;
      "${MODULE}/pkg/server/service"*)
        if [[ "$imp" == "${MODULE}/pkg/server/api"* || "$imp" == "${MODULE}/pkg/server/mcp"* ]]; then
          echo "ERROR: $pkg must not import $imp (service layer must stay transport-neutral)"
          BOUNDARY_ERR=1
        fi
        ;;
      "${MODULE}/pkg/server/api/"*)
        if [[ "$imp" == "${MODULE}/pkg/server/api/"* && "$imp" != "$pkg" ]]; then
          echo "ERROR: $pkg must not import sibling handler package $imp"
          BOUNDARY_ERR=1
        fi
        ;;
      "${MODULE}/pkg/server/diagnostics/"*)
        if [[ "$pkg" != "${MODULE}/pkg/server/diagnostics/common" && "$imp" == "${MODULE}/pkg/server/diagnostics/"* && "$imp" != "${MODULE}/pkg/server/diagnostics/common" && "$imp" != "$pkg" ]]; then
          echo "ERROR: $pkg must not import sibling diagnostics package $imp (use diagnostics/common)"
          BOUNDARY_ERR=1
        fi
        ;;
    esac
  done
done <<< "$PACKAGE_IMPORTS"

if [[ "$BOUNDARY_ERR" -ne 0 ]]; then
  echo "FAIL: package dependency boundary violations detected."
  exit 1
fi
echo "OK: package dependency boundaries clean."

echo "==> [2/5] Running go build & go vet..."
go build . ./pkg/...
go vet . ./pkg/...
echo "OK: build & vet passed."

echo "==> [3/5] Running go test -race -short..."
go test -race -short -count=1 . ./pkg/...
echo "OK: tests passed."

echo "==> [4/5] Running deadcode check..."
if [[ "$SKIP_DEADCODE" == "true" ]]; then
  echo "SKIP: deadcode check skipped (--skip-deadcode)."
else
  DEAD_OUT="$(go run golang.org/x/tools/cmd/deadcode@latest -test . ./pkg/...)"
  if [[ -n "$DEAD_OUT" ]]; then
    echo "FAIL: unreachable functions detected:"
    echo "$DEAD_OUT"
    exit 1
  fi
  echo "OK: 0 unreachable functions."
fi
fi

echo "==> [5/5] Frontend boundary, lint & build check..."
if [[ "$RUN_UI" == "false" && "$BACKEND_ONLY" == "false" ]]; then
  if git status --porcelain -- ui/ 2>/dev/null | grep -q .; then
    RUN_UI=true
  fi
fi

if [[ "$RUN_UI" == "true" ]]; then
  UI_BOUNDARY_ERR="$(grep -rnE "from ['\"](\.\./)+features(/|['\"])" ui/src/components ui/src/api ui/src/utils ui/src/types 2>/dev/null || true)"
  if [[ -n "$UI_BOUNDARY_ERR" ]]; then
    echo "FAIL: frontend layer boundary violation (shared layers must not import from features/):"
    echo "$UI_BOUNDARY_ERR"
    exit 1
  fi
  npm --prefix ui run lint
  npm --prefix ui run build
  echo "OK: frontend boundary, lint & build passed."
else
  echo "SKIP: frontend checks not requested (pass --ui to force)."
fi

echo "ALL CHECKS PASSED."
