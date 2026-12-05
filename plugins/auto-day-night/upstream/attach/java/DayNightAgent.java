package lab.daynight.attach;

import java.io.*;
import java.lang.instrument.*;
import java.lang.management.ManagementFactory;
import java.lang.reflect.*;
import java.net.*;
import java.nio.file.*;
import java.security.*;
import java.util.*;
import java.util.jar.*;

/** Java 8 agent owning the menu runtime and one verified system source hook. */
public final class DayNightAgent {
    private static String helperPrefix;
    private static Instrumentation instrumentation;
    private static ClassLoader viewLoader;
    private static Class<?> runtimeViews;
    private static final PatchSession session = new PatchSession();
    private static int lastRefreshCount;
    private static int transitionMS = 500;
    private static long cooldownMS = 180000;
    private static Class<?> registry;
    private static String namespace = "", helperDigest = "", owner = "";
    private static long generation;
    private static volatile boolean claimed;
    private static Path helperJar;


    public static synchronized void agentmain(String options, Instrumentation inst) throws Exception {
        try (AgentRequest request = AgentRequest.open(options)) {
            instrumentation = inst;
            Throwable failure = null;
            try {
                if (registry == null) {
                    for (Class<?> type : inst.getAllLoadedClasses()) {
                        if (!"lab.daynight.bridge.v1.RuntimeRegistry".equals(type.getName())) continue;
                        if (registry != null && registry != type) throw new SecurityException("Multiple day/night registries");
                        registry = type;
                    }
                }
                if (!request.session.isEmpty() && claimed && !request.session.equals(owner))
                    throw new IllegalStateException("OWNER_MISMATCH: stale manager session");
                if ("install".equals(request.action)) install(request);
                else if ("configure".equals(request.action)) configure(request);
                else if ("remove".equals(request.action)) {
                    if (registry != null && (claimed || !request.session.isEmpty())) {
                        Map<?, ?> current = (Map<?, ?>) registry.getMethod("snapshot").invoke(null);
                        if (claimed || request.session.equals(current.get("session_id")) || !"ORIGINAL".equals(current.get("state")))
                            registry.getMethod("remove", String.class).invoke(null, request.session.isEmpty() ? owner : request.session);
                    }
                    else {
                        if (!claimed && request.session.isEmpty()) auditLegacyRemoval();
                        remove();
                    }
                }
                else if (registry != null) registry.getMethod("check").invoke(null);
            } catch (Throwable error) { failure = error; }
            try { request.write(resultJson(failure == null, request, failure)); }
            catch (Exception reportError) {
                if (failure == null) throw reportError;
                failure.addSuppressed(reportError);
            }
            if (failure instanceof Error) throw (Error)failure;
            if (failure instanceof Exception) throw (Exception)failure;
            if (failure != null) throw new RuntimeException(failure);
        }
    }

