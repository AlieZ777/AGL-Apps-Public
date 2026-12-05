"""Exercise the source filter against the pinned factory Oq/Or publication order."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
JDK = os.environ.get('DAYNIGHT_TEST_JDK')

STUBS = {
    'de/vw/mib/asl/framework/internal/framework/ServiceManager.java': '''public class ServiceManager {
        public interface Switch {void enqueue(Runnable task);}
        public static Switch aslThreadSwitch;
    }''',
    'de/vw/mib/asl/internal/system/SystemAccessor.java': '''public class SystemAccessor {
        public static AslTargetSystemGeneral target;
        public static AslTargetSystemGeneral getGeneralTarget(){return target;}
    }''',
    'de/vw/mib/asl/internal/system/AslTargetSystemGeneral.java': r'''
public final class AslTargetSystemGeneral {
    private int jIB=2,jID=2;
    private boolean jIA,jIz=true,jIE=true,jIC=true,jIF=true;
    public int persistedSystem=2,persistedMap=2,systemMode,hasMode,mapMode=2;
    public boolean systemDay=true,mapDay=true,androidDay=true,navigationDay=true;
    public final java.util.List<String> publications=new java.util.ArrayList<>();
    public boolean failSystemPublication;
    private boolean nlS(){return jIB==2;}
    private void Oq(int requested){
        jIB=requested;
        int effective=jIB;
        if(nlS())effective=jIA?1:0;
        if(effective==-1)return;
        persistedSystem=requested;
        effective=lab.daynight.bridge.v2.GlobalThemeBridge.filterSystem(this,requested,effective);
        boolean day=effective==0;
        updateDayNightValue(day);
        systemMode=effective;publications.add("systemMode="+effective);
        if(failSystemPublication){failSystemPublication=false;throw new IllegalStateException("factory output failed");}
        hasMode=effective;publications.add("hasMode="+effective);
    }
    private void updateDayNightValue(boolean day){
        boolean changed=false;
        if(!jIE){changed=true;jIE=true;}
        if(day!=jIz){changed=true;jIz=day;}
        if(changed){systemDay=androidDay=navigationDay=day;publications.add("systemDay="+day);}
    }
    private void Or(int requested){
        jID=requested;
        int effective=jID;
        if(jID==2)effective=jIA?1:0;
        persistedMap=requested;
        effective=lab.daynight.bridge.v2.GlobalThemeBridge.filterMap(this,requested,effective);
        boolean day=effective==0;
        if(!jIF||day!=jIC){jIF=true;jIC=day;mapDay=day;publications.add("mapDay="+day);}
        mapMode=jID;publications.add("mapMode="+jID);
    }
    public void dsiGeneralVehicleStatesUpdateDisplayDayNightDesign(boolean night,int status){
        if(status!=1)return;
        jIA=night;
        if(nlS())Oq(jIB);
        Or(jID);
    }
    public void setDayNightMode(int mode){Oq(mode);}
    public void setMapDayNightMode(int mode){Or(mode);}
    public void initialized(boolean value){jIE=value;}
    public boolean rawNight(){return jIA;}
}
''',
}

HARNESS = r'''
import java.lang.reflect.*;
import java.util.*;
import java.util.concurrent.TimeUnit;
import de.vw.mib.asl.framework.internal.framework.ServiceManager;
import de.vw.mib.asl.internal.system.AslTargetSystemGeneral;
import de.vw.mib.asl.internal.system.SystemAccessor;
import generated.de.vw.mib.appui.controlcenter.internal.view.SystemTheme;
import lab.daynight.bridge.v1.RuntimeRegistry;
import lab.daynight.bridge.v2.GlobalThemeBridge;

public class SystemThemeHarness {
    static final Queue<Runnable> queue=new ArrayDeque<>();
    static SystemTheme source;
    static AslTargetSystemGeneral target;
    static void require(boolean value,String message){if(!value)throw new AssertionError(message);}
    static void drain(){for(int count=0;!queue.isEmpty();count++){if(count>100)throw new AssertionError("unbounded ASL work");queue.remove().run();}}
    static void asl(Runnable task){queue.add(task);drain();}
    static void field(String name,Object value)throws Exception{Field f=SystemTheme.class.getDeclaredField(name);f.setAccessible(true);f.set(source,value);}
    static long time(String name)throws Exception{Field f=SystemTheme.class.getDeclaredField(name);f.setAccessible(true);return f.getLong(source);}
    static void start()throws Exception{
        ServiceManager.aslThreadSwitch=queue::add;
        RuntimeRegistry.claim("test-build","test-bundle","test-owner");
        target=new AslTargetSystemGeneral();SystemAccessor.target=target;
        source=new SystemTheme(0,500,180000);source.start();drain();source.awaitStarted();source.check();
    }
    static void rendered(int mode){source.onRendered(mode,source.renderToken(mode));drain();}
    static void signal(boolean night){asl(()->target.dsiGeneralVehicleStatesUpdateDisplayDayNightDesign(night,1));}
    static void all(int mode){
        boolean day=mode==0;
        require(target.systemDay==day&&target.systemMode==mode&&target.hasMode==mode,"system boolean/mode/HAS differ");
        require(target.androidDay==day&&target.navigationDay==day,"Android/navigation differ");
    }
    static void stop()throws Exception{source.stop();drain();source.awaitStopped();}
    static void cooldown()throws Exception{
        start();signal(true);all(1);require(!target.mapDay,"map follows first system change");
        long token=source.renderToken(1);signal(false);all(1);
        require(target.rawNight()==false&&target.persistedSystem==2&&target.persistedMap==2,"AUTO/raw signal corrupted");
        require(!target.mapDay&&target.mapMode==2,"map AUTO bypassed cooldown");
        rendered(1);long completed=time("lastCompleted");signal(true);signal(false);
        require(time("lastCompleted")==completed,"raw changes reset cooldown");
        field("lastCompleted",System.nanoTime()-TimeUnit.MILLISECONDS.toNanos(180001));source.poll();drain();all(0);
        require(target.mapDay,"map was not replayed on expiry");
        require(source.renderToken(0)>token,"actual change needs a new render token");stop();
    }
    static void manual()throws Exception{
        start();signal(true);rendered(1);signal(false);
        asl(()->target.setDayNightMode(0));all(0);rendered(0);
        long completed=time("lastCompleted");asl(()->target.setDayNightMode(0));require(time("lastCompleted")==completed,"same manual theme reset cooldown");
        signal(true);all(0);require(!target.mapDay,"map AUTO should preserve independent raw sensor when main is manual");
        asl(()->target.setDayNightMode(2));all(0);require(target.persistedSystem==2,"return AUTO wrote an effective manual mode");
        source.configure(800,0);drain();all(1);require(!target.mapDay,"shortened cooldown did not replay map");
        asl(()->target.setMapDayNightMode(0));signal(false);require(target.mapDay&&target.persistedMap==0,"map manual selection lost");stop();
    }
    static void stale()throws Exception{
        start();asl(()->target.setDayNightMode(1));long old=source.renderToken(1);
        asl(()->target.setDayNightMode(0));long reverse=source.renderToken(0);
        asl(()->target.setDayNightMode(1));long current=source.renderToken(1);
        require(current>reverse&&reverse>old,"ABA changes need distinct tokens");
        source.onRendered(1,old);drain();require(time("lastCompleted")==0,"old same-mode render callback accepted");
        source.onRendered(0,reverse);drain();require(time("lastCompleted")==0,"superseded reverse render callback accepted");
        rendered(1);require(time("lastCompleted")>0,"latest renderer callback rejected");
        asl(()->target.setDayNightMode(2));signal(false);all(1);
        source.poll();source.onRendered(1,current);source.stop();drain();source.awaitStopped();all(0);
        long completed=time("lastCompleted");source.onRendered(1,current);source.poll();drain();
        require(time("lastCompleted")==completed,"callbacks wrote after stop");
        require(target.persistedSystem==2&&target.persistedMap==2,"stop overwrote saved AUTO values");
    }
    static void unavailable()throws Exception{
        ServiceManager.aslThreadSwitch=queue::add;RuntimeRegistry.claim("test-build","test-bundle","test-owner");
        target=new AslTargetSystemGeneral();target.initialized(false);SystemAccessor.target=target;
        source=new SystemTheme(0,500,180000);source.start();drain();
        try{source.awaitStarted();throw new AssertionError("uninitialized source reported ready");}catch(Exception expected){}
        try{source.check();throw new AssertionError("initialization failure hidden");}catch(IllegalStateException expected){}
        stop();
    }
    static void cancelled()throws Exception{
        ServiceManager.aslThreadSwitch=queue::add;RuntimeRegistry.claim("test-build","test-bundle","test-owner");
        target=new AslTargetSystemGeneral();SystemAccessor.target=target;source=new SystemTheme(0,500,180000);
        source.start();source.poll();source.stop();drain();source.awaitStopped();signal(true);all(1);
        require(source.renderToken(1)==-1,"cancelled source became active");
    }
    static void retry()throws Exception{
        start();signal(true);rendered(1);signal(false);all(1);
        target.failSystemPublication=true;source.stop();drain();
        try{source.awaitStopped();throw new AssertionError("factory restore failure hidden");}catch(Exception expected){}
        source.stop();drain();source.awaitStopped();all(0);require(target.mapDay,"cleanup retry skipped map restoration");
    }
    static void exactBoundary()throws Exception{
        start();signal(true);source.configure(300,0);drain();signal(false);all(1);
        rendered(1);all(0);require(target.mapDay,"zero cooldown failed to apply newest signal after animation");
        rendered(0);long completed=time("lastCompleted");signal(false);
        require(time("lastCompleted")==completed,"same theme reset zero cooldown completion");stop();
    }
    public static void main(String[] args)throws Exception{
        switch(args[0]){
            case "cooldown":cooldown();break;case "manual":manual();break;case "stale":stale();break;
            case "unavailable":unavailable();break;case "cancelled":cancelled();break;
            case "retry":retry();break;case "boundary":exactBoundary();break;
        }
        System.out.println("PASS "+args[0]);
    }
}
'''


@unittest.skipUnless(JDK and (Path(JDK) / 'bin/javac').is_file(), 'Set DAYNIGHT_TEST_JDK')
class SystemThemeTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.temporary = tempfile.TemporaryDirectory(prefix='daynight-system-theme-')
        cls.root = Path(cls.temporary.name)
        cls.java = Path(JDK) / 'bin'
        sources = []
        for relative, body in STUBS.items():
            path = cls.root / relative
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text('package ' + relative.rsplit('/', 1)[0].replace('/', '.') + ';\n' + body)
            sources.append(str(path))
        harness = cls.root / 'SystemThemeHarness.java'
        harness.write_text(HARNESS)
        sources += [str(ROOT / 'attach/java' / name)
                    for name in ('SystemTheme.java', 'GlobalThemeBridge.java', 'RuntimeRegistry.java')]
        result = subprocess.run([str(cls.java / 'javac'), '--release', '8', '-Xlint:-options',
                                 '-d', str(cls.root), *sources, str(harness)], capture_output=True, text=True)
        if result.returncode:
            raise AssertionError(result.stdout + result.stderr)

    @classmethod
    def tearDownClass(cls):
        cls.temporary.cleanup()

    def run_scenario(self, scenario):
        result = subprocess.run([str(self.java / 'java'), '-cp', str(self.root), 'SystemThemeHarness', scenario],
                                capture_output=True, text=True, timeout=10)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)

    def test_all_factory_outputs_share_cooldown_and_preserve_auto_and_raw_sensor(self):
        self.run_scenario('cooldown')

    def test_manual_modes_dynamic_configuration_and_return_to_auto(self):
        self.run_scenario('manual')

    def test_aba_render_callbacks_and_old_asl_tasks_are_rejected(self):
        self.run_scenario('stale')

    def test_uninitialized_factory_source_cannot_report_ready(self):
        self.run_scenario('unavailable')

    def test_cancelled_start_and_pending_poll_leave_factory_control_active(self):
        self.run_scenario('cancelled')

    def test_partial_factory_restoration_can_retry_after_filter_removal(self):
        self.run_scenario('retry')

    def test_zero_cooldown_still_waits_for_current_animation_and_keeps_same_theme_time(self):
        self.run_scenario('boundary')
