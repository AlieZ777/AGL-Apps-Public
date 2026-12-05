"""Cross-build class coexistence and shared runtime ownership regression tests."""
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

@unittest.skipUnless(JDK, 'Set DAYNIGHT_TEST_JDK')
class HotUpgradeTests(unittest.TestCase):
    def test_concurrent_owners_stale_cleanup_and_recovery(self):
        java = Path(JDK) / 'bin'
        with tempfile.TemporaryDirectory() as temporary:
            build = subprocess.run([str(java / 'javac'), '--release', '8', '-d', temporary,
                str(ROOT / 'attach/java/RuntimeRegistry.java'), str(ROOT / 'attach/tests/java/RuntimeRegistryHarness.java')], capture_output=True, text=True)
            self.assertEqual(build.returncode, 0, build.stderr)
            run = subprocess.run([str(java / 'java'), '-cp', temporary, 'RuntimeRegistryHarness'], capture_output=True, text=True, timeout=15)
            self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
            self.assertIn('PASS owner isolation', run.stdout)

    def test_helpers_coexist_while_geometry_keeps_original_targets(self):
        spec = importlib.util.spec_from_file_location('upgrade_build', ROOT / 'attach/build.py')
        builder = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(builder)
        metadata, paths = builder.load_inputs('2995', ROOT)
        java = Path(JDK) / 'bin'
        with tempfile.TemporaryDirectory() as temporary:
            base = Path(temporary)
            jars, prefixes, bridge = [], [], []
            for index in range(2):
                work = base / str(index)
                work.mkdir()
                varied = json.loads(json.dumps(metadata))
                varied['upgrade_test_variant'] = index
                builder.build_jars(varied, paths, Path(JDK), work)
                jars.append(work / 'daynight-helpers.jar')
                with zipfile.ZipFile(work / 'daynight-agent.jar') as agent:
                    props = dict(line.split('=', 1) for line in agent.read('firmware.properties').decode().splitlines())
                    prefixes.append(props['helper.prefix'])
                    self.assertEqual(props['target.prefix'], metadata['patch']['class_prefix'].replace('/', '.'))
                with zipfile.ZipFile(jars[-1]) as helper:
                    stable = {'lab/daynight/bridge/v1/RuntimeRegistry.class',
                              'lab/daynight/bridge/v2/GlobalThemeBridge.class',
                              'lab/daynight/bridge/v2/GlobalThemeBridge$Registration.class'}
                    self.assertTrue(all(name.startswith(prefixes[-1].replace('.', '/')) or name in stable
                                        for name in helper.namelist()))
                    bridge.append(helper.read('lab/daynight/bridge/v1/RuntimeRegistry.class'))
            self.assertNotEqual(prefixes[0], prefixes[1])
            self.assertEqual(bridge[0], bridge[1])
            source = base / 'Coexist.java'
            source.write_text("""import java.net.*; import java.lang.reflect.*;
public class Coexist { public static void main(String[] a)throws Exception {
 try(URLClassLoader loader=new URLClassLoader(new URL[]{new java.io.File(a[0]).toURI().toURL(),new java.io.File(a[1]).toURI().toURL()})){
  Class<?> one=Class.forName(a[2]+"RuntimeViews",true,loader),two=Class.forName(a[3]+"RuntimeViews",true,loader);
  if(one==two||one.getClassLoader()!=two.getClassLoader())throw new AssertionError("runtime identity");
  for(String prefix:new String[]{a[2],a[3]}){
   Class<?> rules=Class.forName(prefix+"GeometryRules",true,loader);Field f=rules.getDeclaredField("CLASS_PREFIX");f.setAccessible(true);
   if(!a[4].equals(f.get(null)))throw new AssertionError("OEM discovery prefix changed");
  }
  Class<?> registry=Class.forName("lab.daynight.bridge.v1.RuntimeRegistry",true,loader);
  registry.getMethod("claim",String.class,String.class,String.class).invoke(null,"one","digest","session");
  try{registry.getMethod("claim",String.class,String.class,String.class).invoke(null,"two","digest2","other");throw new AssertionError("second owner");}
  catch(InvocationTargetException expected){if(!expected.getCause().getMessage().contains("RUNTIME_BUSY"))throw expected;}
 }
} }
""")
            subprocess.run([str(java / 'javac'), '--release', '8', '-d', str(base), str(source)], check=True, capture_output=True)
            classpath = os.pathsep.join([str(base), str(paths['hmi_jar']), str(paths['osgi_jar'])])
            run = subprocess.run([str(java / 'java'), '-cp', classpath, 'Coexist', *map(str, jars), *prefixes,
                metadata['patch']['class_prefix'].replace('/', '.')], capture_output=True, text=True, timeout=20)
            self.assertEqual(run.returncode, 0, run.stdout + run.stderr)

    def test_legacy_adapter_rejects_active_and_unverified_state(self):
        java = Path(JDK) / 'bin'
        package = 'generated.de.vw.mib.appui.controlcenter.internal.view'
        with tempfile.TemporaryDirectory() as temporary:
            base = Path(temporary)
            sources = []
            definitions = {
                'RuntimeViews': 'public static java.util.Map heights=new java.util.HashMap(),dataSets=new java.util.HashMap();public static java.util.Set revealedRows=new java.util.HashSet();public static Object monitor;',
                'DayNightSelection': 'public static Object timer,pending;public static java.util.Map listeners=new java.util.HashMap(),views=new java.util.HashMap();public static java.util.concurrent.atomic.AtomicLong attemptedClick=new java.util.concurrent.atomic.AtomicLong();',
                'ThemeController': 'public static Object original,projection,observer,monitor,mapTheme,mapCleanup;public static java.util.Map receivers=new java.util.HashMap();public static boolean running,rendererStarted;',
                'ThemeTransition': 'public static Object desktop,screen,wrapper,timer,completed;',
                'MapTheme': '',
            }
            for name, body in definitions.items():
                file = base / (name + '.java')
                file.write_text('package ' + package + '; public class ' + name + '{' + body + '}')
                sources.append(file)
            agent = base / 'DayNightAgent.java'
            agent.write_text('package lab.daynight.attach.v3079d828a620; public class DayNightAgent { public static class Session{ public String state="ORIGINAL";} public static Session session=new Session();public static Class<?> runtimeViews=generated.de.vw.mib.appui.controlcenter.internal.view.RuntimeViews.class;}')
            harness = base / 'LegacyHarness.java'
            harness.write_text("""package lab.daynight.attach;
import java.lang.instrument.*;import java.lang.reflect.*;
import generated.de.vw.mib.appui.controlcenter.internal.view.*;
public class LegacyHarness {
 interface Work{void run()throws Exception;}
 static void refuse(Work work,String code)throws Exception{try{work.run();throw new AssertionError("accepted "+code);}catch(IllegalStateException e){if(!e.getMessage().contains(code))throw e;}}
 public static void main(String[] a)throws Exception{
  Class<?>[] types={RuntimeViews.class,DayNightSelection.class,ThemeController.class,ThemeTransition.class,MapTheme.class,lab.daynight.attach.v3079d828a620.DayNightAgent.class};
  Instrumentation inst=(Instrumentation)Proxy.newProxyInstance(LegacyHarness.class.getClassLoader(),new Class[]{Instrumentation.class},(p,m,v)->m.getName().equals("getAllLoadedClasses")?types:null);
  Work check=()->LegacyRuntimeAdapter.check(inst,RuntimeViews.class.getClassLoader(),"generated.de.vw.mib.appui.controlcenter.internal.view.");
  check.run();
  lab.daynight.attach.v3079d828a620.DayNightAgent.session.state="INSTALLED";refuse(check,"LEGACY_RUNTIME_ACTIVE");
  lab.daynight.attach.v3079d828a620.DayNightAgent.session.state="ORIGINAL";
  DayNightSelection.attemptedClick.set(1);refuse(check,"LEGACY_RUNTIME_UNVERIFIED");DayNightSelection.attemptedClick.set(0);
  RuntimeViews.monitor=new Object();refuse(check,"CLEANUP_INCOMPLETE");RuntimeViews.monitor=null;
  ThemeController.mapCleanup=new Object();refuse(check,"CLEANUP_INCOMPLETE");ThemeController.mapCleanup=null;
  lab.daynight.attach.v3079d828a620.DayNightAgent.runtimeViews=null;refuse(check,"LEGACY_RUNTIME_UNVERIFIED");
 }
}
""")
            build = subprocess.run([str(java/'javac'), '--release', '8', '-d', str(base),
                str(ROOT/'attach/java/LegacyRuntimeAdapter.java'), str(agent), str(harness), *map(str,sources)],capture_output=True,text=True)
            self.assertEqual(build.returncode,0,build.stderr)
            run=subprocess.run([str(java/'java'),'-cp',str(base),'lab.daynight.attach.LegacyHarness'],capture_output=True,text=True,timeout=10)
            self.assertEqual(run.returncode,0,run.stdout+run.stderr)
