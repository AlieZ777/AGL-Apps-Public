"""Exercise runtime profile selection against isolated process/JAR fixtures."""
import hashlib
import os
from pathlib import Path
import shlex
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = (ROOT / "scripts/native-control.sh").read_text()
SELECT = SCRIPT[SCRIPT.index("select_profile(){"):SCRIPT.index('\ncase "${1:-}" in')]


class ProfileSelectionTest(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)
        self.proc = self.root / "proc"
        self.base = self.root / "plugin"
        (self.base / "native").mkdir(parents=True)
        self.jar = self.proc / "123/root/vw/hmi/jar"
        self.jar.mkdir(parents=True)
        osgi = self.proc / "123/root/vw/hmi/lib/osgi.jar"
        osgi.parent.mkdir()
        osgi.write_bytes(b"fixture-osgi")
        self.names = {"2961": "MIBHMI-STD-H48.6223.14-bin.jar",
                      "2995": "MIBHMI-STD-HCN1.1.134-bin.jar",
                      "3001": "MIBHMI-STD-HCN1.1.153-bin.jar"}
        rows = []
        for system, name in self.names.items():
            content = ("fixture-hmi-" + system).encode()
            (self.jar / name).write_bytes(content)
            rows.append("\t".join((system, name, hashlib.sha256(content).hexdigest(),
                                   hashlib.sha256(osgi.read_bytes()).hexdigest())))
        (self.base / "native/profiles.tsv").write_text("\n".join(rows) + "\n")
        self.bin = self.root / "bin"
        self.bin.mkdir()
        sha = self.bin / "sha256sum"
        sha.write_text("#!" + sys.executable + "\nimport hashlib,sys\np=sys.argv[1]\nprint(hashlib.sha256(open(p,'rb').read()).hexdigest()+'  '+p)\n")
        sha.chmod(0o755)

    def select(self, systems):
        classpath = ":".join("/vw/hmi/jar/" + self.names[system] for system in systems)
        (self.proc / "123/cmdline").write_bytes(
            ("/lge/hmi/jvm/bin/java\0-Xbootclasspath/a:" + classpath + "\0de.vw.mib.MIBMain\0").encode())
        code = "set -eu\nbase=" + shlex.quote(str(self.base)) + "\n"
        # Test-only redirection of process reads; production has no override.
        code += SELECT.replace("/proc/", str(self.proc) + "/") + "\nselect_profile\n"
        return subprocess.run(["sh", "-c", code], text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                              env=dict(os.environ, PATH=str(self.bin) + os.pathsep + os.environ["PATH"]))

    def test_selects_each_actual_boot_profile_even_when_all_three_jars_exist(self):
        for system in self.names:
            with self.subTest(system=system):
                result = self.select([system])
                self.assertEqual(result.returncode, 0, result.stdout)
                self.assertIn("NSPORT_NATIVE_PROFILE=" + system, result.stdout)

    def test_changed_active_jar_is_rejected_instead_of_falling_back_to_another_file(self):
        (self.jar / self.names["2995"]).write_bytes(b"unrecognized hmi")
        result = self.select(["2995"])
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("no attach attempted", result.stdout)

    def test_two_supported_jars_on_the_boot_classpath_are_rejected_as_ambiguous(self):
        result = self.select(["2995", "3001"])
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("ambiguous", result.stdout)

    def test_present_jars_without_a_supported_boot_entry_are_rejected(self):
        result = self.select([])
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("no attach attempted", result.stdout)


if __name__ == "__main__":
    unittest.main()
