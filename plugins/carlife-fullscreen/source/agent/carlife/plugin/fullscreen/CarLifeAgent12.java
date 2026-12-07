package carlife.plugin.fullscreen.v012;

import java.io.File;
import java.io.FileWriter;
import java.io.InputStream;
import java.lang.instrument.Instrumentation;
import java.lang.reflect.Array;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.net.JarURLConnection;
import java.net.URL;
import java.security.MessageDigest;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Properties;
import java.util.concurrent.Callable;
import java.util.concurrent.FutureTask;
import java.util.concurrent.TimeUnit;

/** Reflection-only Java 8 agent: no dependency on a particular firmware's classes. */
public final class CarLifeAgent12 {
    private static Object dispatcher;
    private static Object context;
    private static Thread monitor;
    private static volatile long generation;
    private static boolean applied;
    private static Object appliedScreen;
    private static long pendingSince;
    private static final List<Bounds> saved = new ArrayList<Bounds>();
    private static Object sidebar;
    private static boolean sidebarVisible;

    private CarLifeAgent12() { }

    public static synchronized void agentmain(String args, Instrumentation inst) throws Exception {
        String action = "monitor", status = null;
        if (args != null) for (String pair : args.split(";")) {
            int at = pair.indexOf('=');
            if (at > 0) {
                if ("action".equals(pair.substring(0, at))) action = pair.substring(at + 1);
                if ("status".equals(pair.substring(0, at))) status = pair.substring(at + 1);
            }
        }
        if (status == null) throw new IllegalArgumentException("status path required");
        String result;
        try {
            if (dispatcher == null || context == null) discover(inst);
            if ("restore".equals(action)) {
                generation++;
                if (monitor != null) monitor.interrupt();
                monitor = null;
                ui(new Callable<Object>() { public Object call() throws Exception { restore(); return null; } });
                result = "restored=true\n";
            } else if ("monitor".equals(action)) {
                ui(new Callable<Object>() { public Object call() throws Exception { screen(); return null; } });
                if (monitor == null || !monitor.isAlive()) {
                    final long session = ++generation;
                    final String statusPath = status;
                    monitor = new Thread(new Runnable() {
                        public void run() { monitorLoop(session, statusPath); }
                    }, "CarLifeFullscreenMonitor");
                    monitor.setDaemon(true);
                    monitor.start();
                }
                result = "monitor=started\n";
            } else throw new IllegalArgumentException("Unknown action: " + action);
        } catch (Throwable error) {
            result = "error=" + error.toString().replace('\n', ' ') + "\n";
        }
        writeStatus(status, result);
    }

    private static void discover(Instrumentation inst) throws Exception {
        // Resolve the already loaded ServiceManager rather than an arbitrary VW class loader.
        for (String name : new String[]{"de.vw.mib.widgets.internal.ServiceManager",
                                       "de.vw.mib.asl.framework.internal.framework.ServiceManager"}) {
            for (Class<?> type : inst.getAllLoadedClasses()) if (name.equals(type.getName())) {
                try {
                    Object candidate = type.getField("eventDispatcher").get(null);
                    Object bundle = type.getField("bundleContext").get(null);
                    if (candidate != null && bundle != null && method(candidate, "invoke", new Object[]{new Runnable() { public void run() {} }}) != null) {
                        verifyFirmware(type);
                        dispatcher = candidate;
                        context = bundle;
                        return;
                    }
                } catch (ReflectiveOperationException ignored) { }
            }
        }
        throw new IllegalStateException("HMI UI Invoker/OSGi context unavailable");
    }

    private static void verifyFirmware(Class<?> type) throws Exception {
        Properties supported = new Properties();
        InputStream resource = CarLifeAgent12.class.getResourceAsStream("/META-INF/carlife-firmware.properties");
        if (resource == null) throw new IllegalStateException("Firmware profile resource missing");
        try { supported.load(resource); } finally { resource.close(); }
        File jar = firmwareJar(type);
        if (!jar.isFile()) throw new IllegalStateException("HMI classes do not originate from a pinned JAR");
        MessageDigest digest = MessageDigest.getInstance("SHA-256");
        InputStream input = new java.io.FileInputStream(jar);
        try {
            byte[] buffer = new byte[65536];
            for (int count; (count = input.read(buffer)) >= 0;) digest.update(buffer, 0, count);
        } finally { input.close(); }
        StringBuilder hex = new StringBuilder();
        for (byte value : digest.digest()) hex.append(String.format("%02x", value & 255));
        if (!supported.containsValue(hex.toString())) throw new IllegalStateException("Unsupported HMI JAR SHA-256: " + hex);
    }

