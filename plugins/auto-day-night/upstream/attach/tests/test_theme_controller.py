"""Verify that the renderer observes committed themes without filtering factory consumers."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

from test_stale_callback import STUBS as MENU_STUBS

ROOT = Path(__file__).resolve().parents[2]
JDK = os.environ.get('DAYNIGHT_TEST_JDK')
PACKAGE = 'generated.de.vw.mib.appui.controlcenter.internal.view'

STUBS = dict(MENU_STUBS)
STUBS.update({
    'de/vw/mib/configuration/SkinInformationReceiver.java': '''public interface SkinInformationReceiver {
        void receiveCurrentSkinMode(int mode); void receiveAmbientColorEnabled(boolean enabled);
        void receiveAmbientColor(int color); void receiveAmbientHmiAndSrgbColor(String hmi,String srgb);
    }''',
    'de/vw/mib/configuration/SkinInformationService.java': '''public interface SkinInformationService {
        int getCurrentSkinMode(); void addSkinInformationReceiver(SkinInformationReceiver receiver);
        void removeSkinInformationReceiver(SkinInformationReceiver receiver);
    }''',
    'de/vw/mib/configuration/internal/DefaultSkinInformationReceiver.java': '''public class DefaultSkinInformationReceiver
        implements de.vw.mib.configuration.SkinInformationReceiver {
        public void receiveCurrentSkinMode(int mode) {} public void receiveAmbientColorEnabled(boolean enabled) {}
        public void receiveAmbientColor(int color) {} public void receiveAmbientHmiAndSrgbColor(String hmi,String srgb) {}
    }''',
    'de/vw/mib/widgets/internal/ServiceManager.java': '''public class ServiceManager {
        public static de.vw.mib.timer.Invoker eventDispatcher;
        public static de.vw.mib.timer.TimerManager timerManager;
        public static de.vw.mib.configuration.SkinInformationService skinInformationService;
    }''',
    PACKAGE.replace('.', '/') + '/SystemTheme.java': '''public class SystemTheme {
        public static SystemTheme latest;
        public int mode, duration, completions, polls, stops;
        public long cooldown, token; public boolean failCleanup, started, awaited, stopped;
        public SystemTheme(int mode,int duration,long cooldown){latest=this;this.mode=mode;configure(duration,cooldown);}
        public void start(){started=true;} public void awaitStarted(){awaited=true;}
        public void configure(int duration,long cooldown){this.duration=duration;this.cooldown=cooldown;}
        public long renderToken(int mode){return mode==this.mode?token:-1;}
        public void onRendered(int mode,long token){if(!stopped&&this.mode==mode&&this.token==token)completions++;}
        public void poll(){polls++;} public void check(){}
        public void stop(){stops++;stopped=true;}
        public void awaitStopped(){if(failCleanup){failCleanup=false;throw new IllegalStateException("cleanup interrupted");}}
    }''',
    PACKAGE.replace('.', '/') + '/ThemeTransition.java': '''public class ThemeTransition {
        public static int mode, applications, duration, stops; public static Runnable completed;
        public static void start(Object desktop){}
        public static void apply(int next,int ms,Runnable done){mode=next;duration=ms;applications++;completed=done;}
        public static void stop(){completed=null;stops++;} public static void check(){}
    }''',
})

HARNESS = r'''
import java.util.*;
import de.vw.mib.configuration.*;
import de.vw.mib.configuration.internal.DefaultSkinInformationReceiver;
import de.vw.mib.widgets.internal.ServiceManager;
import generated.de.vw.mib.appui.controlcenter.internal.view.ThemeController;
import generated.de.vw.mib.appui.controlcenter.internal.view.ThemeTransition;
import generated.de.vw.mib.appui.controlcenter.internal.view.SystemTheme;

public class ThemeHarness {
    static Runnable tick;
    static final List<Runnable> ui = new ArrayList<>();
    static boolean queue;
    static class Skin implements SkinInformationService {
        final List<SkinInformationReceiver> receivers=new ArrayList<>();
        int mode;
        public int getCurrentSkinMode(){return mode;}
        public void addSkinInformationReceiver(SkinInformationReceiver receiver){receivers.add(receiver);}
        public void removeSkinInformationReceiver(SkinInformationReceiver receiver){receivers.remove(receiver);}
        void signal(int next){mode=next;for(SkinInformationReceiver receiver:new ArrayList<>(receivers))receiver.receiveCurrentSkinMode(next);}
    }
    static void require(boolean condition,String reason){if(!condition)throw new AssertionError(reason);}
    static Skin start()throws Exception{
        Skin skin=new Skin();ServiceManager.skinInformationService=skin;
        ThemeController.configure(500,180000);ThemeController.start(new Object());ThemeController.awaitSourceReady();
        require(SystemTheme.latest.started&&SystemTheme.latest.awaited,"source must be installed before readiness");
        return skin;
    }
    static void commit(Skin skin,int mode){SystemTheme.latest.mode=mode;SystemTheme.latest.token++;skin.signal(mode);}
    static void consumers()throws Exception{
        Skin skin=new Skin();List<Integer> first=new ArrayList<>(),second=new ArrayList<>();
        SkinInformationReceiver widget=new DefaultSkinInformationReceiver(){public void receiveCurrentSkinMode(int mode){first.add(mode);}};
        SkinInformationReceiver external=new DefaultSkinInformationReceiver(){public void receiveCurrentSkinMode(int mode){second.add(mode);}};
        skin.addSkinInformationReceiver(widget);skin.addSkinInformationReceiver(external);
        ServiceManager.skinInformationService=skin;ThemeController.start(new Object());ThemeController.awaitSourceReady();
        require(ServiceManager.skinInformationService==skin,"renderer replaced the factory skin service");
        require(skin.receivers.contains(widget)&&skin.receivers.contains(external),"renderer replaced original consumers");
        commit(skin,1);commit(skin,0);
        require(first.equals(Arrays.asList(1,0))&&second.equals(first),"factory consumers diverged");
        require(ThemeTransition.applications==2&&ThemeTransition.mode==0,"renderer missed committed themes");
        ThemeController.stop();ThemeController.awaitSourceCleanup();
        require(skin.receivers.size()==2&&skin.receivers.contains(widget),"cleanup changed original subscriptions");
    }
    static void completion()throws Exception{
        Skin skin=start();commit(skin,1);Runnable stale=ThemeTransition.completed;
        commit(skin,0);long current=SystemTheme.latest.token;
        stale.run();require(SystemTheme.latest.completions==0,"superseded animation completed a new source change");
        ThemeTransition.completed.run();require(SystemTheme.latest.completions==1,"render completion did not reach source");
        skin.signal(0);require(ThemeTransition.applications==2&&SystemTheme.latest.token==current,"duplicate source notification restarted animation");
        ThemeController.configure(800,30000);commit(skin,1);
        require(ThemeTransition.duration==800&&SystemTheme.latest.cooldown==30000,"live settings not applied to source and next transition");
        ThemeController.stop();ThemeController.awaitSourceCleanup();
    }
    static void lifecycle()throws Exception{
        Skin skin=start();commit(skin,1);Runnable animation=ThemeTransition.completed,oldTick=tick;
        SystemTheme old=SystemTheme.latest;queue=true;commit(skin,0);
        ThemeController.stop();ThemeController.awaitSourceCleanup();int renders=ThemeTransition.applications;
        animation.run();oldTick.run();for(Runnable task:ui)task.run();
        require(old.stopped&&old.completions==0,"stale completion wrote after removal");
        require(ThemeTransition.applications==renders&&skin.receivers.isEmpty(),"queued theme callback survived removal");
        require(old.polls==0,"stale timer replayed the source");
    }
    static void retry()throws Exception{
        start();SystemTheme old=SystemTheme.latest;old.failCleanup=true;
        ThemeController.stop();
        try{ThemeController.awaitSourceCleanup();throw new AssertionError("cleanup failure hidden");}catch(IllegalStateException expected){}
        ThemeController.stop();ThemeController.awaitSourceCleanup();queue=false;start();
        require(SystemTheme.latest!=old,"retry did not release old source responsibility");
        ThemeController.stop();ThemeController.awaitSourceCleanup();
    }
    public static void main(String[] args)throws Exception{
        ServiceManager.eventDispatcher=task->{if(queue)ui.add(task);else task.run();};
        ServiceManager.timerManager=(name,delay,repeat,task,invoker)->new de.vw.mib.timer.Timer(){
            public void start(){tick=task;}public void stop(){}public void setRunnable(Runnable next,de.vw.mib.timer.Invoker ignored){}
        };
        if(args[0].equals("consumers"))consumers();
        else if(args[0].equals("completion"))completion();
        else if(args[0].equals("lifecycle"))lifecycle();
        else retry();
        System.out.println("PASS renderer observes factory source "+args[0]);
    }
}
'''


@unittest.skipUnless(JDK and (Path(JDK) / 'bin/javac').is_file(), 'Set DAYNIGHT_TEST_JDK')
class ThemeControllerTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.temporary = tempfile.TemporaryDirectory(prefix='daynight-render-controller-')
        cls.root = Path(cls.temporary.name)
        sources = []
        for relative, body in STUBS.items():
            path = cls.root / relative
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text('package ' + relative.rsplit('/', 1)[0].replace('/', '.') + ';\n' + body)
            sources.append(str(path))
        harness = cls.root / 'ThemeHarness.java'
        harness.write_text(HARNESS)
        result = subprocess.run([str(Path(JDK) / 'bin/javac'), '--release', '8', '-d', str(cls.root),
                                 *sources, str(ROOT / 'attach/java/ThemeController.java'), str(harness)],
                                capture_output=True, text=True)
        if result.returncode:
            raise AssertionError(result.stdout + result.stderr)

    @classmethod
    def tearDownClass(cls):
        cls.temporary.cleanup()

    def scenario(self, name):
        result = subprocess.run([str(Path(JDK) / 'bin/java'), '-cp', str(self.root), 'ThemeHarness', name],
                                capture_output=True, text=True, timeout=15)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)

    def test_every_factory_consumer_receives_committed_themes(self):
        self.scenario('consumers')

    def test_render_completion_and_hot_configuration(self):
        self.scenario('completion')

    def test_late_callbacks_cannot_replay_after_removal(self):
        self.scenario('lifecycle')

    def test_cleanup_can_retry_before_restart(self):
        self.scenario('retry')
