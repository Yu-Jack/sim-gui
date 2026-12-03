#!/usr/bin/env python3
"""Claude Code PreToolUse safety guardrail for sim-gui.

Blocks:
- Force pushes (`git push --force`, `-f`, `--force-with-lease`, `+refspec`)
- Staging, committing, or writing sensitive files (`.env*`, real kubeconfigs,
  support bundle archives, private keys/certs outside `testdata/`).
"""
import json
import os
from pathlib import Path, PurePosixPath
import re
import shlex
import subprocess
import sys

SAFE_ENV_SUFFIXES = (".example", ".sample", ".template", ".dist")
KEY_NAMES = {"id_rsa", "id_ed25519", "id_ecdsa", "id_dsa"}
KEY_EXTENSIONS = (".pem", ".key", ".p12", ".pfx")
BUNDLE_SPLIT_RE = re.compile(r"supportbundle.*\.zip\.[0-9a-z]+$", re.IGNORECASE)

GIT_GLOBAL_VALUE_FLAGS = {
    "-C", "-c", "--git-dir", "--work-tree", "--namespace", "--super-prefix",
    "--config-env", "--exec-path",
}
GIT_COMMIT_VALUE_FLAGS = {
    "-m", "--message", "-F", "--file", "-C", "--reuse-message",
    "-c", "--reedit-message", "--fixup", "--squash", "-t", "--template",
    "--author", "--date", "--cleanup", "--trailer",
}


def normalize_path(raw_path, cwd=None):
    path_str = raw_path.strip().replace("\\", "/")
    if not path_str:
        return ""
    if cwd and os.path.isabs(path_str):
        try:
            rel = os.path.relpath(path_str, cwd).replace("\\", "/")
            if not rel.startswith(".."):
                return rel
        except ValueError:
            pass
    while path_str.startswith("./"):
        path_str = path_str[2:]
    return path_str


def sensitive_reason(raw_path, cwd=None):
    norm = normalize_path(raw_path, cwd=cwd)
    if not norm:
        return None
    lower_norm = norm.lower()
    if "/.kube/" in f"/{lower_norm}" or lower_norm.startswith("~/.kube/"):
        return "kubeconfig path under .kube/"

    parts = PurePosixPath(norm).parts
    if not parts:
        return None
    name = parts[-1].lower()
    in_testdata = "testdata" in [p.lower() for p in parts[:-1]]

    if name == ".env" or name.startswith(".env."):
        if any(name.endswith(suffix) for suffix in SAFE_ENV_SUFFIXES):
            return None
        return "environment secret file"

    if in_testdata:
        return None

    if name == "kubeconfig" or name.endswith((".kubeconfig", ".kcfg")):
        return "kubeconfig file (outside testdata/)"

    if "supportbundle" in name and (
        name.endswith((".zip", ".tar.gz", ".tgz", ".tar.xz"))
        or BUNDLE_SPLIT_RE.search(name)
    ):
        return "support bundle archive (outside testdata/)"

    if name in KEY_NAMES or name.endswith(KEY_EXTENSIONS):
        return "private key or certificate (outside testdata/)"

    return None


def split_shell_segments(command):
    segments = []
    buf = []
    in_single = False
    in_double = False
    escape = False
    i = 0
    n = len(command)
    while i < n:
        ch = command[i]
        if escape:
            buf.append(ch)
            escape = False
            i += 1
            continue
        if ch == "\\" and not in_single:
            buf.append(ch)
            escape = True
            i += 1
            continue
        if ch == "'" and not in_double:
            in_single = not in_single
            buf.append(ch)
            i += 1
            continue
        if ch == '"' and not in_single:
            in_double = not in_double
            buf.append(ch)
            i += 1
            continue
        if not in_single and not in_double:
            if command[i:i + 2] in ("&&", "||"):
                segments.append("".join(buf))
                buf = []
                i += 2
                continue
            if ch in (";", "|", "\n"):
                segments.append("".join(buf))
                buf = []
                i += 1
                continue
        buf.append(ch)
        i += 1
    if buf:
        segments.append("".join(buf))
    return [seg.strip() for seg in segments if seg.strip()]


def tokenize(segment):
    try:
        return shlex.split(segment)
    except ValueError:
        return segment.split()


