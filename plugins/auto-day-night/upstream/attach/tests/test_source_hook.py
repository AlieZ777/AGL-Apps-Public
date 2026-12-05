"""Attach the actual source hook to a disposable host JVM and exercise all publications."""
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
sys.path.insert(0, str(ROOT / 'attach'))

TARGET = 'de/vw/mib/asl/internal/system/AslTargetSystemGeneral'
FIXTURES = {
    'de/vw/mib/asl/systemcommon/persistence/SystemCommon.java': '''
package de.vw.mib.asl.systemcommon.persistence;
public interface SystemCommon { void setDayNightMode(int mode); void setMapDayNightMode(int mode); }
''',
    TARGET + '.java': '''
package de.vw.mib.asl.internal.system;
import de.vw.mib.asl.systemcommon.persistence.SystemCommon;
public final class AslTargetSystemGeneral {
 public int requested, mapRequested, raw=1, value, mode, has, mapValue;
 private final SystemCommon persistence=new SystemCommon(){
  public void setDayNightMode(int next){requested=next;}
  public void setMapDayNightMode(int next){mapRequested=next;}
 };
 public void setDayNightMode(int requested){Oq(requested);}
 public void setMapDayNightMode(int requested){Or(requested);}
 public int unrelated(){return 42;}
 private void Oq(int requested){
  int effective=requested==2?raw:requested;
  persistence.setDayNightMode(requested);
  value=effective; mode=effective; has=effective;
 }
 private void Or(int requested){
  int effective=requested==2?raw:requested;
  persistence.setMapDayNightMode(requested);
  mapValue=effective;
 }
}
''',
    'Target.java': '''
import de.vw.mib.asl.internal.system.AslTargetSystemGeneral;
public class Target {
 public static void main(String[] args)throws Exception{
  AslTargetSystemGeneral target=new AslTargetSystemGeneral();
  System.out.println(java.lang.management.ManagementFactory.getRuntimeMXBean().getName().split("@")[0]);
  java.io.BufferedReader input=new java.io.BufferedReader(new java.io.InputStreamReader(System.in));
  for(String line;(line=input.readLine())!=null;){
   if(line.equals("unrelated")){System.out.println(target.unrelated());System.out.flush();continue;}
   int requested=Integer.parseInt(line);
   target.setDayNightMode(requested);target.setMapDayNightMode(requested);
   System.out.println(target.requested+","+target.value+","+target.mode+","+target.has+","+target.mapRequested+","+target.mapValue);
   System.out.flush();
  }
 }
}
''',
    'Load.java': '''
import com.sun.tools.attach.VirtualMachine;
public class Load {public static void main(String[] args)throws Exception{
 VirtualMachine vm=VirtualMachine.attach(args[0]);try{vm.loadAgent(args[1],args[2]);}finally{vm.detach();}
}}
''',
}

