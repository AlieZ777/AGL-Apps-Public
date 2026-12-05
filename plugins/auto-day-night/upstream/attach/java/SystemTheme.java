package generated.de.vw.mib.appui.controlcenter.internal.view;

import de.vw.mib.asl.framework.internal.framework.ServiceManager;
import java.lang.reflect.Field;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.function.BiFunction;

/** ASL-thread gate applied before the factory publishes its effective day/night values. */
public final class SystemTheme {
    private static final String BRIDGE = "lab.daynight.bridge.v2.GlobalThemeBridge";
    private String owner;
    private final CompletableFuture<Void> started = new CompletableFuture<>();
    private CompletableFuture<Void> stopped;
    private final AtomicBoolean pollQueued = new AtomicBoolean();
    private volatile boolean active;
    private volatile long epoch;
    private volatile int committedMode;
    private volatile long commitToken;
    private volatile Settings settings;
    private volatile Throwable failure;
    private Object target;
    private Method updateSystem, updateMap, removeFilter;
    private Field requestedSystem, requestedMap;
    private boolean registered, restorePending, changing, hasCompleted;
    private int latestDesired, lastRequested;
    private long lastCompleted;

    private static final class Settings {
        final long cooldownMS;

        Settings(int transitionMS, long cooldownMS) {
            if (transitionMS != 0 && transitionMS != 200 && transitionMS != 300
                    && transitionMS != 500 && transitionMS != 800)
                throw new IllegalArgumentException("Unsupported theme transition duration");
            if (cooldownMS < 0) throw new IllegalArgumentException("Negative theme cooldown");
            this.cooldownMS = cooldownMS;
        }
    }

    public SystemTheme(int initialMode, int transitionMS, long cooldownMS) {
        if (initialMode != 0 && initialMode != 1) throw new IllegalArgumentException("Invalid initial theme");
        committedMode = initialMode;
        settings = new Settings(transitionMS, cooldownMS);
    }

    public synchronized void start() {
        if (active) return;
        if (started.isDone() || stopped != null) throw new IllegalStateException("Theme source instance already used");
        active = true;
        final long expectedEpoch = ++epoch;
        enqueue(() -> initialize(expectedEpoch));
    }

    private void initialize(long expectedEpoch) {
        if (!current(expectedEpoch)) {
            started.completeExceptionally(new IllegalStateException("Theme source start cancelled"));
            return;
        }
        try {
            ClassLoader loader = SystemTheme.class.getClassLoader();
            Class<?> accessor = Class.forName("de.vw.mib.asl.internal.system.SystemAccessor", false, loader);
            target = accessor.getMethod("getGeneralTarget").invoke(null);
            if (target == null) throw new IllegalStateException("Factory system target is not running");
            Class<?> type = target.getClass();
            Field initialized = field(type, "jIE");
            if (!initialized.getBoolean(target)) throw new IllegalStateException("Factory day/night state is not initialized");
            committedMode = field(type, "jIz").getBoolean(target) ? 0 : 1;
            requestedSystem = field(type, "jIB");
            requestedMap = field(type, "jID");
            lastRequested = requestedSystem.getInt(target);
            if (lastRequested < 0 || lastRequested > 2) throw new IllegalStateException("Invalid saved day/night mode");
            latestDesired = committedMode;
            updateSystem = type.getDeclaredMethod("Oq", int.class);
            updateMap = type.getDeclaredMethod("Or", int.class);
            updateSystem.setAccessible(true);
            updateMap.setAccessible(true);
            Class<?> bridge = Class.forName(BRIDGE, false, type.getClassLoader());
            Class<?> registry = Class.forName("lab.daynight.bridge.v1.RuntimeRegistry", false, loader);
            Object snapshot = registry.getMethod("snapshot").invoke(null);
            Object session = ((Map<?, ?>) snapshot).get("session_id");
            if (!(session instanceof String) || ((String) session).isEmpty())
                throw new IllegalStateException("Factory theme source has no active runtime owner");
            owner = (String) session;
            Method setFilter = bridge.getMethod("setFilter", String.class, BiFunction.class);
            removeFilter = bridge.getMethod("removeFilter", String.class);
            if (!current(expectedEpoch)) {
                started.completeExceptionally(new IllegalStateException("Theme source start cancelled"));
                return;
            }
            BiFunction<Object, int[], Integer> filter = (instance, request) -> filter(expectedEpoch, instance, request);
            setFilter.invoke(null, owner, filter);
            registered = true;
            started.complete(null);
        } catch (Throwable error) {
            failure = unwrap(error);
            started.completeExceptionally(failure);
        }
    }

