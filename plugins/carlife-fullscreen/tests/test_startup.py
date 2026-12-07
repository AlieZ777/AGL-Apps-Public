import os
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]


class StartupErrorsTest(unittest.TestCase):
    def test_agent_error_is_logged_without_waiting_for_start_timeout(self):
        with tempfile.TemporaryDirectory() as folder:
            plugin = Path(folder) / "plugin"
            runtime = Path(folder) / "runtime"
            plugin.mkdir()
            (plugin / "lifecycle.sh").write_text('''hmi_pid() { printf '123\\n'; }
hmi_identity() { printf '456\\n'; }
attach_to() { printf 'error=fixture unsupported HMI\\n' > "$4"; return 1; }
''')
            env = dict(os.environ, PLUGIN_DIR=str(plugin), PLUGIN_TMP_DIR=str(runtime))
            result = subprocess.run(["/bin/sh", str(ROOT / "run.sh")], env=env,
                                    capture_output=True, text=True, timeout=3)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn("error=fixture unsupported HMI", result.stderr)
            self.assertFalse((runtime / "ready").exists())


if __name__ == "__main__":
    unittest.main()