AGENT = r'''
package lab.daynight.attach;
import java.lang.instrument.*;import java.lang.reflect.*;import java.nio.file.*;import java.util.function.*;
public class HookAgent {
 static ClassFileTransformer foreign;
 static Instrumentation foreignInstrumentation;
 static boolean foreignEnabled;
 public static void agentmain(String options,Instrumentation inst)throws Exception{
  String[] args=options.split("\\|",-1);
  try {
   ClassLoader loader=Class.forName("de.vw.mib.asl.internal.system.AslTargetSystemGeneral",false,HookAgent.class.getClassLoader()).getClassLoader();
   if(args[0].equals("install")){
    SourceHook.install(inst,Paths.get(args[2]),loader,args[3]);
    Class<?> bridge=Class.forName("lab.daynight.bridge.v2.GlobalThemeBridge",true,loader);
    BiFunction<Object,int[],Integer> filter=(target,values)->values[1]==2?(values[0]==0?0:1):values[2];
    bridge.getMethod("setFilter",String.class,BiFunction.class).invoke(null,args[3],filter);
   } else if(args[0].equals("remove")){
    Class.forName("lab.daynight.bridge.v2.GlobalThemeBridge",true,loader)
      .getMethod("removeFilter",String.class).invoke(null,args[3]);
    SourceHook.remove(args[3]);
   } else if(args[0].equals("foreign")||args[0].equals("foreign-dormant")){
    java.util.jar.JarFile self=new java.util.jar.JarFile(Paths.get(HookAgent.class.getProtectionDomain().getCodeSource().getLocation().toURI()).toFile());
    java.io.InputStream input=self.getInputStream(self.getJarEntry("foreign-target.class"));
    java.io.ByteArrayOutputStream output=new java.io.ByteArrayOutputStream();byte[] block=new byte[8192];int count;
    while((count=input.read(block))!=-1)output.write(block,0,count);input.close();self.close();
    final byte[] changed=output.toByteArray();
    foreignEnabled=args[0].equals("foreign");
    foreign=new ClassFileTransformer(){public byte[] transform(ClassLoader l,String n,Class<?> c,java.security.ProtectionDomain p,byte[] b){
     return foreignEnabled&&c!=null&&c.getName().equals("de.vw.mib.asl.internal.system.AslTargetSystemGeneral")?changed:null;
    }};
    foreignInstrumentation=inst;inst.addTransformer(foreign,true);
    inst.retransformClasses(Class.forName("de.vw.mib.asl.internal.system.AslTargetSystemGeneral",false,loader));
   } else if(args[0].equals("install-rejected")){
    try{SourceHook.install(inst,Paths.get(args[2]),loader,args[3]);throw new AssertionError("accepted unknown source definition");}
    catch(SecurityException expected){if(!expected.getMessage().contains("admission failed"))throw expected;}
   } else if(args[0].equals("activate-foreign")){
    foreignEnabled=true;inst.retransformClasses(Class.forName("de.vw.mib.asl.internal.system.AslTargetSystemGeneral",false,loader));
   } else if(args[0].equals("check-failed")){
    try{SourceHook.check();throw new AssertionError("lost source hook passed health check");}
    catch(IllegalStateException expected){if(!expected.getMessage().contains("displaced"))throw expected;}
   } else if(args[0].equals("clear-foreign")){
    if(!foreignInstrumentation.removeTransformer(foreign))throw new AssertionError("foreign removal rejected");
    foreign=null;foreignInstrumentation=null;
    inst.retransformClasses(Class.forName("de.vw.mib.asl.internal.system.AslTargetSystemGeneral",false,loader));
   } else if(args[0].equals("check")){SourceHook.check();
   } else if(args[0].equals("mismatch")){
    try{SourceHook.remove("other-owner");throw new AssertionError("accepted wrong owner");}
    catch(IllegalStateException expected){if(!expected.getMessage().contains("OWNER_MISMATCH"))throw expected;}
   }
   Files.write(Paths.get(args[1]),"PASS".getBytes("UTF-8"),StandardOpenOption.CREATE_NEW);
  } catch(Throwable failure){
   java.io.StringWriter text=new java.io.StringWriter();failure.printStackTrace(new java.io.PrintWriter(text));
   Files.write(Paths.get(args[1]),text.toString().getBytes("UTF-8"),StandardOpenOption.CREATE_NEW);
   throw new RuntimeException(failure);
  }
 }
}
'''


