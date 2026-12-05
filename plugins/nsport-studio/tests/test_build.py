"""Exercise source-package boundaries without replacing the real H48 input check."""
import contextlib
import hashlib
import io
import json
from pathlib import Path
import runpy
import tarfile
import tempfile
import unittest
from unittest.mock import patch

BUILD = runpy.run_path(str(Path(__file__).resolve().parents[1] / "build.py"))
build = BUILD["build"]


class SourceBuildTest(unittest.TestCase):
    def test_manifest_must_cover_exact_compiled_profiles(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            manifest = json.loads((BUILD["ROOT"] / "manifest.json").read_text())
            manifest["supported_system_versions"] = ["2961", "2995", "9999"]
            (root / "manifest.json").write_text(json.dumps(manifest))
            (root / "UPSTREAM.json").write_text("{}")
            with patch.dict(build.__globals__, ROOT=root):
                with self.assertRaisesRegex(ValueError, "must match all exact native profiles"):
                    build(root / "output", go_only=True)
            self.assertFalse((root / "output").exists())

    def test_full_build_without_oem_inputs_fails_before_creating_output(self):
        with tempfile.TemporaryDirectory() as temporary:
            output = Path(temporary) / "build"
            with self.assertRaisesRegex(ValueError, "requires --inputs"):
                build(output)
            self.assertFalse(output.exists())

    def test_wrong_oem_input_is_rejected_before_go_or_java_compilation(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            folder = root / "2961"
            folder.mkdir()
            hmi, osgi = folder / "MIBHMI-STD-H48.6223.14-bin.jar", folder / "osgi.jar"
            hmi.write_bytes(b"HCN is not H48")
            osgi.write_bytes(b"OSGi")
            with patch.dict(build.__globals__, build_go=lambda _: self.fail("Compiled before OEM input verification")):
                with self.assertRaisesRegex(ValueError, "Unsupported OEM input"):
                    build(root / "output", root)
            self.assertFalse((root / "output").exists())

    def test_archive_is_reproducible_and_checksum_lists_cover_runtime_files(self):
        with tempfile.TemporaryDirectory() as temporary:
            runtime = Path(temporary)
            (runtime / "native").mkdir()
            (runtime / "manager").write_bytes(b"test executable fixture")
            (runtime / "manager").chmod(0o755)
            (runtime / "manifest.json").write_text('{"id":"fixture"}\n')
            (runtime / "native/agent.jar").write_bytes(b"test jar fixture")
            BUILD["checksums"](runtime / "native")
            BUILD["checksums"](runtime)
            first = BUILD["archive_runtime"](runtime)
            for path in runtime.rglob("*"):
                if path.is_file():
                    import os
                    os.utime(path, (123456789, 123456789))
            self.assertEqual(first, BUILD["archive_runtime"](runtime))
            with tarfile.open(fileobj=io.BytesIO(first), mode="r:gz") as archive:
                self.assertEqual(archive.getmember("manager").mode, 0o755)
                self.assertEqual(archive.getmember("manifest.json").mode, 0o644)
                for checksum, prefix in (("SHA256SUMS", ""), ("native/SHA256SUMS", "native/")):
                    for row in archive.extractfile(checksum).read().decode().splitlines():
                        digest, name = row.split(None, 1)
                        raw = archive.extractfile(prefix + name).read()
                        self.assertEqual(hashlib.sha256(raw).hexdigest(), digest)
                self.assertEqual(set(archive.getnames()), {
                    "manager", "manifest.json", "native/agent.jar", "native/SHA256SUMS", "SHA256SUMS"})

    def test_go_only_never_emits_an_installable_package(self):
        with tempfile.TemporaryDirectory() as temporary:
            output = Path(temporary) / "build"
            def components(path):
                path.mkdir()
                for name in ("manager", "nsport-studio", "timeout"):
                    (path / name).write_bytes(b"component test fixture")
            with patch.dict(build.__globals__, build_go=components), \
                    patch("subprocess.check_output", return_value="go test-version\n"), \
                    contextlib.redirect_stdout(io.StringIO()):
                self.assertIsNone(build(output, go_only=True))
            self.assertFalse(list(output.glob("*.tar.gz")))
            self.assertFalse((output / "manifest.json").exists())
            self.assertEqual(json.loads((output / "local-build.json").read_text())["build_type"], "go-components")

    def test_profiles_have_unique_jar_identity_and_guarded_input_hashes(self):
        profiles = BUILD["PROFILES"]
        self.assertEqual(list(profiles), ["2961", "2995", "3001"])
        self.assertEqual(len({p["hmi_filename"] for p in profiles.values()}), 3)
        self.assertEqual(len({p["hmi_sha256"] for p in profiles.values()}), 3)
        for profile in profiles.values():
            self.assertRegex(profile["hmi_sha256"], r"^[a-f0-9]{64}$")
            self.assertRegex(profile["osgi_sha256"], r"^[a-f0-9]{64}$")


if __name__ == "__main__":
    unittest.main()
