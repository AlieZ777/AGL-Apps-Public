import importlib.util
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location("carlife_build", ROOT / "build.py")
build = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(build)


class FirmwareInputsTest(unittest.TestCase):
    def test_every_declared_firmware_has_pinned_jars(self):
        jars, profiles = build.firmware_inputs(ROOT.parents[1] / "source")
        manifest = json.loads((ROOT / "manifest.json").read_text())
        self.assertEqual(set(jars), set(manifest["supported_system_versions"]))
        self.assertNotIn("*", profiles)
        self.assertEqual(set(jars), {"2961", "2978", "2995", "3001"})

    def test_missing_pointer_and_modified_inputs_fail_before_compilation(self):
        with tempfile.TemporaryDirectory() as temporary:
            directory = Path(temporary)
            with self.assertRaisesRegex(ValueError, "Missing firmware input"):
                build.firmware_inputs(directory)
            jar = directory / "2961/MIBHMI-STD-H48.6223.14-bin.jar"
            jar.parent.mkdir()
            jar.write_text("version https://git-lfs.github.com/spec/v1\n")
            with self.assertRaisesRegex(ValueError, "LFS pointer"):
                build.firmware_inputs(directory)
            jar.write_bytes(b"untrusted firmware")
            with self.assertRaisesRegex(ValueError, "SHA-256 mismatch"):
                build.firmware_inputs(directory)

    def test_agent_geometry_lifecycle_and_real_firmware_identity(self):
        jdk = Path(os.environ["JAVA_HOME"]) if os.environ.get("JAVA_HOME") else Path(shutil.which("javac")).resolve().parents[1]
        jars, profiles = build.firmware_inputs(ROOT.parents[1] / "source")
        with tempfile.TemporaryDirectory() as temporary:
            classes = Path(temporary)
            subprocess.run([str(jdk / "bin/javac"), "--release", "8", "-Xlint:-options", "-encoding", "UTF-8",
                            "-d", str(classes), str(ROOT / "source/agent/carlife/plugin/fullscreen/CarLifeAgent12.java"),
                            str(ROOT / "tests/java/AgentHarness.java")], check=True)
            resources = classes / "META-INF"
            resources.mkdir()
            (resources / "carlife-firmware.properties").write_text("".join(
                version + "=" + profile["files"]["hmi_jar"]["sha256"] + "\n" for version, profile in profiles.items()))
            arguments = [str(ROOT.parents[1] / "source" / version / profile["files"][key]["path"])
                         for version, profile in profiles.items() for key in ("hmi_jar", "osgi_jar")]
            subprocess.run([str(jdk / "bin/java"), "-cp", str(classes), "AgentHarness", *arguments], check=True, timeout=30)
            for hmi, osgi in zip(arguments[::2], arguments[1::2]):
                subprocess.run([str(jdk / "bin/java"), "-Xbootclasspath/a:" + os.pathsep.join((hmi, osgi)),
                                "-cp", str(classes), "AgentHarness", "--bootstrap"], check=True, timeout=30)


if __name__ == "__main__":
    unittest.main()
