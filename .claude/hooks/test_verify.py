import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


HOOK = Path(__file__).with_name("verify.py")


class VerifyHookTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name) / "repo"
        self.root.mkdir()
        self.env = os.environ | {
            "TMPDIR": self.tmp.name,
            "VERIFY_LOG": str(Path(self.tmp.name) / "calls"),
            "CLAUDE_PROJECT_DIR": str(self.root),
        }
        self.git("init", "-q")
        self.write(".gitignore", "ui/node_modules/\n")
        self.write("main.go", "original\n")
        self.write("ui/src/app.tsx", "original\n")
        self.write("ui/README.md", "docs\n")
        self.write("scripts/verify.sh", """#!/bin/sh
echo "$*" >> "$VERIFY_LOG"
if [ "${VERIFY_FAIL:-}" = "$1" ] || [ "${VERIFY_FAIL:-}" = "all" ]; then
  for i in $(seq 1 100); do echo "error $i"; done
  exit 1
fi
""")
        (self.root / "scripts/verify.sh").chmod(0o755)
        self.git("add", ".")
        self.git("-c", "user.name=Test", "-c", "user.email=test@example.com",
                 "commit", "-qm", "initial")

    def git(self, *args):
        subprocess.run(["git", "-C", str(self.root), *args], check=True,
                       stdout=subprocess.PIPE, stderr=subprocess.PIPE)

    def write(self, name, content):
        path = self.root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content)

    def hook(self, action, retry=False):
        event = {"session_id": "test", "cwd": str(self.root), "stop_hook_active": retry}
        return subprocess.run([sys.executable, str(HOOK), action], input=json.dumps(event),
                              text=True, capture_output=True, env=self.env)

    def calls(self):
        path = Path(self.env["VERIFY_LOG"])
        return path.read_text().splitlines() if path.exists() else []

    def test_existing_changes_docs_and_ignored_files_do_not_trigger(self):
        self.write("main.go", "already modified\n")
        self.assertEqual(self.hook("snapshot").returncode, 0)
        self.write("ui/README.md", "new docs\n")
        self.write("ui/node_modules/package/file.js", "ignored\n")
        result = self.hook("verify")
        self.assertEqual((result.returncode, result.stdout, result.stderr), (0, "", ""))
        self.assertEqual(self.calls(), [])

    def test_existing_dirty_file_modified_again_and_frontend_are_checked(self):
        self.write("main.go", "already modified\n")
        self.assertEqual(self.hook("snapshot").returncode, 0)
        self.write("main.go", "modified again\n")
        self.write("ui/src/new.tsx", "new\n")
        result = self.hook("verify")
        self.assertEqual((result.returncode, result.stdout, result.stderr), (0, "", ""))
        self.assertEqual(self.calls(), ["--backend-only --skip-deadcode", "--ui-only"])

    def test_staging_and_committing_unchanged_files_does_not_change_fingerprint(self):
        self.write("main.go", "before prompt\n")
        self.write("ui/src/untracked.tsx", "before prompt\n")
        self.assertEqual(self.hook("snapshot").returncode, 0)
        self.git("add", "main.go", "ui/src/untracked.tsx")
        self.git("-c", "user.name=Test", "-c", "user.email=test@example.com",
                 "commit", "-qm", "existing changes")
        self.assertEqual(self.hook("verify").returncode, 0)
        self.assertEqual(self.calls(), [])
        self.write("main.go", "changed after commit\n")
        self.assertEqual(self.hook("verify").returncode, 0)
        self.assertEqual(self.calls(), ["--backend-only --skip-deadcode"])

    def test_deletion_and_failure_retry_are_bounded(self):
        self.assertEqual(self.hook("snapshot").returncode, 0)
        (self.root / "ui/src/app.tsx").unlink()
        self.env["VERIFY_FAIL"] = "--ui-only"
        failure = self.hook("verify")
        self.assertEqual(failure.returncode, 2)
        self.assertEqual(failure.stdout, "")
        self.assertLessEqual(len(failure.stderr.splitlines()), 80)
        self.assertLessEqual(len(failure.stderr), 8192)
        self.assertIn("error 100", failure.stderr)
        retry = self.hook("verify", retry=True)
        self.assertEqual(retry.returncode, 0)
        self.assertIn("still failed", json.loads(retry.stdout)["systemMessage"])
        self.assertEqual(self.calls(), ["--ui-only", "--ui-only"])

    def test_backend_testdata_change_runs_backend_only(self):
        self.assertEqual(self.hook("snapshot").returncode, 0)
        self.write("pkg/server/testdata/fixture.json", "{}\n")
        self.assertEqual(self.hook("verify").returncode, 0)
        self.assertEqual(self.calls(), ["--backend-only --skip-deadcode"])

    def test_both_failures_are_reported_within_limit(self):
        self.assertEqual(self.hook("snapshot").returncode, 0)
        self.write("main.go", "changed\n")
        self.write("ui/src/app.tsx", "changed\n")
        self.env["VERIFY_FAIL"] = "all"
        failure = self.hook("verify")
        self.assertEqual(failure.returncode, 2)
        self.assertIn("backend verification failed", failure.stderr)
        self.assertIn("ui verification failed", failure.stderr)
        self.assertLessEqual(len(failure.stderr.splitlines()), 80)
        self.assertLessEqual(len(failure.stderr), 8192)

    def test_fixed_retry_runs_checks_again(self):
        self.assertEqual(self.hook("snapshot").returncode, 0)
        self.write("main.go", "changed\n")
        self.env["VERIFY_FAIL"] = "--backend-only"
        self.assertEqual(self.hook("verify").returncode, 2)
        self.env.pop("VERIFY_FAIL")
        retry = self.hook("verify", retry=True)
        self.assertEqual((retry.returncode, retry.stdout, retry.stderr), (0, "", ""))
        self.assertEqual(self.calls(), [
            "--backend-only --skip-deadcode",
            "--backend-only --skip-deadcode",
        ])

    def test_snapshot_failure_does_not_block_prompt(self):
        outside = Path(self.tmp.name) / "not-a-repo"
        outside.mkdir()
        event = {"session_id": "test", "cwd": str(outside)}
        result = subprocess.run([sys.executable, str(HOOK), "snapshot"],
                                input=json.dumps(event), text=True,
                                capture_output=True, env=self.env)
        self.assertEqual(result.returncode, 0)
        self.assertIn("snapshot skipped", json.loads(result.stdout)["systemMessage"])

    def test_missing_snapshot_warns_after_retry(self):
        self.assertEqual(self.hook("verify").returncode, 2)
        retry = self.hook("verify", retry=True)
        self.assertEqual(retry.returncode, 0)
        self.assertIn("Unable to verify", json.loads(retry.stdout)["systemMessage"])


if __name__ == "__main__":
    unittest.main()