    private static void install(AgentRequest request) throws Exception {
        session.requireInstallable();
        if (claimed && !session.installed()) throw new IllegalStateException("CLEANUP_INCOMPLETE: remove previous session first");
        if (session.installed()) return;
        final Properties pins = new Properties();
        try (InputStream in = resource("pins.properties")) { pins.load(in); }
        List<String> names = new ArrayList<String>(pins.stringPropertyNames());
        Collections.sort(names);
        if (names.isEmpty()) throw new SecurityException("Empty patch target set");
        Class<?> root = null;
        for (Class<?> type : instrumentation.getAllLoadedClasses()) {
            if (names.contains(type.getName())) {
                if (root != null && root.getClassLoader() != type.getClassLoader())
                    throw new SecurityException("Multiple target skin class loaders");
                root = type;
            }
        }
        if (root == null) throw new IllegalStateException("Open the original control center before attaching");
        Properties firmware = new Properties();
        try (InputStream in = resource("firmware.properties")) { firmware.load(in); }
        if (names.size() != Integer.parseInt(firmware.getProperty("target.count")))
            throw new SecurityException("Target count differs from selected version");
        helperPrefix = firmware.getProperty("helper.prefix");
        viewLoader = root.getClassLoader();
        URL viewSource = classLocation(root);
        verifyFile(viewSource, firmware.getProperty("view.sha256"));
        Class<?> hmi = Class.forName("de.vw.mib.MIBMain", false, viewLoader);
        verifyFile(classLocation(hmi), firmware.getProperty("hmi.sha256"));
        for (String name : names) {
            Class<?> type = Class.forName(name, false, viewLoader);
            byte[] disk = read(type.getResourceAsStream("/" + name.replace('.', '/') + ".class"));
            if (!sha(disk).equals(pins.getProperty(name))) throw new SecurityException("Unknown target class: " + name);
        }
        loadHelpers();
        onUI(() -> LegacyRuntimeAdapter.check(instrumentation, viewLoader, firmware.getProperty("target.prefix")));
        String nextOwner = request.session.isEmpty() ? UUID.randomUUID().toString().replace("-", "") : request.session;
        long nextGeneration = ((Long) registry.getMethod("claim", String.class, String.class, String.class)
            .invoke(null, namespace, helperDigest, nextOwner)).longValue();
        owner = nextOwner;
        generation = nextGeneration;
        claimed = true;
        registry.getMethod("register", String.class, long.class, java.util.concurrent.Callable.class, java.util.concurrent.Callable.class)
            .invoke(null, owner, generation,
                (java.util.concurrent.Callable<Void>) () -> { remove(); return null; },
                (java.util.concurrent.Callable<Void>) () -> {
                    SourceHook.check();
                    onUI(() -> runtimeViews.getMethod("checkMonitor").invoke(null));
                    return null;
                });
        try {
            Class<?> source = Class.forName("de.vw.mib.asl.internal.system.AslTargetSystemGeneral", false, viewLoader);
            SourceHook.install(instrumentation, helperJar, source.getClassLoader(), owner);
            onUI(() -> {
                applySettings(request);
                session.install(changes());
            });
            runtimeViews.getMethod("awaitSourceReady").invoke(null);
            SourceHook.check();
            onUI(() -> runtimeViews.getMethod("checkMonitor").invoke(null));
            transition("INSTALLED");
        } catch (Throwable error) {
            try { remove(); } catch (Throwable recovery) { error.addSuppressed(recovery); }
            if (error instanceof Error) throw (Error) error;
            if (error instanceof Exception) throw (Exception) error;
            throw new RuntimeException(error);
        }
        System.out.println("DAYNIGHT_ATTACH installed liveNodes=" + lastRefreshCount);
    }

    private static void configure(AgentRequest request) throws Exception {
        if (!session.installed() || !claimed) throw new IllegalStateException("Day/night plugin is not installed");
        onUI(() -> {
            Map<?, ?> current = (Map<?, ?>) registry.getMethod("snapshot").invoke(null);
            if (!"INSTALLED".equals(current.get("state")) || !owner.equals(current.get("session_id")))
                throw new IllegalStateException("OWNER_MISMATCH: runtime is stopping or has changed");
            applySettings(request);
        });
    }

    private static void applySettings(AgentRequest request) throws Exception {
        runtimeViews.getMethod("configure", int.class, long.class).invoke(null, request.transitionMS, request.cooldownMS);
        transitionMS = request.transitionMS;
        cooldownMS = request.cooldownMS;
    }

    private static PatchSession.Changes changes() {
        return new PatchSession.Changes() {
            public void apply() throws Exception { lastRefreshCount = refresh(true); }
            public void restore() throws Exception { lastRefreshCount = refresh(false); }
        };
    }

    private static void auditLegacyRemoval() throws Exception {
        // An old disk record never authorizes removing a newer or unmanaged runtime.
        Properties pins = new Properties();
        try (InputStream in = resource("pins.properties")) { pins.load(in); }
        for (Class<?> type : instrumentation.getAllLoadedClasses()) {
            if (pins.containsKey(type.getName())) { viewLoader = type.getClassLoader(); break; }
        }
        if (viewLoader == null) return;
        Properties firmware = new Properties();
        try (InputStream in = resource("firmware.properties")) { firmware.load(in); }
        onUI(() -> LegacyRuntimeAdapter.check(instrumentation, viewLoader, firmware.getProperty("target.prefix")));
    }

    private static void transition(String next) throws Exception {
        registry.getMethod("transition", String.class, long.class, String.class).invoke(null, owner, generation, next);
    }

    private static void remove() throws Exception {
        if (!claimed) return;
        transition("RESTORING");
        try {
            // Include ASL completion in the transaction even after UI rollback reached ORIGINAL.
            onUI(() -> {
                if (!session.original()) session.remove(changes());
                else runtimeViews.getMethod("refresh", boolean.class).invoke(null, false);
            });
            runtimeViews.getMethod("awaitSourceCleanup").invoke(null);
            SourceHook.remove(owner);
            runtimeViews.getMethod("awaitQuiescent").invoke(null);
            transition("ORIGINAL");
            claimed = false;
        } catch (Throwable error) {
            try { transition("RECOVERY_REQUIRED"); } catch (Throwable report) { error.addSuppressed(report); }
            if (error instanceof Error) throw (Error)error;
            if (error instanceof Exception) throw (Exception)error;
            throw new RuntimeException(error);
        }
    }