    private static File firmwareJar(Class<?> type) throws Exception {
        if (type.getProtectionDomain() != null && type.getProtectionDomain().getCodeSource() != null)
            return new File(type.getProtectionDomain().getCodeSource().getLocation().toURI());
        // Factory HMI classes can originate from -Xbootclasspath/a, where the
        // CodeSource is null. Resolve this class's own JAR resource and apply
        // the same complete-JAR digest check; never guess an installation path.
        URL resource = type.getResource("/" + type.getName().replace('.', '/') + ".class");
        if (resource != null && "jar".equals(resource.getProtocol())) {
            JarURLConnection connection = (JarURLConnection) resource.openConnection();
            connection.setUseCaches(false);
            URL origin = connection.getJarFileURL();
            if ("file".equals(origin.getProtocol())) return new File(origin.toURI());
        }
        throw new IllegalStateException("Cannot identify HMI JAR");
    }

    private static Object ui(Callable<Object> work) throws Exception {
        FutureTask<Object> task = new FutureTask<Object>(work);
        call(dispatcher, "invoke", task);
        try { return task.get(5, TimeUnit.SECONDS); }
        catch (Exception error) { task.cancel(false); throw error; }
    }

    private static Object screen() throws Exception {
        Object reference = call(context, "getServiceReference", "de.vw.mib.desktop.DesktopManager");
        if (reference == null) throw new IllegalStateException("DesktopManager unavailable");
        try {
            Object desktop = call(context, "getService", reference);
            Object screen = call(desktop, "getScreen");
            if (screen == null || number(screen, "get_width") <= 0 || number(screen, "get_height") <= 0)
                throw new IllegalStateException("HMI screen geometry unavailable");
            return screen;
        } finally { call(context, "ungetService", reference); }
    }

    private static void monitorLoop(final long session, String status) {
        while (session == generation) {
            try {
                ui(new Callable<Object>() {
                    public Object call() throws Exception {
                        if (session != generation) return null;
                        Object root = screen();
                        Object view = find(root, "CARLIFE_MAIN");
                        if (applied && (view == null || root != appliedScreen || saved.get(0).node != view)) restore();
                        if (view == null) pendingSince = 0;
                        else if (!applied) {
                            long now = System.nanoTime();
                            if (pendingSince == 0) pendingSince = now;
                            else if (now - pendingSince >= 500000000L) { apply(root, view); pendingSince = 0; }
                        }
                        return null;
                    }
                });
                Thread.sleep(300);
            } catch (InterruptedException stopped) { return; }
            catch (Throwable error) {
                try { writeStatus(status, "error=" + error.toString().replace('\n', ' ') + "\n"); }
                catch (Exception ignored) { }
                try { Thread.sleep(1500); } catch (InterruptedException stopped) { return; }
            }
        }
    }

    private static void apply(Object root, Object view) throws Exception {
        if (!saved.isEmpty()) throw new IllegalStateException("Previous geometry restore is incomplete");
        List<Bounds> pending = new ArrayList<Bounds>();
        IdentityHashMap<Object, Boolean> seen = new IdentityHashMap<Object, Boolean>();
        Object current = view, stage = null;
        while (current != null && current != root && pending.size() < 64 && seen.put(current, Boolean.TRUE) == null) {
            pending.add(new Bounds(current));
            if ("ScreenAreaStage".equals(call(current, "get_name"))) { stage = current; break; }
            current = call(current, "getParent");
        }
        if (stage == null) throw new IllegalStateException("CarLife is not inside ScreenAreaStage");
        int offsetX = 0, offsetY = 0, depth = 0;
        Object parent = call(stage, "getParent");
        while (parent != root && parent != null && depth++ < 64) {
            offsetX += number(parent, "get_x");
            offsetY += number(parent, "get_y");
            parent = call(parent, "getParent");
        }
        if (parent != root) throw new IllegalStateException("Stage does not belong to the active screen");
        Object canvas = find(view, "Canvas");
        if (canvas != null && !seen.containsKey(canvas)) pending.add(new Bounds(canvas));
        Object side = find(root, "ScreenAreaMainBar");
        boolean visible = side != null && Boolean.TRUE.equals(call(side, "is_visible"));
        if (side != null) require(side, "set_visible", Boolean.FALSE);
        int width = number(root, "get_width"), height = number(root, "get_height");
        saved.addAll(pending);
        sidebar = side;
        sidebarVisible = visible;
        appliedScreen = root;
        try {
            if (sidebar != null) call(sidebar, "set_visible", Boolean.FALSE);
            for (Bounds bounds : saved) bounds.set(bounds.node == stage ? -offsetX : 0,
                                                  bounds.node == stage ? -offsetY : 0, width, height);
            applied = true;
        } catch (Exception error) {
            try { restore(); } catch (Exception rollback) { error.addSuppressed(rollback); }
            throw error;
        }
    }

