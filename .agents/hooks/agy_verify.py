#!/usr/bin/env python3
"""Antigravity PreInvocation / Stop adapter for .claude/hooks/verify.py."""
import json
import os
from pathlib import Path
import subprocess
import sys

REPO_ROOT = Path(__file__).resolve().parents[2]
CLAUDE_HOOKS_DIR = REPO_ROOT / ".claude" / "hooks"
if str(CLAUDE_HOOKS_DIR) not in sys.path:
    sys.path.insert(0, str(CLAUDE_HOOKS_DIR))

os.environ.setdefault("CLAUDE_PROJECT_DIR", str(REPO_ROOT))

import verify  # noqa: E402


def handle_snapshot(event):
    cwd = event.get("cwd") or str(REPO_ROOT)
    session_id = event.get("conversationId") or "default"
    root = verify.project_root(cwd)
    path = verify.snapshot_path(root, f"agy-{session_id}")
    # PreInvocation fires before every model call in a turn; only capture the
    # baseline once per turn. Stop cleans up the snapshot when the turn ends.
    if not path.exists():
        verify.save_snapshot(path, verify.fingerprints(root))
    print("{}")
    return 0


def handle_verify(event):
    cwd = event.get("cwd") or str(REPO_ROOT)
    session_id = event.get("conversationId") or "default"
    termination_reason = event.get("terminationReason", "")
    retry = bool(event.get("continuationActive", False))

    path = None
    try:
        root = verify.project_root(cwd)
        path = verify.snapshot_path(root, f"agy-{session_id}")

        # Only run verification on normal turn completion; clean up otherwise so
        # the next turn starts with a fresh snapshot.
        if termination_reason and termination_reason != "NO_TOOL_CALL":
            path.unlink(missing_ok=True)
            print("{}")
            return 0

        if not path.exists():
            print("{}")
            return 0

        with path.open(encoding="utf-8") as source:
            before = json.load(source)
        after = verify.fingerprints(root)
        sides = [side for side in ("backend", "ui") if before[side] != after[side]]
        failure = verify.run_verification(root, sides)
    except (OSError, ValueError, KeyError, RuntimeError, subprocess.SubprocessError) as error:
        failure = f"Unable to verify this turn: {error}"

    if failure:
        message = "Verification hook:\n" + "\n".join(failure.splitlines()[-79:])[-8160:]
        if retry:
            if path is not None:
                path.unlink(missing_ok=True)
            print("{}")
            return 0
        print(json.dumps({"decision": "continue", "reason": message}))
        return 0

    if path is not None:
        path.unlink(missing_ok=True)
    print("{}")
    return 0


def main():
    event = json.load(sys.stdin)
    action = sys.argv[1] if len(sys.argv) > 1 else ""
    if action == "snapshot":
        return handle_snapshot(event)
    if action == "verify":
        return handle_verify(event)
    raise ValueError(f"unknown action: {action}")


if __name__ == "__main__":
    hook_action = sys.argv[1] if len(sys.argv) > 1 else ""
    try:
        sys.exit(main())
    except Exception as error:
        if hook_action == "snapshot":
            # Never block a turn on snapshot failure.
            print(
                json.dumps(
                    {
                        "injectSteps": [
                            {
                                "systemMessage": {
                                    "systemMessage": f"Verification hook snapshot skipped: {error}"
                                }
                            }
                        ]
                    }
                )
            )
            sys.exit(0)
        print(json.dumps({"decision": "continue", "reason": f"Verification hook failed: {error}"}))
        sys.exit(0)
