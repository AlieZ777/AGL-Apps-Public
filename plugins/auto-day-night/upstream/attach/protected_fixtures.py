"""Exercise the exact protected payload; remap fixtures using its private map."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import zipfile

from protect import ROOT, execute, proguard, read_jar, write_jar


def renamed_fields(mapping):
    result, current = {}, None
    for line in mapping.read_text().splitlines():
        if line and not line[0].isspace() and ' -> ' in line:
            current = line.split(' -> ')[0]
            result[current] = {}
        elif current and ' -> ' in line and '(' not in line:
            old, new = line.strip().split(' -> ')
            result[current][old.split()[-1]] = new
    return result


def verify_runtime(java, tool, private, paths, agent_package, helper_package, raw_agent, raw_helpers, agent, helpers, mapping):
    sys.path.insert(0, str(ROOT / 'attach/tests'))
    from test_factory_source import STUBS
    from test_source_hook import AGENT
    stubs = dict(STUBS)
    stubs['de/vw/mib/asl/framework/internal/framework/ServiceManager.java'] = '''
        package de.vw.mib.asl.framework.internal.framework;
        public final class ServiceManager { public static de.vw.mib.genericevents.ThreadSwitchingTarget aslThreadSwitch; }'''
    fixtures = private / 'fixtures'
    fixtures.mkdir()
    sources, classes = fixtures / 'sources', fixtures / 'classes'
    sources.mkdir()
    classes.mkdir()
    fields = renamed_fields(mapping)
    names = ('ReviewHarness', 'GeometryHarness', 'FactorySourceHarness', 'RuntimeRegistryHarness', 'ThemeTransitionHarness')
    files = []
    hook = sources / 'HookAgent.java'
    hook.write_text(AGENT.replace('package lab.daynight.attach;', 'package ' + agent_package + ';'))
    files.append(hook)
    for name in names:
        content = (ROOT / 'attach/tests/java' / (name + '.java')).read_text()
        content = content.replace('lab.daynight.attach;', agent_package + ';')
        content = content.replace('generated.de.vw.mib.appui.controlcenter.internal.view', helper_package)
        if name == 'FactorySourceHarness':
            content = content.replace('ServiceManager.aslThreadSwitch = asl::add;', '''
                ServiceManager.aslThreadSwitch = proxy(de.vw.mib.genericevents.ThreadSwitchingTarget.class,
                    (object, method, args) -> { if (method.getName().equals("enqueue") || method.getName().equals("invoke"))
                        asl.add((Runnable) args[0]); return null; });''')
        target = helper_package + ('.ThemeTransition' if name == 'ThemeTransitionHarness' else '.SystemTheme')
        if name in ('ThemeTransitionHarness', 'FactorySourceHarness'):
            # Field names are passed through a helper method, outside ProGuard's
            # automatic constant reflection handling. Remap fixture literals only.
            for old, new in fields[target].items():
                content = content.replace('"' + old + '"', '"' + new + '"')
        path = sources / (name + '.java')
        path.write_text(content)
        files.append(path)
    for name, content in stubs.items():
        path = sources / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content)
        files.append(path)
    libraries = [paths['hmi_jar'], paths['osgi_jar']]
    execute([java / 'javac', '--release', '8', '-g:none', '-cp', os.pathsep.join(map(str, [raw_agent, raw_helpers, *libraries])),
             '-d', classes, *files])
    original_tests = fixtures / 'original-tests.jar'
    write_jar(original_tests, {path.relative_to(classes).as_posix(): path.read_bytes() for path in classes.rglob('*.class')})
    protected_tests = fixtures / 'tests.jar'
    proguard(java, tool, [(original_tests, protected_tests), (raw_agent, fixtures / 'discard-agent.jar'),
                         (raw_helpers, fixtures / 'discard-helpers.jar')], libraries,
             fixtures / 'remap', fixtures / 'mapping.txt', mapping)
    # Production classes come exclusively from the tested/shipped JARs; test
    # bytecode cannot accidentally replace them on the fixture classpath.
    fixture_entries = read_jar(protected_tests)
    if any(name.startswith('lab/daynight/') and 'Harness' not in name and 'HookAgent' not in name for name in fixture_entries):
        raise ValueError('Production class leaked into protected fixtures')
    patched = fixtures / 'patched'
    path = patched / 'de/vw/mib/asl/internal/system/AslTargetSystemGeneral.class'
    path.parent.mkdir(parents=True)
    resource = read_jar(agent)['source-hook/AslTargetSystemGeneral.class']
    path.write_bytes(resource)
    classpath = os.pathsep.join(map(str, [protected_tests, agent, helpers, *libraries]))
    results = []
    def run(name, *args, cp=classpath):
        result = execute([java / 'java', '-Xverify:all', '-cp', cp, name, *args])
        results.append(result.strip())
    for case in ('rollback', 'linkage', 'queue', 'interrupt', 'report', 'settings'):
        run(agent_package + '.ReviewHarness', case, fixtures)
    run(helper_package + '.GeometryHarness')
    run('RuntimeRegistryHarness')
    run('ThemeTransitionHarness')
    with zipfile.ZipFile(paths['hmi_jar']) as original:
        original_sha = hashlib.sha256(original.read('de/vw/mib/asl/internal/system/AslTargetSystemGeneral.class')).hexdigest()
    run('FactorySourceHarness', 'original', original_sha)
    run('FactorySourceHarness', 'patched', hashlib.sha256(resource).hexdigest(), cp=os.pathsep.join([str(patched), classpath]))
    verify_agent(java, fixtures, agent, helpers)
    results.append('PASS exact protected agent attach/status/refusal/configure/remove lifecycle')
    verify_helper_loading(java, fixtures, paths, agent_package, agent, mapping)
    results.append('PASS exact protected agent defines its complete helper bundle and reflection API')
    verify_source_hook(java, fixtures, paths, agent_package, fixture_entries, agent, helpers)
    results.append('PASS exact protected source-hook attach/health/ownership/restore/reinstall')
    print('PASS protected fixtures:', len(results), flush=True)
    return results


def verify_agent(java, directory, agent, helpers):
    (directory / 'Target.java').write_text('''public class Target {public static void main(String[] a)throws Exception{
        System.out.println(java.lang.management.ManagementFactory.getRuntimeMXBean().getName().split("@")[0]);
        System.out.flush();Thread.sleep(120000);}}''')
    (directory / 'Load.java').write_text('''import com.sun.tools.attach.VirtualMachine;
        public class Load {public static void main(String[] a)throws Exception{
        VirtualMachine vm=VirtualMachine.attach(a[0]);try{vm.loadAgent(a[1],a[2]);}finally{vm.detach();}}}''')
    execute([java / 'javac', '-d', directory, directory / 'Target.java', directory / 'Load.java'])
    # The agent discovers its helper alongside itself. These are the exact bytes
    # subsequently embedded in each Linux ARM64 executable.
    selected = directory / 'payload'
    selected.mkdir()
    (selected / 'daynight-agent.jar').write_bytes(agent.read_bytes())
    (selected / 'daynight-helpers.jar').write_bytes(helpers.read_bytes())
    target = subprocess.Popen([str(java / 'java'), '-cp', str(directory), 'Target'], stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    try:
        pid = target.stdout.readline().strip()
        if not pid.isdigit():
            raise ValueError('Protected fixture JVM did not start')
        for index, (action, ok, detail) in enumerate((('status', True, ''), ('install', False, 'original control center'),
                ('status', True, ''), ('configure', False, 'not installed'), ('remove', True, ''))):
            report = directory / f'agent-{index}.json'
            options = action + '|' + str(report) + ('|500|180000' if action == 'configure' else '')
            result = subprocess.run([str(java / 'java'), '-cp', str(directory), 'Load', pid,
                                     str(selected / 'daynight-agent.jar'), options], capture_output=True, text=True, timeout=25)
            record = json.loads(report.read_text())
            if record['ok'] != ok or (result.returncode == 0) != ok or (detail and detail not in record['error']):
                raise ValueError('Protected agent lifecycle changed: ' + str(record) + result.stderr)
    finally:
        target.terminate()
        target.communicate(timeout=10)


def verify_source_hook(java, directory, paths, package, entries, agent, helpers):
    target_source = directory / 'HookTarget.java'
    target_source.write_text('''public class HookTarget {public static void main(String[] a)throws Exception{
        Class.forName("de.vw.mib.asl.internal.system.AslTargetSystemGeneral",false,HookTarget.class.getClassLoader());
        System.out.println(java.lang.management.ManagementFactory.getRuntimeMXBean().getName().split("@")[0]);
        System.out.flush();Thread.sleep(120000);}}''')
    execute([java / 'javac', '-d', directory, target_source])
    prefix = package.replace('.', '/') + '/HookAgent'
    selected = {name: data for name, data in entries.items() if name.startswith(prefix)}
    selected['META-INF/MANIFEST.MF'] = ('Manifest-Version: 1.0\r\nAgent-Class: ' + package + '.HookAgent\r\n'
                                       'Can-Retransform-Classes: true\r\n\r\n').encode()
    hook = directory / 'hook-agent.jar'
    write_jar(hook, selected)
    classpath = os.pathsep.join(map(str, [directory, agent, paths['hmi_jar'], paths['osgi_jar']]))
    target = subprocess.Popen([str(java / 'java'), '--add-opens=java.base/java.lang=ALL-UNNAMED', '-Xverify:all',
                               '-cp', classpath, 'HookTarget'], stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    try:
        pid = target.stdout.readline().strip()
        if not pid.isdigit():
            raise ValueError('Protected source-hook JVM did not start')
        for index, action in enumerate(('install', 'check', 'mismatch', 'remove', 'install', 'check', 'remove')):
            report = directory / f'hook-{index}.txt'
            execute([java / 'java', '-cp', directory, 'Load', pid, hook,
                     '|'.join((action, str(report), str(helpers), 'session-one'))])
            if report.read_text() != 'PASS':
                raise ValueError('Protected source-hook failed: ' + report.read_text())
    finally:
        target.terminate()
        target.communicate(timeout=10)


def verify_helper_loading(java, directory, paths, package, agent, mapping):
    fields = renamed_fields(mapping)
    selected = fields[package + '.DayNightAgent']['viewLoader']
    helper_field = fields[package + '.DayNightAgent']['helperPrefix']
    with zipfile.ZipFile(agent) as archive:
        properties = dict(line.split('=', 1) for line in archive.read('firmware.properties').decode().splitlines())
    method = None
    current = None
    for line in mapping.read_text().splitlines():
        if line and not line[0].isspace() and ' -> ' in line:
            current = line.split(' -> ')[0]
        elif current == package + '.DayNightAgent' and 'void loadHelpers() -> ' in line:
            method = line.strip().split(' -> ')[1]
    if method is None:
        raise ValueError('Missing protected helper loader in mapping')
    source = directory / 'LoadHelpersHarness.java'
    source.write_text('''import java.net.*;import java.lang.reflect.*;
        public class LoadHelpersHarness {public static void main(String[] a)throws Exception{
          try(URLClassLoader loader=new URLClassLoader(new URL[]{new java.io.File(a[0]).toURI().toURL(),
                new java.io.File(a[1]).toURI().toURL()},LoadHelpersHarness.class.getClassLoader())){
            Class<?> agent=Class.forName(a[2]);Field field=agent.getDeclaredField(a[3]);field.setAccessible(true);field.set(null,loader);
            Field prefix=agent.getDeclaredField(a[5]);prefix.setAccessible(true);prefix.set(null,a[6]);
            Method load=agent.getDeclaredMethod(a[4]);load.setAccessible(true);load.invoke(null);
            Class<?> registry=Class.forName("lab.daynight.bridge.v1.RuntimeRegistry",true,loader);
            if(registry.getClassLoader()!=loader)throw new AssertionError("registry loader");
            registry.getMethod("snapshot").invoke(null);
          }System.out.println("PASS protected helper definition and reflection ABI");}}''')
    execute([java / 'javac', '-d', directory, source])
    execute([java / 'java', '--add-opens=java.base/java.lang=ALL-UNNAMED', '-Xverify:all', '-cp',
             os.pathsep.join(map(str, [directory, directory / 'payload/daynight-agent.jar'])),
             'LoadHelpersHarness', paths['hmi_jar'], paths['osgi_jar'], package + '.DayNightAgent', selected, method,
             helper_field, properties['helper.prefix']])