    private static void restore() throws Exception {
        Exception failure = null;
        for (int index = saved.size() - 1; index >= 0; index--) {
            Bounds bounds = saved.get(index);
            try { bounds.set(bounds.x, bounds.y, bounds.width, bounds.height); }
            catch (Exception error) { failure = error; }
        }
        if (sidebar != null) try { call(sidebar, "set_visible", Boolean.valueOf(sidebarVisible)); }
        catch (Exception error) { failure = error; }
        if (failure != null) throw failure;
        saved.clear(); sidebar = null; appliedScreen = null; applied = false; pendingSince = 0;
    }

    private static Object find(Object root, String name) throws Exception {
        ArrayDeque<Object> queue = new ArrayDeque<Object>();
        IdentityHashMap<Object, Boolean> seen = new IdentityHashMap<Object, Boolean>();
        queue.add(root);
        for (int count = 0; !queue.isEmpty() && count < 20000; count++) {
            Object node = queue.remove();
            if (seen.put(node, Boolean.TRUE) != null) continue;
            if (name.equals(call(node, "get_name"))) return node;
            if (method(node, "getChildren", new Object[0]) == null) continue;
            Object children = call(node, "getChildren");
            if (children == null) continue;
            if (children.getClass().isArray()) {
                for (int i = 0; i < Array.getLength(children); i++) {
                    Object child = Array.get(children, i);
                    if (child != null) queue.add(child);
                }
            } else if (children instanceof Iterable<?>) {
                for (Object child : (Iterable<?>) children) if (child != null) queue.add(child);
            } else throw new IllegalStateException("Unsupported HMI children collection");
        }
        return null;
    }

    private static int number(Object node, String name) throws Exception { return ((Number) call(node, name)).intValue(); }

    private static Method method(Object target, String name, Object[] args) {
        if (target == null) return null;
        for (Method method : target.getClass().getMethods()) {
            Class<?>[] types = method.getParameterTypes();
            if (!name.equals(method.getName()) || types.length != args.length) continue;
            boolean matches = true;
            for (int index = 0; index < types.length; index++) {
                Class<?> type = types[index];
                if (type == Integer.TYPE) type = Integer.class;
                if (type == Boolean.TYPE) type = Boolean.class;
                if (args[index] == null ? type.isPrimitive() : !type.isInstance(args[index])) matches = false;
            }
            if (matches) return method;
        }
        return null;
    }

    private static Method require(Object target, String name, Object... args) throws NoSuchMethodException {
        Method found = method(target, name, args);
        if (found == null) throw new NoSuchMethodException(name);
        found.setAccessible(true);
        return found;
    }

    private static Object call(Object target, String name, Object... args) throws Exception {
        try { return require(target, name, args).invoke(target, args); }
        catch (InvocationTargetException error) {
            Throwable cause = error.getCause();
            if (cause instanceof Exception) throw (Exception) cause;
            throw error;
        }
    }

    private static void writeStatus(String path, String content) throws Exception {
        File output = new File(path), temporary = new File(path + ".new");
        FileWriter writer = new FileWriter(temporary);
        try { writer.write(content); } finally { writer.close(); }
        if (!temporary.renameTo(output)) throw new IllegalStateException("Cannot replace agent status");
    }

    private static final class Bounds {
        final Object node;
        final int x, y, width, height;
        Bounds(Object node) throws Exception {
            this.node = node;
            x = number(node, "get_x"); y = number(node, "get_y");
            width = number(node, "get_width"); height = number(node, "get_height");
            for (String setter : new String[]{"set_x", "set_y", "set_width", "set_height"}) require(node, setter, Integer.valueOf(0));
        }
        void set(int x, int y, int width, int height) throws Exception {
            call(node, "set_x", Integer.valueOf(x)); call(node, "set_y", Integer.valueOf(y));
            call(node, "set_width", Integer.valueOf(width)); call(node, "set_height", Integer.valueOf(height));
        }
    }
}
