"""Run pinned OEM Oq/Or bytecode with isolated persistence and publication endpoints."""
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
import zipfile

ROOT = Path(__file__).resolve().parents[2]
JDK = os.environ.get('DAYNIGHT_TEST_JDK')
INPUTS = Path(os.environ.get('DAYNIGHT_TEST_INPUTS', str(ROOT / 'source')))
TARGET = 'de/vw/mib/asl/internal/system/AslTargetSystemGeneral.class'
TARGET_SHA = '5f447a4e80e3451855c57b11ecabedbd195f02a5032252dd575d4ecef7e6f674'

STUBS = {
    'de/vw/mib/asl/framework/internal/framework/ServiceManager.java': '''
package de.vw.mib.asl.framework.internal.framework;
public final class ServiceManager {
    public interface Switch { void enqueue(Runnable task); }
    public static Switch aslThreadSwitch;
}
''',
    'de/vw/mib/asl/framework/internal/framework/AbstractASLTarget.java': '''
package de.vw.mib.asl.framework.internal.framework;
public abstract class AbstractASLTarget implements de.vw.mib.genericevents.Target {
    public AbstractASLTarget(de.vw.mib.genericevents.GenericEvents events,int id,String task) {}
    public boolean isTraceEnabled() { return false; }
    public de.vw.mib.log4mib.LogMessage trace() { throw new AssertionError("Unexpected trace"); }
    public de.vw.mib.log4mib.LogMessage error() { throw new AssertionError("Unexpected factory error"); }
}
''',
}


@unittest.skipUnless(JDK and (Path(JDK) / 'bin/javac').is_file(), 'Set DAYNIGHT_TEST_JDK')
class FactorySourceTests(unittest.TestCase):
    def test_original_and_patched_oem_publications(self):
        java = Path(JDK) / 'bin'
        sys.path.insert(0, str(ROOT / 'attach'))
        spec = importlib.util.spec_from_file_location('factory_source_build', ROOT / 'attach/build.py')
        builder = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(builder)
        available = []
        for version in ('2995', '3001'):
            metadata = json.loads((ROOT / 'source' / version / 'inputs.json').read_text())
            entry = metadata['files']['hmi_jar']
            jar = INPUTS / version / entry['path']
            if jar.is_file():
                self.assertEqual(hashlib.sha256(jar.read_bytes()).hexdigest(), entry['sha256'])
                available.append((version, jar))
        if not available:
            self.skipTest('Provide original firmware JARs through DAYNIGHT_TEST_INPUTS')
        for version, jar in available:
            with self.subTest(firmware=version), tempfile.TemporaryDirectory(prefix='daynight-oem-source-') as temporary:
                work = Path(temporary)
                classes = work / 'classes'
                classes.mkdir()
                sources = []
                for name, body in STUBS.items():
                    path = work / name
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(body)
                    sources.append(str(path))
                sources += [str(ROOT / 'attach/java' / name)
                            for name in ('SystemTheme.java', 'GlobalThemeBridge.java', 'RuntimeRegistry.java')]
                sources.append(str(ROOT / 'attach/tests/java/FactorySourceHarness.java'))
                build = subprocess.run([str(java / 'javac'), '--release', '8', '-Xlint:-options',
                                        '-cp', str(jar), '-d', str(classes), *sources],
                                       capture_output=True, text=True)
                self.assertEqual(build.returncode, 0, build.stdout + build.stderr)
                with zipfile.ZipFile(jar) as archive:
                    original = archive.read(TARGET)
                self.assertEqual(hashlib.sha256(original).hexdigest(), TARGET_SHA)
                entries = builder.build_source_hook(java, jar, work)
                patched = entries['source-hook/AslTargetSystemGeneral.class']
                patched_classes = work / 'patched'
                target = patched_classes / TARGET
                target.parent.mkdir(parents=True)
                target.write_bytes(patched)
                for mode, folders, digest in (
                    ('original', [classes, jar], TARGET_SHA),
                    ('patched', [patched_classes, classes, jar], hashlib.sha256(patched).hexdigest()),
                ):
                    result = subprocess.run([str(java / 'java'), '-cp', os.pathsep.join(map(str, folders)),
                                             'FactorySourceHarness', mode, digest],
                                            capture_output=True, text=True, timeout=20)
                    self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
                    self.assertIn('PASS OEM ' + mode, result.stdout)
