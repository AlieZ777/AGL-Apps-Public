#!/usr/bin/env python3
"""Package and rule checks for steering-key-enhance."""

import importlib.util
import json
from pathlib import Path
import shutil
import subprocess
import sys
import tarfile
import tempfile
import unittest

HERE = Path(__file__).resolve().parent
PLUGIN = HERE.parent
ROOT = PLUGIN.parents[1]
SCRIPTS = ("run.sh", "cleanup.sh", "manager/manager.sh",
           "daemon/ptt-phone-daemon.sh", "daemon/ok-media-daemon.sh")
FILES = ("manifest.json", "run.sh", "cleanup.sh", "manager/manager.sh",
         "daemon/ptt-phone-daemon.sh", "daemon/ok-media-daemon.sh", "README.md")


def load(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


class SteeringKeyPackageTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.build = load("ske_build", PLUGIN / "build.py")
        cls.temp = tempfile.TemporaryDirectory()
        cls.output = Path(cls.temp.name) / "out"
        cls.archive = cls.build.build(cls.output)
        cls.data = cls.archive.read_bytes()
        with tarfile.open(cls.archive, mode="r:gz") as tar:
            cls.members = {member.name: member for member in tar}

    @classmethod
    def tearDownClass(cls):
        cls.temp.cleanup()

    def row(self):
        catalog = ROOT / "catalog.tsv"
        if not catalog.is_file():
            self.skipTest("run inside the AGL-Apps-Public checkout")
        for line in catalog.read_text(encoding="utf-8").splitlines()[1:]:
            fields = line.split("\t")
            if fields[0] == "steering-key-enhance":
                return fields
        self.fail("steering-key-enhance is missing from catalog.tsv")

    def test_build_is_deterministic(self):
        again = Path(self.temp.name) / "again"
        self.assertEqual(self.data, self.build.build(again).read_bytes())
        sidecar = self.archive.with_name(self.archive.name + ".sha256").read_text(encoding="ascii")
        self.assertEqual(sidecar.split(), ["%s" % __import__("hashlib").sha256(self.data).hexdigest(), self.archive.name])

    def test_archive_layout_and_modes(self):
        self.assertEqual(set(self.members), set(FILES))
        for name, member in self.members.items():
            self.assertTrue(member.isfile(), name)
            self.assertFalse(Path(name).is_absolute() and name.startswith("/"))
            self.assertNotIn("..", Path(name).parts)
            self.assertEqual(member.mode, 0o755 if name.endswith(".sh") else 0o644, name)
        self.assertLessEqual(len(self.data), 32 << 20)

    def test_sources_use_lf_and_posix_shell_headers(self):
        for name in FILES:
            self.assertNotIn(b"\r", (PLUGIN / name).read_bytes(), name)
        for name in SCRIPTS:
            self.assertTrue((PLUGIN / name).read_bytes().startswith(b"#!/bin/sh\n"), name)

    def test_manifest_matches_descriptor_and_catalog(self):
        manifest = json.loads((PLUGIN / "manifest.json").read_text(encoding="utf-8"))
        descriptor = json.loads((PLUGIN / "plugin.json").read_text(encoding="utf-8"))
        row = self.row()
        self.assertEqual(len(row), 7)
        self.assertEqual(manifest["id"], descriptor["id"])
        self.assertEqual(manifest["version"], descriptor["version"])
        self.assertEqual(manifest["version"], row[3])
        self.assertEqual(set(manifest["supported_system_versions"]), set(descriptor["supportedSystemVersions"]))
        self.assertFalse(manifest["autostart"])
        self.assertEqual(manifest["entrypoint"], "run.sh")
        self.assertEqual(manifest["cleanup_entrypoint"], "cleanup.sh")
        packaged = json.loads(tarfile.open(self.archive, mode="r:gz").extractfile("manifest.json").read().decode("utf-8"))
        self.assertEqual(packaged, manifest)

    def test_repository_rules_accept_the_package(self):
        tools = ROOT / "tools" / "plugin-release.py"
        if not tools.is_file():
            self.skipTest("run inside the AGL-Apps-Public checkout")
        release = load("plugin_release", tools)
        row = self.row()
        # The release workflow pins the digest of the built package before it
        # publishes; validate the archive the same way once the digest is pinned.
        descriptor = json.loads((PLUGIN / "plugin.json").read_text(encoding="utf-8"))
        descriptor["sha256"] = __import__("hashlib").sha256(self.data).hexdigest()
        package = release.Package(row, PLUGIN / "plugin.json", descriptor,
                                  json.loads((PLUGIN / "manifest.json").read_text(encoding="utf-8")))
        release.Package.validate_archive(package, self.data)

    def test_switches_and_shell_syntax(self):
        if not shutil.which("sh"):
            self.skipTest("sh is not available")
        for name in SCRIPTS:
            subprocess.run(["sh", "-n", str(PLUGIN / name)], check=True)
        config = Path(self.temp.name) / "config.json"
        manager = PLUGIN / "manager" / "manager.sh"

        def switches(text):
            config.write_text(text, encoding="utf-8")
            return subprocess.check_output(["sh", str(manager), "config-test", str(config)], text=True).strip()

        self.assertEqual(switches('{"pttCall": true, "pttVoice": true, "okMedia": true}'),
                         "pttCall=true pttVoice=true okMedia=true")
        self.assertEqual(switches('{"pttCall": false, "pttVoice": false, "okMedia": false}'),
                         "pttCall=false pttVoice=false okMedia=false")
        self.assertEqual(switches('{"okMedia" : false }'), "pttCall=true pttVoice=true okMedia=false")
        self.assertEqual(switches(""), "pttCall=true pttVoice=true okMedia=true")


if __name__ == "__main__":
    unittest.main(verbosity=2)
