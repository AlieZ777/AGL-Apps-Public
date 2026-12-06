import importlib.util
from pathlib import Path
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location("carlife_build", ROOT / "build.py")
build = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(build)


class FirmwareInputsTest(unittest.TestCase):
    def test_repository_inputs_and_legacy_directory_have_identical_pinned_bytes(self):
        jars, provenance = build.firmware_inputs(ROOT.parents[1] / "source")
        self.assertEqual([p.name for p in jars], ["viewhandler.jar", "MIBHMI-STD-HCN1.1.134-bin.jar"])
        with tempfile.TemporaryDirectory() as temporary:
            directory = Path(temporary)
            for jar, name in zip(jars, ("viewhandler.jar", "MIBHMI.jar")):
                (directory / name).symlink_to(jar)
            legacy, metadata = build.firmware_inputs(directory)
            self.assertEqual(metadata, provenance)
            self.assertEqual([p.read_bytes() for p in legacy], [p.read_bytes() for p in jars])

    def test_missing_pointer_and_modified_inputs_fail_before_compilation(self):
        with tempfile.TemporaryDirectory() as temporary:
            directory = Path(temporary)
            with self.assertRaisesRegex(ValueError, "Missing firmware input"):
                build.firmware_inputs(directory)
            jar = directory / "viewhandler.jar"
            jar.write_text("version https://git-lfs.github.com/spec/v1\n")
            with self.assertRaisesRegex(ValueError, "LFS pointer"):
                build.firmware_inputs(directory)
            jar.write_bytes(b"untrusted firmware")
            with self.assertRaisesRegex(ValueError, "SHA-256 mismatch"):
                build.firmware_inputs(directory)


if __name__ == "__main__":
    unittest.main()