    private static void loadHelpers() throws Exception {
        Path self = Paths.get(DayNightAgent.class.getProtectionDomain().getCodeSource().getLocation().toURI());
        Path helper = self.resolveSibling("daynight-helpers.jar");
        helperJar = helper;
        Properties meta = new Properties();
        try (InputStream in = resource("bundle.properties")) { meta.load(in); }
        helperDigest = meta.getProperty("helpers.sha256");
        Properties firmware = new Properties();
        try (InputStream in = resource("firmware.properties")) { firmware.load(in); }
        namespace = firmware.getProperty("namespace.id");
        if (!sha(Files.readAllBytes(helper)).equals(helperDigest))
            throw new SecurityException("Helper JAR hash mismatch");
        if (viewLoader == null) throw new SecurityException("Unsupported bootstrap skin loader");
        synchronized (viewLoader) {
            Method define = ClassLoader.class.getDeclaredMethod("defineClass", String.class, byte[].class, int.class, int.class);
            define.setAccessible(true);
            try (JarFile jar = new JarFile(helper.toFile())) {
                List<String> entries = Collections.list(jar.entries()).stream()
                    .filter(e -> e.getName().endsWith(".class")).map(JarEntry::getName)
                    .sorted().collect(java.util.stream.Collectors.toList());
                for (String entry : entries) {
                    // The source class lives above the skin loader and must resolve its bridge there.
                    if (entry.startsWith("lab/daynight/bridge/v2/")) continue;
                    String name = entry.replace('/', '.').replace(".class", "");
                    try { Class.forName(name, false, viewLoader); }
                    catch (ClassNotFoundException missing) {
                        byte[] bytes = read(jar.getInputStream(jar.getJarEntry(entry)));
                        define.invoke(viewLoader, name, bytes, 0, bytes.length);
                    }
                }
            }
            registry = Class.forName("lab.daynight.bridge.v1.RuntimeRegistry", true, viewLoader);
            if (registry.getClassLoader() != viewLoader || !"daynight-registry-v1-20261201".equals(registry.getField("ABI").get(null)))
                throw new SecurityException("PROTOCOL_MISMATCH: incompatible runtime bridge");
        }
        runtimeViews = Class.forName(helperPrefix + "RuntimeViews", true, viewLoader);
    }

    private static int refresh(boolean apply) throws Exception {
        try { return ((Integer) runtimeViews.getMethod("refresh", boolean.class).invoke(null, apply)).intValue(); }
        catch (InvocationTargetException error) { throw new Exception(error.getCause()); }
    }

    private static void onUI(UiExecutor.Work work) throws Exception {
        Class<?> services = Class.forName("de.vw.mib.widgets.internal.ServiceManager", false, viewLoader);
        final Object dispatcher = services.getField("eventDispatcher").get(null);
        if (dispatcher == null) throw new IllegalStateException("HMI UI dispatcher unavailable");
        final Class<?> invoker = Class.forName("de.vw.mib.timer.Invoker", false, viewLoader);
        UiExecutor.execute(new UiExecutor.Dispatcher() {
            public void invoke(Runnable task) throws Exception {
                invoker.getMethod("invoke", Runnable.class).invoke(dispatcher, task);
            }
        }, work, 15000);
    }

    private static void verifyFile(URL url, String expected) throws Exception {
        if (url == null || !"file".equals(url.getProtocol())) throw new SecurityException("Expected local firmware JAR");
        if (!sha(Files.readAllBytes(Paths.get(url.toURI()))).equals(expected)) throw new SecurityException("Unsupported firmware JAR: " + url);
    }
    private static URL classLocation(Class<?> type) throws Exception {
        CodeSource source = type.getProtectionDomain().getCodeSource();
        if (source != null) return source.getLocation();
        URL resource = type.getResource("/" + type.getName().replace('.', '/') + ".class");
        if (resource == null || !"jar".equals(resource.getProtocol()))
            throw new SecurityException("Cannot verify original class source: " + type.getName());
        return ((JarURLConnection)resource.openConnection()).getJarFileURL();
    }
    private static InputStream resource(String name) throws IOException {
        try {
            Path self = Paths.get(DayNightAgent.class.getProtectionDomain().getCodeSource().getLocation().toURI());
            try (JarFile jar = new JarFile(self.toFile())) {
                JarEntry entry = jar.getJarEntry(name);
                if (entry == null) throw new FileNotFoundException(name);
                return new ByteArrayInputStream(read(jar.getInputStream(entry)));
            }
        } catch (URISyntaxException error) { throw new IOException(error); }
    }
    private static byte[] read(InputStream input) throws IOException {
        if (input == null) throw new FileNotFoundException("Missing class bytes");
        try (InputStream in = input; ByteArrayOutputStream out = new ByteArrayOutputStream()) {
            byte[] block = new byte[16384]; int count;
            while ((count = in.read(block)) != -1) out.write(block, 0, count);
            return out.toByteArray();
        }
    }
    private static String sha(byte[] bytes) throws Exception {
        StringBuilder result = new StringBuilder();
        for (byte b : MessageDigest.getInstance("SHA-256").digest(bytes)) result.append(String.format("%02x", b & 255));
        return result.toString();
    }
    private static String describe(Throwable failure) {
        StringBuilder out = new StringBuilder();
        appendFailure(failure, out, Collections.newSetFromMap(new IdentityHashMap<Throwable, Boolean>()));
        return out.toString();
    }

