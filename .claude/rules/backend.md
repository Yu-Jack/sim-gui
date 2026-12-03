---
paths:
  - "**/*.go"
  - "go.mod"
  - "go.sum"
---

# Go Backend Architecture and Reliability

Maintain an acyclic, layered package structure:

- `pkg/server/main.go`: composition root wiring `service.New`, `api.NewServer`, and `mcp.NewHandler`, plus graceful `SIGINT`/`SIGTERM` shutdown (`defer upd.Stop()`, `defer svc.Close()`).
- `pkg/server/service`: transport-neutral business logic shared by REST and MCP (`Service`, workspace locking, version/executor/cache helpers, kubeconfig export, resource history, live migration checks).
- `pkg/server/mcp`: standalone MCP adapter depending only on `pkg/server/service` (via `mcp.Backend` interface) and `pkg/server/diagnostics`; never import `pkg/server/api`.
- `pkg/server/api/*`: domain-split HTTP adapters (`workspace`, `version`, `diagnostics`, `migration`, `codeserver`, `update`) embedding `*service.Service` with zero cross-handler imports.
- `pkg/server/diagnostics/*`: independent domain subpackages (`overview`, `vm`, `storage`, `upgrade`, `network`, `drain`, `logs`) depending only on `pkg/server/diagnostics/common`; `pkg/server/diagnostics` is a thin facade and schema package.
- `pkg/docker`: pure Docker primitives only; no imports from `pkg/server/*`, and no workspace/version business logic.

## File Splitting and Naming

When a Go package grows beyond a single cohesive concern, especially under `pkg/server/diagnostics/<module>/` or `pkg/server/service/`:

- Separate DTOs, orchestration, analysis, and formatting: use `types.go` for exported DTOs and report payload structs; `<module>.go` or `inspector.go` for a thin orchestrator (`KubectlBatch`, error/warning handling, `common.FinalizeReport`); responsibility-focused analyzer/parser files of roughly 100–300 lines; `markdown.go` for rendering; and `<module>_test.go` for tests.
- Avoid ambiguous near-duplicate filenames: prefer `upgrade_analyze.go` over `upgrades.go` next to `upgrade.go`.
- Put cross-diagnostic helpers in `pkg/server/diagnostics/common`, shared archive/validation utilities in `pkg/server/utils`, and transport-neutral business logic in `pkg/server/service`. Never cross-import sibling `api/*` or `diagnostics/*` packages.
- Every analyzer/parser should return errors instead of silently swallowing JSON unmarshal or query failures; the orchestrator records non-missing errors in `report.Warnings`.

## Store and Concurrency

- Persist JSON store updates via a same-directory temp file, `Sync()`, and atomic `os.Rename`.
- Commit in-memory state only after disk persistence succeeds.
- Use `Store.MutateWorkspace(name, fn)` for workspace mutations, not unlocked read-modify-write via `GetWorkspace`.
- Serialize multi-step per-workspace operations, including version ID allocation, extraction, and version deletion, with `Service.LockWorkspace(name)`.

## Upload and Archive Extraction

- Bound HTTP upload request bodies with `http.MaxBytesReader`.
- Enforce cumulative uncompressed byte and file-count budgets via `utils.ExtractBudget` and reject path traversal via `utils.SafeJoinUnder`.
- Clean up partial version/extraction directories on failure with a deferred cleanup guard.
- When piping from external decompressors such as `xz -dc`, close stdout and kill the child before `Wait()` on early read/parse errors to avoid pipe deadlocks.

## Diagnostics and Querying

- Never treat kubectl/JSON query failures as missing resources or healthy results. Use `common.IsNotFoundErr` and `common.IsMissingResourceErr` to distinguish confirmed absence from connection, timeout, and RBAC errors.
- Append query, parse, `WalkDir`, file-open, and `bufio.Scanner` errors to `report.Warnings` so `common.FinalizeReport` transitions `healthy` to `unknown`.
- Pass the request/MCP `ctx` and use `Service.GetExecutorContext(ctx, ...)` or `Service.GetLatestAvailableExecutorContext(ctx, ...)` for consistent caching and cancellation.
- Avoid N+1 `kubectl get` loops when a single list response already contains the needed objects.
