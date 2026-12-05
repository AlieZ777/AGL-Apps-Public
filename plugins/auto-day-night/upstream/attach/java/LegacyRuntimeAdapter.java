package lab.daynight.attach;

import java.lang.instrument.Instrumentation;
import java.lang.reflect.Field;
import java.util.*;
import java.util.concurrent.atomic.AtomicLong;

/** Read-only compatibility audit of the exact published 0.2.0/0.2.1 runtime layouts. */
final class LegacyRuntimeAdapter {
    private static final Set<String> AGENTS = new HashSet<>(Arrays.asList(
        "lab.daynight.attach.v3079d828a620.DayNightAgent", "lab.daynight.attach.v1c8862e0a0d2.DayNightAgent",
        "lab.daynight.attach.vccf2bb76f0cb.DayNightAgent", "lab.daynight.attach.vb09582099572.DayNightAgent",
        "lab.daynight.attach.vb7f6f8222606.DayNightAgent", "lab.daynight.attach.v5dc3bf75b136.DayNightAgent"));

    static void check(Instrumentation inst, ClassLoader loader, String prefix) throws Exception {
        Map<String, Class<?>> helpers = new HashMap<>();
        List<Class<?>> agents = new ArrayList<>();
        for (Class<?> type : inst.getAllLoadedClasses()) {
            if (AGENTS.contains(type.getName())) agents.add(type);
            if (type.getClassLoader() == loader && type.getName().startsWith(prefix))
                helpers.put(type.getSimpleName(), type);
        }
        Class<?> runtime = helpers.get("RuntimeViews");
        if (runtime == null && !helpers.containsKey("DayNightSelection")) return;
        int owners = 0;
        for (Class<?> agent : agents) {
            Object session = field(agent, "session");
            if (!"ORIGINAL".equals(String.valueOf(field(session.getClass(), session, "state"))))
                throw new IllegalStateException("LEGACY_RUNTIME_ACTIVE: stop the old plugin before upgrading");
            if (field(agent, "runtimeViews") == runtime && runtime != null) owners++;
        }
        if (runtime == null || owners != 1)
            throw new IllegalStateException("LEGACY_RUNTIME_UNVERIFIED: helper=" + runtime + " owners=" + owners + " agents=" + agents + "; restart HMI");
        empty(runtime, "heights", "revealedRows", "dataSets");
        absent(runtime, "monitor");
        Class<?> menu = required(helpers, "DayNightSelection");
        absent(menu, "timer", "pending");
        empty(menu, "listeners", "views");
        // The old ABI has no in-flight write counter. A corrected manual write may
        // still complete after remove; do not guess that an ASL queue barrier drains it.
        if (((AtomicLong) field(menu, "attemptedClick")).get() != 0)
            throw new IllegalStateException("LEGACY_RUNTIME_UNVERIFIED: legacy mode write completion unknown; restart HMI");
        Class<?> theme = required(helpers, "ThemeController");
        absent(theme, "original", "projection", "observer", "monitor");
        empty(theme, "receivers");
        if (Boolean.TRUE.equals(field(theme, "running")) || Boolean.TRUE.equals(field(theme, "rendererStarted")))
            throw new IllegalStateException("LEGACY_RUNTIME_ACTIVE: theme is still running");
        if (helpers.containsKey("MapTheme")) absent(theme, "mapTheme", "mapCleanup");
        absent(required(helpers, "ThemeTransition"), "desktop", "screen", "wrapper", "timer", "completed");
    }

    private static Class<?> required(Map<String, Class<?>> types, String name) {
        Class<?> type = types.get(name);
        if (type == null) throw new IllegalStateException("LEGACY_RUNTIME_UNVERIFIED: incomplete helper " + name);
        return type;
    }

    private static void absent(Class<?> type, String... names) throws Exception {
        for (String name : names) if (field(type, name) != null)
            throw new IllegalStateException("CLEANUP_INCOMPLETE: legacy " + type.getSimpleName() + "." + name);
    }

    private static void empty(Class<?> type, String... names) throws Exception {
        for (String name : names) {
            Object value = field(type, name);
            if (!(value instanceof Map ? ((Map<?, ?>) value).isEmpty() : value instanceof Collection && ((Collection<?>) value).isEmpty()))
                throw new IllegalStateException("CLEANUP_INCOMPLETE: legacy " + type.getSimpleName() + "." + name);
        }
    }

    private static Object field(Class<?> type, String name) throws Exception { return field(type, null, name); }
    private static Object field(Class<?> type, Object target, String name) throws Exception {
        Field field = type.getDeclaredField(name);
        field.setAccessible(true);
        return field.get(target);
    }
}
