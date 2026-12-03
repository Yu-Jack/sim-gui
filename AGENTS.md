# sim-gui Agent Guidelines

`sim-gui` is a Harvester support-bundle simulator and diagnostics web/MCP tool with a Go backend (`main.go`, `pkg/`) and a React/TypeScript frontend (`ui/`).

## Architecture Overview

- **Backend**: `pkg/server/main.go` wires `pkg/server/service` (transport-neutral logic), `pkg/server/api/*` (REST handlers), and `pkg/server/mcp` (MCP adapter, never imports `api`). Diagnostics live in independent `pkg/server/diagnostics/*` subpackages sharing `diagnostics/common`. `pkg/docker` stays server-agnostic.
- **Frontend**: Unidirectional layers in `ui/src/`: `types/`, `utils/`, `api/` -> `components/`, `contexts/` -> `features/` -> `App.tsx`. Shared layers must never import from `features/`.

## Verification

- Always run Go commands with `. ./pkg/...` — **never** `./...` (Go files can exist under `ui/node_modules`).
- Use `yarn --cwd ui` for frontend commands (matching `ui/yarn.lock`).
- Run `scripts/verify.sh` before committing (`--ui`, `--backend-only`, `--ui-only`, `--skip-deadcode`).

## Detailed Rules

- [Backend architecture & reliability](.claude/rules/backend.md)
- [Frontend architecture & refactoring](.claude/rules/frontend.md)
- [Verification & hooks](.claude/rules/verification.md)
- [Commit message conventions](.claude/rules/commits.md)
- [Keep skills in sync with API/MCP](.claude/rules/skills-sync.md)
- [De-identify all test data](.claude/rules/test-data.md)