    private synchronized Integer filter(long expectedEpoch, Object instance, int[] request) {
        int desired = request[2];
        if (!current(expectedEpoch)) return desired;
        try {
            if (instance != target || request.length != 3 || (desired != 0 && desired != 1))
                throw new IllegalStateException("Unexpected factory theme source request");
            int kind = request[0], requested = request[1];
            if (kind == 1)
                return requested == 2 && requestedSystem.getInt(target) == 2 ? committedMode : desired;
            if (kind != 0 || requested < 0 || requested > 2)
                throw new IllegalStateException("Unexpected factory theme mode");
            lastRequested = requested;
            latestDesired = desired;
            if (desired == committedMode) return committedMode;
            if (requested == 2 && (changing || coolingDown())) return committedMode;
            committedMode = desired;
            commitToken++;
            changing = true;
            return desired;
        } catch (Throwable error) {
            failure = unwrap(error);
            return desired;
        }
    }

    public void configure(int transitionMS, long cooldownMS) {
        settings = new Settings(transitionMS, cooldownMS);
        poll();
    }

    /** Capture this value with the original skin notification before starting an animation. */
    public synchronized long renderToken(int mode) {
        long token = commitToken;
        return active && mode == committedMode ? token : -1;
    }

    public void onRendered(int mode, long token) {
        final long expectedEpoch = epoch;
        if (!active || token < 0) return;
        enqueue(() -> {
            if (!current(expectedEpoch) || mode != committedMode || token != commitToken || !changing) return;
            changing = false;
            hasCompleted = true;
            lastCompleted = System.nanoTime();
            reconcile();
        });
    }

    public void poll() {
        final long expectedEpoch = epoch;
        if (!active || !pollQueued.compareAndSet(false, true)) return;
        try {
            enqueue(() -> {
                pollQueued.set(false);
                if (current(expectedEpoch) && started.isDone() && !started.isCompletedExceptionally()) reconcile();
            });
        } catch (RuntimeException error) {
            pollQueued.set(false);
            throw error;
        }
    }

    private boolean coolingDown() {
        return hasCompleted && TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - lastCompleted) < settings.cooldownMS;
    }

    private void reconcile() {
        if (!active || failure != null || lastRequested != 2 || changing || coolingDown()
                || latestDesired == committedMode) return;
        try { replay(); }
        catch (Throwable error) { failure = unwrap(error); }
    }

    private void replay() throws ReflectiveOperationException {
        updateSystem.invoke(target, requestedSystem.getInt(target));
        updateMap.invoke(target, requestedMap.getInt(target));
    }

    public synchronized void stop() {
        active = false;
        epoch++;
        if (stopped != null && !stopped.isCompletedExceptionally()) return;
        final CompletableFuture<Void> completion = new CompletableFuture<>();
        stopped = completion;
        try {
            if (ServiceManager.aslThreadSwitch == null) throw new IllegalStateException("Factory ASL dispatcher unavailable");
            ServiceManager.aslThreadSwitch.enqueue(() -> {
                try {
                    if (registered) {
                        restorePending = true;
                        removeFilter.invoke(null, owner);
                        registered = false;
                    }
                    if (restorePending) {
                        replay();
                        restorePending = false;
                    }
                    started.completeExceptionally(new IllegalStateException("Theme source stopped before initialization"));
                    completion.complete(null);
                } catch (Throwable error) {
                    failure = unwrap(error);
                    completion.completeExceptionally(failure);
                }
            });
        } catch (Throwable error) {
            failure = unwrap(error);
            completion.completeExceptionally(failure);
        }
    }

    public void awaitStarted() throws Exception { await(started, "Factory theme source initialization"); }

    public void awaitStopped() throws Exception {
        CompletableFuture<Void> completion;
        synchronized (this) { completion = stopped; }
        if (completion == null) throw new IllegalStateException("Theme source stop was not requested");
        await(completion, "Factory theme source cleanup");
    }

    private static void await(CompletableFuture<Void> completion, String operation) throws Exception {
        try { completion.get(15, TimeUnit.SECONDS); }
        catch (ExecutionException error) { throw new Exception(operation + " failed", error.getCause()); }
        catch (TimeoutException error) { throw new Exception(operation + " timed out", error); }
        catch (InterruptedException error) {
            Thread.currentThread().interrupt();
            throw error;
        }
    }

    public void check() {
        if (failure != null) throw new IllegalStateException("Factory theme source failed", failure);
    }

    private void enqueue(Runnable work) {
        try {
            if (ServiceManager.aslThreadSwitch == null) throw new IllegalStateException("Factory ASL dispatcher unavailable");
            ServiceManager.aslThreadSwitch.enqueue(work);
        } catch (RuntimeException | LinkageError error) {
            failure = error;
            started.completeExceptionally(error);
            throw error;
        }
    }

    private boolean current(long expectedEpoch) { return active && epoch == expectedEpoch; }

    private static Field field(Class<?> type, String name) throws NoSuchFieldException {
        Field field = type.getDeclaredField(name);
        field.setAccessible(true);
        return field;
    }

    private static Throwable unwrap(Throwable error) {
        return error instanceof InvocationTargetException && error.getCause() != null ? error.getCause() : error;
    }
}
