import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


HOOK = Path(__file__).with_name("guard.py")


class GuardHookTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name) / "repo"
        self.root.mkdir()
        self.git("init", "-q")
        self.write("README.md", "hello\n")
        self.git("add", "README.md")
        self.git("-c", "user.name=Test", "-c", "user.email=test@example.com",
                 "commit", "-qm", "initial")

    def git(self, *args):
        subprocess.run(["git", "-C", str(self.root), *args], check=True,
                       stdout=subprocess.PIPE, stderr=subprocess.PIPE)

    def write(self, name, content):
        path = self.root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content)

    def run_guard(self, tool_name, tool_input):
        event = {
            "tool_name": tool_name,
            "tool_input": tool_input,
            "cwd": str(self.root),
        }
        return subprocess.run(
            [sys.executable, str(HOOK)],
            input=json.dumps(event),
            text=True,
            capture_output=True,
        )

    def test_blocks_force_push_variants(self):
        for cmd in (
            "git push --force origin main",
            "git push -f origin main",
            "git push --force-with-lease origin feat",
            "git push -uf origin feat",
            "git push origin +HEAD:main",
            "echo ok && git -C . push --force",
        ):
            res = self.run_guard("Bash", {"command": cmd})
            self.assertEqual(res.returncode, 2, f"expected block for: {cmd}")
            self.assertIn("force push", res.stderr.lower())

    def test_allows_normal_push(self):
        res = self.run_guard("Bash", {"command": "git push -u origin feat/my-branch"})
        self.assertEqual(res.returncode, 0)

    def test_blocks_staging_sensitive_files(self):
        for path in (
            ".env",
            ".env.local",
            "cluster.kubeconfig",
            "supportbundle_1234.zip",
            "server.key",
            "~/.kube/config",
        ):
            res = self.run_guard("Bash", {"command": f"git add {path}"})
            self.assertEqual(res.returncode, 2, f"expected block for git add {path}")

    def test_allows_testdata_fixtures_and_env_example(self):
        for path in (
            ".env.example",
            "pkg/kubeconfig/testdata/admin.kubeconfig",
            "pkg/docker/testdata/supportbundle_sample.zip",
        ):
            res = self.run_guard("Bash", {"command": f"git add {path}"})
            self.assertEqual(res.returncode, 0, f"expected allow for git add {path}: {res.stderr}")

    def test_blocks_commit_when_sensitive_file_is_staged(self):
        self.write("prod.kubeconfig", "apiVersion: v1\n")
        self.git("add", "prod.kubeconfig")
        res = self.run_guard("Bash", {"command": 'git commit -m "chore: update"'})
        self.assertEqual(res.returncode, 2)
        self.assertIn("prod.kubeconfig", res.stderr)

    def test_allows_commit_with_normal_and_testdata_files(self):
        self.write("pkg/kubeconfig/testdata/admin.kubeconfig", "apiVersion: v1\n")
        self.git("add", "pkg/kubeconfig/testdata/admin.kubeconfig")
        res = self.run_guard("Bash", {"command": 'git commit -m "test: add fixture"'})
        self.assertEqual(res.returncode, 0, res.stderr)

    def test_blocks_write_and_edit_on_sensitive_files(self):
        res = self.run_guard("Write", {"file_path": str(self.root / ".env")})
        self.assertEqual(res.returncode, 2)
        res2 = self.run_guard("Edit", {"file_path": str(self.root / "my.kubeconfig")})
        self.assertEqual(res2.returncode, 2)

    def test_malformed_input_fails_closed(self):
        for payload in (
            {"tool_name": "Bash", "tool_input": "git push --force", "cwd": str(self.root)},
            {"tool_name": "Bash", "tool_input": {"command": "ls"}, "cwd": 123},
            [],
            "not json",
        ):
            data = payload if isinstance(payload, str) else json.dumps(payload)
            res = subprocess.run([sys.executable, str(HOOK)], input=data,
                                 text=True, capture_output=True)
            self.assertEqual(res.returncode, 2, f"expected block for: {payload!r}")

    def test_allows_write_on_safe_files(self):
        res = self.run_guard("Write", {"file_path": str(self.root / ".env.example")})
        self.assertEqual(res.returncode, 0)
        res2 = self.run_guard(
            "Write", {"file_path": str(self.root / "pkg/kubeconfig/testdata/test.kubeconfig")}
        )
        self.assertEqual(res2.returncode, 0)


if __name__ == "__main__":
    unittest.main()
