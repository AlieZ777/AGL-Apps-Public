package lab.daynight.bridge.v1;

import java.util.LinkedHashMap;
import java.util.Map;
import java.util.concurrent.Callable;

/** Fixed ABI shared by all builds in one skin loader. Never wait on HMI threads under this lock. */
public final class RuntimeRegistry {
    public static final int PROTOCOL = 1;
    public static final String ABI = "daynight-registry-v1-20261201";
    private static String build = "", bundle = "", owner = "", state = "ORIGINAL";
    private static long generation;
    private static boolean removing;
    private static Callable<Void> cleanup, health;
    private static final Map<String, String> bundles = new LinkedHashMap<>();

    private RuntimeRegistry() {}

    public static synchronized long claim(String nextBuild, String nextBundle, String session) {
        String previous = bundles.get(nextBuild);
        if (previous != null && !previous.equals(nextBundle))
            throw new IllegalStateException("BUNDLE_ID_MISMATCH: namespace has different class bytes");
        if (removing || !"ORIGINAL".equals(state))
            throw new IllegalStateException("RUNTIME_BUSY: " + state + " owner=" + build);
        bundles.put(nextBuild, nextBundle);
        build = nextBuild;
        bundle = nextBundle;
        owner = session;
        cleanup = health = null;
        state = "INSTALLING";
        return ++generation;
    }

    public static synchronized void transition(String session, long expected, String next) {
        requireOwner(session, expected);
        boolean valid = ("INSTALLED".equals(next) && "INSTALLING".equals(state))
            || ("RESTORING".equals(next) && !"ORIGINAL".equals(state))
            || ("ORIGINAL".equals(next) && "RESTORING".equals(state))
            || ("RECOVERY_REQUIRED".equals(next) && "RESTORING".equals(state));
        if (!valid) throw new IllegalStateException("Invalid runtime transition " + state + " -> " + next);
        state = next;
        if ("ORIGINAL".equals(next)) cleanup = health = null;
    }

    public static synchronized void register(String session, long expected, Callable<Void> remove, Callable<Void> check) {
        requireOwner(session, expected);
        if (!"INSTALLING".equals(state) || cleanup != null)
            throw new IllegalStateException("Runtime callbacks are already registered");
        cleanup = remove;
        health = check;
    }

    public static void remove(String session) throws Exception {
        Callable<Void> task;
        synchronized (RuntimeRegistry.class) {
            if (!owner.equals(session)) throw new IllegalStateException("OWNER_MISMATCH: cleanup belongs to another session");
            if ("ORIGINAL".equals(state)) return;
            task = cleanup;
            if (task == null) throw new IllegalStateException("CLEANUP_INCOMPLETE: runtime cleanup is not registered");
            if (removing) throw new IllegalStateException("RUNTIME_BUSY: cleanup is already running");
            removing = true;
        }
        try { task.call(); }
        finally { synchronized (RuntimeRegistry.class) { removing = false; } }
    }

    public static void check() throws Exception {
        Callable<Void> task;
        synchronized (RuntimeRegistry.class) { task = "INSTALLED".equals(state) ? health : null; }
        if (task != null) task.call();
    }

    public static synchronized void requireOwner(String session, long expected) {
        if (session.isEmpty() || !owner.equals(session) || expected != generation)
            throw new IllegalStateException("OWNER_MISMATCH: request belongs to another runtime session");
    }

    public static synchronized Map<String, String> snapshot() {
        Map<String, String> result = new LinkedHashMap<>();
        result.put("namespace_id", build);
        result.put("bundle_sha256", bundle);
        result.put("session_id", owner);
        result.put("state", state);
        result.put("generation", Long.toString(generation));
        return result;
    }
}
