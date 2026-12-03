# Verification

Run `scripts/verify.sh` before committing. It checks Go package boundaries, build, vet, race-enabled short tests, dead code, and, when `ui/` has uncommitted changes, frontend boundaries, lint, and build. Use `. ./pkg/...`, not `./...`, because Go files can exist under `ui/node_modules`.

- `--ui` forces frontend checks; `--backend-only` and `--ui-only` run only the selected side.
- `--skip-deadcode` skips dead-code checking for rapid local iteration; do not skip it before a final commit after refactoring.
- Also manually review superseded interface methods and wrappers with zero production callers.

Claude Code's prompt and Stop hooks require Python 3 and Git. They compare per-session fingerprints of tracked and non-ignored untracked Go, `pkg/`, and UI files, and run only the changed side; Markdown and UI documentation-directory changes do not trigger checks. The snapshot includes pre-existing worktree changes but only changes made after the prompt trigger verification. Successful checks are silent. Failures return at most 80 lines and 8192 characters; after a failed retry the hook warns and allows Claude to stop. Snapshots contain hashes, not file contents, and are removed when the session ends.