@unittest.skipUnless(JDK and (Path(JDK) / 'bin/javac').is_file(), 'Set DAYNIGHT_TEST_JDK')
class SourceHookTests(unittest.TestCase):
    def test_actual_attach_filters_all_outputs_and_restores_original(self):
        self.exercise_source_hook()

    def test_real_firmware_definitions_accept_jvm_normalization(self):
        for version in ('2995', '3001'):
            with self.subTest(version=version):
                self.exercise_source_hook(version)

    def test_unknown_existing_method_change_is_refused_and_preserved(self):
        self.exercise_source_hook(foreign=True)

    def exercise_source_hook(self, firmware_version=None, foreign=False):
        java = Path(JDK) / 'bin'
        spec = importlib.util.spec_from_file_location('source_hook_build', ROOT / 'attach/build.py')
        builder = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(builder)
        with tempfile.TemporaryDirectory(prefix='daynight-source-test-') as temporary:
            root = Path(temporary)
            classes = root / 'classes'
            classes.mkdir()
            sources = []
            fixtures = dict(FIXTURES)
            if firmware_version:
                fixtures = {'Load.java': FIXTURES['Load.java'], 'Target.java': '''
                    public class Target { public static void main(String[] args)throws Exception {
                        Class.forName("de.vw.mib.asl.internal.system.AslTargetSystemGeneral",false,Target.class.getClassLoader());
                        System.out.println(java.lang.management.ManagementFactory.getRuntimeMXBean().getName().split("@")[0]);
                        System.out.flush();Thread.sleep(120000);
                    }}'''}
            for name, text in fixtures.items():
                path = root / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(text)
                if name != 'Load.java':
                    sources.append(str(path))
            build = subprocess.run([str(java / 'javac'), '--release', '8', '-d', str(classes), *sources],
                                   capture_output=True, text=True)
            self.assertEqual(build.returncode, 0, build.stdout + build.stderr)
            subprocess.run([str(java / 'javac'), '-d', str(classes), str(root / 'Load.java')],
                           check=True, capture_output=True)
            firmware = root / 'firmware.jar'
            classpath = str(classes)
            if firmware_version:
                inputs = Path(os.environ.get('DAYNIGHT_TEST_INPUTS', str(ROOT / 'source')))
                jars = list((inputs / firmware_version).glob('MIBHMI-*.jar'))
                self.assertEqual(len(jars), 1, 'Provide the pinned HMI inputs')
                firmware = jars[0]
                metadata = json.loads((ROOT / 'source' / firmware_version / 'inputs.json').read_text())
                self.assertEqual(hashlib.sha256(firmware.read_bytes()).hexdigest(), metadata['files']['hmi_jar']['sha256'])
                classpath = os.pathsep.join((str(classes), str(firmware), str(inputs / firmware_version / 'osgi.jar')))
            else:
                with zipfile.ZipFile(firmware, 'w') as archive:
                    archive.write(classes / (TARGET + '.class'), TARGET + '.class')
            bridge = root / 'bridge'
            bridge.mkdir()
            subprocess.run([str(java / 'javac'), '--release', '8', '-d', str(bridge),
                            str(ROOT / 'attach/java/GlobalThemeBridge.java')], check=True, capture_output=True)
            helpers = root / 'helpers.jar'
            builder.write_jar(helpers, builder.class_entries(bridge))
            agent_source = root / 'HookAgent.java'
            agent_source.write_text(AGENT)
            agent_classes = root / 'agent-classes'
            agent_classes.mkdir()
            build = subprocess.run([str(java / 'javac'), '--release', '8', '-d', str(agent_classes),
                                   str(ROOT / 'attach/java/SourceHook.java'), str(ROOT / 'attach/java/SourceDefinition.java'),
                                   str(agent_source)],
                                  capture_output=True, text=True)
            self.assertEqual(build.returncode, 0, build.stdout + build.stderr)
            entries = builder.class_entries(agent_classes)
            entries.update(builder.build_source_hook(java, firmware, root))
            if foreign:
                mutator = root / 'ChangeMethod.java'
                mutator.write_text('''import java.nio.file.*;import jdk.internal.org.objectweb.asm.*;
                    import jdk.internal.org.objectweb.asm.tree.*;
                    public class ChangeMethod {public static void main(String[] args)throws Exception {
                        ClassReader reader=new ClassReader(Files.readAllBytes(Paths.get(args[0])));
                        ClassNode node=new ClassNode(Opcodes.ASM7);reader.accept(node,0);int changed=0;
                        for(MethodNode method:node.methods)if(method.name.equals("unrelated"))
                            for(AbstractInsnNode instruction:method.instructions)
                                if(instruction instanceof IntInsnNode&&((IntInsnNode)instruction).operand==42){
                                    ((IntInsnNode)instruction).operand=43;changed++;
                                }
                        if(changed!=1)throw new AssertionError("method mutation");
                        ClassWriter writer=new ClassWriter(reader,0);node.accept(writer);
                        Files.write(Paths.get(args[1]),writer.toByteArray());
                    }}''')
                exports = ['--add-exports=java.base/jdk.internal.org.objectweb.asm=ALL-UNNAMED',
                           '--add-exports=java.base/jdk.internal.org.objectweb.asm.tree=ALL-UNNAMED']
                subprocess.run([str(java / 'javac'), *exports, '-d', str(classes), str(mutator)],
                               check=True, capture_output=True)
                mutated = root / 'foreign-target.class'
                subprocess.run([str(java / 'java'), *exports, '-cp', str(classes), 'ChangeMethod',
                                str(classes / (TARGET + '.class')), str(mutated)], check=True, capture_output=True)
                entries['foreign-target.class'] = mutated.read_bytes()
            agent = root / 'agent.jar'
            builder.write_jar(agent, entries,
                              'Manifest-Version: 1.0\r\nAgent-Class: lab.daynight.attach.HookAgent\r\n'
                              'Can-Retransform-Classes: true\r\n\r\n')
            target = subprocess.Popen([str(java / 'java'), '--add-opens=java.base/java.lang=ALL-UNNAMED',
                                       '-cp', classpath, 'Target'], stdin=subprocess.PIPE,
                                      stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
            try:
                pid = target.stdout.readline().strip()
                if not pid.isdigit():
                    target.terminate()
                    self.fail(pid + target.communicate(timeout=10)[1])
                def query(requested):
                    target.stdin.write(str(requested) + '\n')
                    target.stdin.flush()
                    return [int(value) for value in target.stdout.readline().strip().split(',')]
                def expect(requested, expected):
                    if not firmware_version:
                        self.assertEqual(query(requested), expected)
                def unrelated():
                    target.stdin.write('unrelated\n')
                    target.stdin.flush()
                    return target.stdout.readline().strip()
                def attach(action, ordinal):
                    report = root / ('report-' + str(ordinal))
                    result = subprocess.run([str(java / 'java'), '-cp', str(classes), 'Load', pid,
                                             str(agent), '|'.join((action, str(report), str(helpers), 'session-one'))],
                                            capture_output=True, text=True, timeout=20)
                    self.assertEqual(result.returncode, 0,
                                     (report.read_text() if report.exists() else '') + result.stdout + result.stderr)
                    self.assertEqual(report.read_text(), 'PASS')
                if foreign:
                    self.assertEqual(unrelated(), '42')
                    attach('foreign', 0)
                    self.assertEqual(unrelated(), '43')
                    attach('install-rejected', 1)
                    self.assertEqual(unrelated(), '43')
                    attach('clear-foreign', 2)
                    self.assertEqual(unrelated(), '42')
                    attach('install', 3)
                    expect(2, [2, 0, 0, 0, 2, 1])
                    attach('remove', 4)
                    attach('foreign-dormant', 5)
                    attach('install', 6)
                    attach('check', 7)
                    attach('activate-foreign', 8)
                    attach('check-failed', 9)
                    attach('remove', 10)
                    self.assertEqual(unrelated(), '43')
                    attach('clear-foreign', 11)
                    self.assertEqual(unrelated(), '42')
                    return
                expect(2, [2, 1, 1, 1, 2, 1])
                attach('install', 1)
                attach('check', 10)
                expect(2, [2, 0, 0, 0, 2, 1])
                expect(0, [0, 0, 0, 0, 0, 0])
                attach('mismatch', 2)
                attach('remove', 3)
                expect(2, [2, 1, 1, 1, 2, 1])
                attach('install', 4)
                expect(2, [2, 0, 0, 0, 2, 1])
                attach('remove', 5)
                expect(2, [2, 1, 1, 1, 2, 1])
            finally:
                target.terminate()
                target.communicate(timeout=10)