    private static void appendFailure(Throwable error, StringBuilder out, Set<Throwable> seen) {
        if (error == null || !seen.add(error)) return;
        out.append(error.toString());
        if (error.getCause() != null) { out.append(" caused by "); appendFailure(error.getCause(), out, seen); }
        for (Throwable suppressed : error.getSuppressed()) { out.append("; cleanup: "); appendFailure(suppressed, out, seen); }
    }

    private static String errorCode(Throwable error) {
        if (error == null) return "null";
        String detail = describe(error);
        for (String code : new String[]{"LEGACY_RUNTIME_ACTIVE", "LEGACY_RUNTIME_UNVERIFIED", "RUNTIME_BUSY",
                "OWNER_MISMATCH", "PROTOCOL_MISMATCH", "BUNDLE_ID_MISMATCH", "CLEANUP_INCOMPLETE", "SOURCE_HOOK_UNAVAILABLE"})
            if (detail.contains(code)) return AgentRequest.quote(code);
        return AgentRequest.quote("RUNTIME_FAILURE");
    }

    private static String resultJson(boolean ok, AgentRequest request, Throwable failure) throws Exception {
        Map<?, ?> snapshot = registry == null ? Collections.emptyMap()
            : (Map<?, ?>) registry.getMethod("snapshot").invoke(null);
        String state = (String) snapshot.get("state");
        if (state == null) state = session.state().name();
        String reportedOwner = (String) snapshot.get("session_id");
        String reportedNamespace = (String) snapshot.get("namespace_id");
        long reportedGeneration = snapshot.containsKey("generation") ? Long.parseLong((String)snapshot.get("generation")) : 0;
        // A failed admission has no runtime resources, but still acknowledges its manager's cleanup token.
        if (!claimed && "ORIGINAL".equals(state) && !request.session.isEmpty() && !request.session.equals(reportedOwner)) {
            reportedOwner = request.session;
            reportedGeneration = 0;
        }
        if (reportedOwner == null) reportedOwner = request.session;
        if (reportedNamespace == null || reportedNamespace.isEmpty()) reportedNamespace = namespace;
        return "{\"ok\":" + ok + ",\"action\":" + AgentRequest.quote(request.action)
            + ",\"installed\":" + "INSTALLED".equals(state) + ",\"state\":" + AgentRequest.quote(state)
            + ",\"runtime\":" + AgentRequest.quote(ManagementFactory.getRuntimeMXBean().getName())
            + ",\"start_time_ms\":" + ManagementFactory.getRuntimeMXBean().getStartTime()
            + ",\"redefine_supported\":" + instrumentation.isRedefineClassesSupported()
            + ",\"retransform_supported\":" + instrumentation.isRetransformClassesSupported()
            + ",\"view_loader\":" + AgentRequest.quote(viewLoader == null ? "bootstrap" : viewLoader.getClass().getName())
            + ",\"protocol_version\":1,\"namespace_id\":" + AgentRequest.quote(reportedNamespace)
            + ",\"session_id\":" + AgentRequest.quote(reportedOwner)
            + ",\"generation\":" + reportedGeneration
            + ",\"bundle_sha256\":" + AgentRequest.quote(snapshot.get("bundle_sha256") == null ? helperDigest : (String)snapshot.get("bundle_sha256"))
            + ",\"error_code\":" + errorCode(failure)
            + ",\"cleanup_complete\":" + (failure == null && "ORIGINAL".equals(state))
            + ",\"live_nodes\":" + lastRefreshCount
            + ",\"transition_ms\":" + transitionMS + ",\"cooldown_ms\":" + cooldownMS + ",\"error\":"
            + (failure == null ? "null" : AgentRequest.quote(describe(failure))) + "}\n";
    }
}
