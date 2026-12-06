package carlife.plugin.fullscreen;

import de.vw.mib.widgets.models.ContainerModel;
import de.vw.mib.widgets.models.WidgetModel;
import java.io.File;
import java.io.FileWriter;
import java.lang.instrument.Instrumentation;
import java.lang.reflect.Method;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.IdentityHashMap;
import java.util.List;

/**
 * CarLife 全屏 agent v6：apply 时保存"对象+原几何"，restore 只还原这些对象，
 * 避免误改主界面同名控件。
 */
public final class CarLifeAgent12 {

    private static final int FULL_W = 1560;
    private static final int FULL_H = 700;
    private static final String VIEW_NAME = "CARLIFE_MAIN";
    private static final String SIDEBAR_NAME = "ScreenAreaMainBar";

    private static ClassLoader cl;
    private static Object eventDispatcher;
    private static volatile boolean applied = false;
    private static volatile long pendingSince = 0L;
    private static Object sidebar;
    private static final List<Object> savedObjs = new ArrayList<Object>();
    private static final List<int[]> savedBounds = new ArrayList<int[]>();

    private CarLifeAgent12() {
    }

    public static void agentmain(String args, Instrumentation inst) throws Exception {
        String action = "apply";
        String status = "/tmp/carlife-fs12.status";
        if (args != null) {
            for (String kv : args.split(";")) {
                int i = kv.indexOf('=');
                if (i <= 0) continue;
                String k = kv.substring(0, i), v = kv.substring(i + 1);
                if ("action".equals(k)) action = v;
                else if ("status".equals(k)) status = v;
            }
        }
        StringBuilder log = new StringBuilder();
        try {
            boolean found = false;
            for (Class<?> c : inst.getAllLoadedClasses()) {
                if (c.getName().startsWith("de.vw.mib.")) { cl = c.getClassLoader(); found = true; break; }
            }
            if (!found) throw new IllegalStateException("HMI classes not found");
            Object ed = field("de.vw.mib.widgets.internal.ServiceManager", "eventDispatcher");
            if (ed == null) ed = field("de.vw.mib.asl.framework.internal.framework.ServiceManager", "eventDispatcher");
            if (ed == null) throw new IllegalStateException("eventDispatcher absent");
            eventDispatcher = ed;

            final String act = action;
            runOnUi(new Runnable() {
                public void run() {
                    if ("restore".equals(act)) restore();
                    else if ("apply".equals(act)) apply();
                }
            });
            if ("monitor".equals(act)) {
                Thread t = new Thread(new Runnable() {
                    public void run() { monitorLoop(); }
                }, "CarLifeFullscreenMonitor");
                t.setDaemon(true);
                t.start();
                log.append("monitor=started\n");
            }
            log.append("applied=").append(applied).append('\n');
        } catch (Throwable t) {
            log.append("error=").append(t).append('\n');
        }
        FileWriter w = new FileWriter(new File(status), false);
        try { w.write(log.toString()); } finally { w.close(); }
    }

    private static void monitorLoop() {
        while (true) {
            try {
                long pause = (pendingSince != 0L && !applied) ? 300L : 1500L;
                Thread.sleep(pause);
                runOnUi(new Runnable() {
                    public void run() {
                        try {
                            boolean present = findByName(VIEW_NAME) != null;
                            if (present && !applied) {
                                long now = System.currentTimeMillis();
                                if (pendingSince == 0L) {
                                    pendingSince = now;
                                } else if (now - pendingSince >= 500L) {
                                    apply();
                                    pendingSince = 0L;
                                }
                            } else if (!present && applied) {
                                restore();
                                pendingSince = 0L;
                            } else if (!present) {
                                pendingSince = 0L;
                            }
                        } catch (Throwable ignored) { }
                    }
                });
            } catch (Throwable ignored) { }
        }
    }

    private static void runOnUi(Runnable r) throws Exception {
        Method m = eventDispatcher.getClass().getMethod("invoke", Runnable.class);
        m.setAccessible(true);
        m.invoke(eventDispatcher, r);
    }

