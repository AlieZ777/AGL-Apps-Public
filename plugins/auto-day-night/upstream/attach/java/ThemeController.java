package generated.de.vw.mib.appui.controlcenter.internal.view;

import de.vw.mib.configuration.SkinInformationReceiver;
import de.vw.mib.configuration.SkinInformationService;
import de.vw.mib.configuration.internal.DefaultSkinInformationReceiver;
import de.vw.mib.timer.Timer;
import de.vw.mib.widgets.internal.ServiceManager;

/** Renders committed factory themes. The ASL source owns the cooldown decision. */
public final class ThemeController {
    private static SkinInformationService original;
    private static SkinInformationReceiver observer;
    private static SystemTheme source;
    private static volatile SystemTheme cleanup;
    private static Timer monitor;
    private static int transitionMS = 500;
    private static long cooldownMS = 180000;
    private static long epoch, lastRenderToken = -1;
    private static boolean running, rendererStarted;
    private static Throwable failure;

    private ThemeController() {}

    public static void configure(int durationMS, long delayMS) {
        if (durationMS != 0 && durationMS != 200 && durationMS != 300 && durationMS != 500 && durationMS != 800)
            throw new IllegalArgumentException("Unsupported theme transition duration");
        if (delayMS < 0 || delayMS > 3600000 || delayMS % 30000 != 0)
            throw new IllegalArgumentException("Unsupported theme cooldown");
        transitionMS = durationMS;
        cooldownMS = delayMS;
        if (source != null) source.configure(durationMS, delayMS);
    }

    public static void start(Object desktop) throws Exception {
        if (running) return;
        if (original != null || cleanup != null) throw new IllegalStateException("Theme cleanup must finish before restart");
        if (ServiceManager.skinInformationService == null || ServiceManager.eventDispatcher == null
                || ServiceManager.timerManager == null)
            throw new IllegalStateException("Factory theme services unavailable");
        failure = null;
        original = ServiceManager.skinInformationService;
        int mode = checkedMode(original.getCurrentSkinMode());
        source = new SystemTheme(mode, transitionMS, cooldownMS);
        lastRenderToken = -1;
        final long installedEpoch = ++epoch;
        running = true;
        observer = new DefaultSkinInformationReceiver() {
            @Override public void receiveCurrentSkinMode(final int next) {
                ServiceManager.eventDispatcher.invoke(() -> {
                    if (!running || epoch != installedEpoch) return;
                    try { render(checkedMode(next), installedEpoch); }
                    catch (RuntimeException | LinkageError error) { failure = error; }
                });
            }
        };
        original.addSkinInformationReceiver(observer);
        rendererStarted = true;
        ThemeTransition.start(desktop);
        source.start();
        monitor = ServiceManager.timerManager.createTimer("BetterMebDayNightTheme", 100, true, () -> {
            if (!running || epoch != installedEpoch || failure != null) return;
            try {
                check();
                source.poll();
            } catch (RuntimeException | LinkageError error) { failure = error; }
        }, ServiceManager.eventDispatcher);
        monitor.start();
    }

    private static void render(int mode, long installedEpoch) {
        final SystemTheme current = source;
        final long token = current.renderToken(mode);
        if (token < 0 || token == lastRenderToken) return;
        lastRenderToken = token;
        ThemeTransition.apply(mode, transitionMS, () -> {
            if (running && epoch == installedEpoch && source == current)
                current.onRendered(mode, token);
        });
    }

    public static void awaitSourceReady() throws Exception {
        SystemTheme current = source;
        if (current == null) throw new IllegalStateException("Global day/night source is unavailable");
        current.awaitStarted();
    }

    public static void awaitSourceCleanup() throws Exception {
        SystemTheme pending = cleanup;
        if (pending == null) return;
        pending.awaitStopped();
        if (cleanup == pending) cleanup = null;
    }

    public static void check() {
        if (failure != null) throw new IllegalStateException("Day/night renderer failed", failure);
        if (running && ServiceManager.skinInformationService != original)
            throw new IllegalStateException("Factory skin service ownership changed");
        if (source != null) source.check();
        if (rendererStarted) {
            try { ThemeTransition.check(); }
            catch (Exception error) { throw new IllegalStateException("Theme renderer check failed", error); }
        }
    }

    public static void stop() throws Exception {
        running = false;
        epoch++;
        Throwable error = null;
        if (source != null) {
            cleanup = source;
            source = null;
        }
        if (cleanup != null) {
            try { cleanup.stop(); }
            catch (Throwable problem) { error = problem; }
        }
        if (monitor != null) {
            try { monitor.stop(); monitor = null; }
            catch (Throwable problem) { error = combine(error, problem); }
        }
        if (observer != null) {
            try { original.removeSkinInformationReceiver(observer); observer = null; }
            catch (Throwable problem) { error = combine(error, problem); }
        }
        if (rendererStarted) {
            try { ThemeTransition.stop(); rendererStarted = false; }
            catch (Throwable problem) { error = combine(error, problem); }
        }
        if (error != null) throw new Exception("Theme cleanup incomplete", error);
        original = null;
        failure = null;
    }

    private static int checkedMode(int mode) {
        if (mode != 0 && mode != 1) throw new IllegalArgumentException("Invalid factory theme mode: " + mode);
        return mode;
    }

    private static Throwable combine(Throwable previous, Throwable error) {
        if (previous == null) return error;
        previous.addSuppressed(error);
        return previous;
    }
}
