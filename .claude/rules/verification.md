# Verification

Run `scripts/verify.sh` before committing. It checks Go package boundaries, build, vet, race-enabled short tests, dead code (`go tool deadcode`, pinned in `go.mod`), and, when `ui/` has uncommitted changes, frontend boundaries, `yarn --cwd ui lint`, and `yarn --cwd ui build`. Use `. ./pkg/...`, not `./...`, because Go files can exist under `ui/node_modules`.

- `--ui` forces frontend checks; `--backend-only` and `--ui-only` run only the selected side.
- `--skip-deadcode` skips dead-code checking for rapid local iteration; GitHub Actions CI runs `scripts/verify.sh` without `--skip-deadcode`.
- Also manually review superseded interface methods and wrappers with zero production callers.

Claude Code's prompt and Stop hooks require Python 3 and Git. They compare per-session fingerprints of tracked and non-ignored untracked Go, `pkg/`, and UI files, and run only the changed side (passing `--skip-deadcode` for backend checks to keep local turns fast and offline-safe); Markdown and UI documentation-directory changes do not trigger checks. The snapshot includes pre-existing worktree changes but only changes made after the prompt trigger verification. Successful checks are silent. Failures return at most 80 lines and 8192 characters; after a failed retry the hook warns and allows Claude to stop. Snapshots contain hashes, not file contents, and are removed when the session ends. Snapshot and cleanup failures never block the prompt or session end; they show a warning, and the Stop hook then reports that it could not verify the turn.

A `PreToolUse` safety hook (`.claude/hooks/guard.py`) blocks `git push --force` (and equivalent force-push flags/refspecs) and prevents staging, committing, or writing `.env*`, kubeconfigs, support bundle archives, or private keys outside `testdata/`. It fails closed: malformed hook input or any unexpected error exits 2 and blocks the tool call. `permissions.deny` in `.claude/settings.json` adds string-prefix force-push rules as a backup if the hook cannot run.
