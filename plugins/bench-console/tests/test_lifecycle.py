import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import time
import unittest

PLUGIN = Path(__file__).resolve().parents[1]


class LifecycleTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        (self.root / "hmi").mkdir()
        self.tmp = self.root / "tmp"
        self.tmp.mkdir()
        self.environment = dict(os.environ, PLUGIN_DIR=str(self.root), PLUGIN_TMP_DIR=str(self.tmp))
        for name in ("run.sh", "cleanup.sh"):
            shutil.copyfile(PLUGIN / name, self.root / name)
        self.load = self.root / "hmi/load.sh"
        self.load.write_text('''#!/bin/sh
case "$1" in
    install) echo 'MENU_REGISTERED id=1' ;;
    status) echo 'STATUS owned=true grid=true page=false' ;;
    cleanup) echo 'CLEAN menu=absent page=closed' ;;
esac
''')

    def test_startup_reports_ready_and_cleanup_removes_it(self):
        process = subprocess.Popen(["sh", str(self.root / "run.sh")], env=self.environment,
                                   start_new_session=True)
        def stop():
            if process.poll() is None:
                import signal
                os.killpg(process.pid, signal.SIGTERM)
                process.wait(timeout=5)
        self.addCleanup(stop)
        ready = self.tmp / "ready"
        deadline = time.monotonic() + 5
        while not ready.exists() and time.monotonic() < deadline:
            time.sleep(0.05)
        self.assertIsNone(process.poll())
        self.assertIn("MENU_REGISTERED", ready.read_text())
        stop()
        subprocess.run(["sh", str(self.root / "cleanup.sh")], env=self.environment, check=True)
        self.assertFalse(ready.exists())
        self.assertEqual((self.tmp / "cleanup.status").read_text(), "CLEAN\n")

    def test_cleanup_failure_is_reported(self):
        self.load.write_text("#!/bin/sh\necho NO_HMI_PID\nexit 1\n")
        (self.tmp / "ready").write_text("MENU_REGISTERED\n")
        result = subprocess.run(["sh", str(self.root / "cleanup.sh")], env=self.environment)
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual((self.tmp / "cleanup.status").read_text(), "FAILED: NO_HMI_PID\n")


if __name__ == "__main__":
    unittest.main()
