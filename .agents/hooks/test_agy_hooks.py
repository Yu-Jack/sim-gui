#!/usr/bin/env python3
"""Unit tests for Antigravity hook adapters."""
import json
from pathlib import Path
import subprocess
import sys
import unittest

HOOKS_DIR = Path(__file__).resolve().parent
REPO_ROOT = HOOKS_DIR.parents[1]
GUARD_SCRIPT = HOOKS_DIR / "agy_guard.py"
VERIFY_SCRIPT = HOOKS_DIR / "agy_verify.py"


def run_hook(script, payload, *args):
    proc = subprocess.run(
        [sys.executable, str(script), *args],
        input=payload if isinstance(payload, str) else json.dumps(payload),
        text=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        cwd=HOOKS_DIR.parent,
        check=False,
    )
    return proc.returncode, json.loads(proc.stdout), proc.stderr


class AgyGuardTests(unittest.TestCase):
    def test_blocks_force_push(self):
        code, out, _ = run_hook(
            GUARD_SCRIPT,
            {
                "toolCall": {
                    "name": "run_command",
                    "args": {"CommandLine": "git push --force origin main"},
                },
                "cwd": str(REPO_ROOT),
            },
        )
        self.assertEqual(code, 0)
        self.assertEqual(out.get("decision"), "deny")
        self.assertIn("force push", out.get("reason", ""))

    def test_allows_safe_command(self):
        code, out, _ = run_hook(
            GUARD_SCRIPT,
            {
                "toolCall": {
                    "name": "run_command",
                    "args": {"CommandLine": "git status"},
                },
                "cwd": str(REPO_ROOT),
            },
        )
        self.assertEqual(code, 0)
        self.assertEqual(out, {"decision": "allow"})

    def test_asks_on_bypass_sandbox_command(self):
        code, out, _ = run_hook(
            GUARD_SCRIPT,
            {
                "toolCall": {
                    "name": "run_command",
                    "args": {"CommandLine": "git status", "BypassSandbox": True},
                },
                "cwd": str(REPO_ROOT),
            },
        )
        self.assertEqual(code, 0)
        self.assertEqual(out, {"decision": "ask"})

    def test_blocks_sensitive_write(self):
        code, out, _ = run_hook(
            GUARD_SCRIPT,
            {
                "toolCall": {
                    "name": "write_file",
                    "args": {"Path": str(REPO_ROOT / ".env.local")},
                },
                "cwd": str(REPO_ROOT),
            },
        )
        self.assertEqual(code, 0)
        self.assertEqual(out.get("decision"), "deny")
        self.assertIn("environment secret file", out.get("reason", ""))

    def test_allows_testdata_key(self):
        code, out, _ = run_hook(
            GUARD_SCRIPT,
            {
                "toolCall": {
                    "name": "edit_file",
                    "args": {"Path": str(REPO_ROOT / "pkg/foo/testdata/fake.pem")},
                },
                "cwd": str(REPO_ROOT),
            },
        )
        self.assertEqual(code, 0)
        self.assertEqual(out, {"decision": "allow"})

    def test_fails_closed_on_malformed_json(self):
        code, out, _ = run_hook(GUARD_SCRIPT, "{not valid json")
        self.assertEqual(code, 0)
        self.assertEqual(out.get("decision"), "deny")
        self.assertIn("Safety guard error", out.get("reason", ""))


class AgyVerifyTests(unittest.TestCase):
    def test_snapshot_and_no_change_verify(self):
        conv_id = "test-conv-no-change"
        base_event = {"conversationId": conv_id, "cwd": str(REPO_ROOT)}

        code, out, _ = run_hook(VERIFY_SCRIPT, base_event, "snapshot")
        self.assertEqual(code, 0)
        self.assertEqual(out, {})

        # Second snapshot in the same turn is a no-op.
        code, out, _ = run_hook(VERIFY_SCRIPT, base_event, "snapshot")
        self.assertEqual(code, 0)
        self.assertEqual(out, {})

        # Verify with no changes allows stop and cleans up snapshot.
        code, out, _ = run_hook(
            VERIFY_SCRIPT,
            {**base_event, "terminationReason": "NO_TOOL_CALL", "continuationActive": False},
            "verify",
        )
        self.assertEqual(code, 0)
        self.assertEqual(out, {})

    def test_non_normal_termination_skips_verify(self):
        conv_id = "test-conv-canceled"
        base_event = {"conversationId": conv_id, "cwd": str(REPO_ROOT)}

        run_hook(VERIFY_SCRIPT, base_event, "snapshot")
        code, out, _ = run_hook(
            VERIFY_SCRIPT,
            {**base_event, "terminationReason": "USER_CANCELED", "continuationActive": False},
            "verify",
        )
        self.assertEqual(code, 0)
        self.assertEqual(out, {})


if __name__ == "__main__":
    unittest.main()
