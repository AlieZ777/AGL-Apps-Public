import io
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tarfile
import tempfile
import unittest

PLUGIN = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(PLUGIN))
import build
import verify_package


class FirmwareInputTest(unittest.TestCase):
    def test_lfs_pointer_and_altered_firmware_are_rejected(self):
        with tempfile.TemporaryDirectory() as temporary:
            inputs = Path(temporary)
            version = inputs / "3001"
            version.mkdir()
            profiles = json.loads((PLUGIN / "firmware.json").read_text())
            path = version / next(iter(profiles["3001"]["files"].values()))["path"]
            path.write_bytes(b"version https://git-lfs.github.com/spec/v1\n")
            with self.assertRaisesRegex(ValueError, "LFS pointer"):
                build.firmware_inputs(inputs)
            path.write_bytes(b"altered jar")
            with self.assertRaisesRegex(ValueError, "SHA-256 mismatch"):
                build.firmware_inputs(inputs)


class SourceBuildTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        if not os.environ.get("AGL_FIRMWARE_ROOT"):
            raise unittest.SkipTest("Set AGL_FIRMWARE_ROOT to run the source build tests")
        cls.temporary = tempfile.TemporaryDirectory()
        cls.addClassCleanup(cls.temporary.cleanup)
        cls.root = Path(cls.temporary.name)
        cls.inputs = Path(os.environ["AGL_FIRMWARE_ROOT"])
        cls.jdk = Path(os.environ["JAVA_HOME"]) if os.environ.get("JAVA_HOME") else None
        cls.archive = build.build(cls.inputs, cls.jdk, cls.root / "first")

    def test_complete_package_is_reproducible_and_launcher_is_loadable(self):
        verify_package.verify(self.archive)
        second = build.build(self.inputs, self.jdk, self.root / "second")
        self.assertEqual(self.archive.read_bytes(), second.read_bytes())
        with tarfile.open(self.archive) as archive:
            launcher = self.root / "launcher.jar"
            launcher.write_bytes(archive.extractfile("hmi/launcher.jar").read())
        java = str(self.jdk / "bin/java") if self.jdk else shutil.which("java")
        result = subprocess.run([java, "-cp", str(launcher), "bench.console.Launcher"],
                                capture_output=True, text=True)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("Usage: Launcher PID OP AGENT_JAR REPLY_FILE", result.stderr)
        self.assertNotIn("ClassNotFoundException", result.stderr)

    def test_packaged_payload_tampering_is_rejected(self):
        with tarfile.open(self.archive) as archive:
            members = [(m, archive.extractfile(m).read()) for m in archive.getmembers()]
        changed = self.root / "tampered.tar.gz"
        with tarfile.open(changed, "w:gz") as archive:
            for member, data in members:
                if member.name == "hmi/launcher.jar":
                    data = b"invalid jar"
                member.size = len(data)
                archive.addfile(member, io.BytesIO(data))
        changed.with_name(changed.name + ".sha256").write_text(
            f"{build.digest(changed.read_bytes())}  {changed.name}\n")
        with self.assertRaisesRegex(ValueError, "Payload digest mismatch"):
            verify_package.verify(changed)


if __name__ == "__main__":
    unittest.main()