def parse_git_invocation(tokens, default_cwd):
    idx = 0
    while idx < len(tokens):
        tok = tokens[idx]
        if "=" in tok and not tok.startswith("-") and tok.split("=", 1)[0].isidentifier():
            idx += 1
            continue
        if tok in ("env", "sudo", "command"):
            idx += 1
            continue
        break
    if idx >= len(tokens) or os.path.basename(tokens[idx]) != "git":
        return None

    idx += 1
    git_dir = default_cwd
    while idx < len(tokens):
        tok = tokens[idx]
        if tok == "-C" and idx + 1 < len(tokens):
            target = tokens[idx + 1]
            git_dir = target if os.path.isabs(target) else os.path.join(default_cwd, target)
            idx += 2
            continue
        if tok in GIT_GLOBAL_VALUE_FLAGS and idx + 1 < len(tokens):
            idx += 2
            continue
        if tok.startswith("-"):
            idx += 1
            continue
        return tok, tokens[idx + 1:], git_dir
    return None


def check_git_push(args):
    after_double_dash = False
    for arg in args:
        if arg == "--":
            after_double_dash = True
            continue
        if not after_double_dash:
            if arg in ("-f", "--force", "--force-with-lease", "--force-if-includes"):
                return f"Blocked force push (`{arg}`)."
            if arg.startswith("--force-with-lease="):
                return f"Blocked force push (`{arg}`)."
            if arg.startswith("-") and not arg.startswith("--") and "f" in arg[1:]:
                return f"Blocked force push (`{arg}`)."
        if after_double_dash or not arg.startswith("-"):
            if arg.startswith("+"):
                return f"Blocked force push refspec (`{arg}`)."
    return None


def check_git_add(args, cwd):
    after_double_dash = False
    for arg in args:
        if arg == "--":
            after_double_dash = True
            continue
        if not after_double_dash and arg.startswith("-"):
            continue
        reason = sensitive_reason(arg, cwd=cwd)
        if reason:
            return f"Blocked staging sensitive path `{arg}` ({reason})."
    return None


def staged_files(git_dir):
    try:
        result = subprocess.run(
            ["git", "-C", git_dir, "diff", "--cached", "--name-only", "-z"],
            check=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
        )
    except (OSError, subprocess.SubprocessError):
        return []
    return [os.fsdecode(p) for p in result.stdout.split(b"\0") if p]


def check_git_commit(args, git_dir):
    flagged = []
    for path in staged_files(git_dir):
        reason = sensitive_reason(path, cwd=git_dir)
        if reason:
            flagged.append(f"`{path}` ({reason})")

    idx = 0
    after_double_dash = False
    while idx < len(args):
        arg = args[idx]
        if arg == "--":
            after_double_dash = True
            idx += 1
            continue
        if not after_double_dash:
            if arg in GIT_COMMIT_VALUE_FLAGS and idx + 1 < len(args):
                idx += 2
                continue
            if arg.startswith("-"):
                idx += 1
                continue
        reason = sensitive_reason(arg, cwd=git_dir)
        if reason:
            entry = f"`{arg}` ({reason})"
            if entry not in flagged:
                flagged.append(entry)
        idx += 1

    if flagged:
        return "Blocked commit containing sensitive file(s): " + ", ".join(flagged)
    return None


def check_bash_command(command, cwd):
    for segment in split_shell_segments(command):
        tokens = tokenize(segment)
        parsed = parse_git_invocation(tokens, cwd)
        if not parsed:
            continue
        subcmd, args, git_dir = parsed
        if subcmd == "push":
            err = check_git_push(args)
            if err:
                return err
        elif subcmd == "add":
            err = check_git_add(args, git_dir)
            if err:
                return err
        elif subcmd == "commit":
            err = check_git_commit(args, git_dir)
            if err:
                return err
    return None


def check_event(event):
    if not isinstance(event, dict):
        raise ValueError("hook event is not a JSON object")
    tool_name = event.get("tool_name", "")
    tool_input = event.get("tool_input") or {}
    if not isinstance(tool_input, dict):
        raise ValueError("tool_input is not a JSON object")
    cwd = event.get("cwd") or os.getcwd()
    if not isinstance(cwd, str):
        raise ValueError("cwd is not a string")

    if tool_name == "Bash":
        command = tool_input.get("command", "")
        if isinstance(command, str) and command.strip():
            return check_bash_command(command, cwd)
    elif tool_name in ("Write", "Edit"):
        file_path = tool_input.get("file_path", "")
        if isinstance(file_path, str) and file_path.strip():
            reason = sensitive_reason(file_path, cwd=cwd)
            if reason:
                return f"Blocked {tool_name} to sensitive file `{file_path}` ({reason})."
    return None


def main():
    event = json.load(sys.stdin)
    error = check_event(event)
    if error:
        print(f"Safety guard: {error}", file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    # Fail closed: any unexpected error must block the tool call (exit 2), never allow it.
    try:
        sys.exit(main())
    except Exception as error:
        print(f"Safety guard error (blocking): {type(error).__name__}: {error}", file=sys.stderr)
        sys.exit(2)