    private static synchronized void apply() {
        try {
            Object view = findByName(VIEW_NAME);
            if (view == null) return;
            if (applied) return;
            savedObjs.clear();
            savedBounds.clear();

            // 侧栏：记录并隐藏
            Object side = findByName(SIDEBAR_NAME);
            if (side != null) {
                sidebar = side;
                call(side, "set_visible", Boolean.FALSE);
            }

            // 从 view 向上到 stage 的祖先链 + 其下 Canvas
            List<Object> chain = new ArrayList<Object>();
            Object cur = view;
            for (int i = 0; cur != null && i < 64; i++) {
                chain.add(cur);
                String name = str(call(cur, "get_name"));
                if ("ScreenAreaStage".equals(name)) break;
                cur = call(cur, "getParent");
            }
            Object canvas = findUnder(view, "Canvas");
            if (canvas != null) chain.add(canvas);

            for (Object n : chain) {
                int x = num(call(n, "get_x")), y = num(call(n, "get_y"));
                int w = num(call(n, "get_width")), h = num(call(n, "get_height"));
                savedObjs.add(n);
                savedBounds.add(new int[]{x, y, w, h});
                call(n, "set_x", Integer.valueOf(0));
                call(n, "set_y", Integer.valueOf(0));
                call(n, "set_width", Integer.valueOf(FULL_W));
                call(n, "set_height", Integer.valueOf(FULL_H));
            }
            applied = true;
        } catch (Throwable ignored) { }
    }

    private static synchronized void restore() {
        try {
            for (int i = savedObjs.size() - 1; i >= 0; i--) {
                Object n = savedObjs.get(i);
                int[] b = savedBounds.get(i);
                call(n, "set_x", Integer.valueOf(b[0]));
                call(n, "set_y", Integer.valueOf(b[1]));
                call(n, "set_width", Integer.valueOf(b[2]));
                call(n, "set_height", Integer.valueOf(b[3]));
            }
            if (sidebar != null) call(sidebar, "set_visible", Boolean.TRUE);
            sidebar = null;
            savedObjs.clear();
            savedBounds.clear();
            applied = false;
        } catch (Throwable ignored) { }
    }

    private static Object findUnder(Object root, String name) {
        ArrayDeque<Object> q = new ArrayDeque<Object>();
        IdentityHashMap<Object, Boolean> seen = new IdentityHashMap<Object, Boolean>();
        q.add(root);
        int guard = 0;
        while (!q.isEmpty() && guard++ < 20000) {
            Object n = q.poll();
            if (n == null || seen.put(n, Boolean.TRUE) != null) continue;
            String nm = null;
            try { nm = str(call(n, "get_name")); } catch (Throwable t) { }
            if (name.equals(nm)) return n;
            if (n instanceof ContainerModel) {
                WidgetModel[] kids = ((ContainerModel) n).getChildren();
                if (kids != null) for (WidgetModel k : kids) q.add(k);
            }
        }
        return null;
    }

    private static Object findByName(String name) {
        try {
            Object bc = field("de.vw.mib.widgets.internal.ServiceManager", "bundleContext");
            if (bc == null) bc = field("de.vw.mib.asl.framework.internal.framework.ServiceManager", "bundleContext");
            if (bc == null) return null;
            Object ref = call(bc, "getServiceReference", "de.vw.mib.desktop.DesktopManager");
            if (ref == null) return null;
            Object dm = call(bc, "getService", ref);
            Object screen;
            try { screen = call(dm, "getScreen"); } finally { try { call(bc, "ungetService", ref); } catch (Throwable ignored) { } }
            if (screen == null) return null;
            return findUnder(screen, name);
        } catch (Throwable ignored) { }
        return null;
    }

    private static Object field(String cls, String name) throws Exception {
        Class<?> c = Class.forName(cls, true, cl);
        return c.getField(name).get(null);
    }

    private static Object call(Object target, String method, Object arg) throws Exception {
        return call(target, method, new Object[]{arg});
    }

    private static Object call(Object target, String method) throws Exception {
        return call(target, method, new Object[0]);
    }

    private static Object call(Object target, String method, Object[] args) throws Exception {
        if (target == null) return null;
        for (Method m : target.getClass().getMethods()) {
            if (!m.getName().equals(method) || m.getParameterTypes().length != args.length) continue;
            m.setAccessible(true);
            return m.invoke(target, args);
        }
        return null;
    }

    private static String str(Object o) { return o == null ? "" : String.valueOf(o); }
    private static int num(Object o) { return o instanceof Number ? ((Number) o).intValue() : 0; }
}
