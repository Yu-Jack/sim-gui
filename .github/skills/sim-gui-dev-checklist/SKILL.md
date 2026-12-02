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

### Go Backend File-Splitting & Naming Conventions
When a Go package grows beyond a single cohesive concern (especially under `pkg/server/diagnostics/<module>/` or `pkg/server/service/`):

- **Separate DTOs, orchestration, analysis, and formatting**:
  - `types.go`: exported DTOs and report payload structs.
  - `<module>.go` (or `inspector.go`): thin entrypoint orchestrator (`KubectlBatch` queries, error/warning handling, `common.FinalizeReport`).
  - Responsibility-focused analyzer/parser files (~100–300 lines each, e.g., `upgrade_analyze.go`, `charts.go`, `workloads.go`, `nodes.go`, `volumes.go`, `claims.go`, `vlan.go`, `nad.go`, `vm_parse.go`) instead of monolithic `<module>.go` or catch-all `analyzers.go` files.
  - `markdown.go`: Markdown report rendering.
  - `<module>_test.go`: package unit tests.
- **Avoid ambiguous near-duplicate filenames**: never create a plural sibling that looks identical to the entrypoint (e.g., prefer `upgrade_analyze.go` over `upgrades.go` next to `upgrade.go`).
- **Extract shared helpers to the right layer**: put cross-diagnostic helpers in `pkg/server/diagnostics/common`, shared archive/validation utilities in `pkg/server/utils`, and transport-neutral business logic in `pkg/server/service`. Never cross-import sibling `api/*` or `diagnostics/*` packages.
- **Consistent error-to-warning handling**: every analyzer/parser should return `error` (never silently swallow JSON unmarshal or query failures) and let the orchestrator record non-missing errors into `report.Warnings`.

## 2. Frontend Architecture & Refactoring Guidelines (`ui/src`)

Follow the same **layer-by-feature + unidirectional dependency** design in the React/TypeScript frontend:

### Directory Layout & Dependency Direction
Dependencies must flow strictly downward (never upward or sideways into sibling internals):

```text
types/ & utils/ & api/  ──▶  components/ & contexts/  ──▶  features/  ──▶  App.tsx
```

- `ui/src/api/`: Domain-split API client mirroring `pkg/server/api/` (`http.ts`, `workspaces.ts`, `resources.ts`, `codeserver.ts`, `system.ts`, `diagnostics/{types,overview,vm,storage,upgrade,network,drain,logs,index}.ts`) re-exported through `ui/src/api/index.ts`. Do **not** add monolithic `client.ts` files.
- `ui/src/types/`: Shared domain models (`Workspace`, `Version`, `UpdateStatus`) and cross-feature navigation selection types (`VMSelection`, `LogScanSelection`, `ResourceHistorySelection`, `NodeExplorerSelection`) so `components/` and sibling `features/` stay decoupled.
- `ui/src/utils/`: Pure, framework-light helpers (`errors.ts`, `format.ts`, `highlight.tsx`, `yamlHighlight.tsx`, `workspace.ts`).
- `ui/src/components/`: Cross-feature reusable UI primitives (`ContextDrawer`, `ResourceYamlDrawer`, `SearchableDropdown`, `ConfirmDialog`, `Layout`, `Toast`, `UpdateNotification`). Must **never** import from `ui/src/features/`.
- `ui/src/features/`: Feature-owned folders (`workspaces/`, `resource-history/`, `node-explorer/`, `live-migration/`, `diagnostics/`).
  - `ui/src/features/diagnostics/`: Shell (`index.tsx`), shared components/hooks (`shared/`), and one folder per diagnostic module (`overview/`, `vm-inspector/`, `storage/`, `upgrade/`, `network/`, `drain/`, `logs/`).

### Component Decomposition Conventions
- **Orchestrator `index.tsx`**: Each feature folder exposes its main entry via `index.tsx`, keeping it focused on layout/tab orchestration rather than inline table or form markup.
- **Per-tab / per-section sub-components**: Split large feature views into focused sub-components (e.g., `*SummaryCards.tsx`, `*Tab.tsx`, `*QueryBar.tsx`, `*MatchCard.tsx`, `*Tables.tsx`). For multi-layer views like `vm-inspector/topology/`, nest a subfolder with `index.tsx` as the layer skeleton plus one component per layer (`VMNodeCard`, `RuntimeTopologySection`, `StorageTopologySection`, `NetworkTopologySection`).
- **Custom hooks & helpers**: Extract complex state/fetch/clipboard workflows into `use<Feature>.ts` (e.g., `useVMInspector.ts`) and deduplicate feature-local formatting/parsing into `helpers.ts` (or `ui/src/utils/` if shared across features).
- **ESLint / React Compiler rules**: Keep pure utility functions out of component files (`react-refresh/only-export-components`), destructure optional object props into locals before `useCallback` dependencies (`react-hooks/preserve-manual-memoization`), and avoid synchronous `setState` directly inside effects where avoidable (`react-hooks/set-state-in-effect`).
- **Gitignore caveat**: `ui/.gitignore` must keep `/logs` root-scoped (not bare `logs`) so files under `ui/src/features/diagnostics/logs/` are never accidentally ignored.

## 3. Reliability & Correctness Guardrails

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

## 4. Pre-Commit Verification Script & Commands

Run the bundled verification script before committing:

```bash
.github/skills/sim-gui-dev-checklist/scripts/verify.sh
```

Options:
- `--ui`: force running frontend checks (otherwise auto-runs when `ui/` has uncommitted changes)
- `--skip-deadcode`: skip `deadcode` during rapid local iteration (do **not** skip before final commit after refactoring)

The script automates five checks (using `. ./pkg/...`, **not** `./...`, because `ui/node_modules/flatted/golang/...` lives under `ui/node_modules`):
1. **Package dependency boundary guard** (`go list`): enforces that `pkg/docker` never imports `pkg/server/*`, `pkg/server/mcp` never imports `pkg/server/api/*`, `pkg/server/service` never imports `api`/`mcp`, and sibling `api/*` or `diagnostics/*` subpackages never cross-import.
2. **Build & static vet**: `go build . ./pkg/... && go vet . ./pkg/...`
3. **Tests with race detector**: `go test -race -short -count=1 . ./pkg/...`
4. **Dead-code check**: `go run golang.org/x/tools/cmd/deadcode@latest -test . ./pkg/...` (also manually review superseded interface methods or wrappers with zero production callers).
5. **Frontend boundary, lint & build**: verifies `ui/src/{components,api,utils,types}` never import `features/`, then runs `npm --prefix ui run lint` and `npm --prefix ui run build` when `ui/` changes or `--ui` is passed.
