"""Exercise real pinned HMI interfaces with a fake graphics backend."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
JDK = os.environ.get('DAYNIGHT_TEST_JDK')
INPUTS = Path(os.environ.get('DAYNIGHT_TEST_INPUTS', str(ROOT / 'source')))
HMI = INPUTS / '2995' / 'MIBHMI-STD-HCN1.1.134-bin.jar'


@unittest.skipUnless(JDK and HMI.is_file(), 'Set DAYNIGHT_TEST_JDK and provide pinned firmware inputs')
class ThemeTransitionTests(unittest.TestCase):
    def test_real_interfaces_and_renderer_lifecycle(self):
        java = Path(JDK) / 'bin'
        classpath = os.pathsep.join((str(HMI), str(INPUTS / '2995' / 'osgi.jar')))
        with tempfile.TemporaryDirectory(prefix='daynight-render-test-') as temporary:
            build = subprocess.run([
                str(java / 'javac'), '--release', '8', '-Xlint:-options', '-cp', classpath,
                '-d', temporary, str(ROOT / 'attach/java/ThemeTransition.java'),
                str(ROOT / 'attach/tests/java/ThemeTransitionHarness.java'),
            ], capture_output=True, text=True)
            self.assertEqual(build.returncode, 0, build.stdout + build.stderr)
            result = subprocess.run([
                str(java / 'java'), '-cp', os.pathsep.join((temporary, classpath)), 'ThemeTransitionHarness',
            ], capture_output=True, text=True, timeout=20)
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertIn('PASS theme rendering', result.stdout)
