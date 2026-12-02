---
name: sim-gui-dev-checklist
description: Development, refactoring, code-review, and pre-commit verification checklist for sim-gui Go backend and UI changes. Use whenever implementing features, refactoring packages, fixing bugs, or auditing dead code in sim-gui.
---

# sim-gui Development & Verification Checklist

Use this skill whenever developing, refactoring, reviewing, or preparing commits in `sim-gui`.

## 1. Package Architecture & Dependency Boundaries

Maintain an acyclic, layered package structure:

- `pkg/server/main.go`: Composition root wiring `service.New`, `api.NewServer`, and `mcp.NewHandler`, plus graceful `SIGINT`/`SIGTERM` shutdown (`defer upd.Stop()`, `defer svc.Close()`).
- `pkg/server/service`: Transport-neutral business logic shared by REST and MCP (`Service`, workspace locking, version/executor/cache helpers, kubeconfig export, resource history, live migration checks).
- `pkg/server/mcp`: Standalone MCP adapter depending **only** on `pkg/server/service` (via `mcp.Backend` interface) and `pkg/server/diagnostics` — **never** import `pkg/server/api`.
- `pkg/server/api/*`: Domain-split HTTP adapters (`workspace`, `version`, `diagnostics`, `migration`, `codeserver`, `update`) embedding `*service.Service` with zero cross-handler imports.
- `pkg/server/diagnostics/*`: Independent domain subpackages (`overview`, `vm`, `storage`, `upgrade`, `network`, `drain`, `logs`) depending **only** on `pkg/server/diagnostics/common`; `pkg/server/diagnostics` is a thin facade + schema package.
- `pkg/docker`: Pure Docker primitives only — no imports from `pkg/server/*`, no workspace/version business logic.

## 2. Reliability & Correctness Guardrails

### Store & Concurrency Safety
- Persist JSON store updates via same-directory temp file + `Sync()` + atomic `os.Rename`.
- Commit in-memory state **only after** disk persistence succeeds so failed writes never diverge memory from disk.
- Use `Store.MutateWorkspace(name, fn)` for all workspace mutations; never do unlocked read-modify-write via `GetWorkspace`.
- Serialize multi-step per-workspace operations (version ID allocation + file extraction, version deletion) with `Service.LockWorkspace(name)`.

### Upload & Archive Extraction
- Bound HTTP upload request bodies with `http.MaxBytesReader`.
- Enforce cumulative uncompressed byte and file-count budgets via `utils.ExtractBudget` and reject path traversal via `utils.SafeJoinUnder`.
- Clean up partial version/extraction directories on failure (`defer` cleanup guard).
- When piping from external decompressors (e.g., `xz -dc`), close the stdout pipe and `Kill()` the child process before calling `Wait()` on early read/parse errors to avoid pipe deadlocks.

### Diagnostics Error Semantics
- Never treat kubectl/JSON query failures as "resource missing" or "healthy".
- Use `common.IsNotFoundErr` and `common.IsMissingResourceErr` to distinguish confirmed absence from connection/timeout/RBAC errors.
- Append query, parse, `WalkDir`, file-open, and `bufio.Scanner` (e.g., overlong line >1 MiB) errors to `report.Warnings` so `common.FinalizeReport` transitions `healthy` → `unknown`.

### Context Cancellation, Caching & Query Efficiency
- Always pass request/MCP `ctx` and use `Service.GetExecutorContext(ctx, ...)` or `Service.GetLatestAvailableExecutorContext(ctx, ...)` so `ExecCache` and cancellation are applied consistently.
- Avoid N+1 `kubectl get` loops when a single list response already contains the needed objects (parse items directly from list JSON/YAML).

## 3. Pre-Commit Verification Commands

Run all of the following before committing Go changes (use `. ./pkg/...`, **not** `./...`, because `ui/node_modules/flatted/golang/...` lives under `ui/node_modules`):

1. **Tests with race detector**:
   ```bash
   go test -race -short -count=1 . ./pkg/...
   ```
2. **Build & static vet**:
   ```bash
   go build . ./pkg/... && go vet . ./pkg/...
   ```
3. **Dead-code & unreachable-function check** (mandatory after refactoring):
   ```bash
   go run golang.org/x/tools/cmd/deadcode@latest -test . ./pkg/...
   ```
   Also check for orphaned interface methods or superseded wrappers (e.g., old non-`Context` or `Update*` methods) that still appear only in declarations/mocks with zero production callers, and remove them.
4. **Frontend lint** (when `ui/` files are modified):
   ```bash
   npm --prefix ui run lint
   ```
