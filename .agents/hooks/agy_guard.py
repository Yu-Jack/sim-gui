#!/usr/bin/env python3
"""Antigravity PreToolUse adapter for .claude/hooks/guard.py."""
import json
import os
from pathlib import Path
import sys

REPO_ROOT = Path(__file__).resolve().parents[2]
CLAUDE_HOOKS_DIR = REPO_ROOT / ".claude" / "hooks"
if str(CLAUDE_HOOKS_DIR) not in sys.path:
    sys.path.insert(0, str(CLAUDE_HOOKS_DIR))

import guard  # noqa: E402

COMMAND_TOOLS = {"run_command"}
FILE_TOOLS = {
    "write_file",
    "edit_file",
    "write_to_file",
    "replace_file_content",
    "multi_replace_file_content",
}


def check_event(event):
    if not isinstance(event, dict):
        raise ValueError("hook event is not a JSON object")

    tool_call = event.get("toolCall")
    if not isinstance(tool_call, dict):
        raise ValueError("toolCall is not a JSON object")

    tool_name = tool_call.get("name", "")
    args = tool_call.get("args") or {}
    if not isinstance(args, dict):
        raise ValueError("toolCall.args is not a JSON object")

    cwd = event.get("cwd") or os.getcwd()
    if not isinstance(cwd, str):
        raise ValueError("cwd is not a string")

    if tool_name in COMMAND_TOOLS:
        command = args.get("CommandLine") or args.get("command") or ""
        if isinstance(command, str) and command.strip():
            return guard.check_bash_command(command, cwd)
    elif tool_name in FILE_TOOLS:
        file_path = args.get("Path") or args.get("TargetFile") or args.get("file_path") or ""
        if isinstance(file_path, str) and file_path.strip():
            reason = guard.sensitive_reason(file_path, cwd=cwd)
            if reason:
                return f"Blocked {tool_name} to sensitive file `{file_path}` ({reason})."
    return None


def allow_decision(event):
    tool_call = event.get("toolCall") if isinstance(event, dict) else None
    if isinstance(tool_call, dict) and tool_call.get("name") in COMMAND_TOOLS:
        args = tool_call.get("args") or {}
        if isinstance(args, dict) and args.get("BypassSandbox"):
            return {"decision": "ask"}
    return {"decision": "allow"}


def main():
    event = json.load(sys.stdin)
    error = check_event(event)
    if error:
        print(json.dumps({"decision": "deny", "reason": f"Safety guard: {error}"}))
        return 0
    print(json.dumps(allow_decision(event)))
    return 0


if __name__ == "__main__":
    # Fail closed: any unexpected error denies the tool call rather than allowing it.
    try:
        sys.exit(main())
    except Exception as error:
        print(
            json.dumps(
                {
                    "decision": "deny",
                    "reason": f"Safety guard error (blocking): {type(error).__name__}: {error}",
                }
            )
        )
        sys.exit(0)
