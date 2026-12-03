#!/usr/bin/env python3
import hashlib
import json
import os
from pathlib import Path
import stat
import subprocess
import sys
import tempfile


def project_root(cwd):
    result = subprocess.run(
        ["git", "-C", cwd, "rev-parse", "--show-toplevel"],
        check=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
    )
    root = Path(os.fsdecode(result.stdout.rstrip(b"\n")))
    project = Path(os.environ["CLAUDE_PROJECT_DIR"])
    common_dirs = []
    for directory in (root, project):
        result = subprocess.run(
            ["git", "-C", str(directory), "rev-parse", "--git-common-dir"],
            check=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
        )
        common_dirs.append((directory / os.fsdecode(result.stdout.rstrip(b"\n"))).resolve())
    if common_dirs[0] != common_dirs[1]:
        raise RuntimeError(f"current directory is outside the project repository: {root}")
    return root


def snapshot_path(root, session_id):
    directory = Path(tempfile.gettempdir()) / f"sim-gui-claude-{os.getuid()}"
    directory.mkdir(mode=0o700, exist_ok=True)
    info = directory.lstat()
    if not stat.S_ISDIR(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & 0o077:
        raise RuntimeError(f"unsafe snapshot directory: {directory}")
    key = hashlib.sha256(os.fsencode(str(root)) + b"\0" + session_id.encode()).hexdigest()
    return directory / f"{key}.json"


def side_for(path):
    if path.lower().endswith((b".md", b".mdx", b".rst")):
        return None
    if path.startswith(b"ui/"):
        if path.startswith(b"ui/docs/"):
            return None
        return "ui"
    if (path.startswith(b"pkg/") or path.endswith(b".go")
            or path in (b"go.mod", b"go.sum", b"go.work", b"go.work.sum")):
        return "backend"
    return None


def fingerprints(root):
    result = subprocess.run(
        ["git", "-C", str(root), "ls-files", "-z", "--cached", "--others",
         "--exclude-standard", "--deduplicate"],
        check=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
    )
    hashes = {side: hashlib.sha256() for side in ("backend", "ui")}
    for path in sorted(set(result.stdout.split(b"\0")) - {b""}):
        side = side_for(path)
        if side is None:
            continue
        full_path = os.path.join(os.fsencode(root), path)
        try:
            info = os.lstat(full_path)
        except FileNotFoundError:
            continue
        digest = hashlib.sha256()
        if stat.S_ISLNK(info.st_mode):
            digest.update(b"symlink\0" + os.readlink(full_path))
        elif stat.S_ISREG(info.st_mode):
            digest.update(b"file\0" + str(info.st_mode & 0o111).encode() + b"\0")
            with open(full_path, "rb") as source:
                for block in iter(lambda: source.read(1024 * 1024), b""):
                    digest.update(block)
        else:
            raise RuntimeError(f"not a regular file or symlink: {os.fsdecode(path)}")
        hashes[side].update(len(path).to_bytes(8, "big") + path + digest.digest())
    return {side: digest.hexdigest() for side, digest in hashes.items()}


def save_snapshot(path, snapshot):
    flags = os.O_WRONLY | os.O_CREAT | os.O_TRUNC | getattr(os, "O_NOFOLLOW", 0)
    fd = os.open(path, flags, 0o600)
    with os.fdopen(fd, "w", encoding="utf-8") as output:
        json.dump(snapshot, output)


def run_verification(root, sides):
    failures = []
    for side in sides:
        command = [str(root / "scripts" / "verify.sh"), f"--{side}-only"]
        if side == "backend":
            command.append("--skip-deadcode")
        with tempfile.TemporaryFile() as output:
            try:
                result = subprocess.run(
                    command, cwd=root, stdout=output, stderr=subprocess.STDOUT,
                    timeout=840,
                )
                error = None if result.returncode == 0 else f"exit {result.returncode}"
            except subprocess.TimeoutExpired:
                error = "timed out after 840 seconds"
            if error:
                output.seek(0, os.SEEK_END)
                output.seek(max(0, output.tell() - 32768))
                tail = output.read().decode("utf-8", errors="replace")
                tail = "\n".join(tail.splitlines()[-37:])[-3980:]
                failures.append(f"{side} verification failed ({error}):\n{tail}")
    if not failures:
        return ""
    return "Verification failed:\n" + "\n".join(failures)


def report_failure(message, retry):
    message = "Verification hook:\n" + "\n".join(message.splitlines()[-79:])[-8160:]
    if retry:
        print(json.dumps({"systemMessage": "Verification still failed; stopping retry. " + message}))
        return 0
    print(message, file=sys.stderr)
    return 2


def main():
    event = json.load(sys.stdin)
    action = sys.argv[1]
    retry = event.get("stop_hook_active", False)
    try:
        root = project_root(event["cwd"])
        path = snapshot_path(root, event["session_id"])
        if action == "snapshot":
            save_snapshot(path, fingerprints(root))
            return 0
        if action == "cleanup":
            path.unlink(missing_ok=True)
            return 0
        if action != "verify":
            raise ValueError(f"unknown action: {action}")
        with path.open(encoding="utf-8") as source:
            before = json.load(source)
        after = fingerprints(root)
        sides = [side for side in ("backend", "ui") if before[side] != after[side]]
        failure = run_verification(root, sides)
    except (OSError, ValueError, KeyError, RuntimeError, subprocess.SubprocessError) as error:
        if action != "verify":
            raise
        failure = f"Unable to verify this turn: {error}"
    if failure:
        return report_failure(failure, retry)
    return 0


if __name__ == "__main__":
    hook_action = sys.argv[1] if len(sys.argv) > 1 else ""
    try:
        sys.exit(main())
    except Exception as error:
        if hook_action in ("snapshot", "cleanup"):
            # Never block prompt submission or session end; the Stop hook reports the missing snapshot.
            print(json.dumps({"systemMessage": f"Verification hook {hook_action} skipped: {error}"}))
            sys.exit(0)
        print(f"Claude verification hook failed: {error}", file=sys.stderr)
        sys.exit(2)
