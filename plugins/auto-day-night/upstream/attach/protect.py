"""ProGuard policy adapted from BetterMEB hmi/tools/protect.py; maps stay private."""
import hashlib
import json
from pathlib import Path
import subprocess
import zipfile

from protection_checks import DEBUG_ATTRIBUTES, class_attributes, require, verify_mapping

ROOT = Path(__file__).resolve().parents[1]
ATTRIBUTES = 'Exceptions,InnerClasses,EnclosingMethod,Signature,StackMapTable,BootstrapMethods,*Annotation*'
RULES = [
    '-dontshrink', '-dontoptimize', '-dontnote', '-dontwarn', '-useuniqueclassmembernames',
    '-keeppackagenames lab.daynight.**', '-keepattributes ' + ATTRIBUTES,
    '-keepclassmembernames interface lab.daynight.** { <methods>; }',
    '-keep class **.DayNightAgent { public static void agentmain(java.lang.String, java.lang.instrument.Instrumentation); }',
    '-keep class **.RuntimeViews { public static <methods>; }',
    # These three classes form the stable cross-build ABI in the OEM loader.
    '-keep class lab.daynight.bridge.** { *; }',
]


def protection_identity(tool):
    digest = hashlib.sha256(Path(__file__).read_bytes().replace(b'\r\n', b'\n'))
    digest.update(Path(__file__).with_name('protection_checks.py').read_bytes().replace(b'\r\n', b'\n'))
    for jar in sorted(tool.parent.glob('*.jar')):
        digest.update(jar.name.encode())
        digest.update(jar.read_bytes())
    return digest.digest()


def execute(command, **kwargs):
    result = subprocess.run(list(map(str, command)), capture_output=True, text=True, timeout=180, **kwargs)
    if result.returncode:
        raise RuntimeError(f'Protection command failed ({result.returncode}):\n{result.stdout}\n{result.stderr}')
    return result.stdout


def quote(path):
    value = str(path.resolve())
    if any(character in value for character in "'\r\n"):
        raise ValueError('Unsupported ProGuard path')
    return "'" + value + "'"


def proguard(java, tool, programs, libraries, directory, mapping, apply_mapping=None):
    directory.mkdir(parents=True, exist_ok=True)
    rules = []
    for source, target in programs:
        rules.extend(['-injars ' + quote(source), '-outjars ' + quote(target)])
    rules += ['-libraryjars ' + quote(path) for path in libraries]
    for module in ('java.base', 'java.desktop', 'java.instrument', 'java.logging', 'java.management', 'java.xml', 'jdk.unsupported'):
        rules.append('-libraryjars ' + quote(java.parent / 'jmods' / (module + '.jmod')) + '(!**.jar;!module-info.class)')
    rules += RULES + ['-printmapping ' + quote(mapping)]
    if apply_mapping:
        rules += ['-applymapping ' + quote(apply_mapping), '-keep class **Harness { *; }',
                  '-keep class **Harness$* { *; }', '-keep class de.vw.** { *; }',
                  '-keep interface de.vw.** { *; }', '-keep interface **Harness$* { *; }',
                  '-keep class **.HookAgent { public static void agentmain(java.lang.String,java.lang.instrument.Instrumentation); }']
    config = directory / 'proguard.pro'
    config.write_text('\n'.join(rules) + '\n')
    output = execute([java / 'java', '-jar', tool, '@' + str(config)])
    (directory / 'proguard.log').write_text(output)


def write_jar(path, entries):
    with zipfile.ZipFile(path, 'w', zipfile.ZIP_DEFLATED) as archive:
        for name, content in sorted(entries.items()):
            info = zipfile.ZipInfo(name, (1980, 1, 1, 0, 0, 0))
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = 0o100600 << 16
            archive.writestr(info, content)


def read_jar(path):
    with zipfile.ZipFile(path) as archive:
        return {name: archive.read(name) for name in archive.namelist() if not name.endswith('/')}


def verify_jar(path):
    entries = read_jar(path)
    require(b'AGL-Protection: proguard' in entries['META-INF/MANIFEST.MF'], 'Missing Java protection marker')
    classes = {name for name in entries if name.endswith('.class') and not name.startswith('source-hook/')}
    require(bool(classes), 'Empty Java payload')
    for name, content in entries.items():
        if name.endswith('.class'):
            require(class_attributes(content).isdisjoint(DEBUG_ATTRIBUTES), 'Java debug attributes remain: ' + name)
            require('Harness' not in name and 'Test' not in name, 'Fixture leaked into release: ' + name)
    return classes


def protect_jars(java, tool, work, paths, agent_package, helper_package):
    private = work / 'private-protection'
    private.mkdir(mode=0o700)
    raw_agent, raw_helpers = private / 'raw-agent.jar', private / 'raw-helpers.jar'
    raw_agent.write_bytes((work / 'daynight-agent.jar').read_bytes())
    raw_helpers.write_bytes((work / 'daynight-helpers.jar').read_bytes())
    agent, helpers = private / 'agent.jar', private / 'helpers.jar'
    mapping = private / 'mapping.txt'
    libraries = [paths['hmi_jar'], paths['osgi_jar']]
    # The OEM source-hook class is a resource, never a program class to rename.
    agent_entries = read_jar(raw_agent)
    resource = agent_entries.pop('source-hook/AslTargetSystemGeneral.class')
    write_jar(raw_agent, agent_entries)
    proguard(java, tool, [(raw_agent, agent), (raw_helpers, helpers)], libraries, private / 'production', mapping)
    for path in (agent, helpers):
        entries = read_jar(path)
        manifest = entries.get('META-INF/MANIFEST.MF', b'Manifest-Version: 1.0\n').rstrip()
        entries['META-INF/MANIFEST.MF'] = manifest + b'\r\nAGL-Protection: proguard\r\n\r\n'
        write_jar(path, entries)
    entries = read_jar(agent)
    entries['source-hook/AslTargetSystemGeneral.class'] = resource
    entries['bundle.properties'] = ('helpers.sha256=' + hashlib.sha256(helpers.read_bytes()).hexdigest() + '\n').encode()
    write_jar(agent, entries)
    classes = verify_jar(agent) | verify_jar(helpers)
    renamed = verify_mapping(mapping.read_text(), classes)
    from protected_fixtures import verify_runtime
    fixtures = verify_runtime(java, tool, private, paths, agent_package, helper_package, raw_agent, raw_helpers, agent, helpers, mapping)
    for original, protected in ((work / 'daynight-agent.jar', agent), (work / 'daynight-helpers.jar', helpers)):
        original.write_bytes(protected.read_bytes())
    report = {'tool': 'proguard', 'renamed': renamed, 'fixtures': fixtures,
              'java_debug_attributes_removed': True,
              'jars': {path.name: hashlib.sha256(path.read_bytes()).hexdigest() for path in (agent, helpers)}}
    (private / 'verification.json').write_text(json.dumps(report, indent=2) + '\n')
    print('PASS protected Java payload:', renamed, flush=True)
