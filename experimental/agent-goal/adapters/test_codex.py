import importlib.util
import io
import json
from pathlib import Path
import subprocess
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("codex_adapter", Path(__file__).with_name("codex.py"))
adapter = importlib.util.module_from_spec(spec)
spec.loader.exec_module(adapter)


class AdapterTests(unittest.TestCase):
    def test_sandbox_and_result(self):
        for role in ("planner", "worker", "guard"):
            with self.subTest(role=role):
                request = {"role": role, "workspace": "/workspace", "goal": "test"}
                result = subprocess.CompletedProcess([], 0, '{"outcome":"test"}')
                with patch("sys.argv", ["codex.py", "--model", "gpt-6-luna", role]), \
                     patch("sys.stdin", io.StringIO(json.dumps(request))), \
                     patch("sys.stdout", new_callable=io.StringIO) as stdout, \
                     patch.object(adapter.subprocess, "run", return_value=result) as run:
                    self.assertEqual(adapter.main(), 0)
                    self.assertEqual(json.loads(stdout.getvalue()), {"outcome": "test"})
                    command = run.call_args.args[0]
                    self.assertEqual(command[command.index("--sandbox") + 1],
                                     "workspace-write" if role == "worker" else "read-only")
                    self.assertEqual(command[command.index("--model") + 1], "gpt-6-luna")
                    self.assertIn(json.dumps(request), run.call_args.kwargs["input"])

    def test_invalid_result_fails(self):
        result = subprocess.CompletedProcess([], 0, 'not json')
        with patch("sys.argv", ["codex.py", "--model", "gpt-6-luna", "guard"]), \
             patch("sys.stdin", io.StringIO('{"workspace":"/workspace"}')), \
             patch("sys.stderr", new_callable=io.StringIO), \
             patch.object(adapter.subprocess, "run", return_value=result):
            self.assertEqual(adapter.main(), 1)


if __name__ == "__main__":
    unittest.main()
