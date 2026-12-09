package bench.console;

import de.vw.mib.app.framework.AppDefinition;
import de.vw.mib.app.framework.assembly.CioFilterData;
import de.vw.mib.cio.CioActionParameters;
import de.vw.mib.cio.CioDictionary;
import de.vw.mib.cio.CioExecutor;
import de.vw.mib.cio.CioIntent;
import de.vw.mib.cio.ContentInformationObject;
import de.vw.mib.cio.app.framework.AppFrameworkCioFactory;
import de.vw.mib.configuration.ConfigurationManager;
import de.vw.mib.desktop.DesktopManager;
import de.vw.mib.desktop.internal.DesktopManagerImpl;
import de.vw.mib.event.dispatcher.FrameworkEventDispatcher;
import de.vw.mib.timer.Invoker;
import de.vw.mib.widgets.Container;
import de.vw.mib.widgets.View;
import de.vw.mib.widgets.TextArea;
import de.vw.mib.widgets.controller.DefaultPushButtonController;
import de.vw.mib.widgets.controller.DefaultViewController;
import de.vw.mib.widgets.controller.WidgetController;
import de.vw.mib.widgets.internal.ServiceManager;
import de.vw.mib.widgets.models.WidgetModel;
import de.vw.mib.widgets.params.TextAreaParams;
import de.vw.mib.widgets.params.ViewParams;
import de.vw.mib.widgets.params.WidgetParams;
import de.vw.mib.widgets.ui.TextAreaUI;
import de.vw.mib.widgets.ui.ViewUI;
import de.vw.mib.widgets.ui.WidgetUI;
import de.vw.mib.graphics.Color;
import de.vw.mib.graphics.font.FontAttribs;
import de.vw.mib.graphics.Color4b;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.concurrent.Executors;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.TimeUnit;
import org.osgi.framework.BundleContext;
import org.osgi.framework.ServiceReference;

/** Registers a "控制台" entry in the original app grid and hosts a console page. */
public final class ConsoleAgent {
    private static final String ACTION = "MenuAction";
    private static final String USAGE = "GridMenuAction";
    private static final String CIO_NAME = "BenchConsoleAction";
    private static final String APP = "BenchConsole";
    private static final String TITLE = "控制台";
    private static final String INTENT = APP + "Open";
    private static final AppDefinition DEFINITION = new AppDefinition.EmptyAppDefinition() {
        public String getAppName() { return APP; }
        public String getAppInstanceName() { return APP; }
    };
    private static final ScheduledExecutorService WORKERS = Executors.newScheduledThreadPool(1, r -> {
        Thread t = new Thread(r, "BenchConsole");
        t.setDaemon(true);
        return t;
    });
    private static ContentInformationObject entry;
    private static ConsolePage page;

    private ConsoleAgent() {}

    public static void agentmain(String options) {
        String[] parts = options.split("\n", -1);
        if (parts.length != 3) throw new IllegalArgumentException("Missing agent request");
        String op = parts[0];
        final java.nio.file.Path reply = java.nio.file.Paths.get(parts[1]);
        final String jar = parts[2];
        WORKERS.execute(() -> {
            String result;
            try {
                result = run(op, jar);
            } catch (Throwable error) {
                Throwable cause = error.getCause() == null ? error : error.getCause();
                result = "ERROR " + cause.getClass().getSimpleName() + " " + String.valueOf(cause.getMessage()).replace('\n', ' ');
            }
            try {
                java.nio.file.Files.write(reply.resolveSibling("reply.pending"),
                        (result + "\n").getBytes(StandardCharsets.UTF_8));
                java.nio.file.Files.move(reply.resolveSibling("reply.pending"), reply,
                        java.nio.file.StandardCopyOption.ATOMIC_MOVE);
            } catch (Exception ignored) {
            }
        });
    }

    private static String run(String op, String jar) throws Exception {
        if ("ping".equals(op)) return "ATTACH_OK java=" + System.getProperty("java.version");
        java.util.concurrent.FutureTask<String> task = new java.util.concurrent.FutureTask<>(() -> apply(op, jar));
        Invoker invoker = (Invoker) service(FrameworkEventDispatcher.class);
        invoker.invoke(task);
        return task.get(60, TimeUnit.SECONDS);
    }

    private static String apply(String op, String jar) {
        switch (op) {
            case "install": return install(jar);
            case "status": return status();
            case "cleanup": return cleanup();
            case "bench-open": return benchOpen();
            case "open": return openDirect();
            default: throw new IllegalArgumentException("Unknown operation " + op);
        }
    }

    private static String openDirect() {
        openPage();
        return "OPEN_OK mounted=" + (page != null && page.isMounted());
    }

    private static String install(String jar) {
        CioDictionary dictionary = service(CioDictionary.class);
        String filter = gridFilter();
        CioIntent[] grid = dictionary.getCioIntentsByFilter(filter);
        if (grid == null || grid.length == 0) throw new IllegalStateException("Original app grid is not ready");
        java.nio.file.Path icon = java.nio.file.Paths.get(jar).resolveSibling("console.png");
        if (!java.nio.file.Files.isRegularFile(icon)) throw new IllegalStateException("Console icon is missing");
        String iconUri = icon.toUri().toASCIIString();
        if (entry != null && entry.isRegistered()) return verify(filter, iconUri);
        if (find(dictionary.getCioIntents(ACTION)) != null) throw new IllegalStateException("Intent already registered");
        entry = service(AppFrameworkCioFactory.class).createCio(DEFINITION)
                .setCioName(CIO_NAME).setCioIntentName(INTENT)
                .register(ACTION, USAGE, new CioExecutor() {
                    public boolean onCioIntentRegistration(ContentInformationObject cio) { return false; }
                    public void execute(ContentInformationObject cio, CioActionParameters parameters) {
                        log("MENU_ACTION id=" + cio.getCioIntentId());
                        openPage();
                    }
                });
        entry.setCustomTextOfVisualization(TITLE);
        entry.setCustomDynamicImage(new org.dsi.ifc.global.ResourceLocator(iconUri));
        entry.setAvailable(true);
        entry.setVisible(true);
        return verify(filter, iconUri);
    }

    private static String verify(String filter, String iconUri) {
        CioIntent intent = find(service(CioDictionary.class).getCioIntentsByFilter(filter));
        if (intent == null || entry == null || intent.getCioIntentId() != entry.getCioIntentId() || !intent.isVisible() || !intent.isAvailable())
            throw new IllegalStateException("Console entry missing from active grid");
        return "MENU_REGISTERED id=" + entry.getCioIntentId() + " filter=" + filter + " icon=" + (iconUri != null);
    }

    private static String status() {
        boolean inGrid = find(service(CioDictionary.class).getCioIntentsByFilter(gridFilter())) != null;
        return "STATUS owned=" + (entry != null && entry.isRegistered()) + " grid=" + inGrid
                + " page=" + (page != null && page.isMounted());
    }

    private static String cleanup() {
        if (page != null) { page.close(); page = null; }
        if (entry != null && entry.isRegistered()) entry.unregister();
        if (find(service(CioDictionary.class).getCioIntents(ACTION)) != null)
            throw new IllegalStateException("Console entry still registered");
        entry = null;
        return "CLEAN menu=absent page=closed";
    }

    private static String benchOpen() {
        CioIntent intent = find(service(CioDictionary.class).getCioIntentsByFilter(gridFilter()));
        log("bench-open direct page, grid=" + (intent != null));
        openPage();
        return "OPEN_OK mounted=" + (page != null && page.isMounted()) + " grid=" + (intent != null);
    }

    private static void openPage() {
        if (page != null) {
            if (page.isAttached()) return;
            page = null;
        }
        try {
            log("openPage start");
            page = ConsolePage.open(stage());
            log("openPage done mounted=" + (page != null && page.isMounted()));
        } catch (Throwable error) {
            page = null;
            log("PAGE_ERROR " + error);
            error.printStackTrace();
        }
    }

    private static Container stage() {
        DesktopManager desktop = service(DesktopManager.class);
        if (!(desktop instanceof DesktopManagerImpl) || ((DesktopManagerImpl) desktop).getScreen() == null)
            throw new IllegalStateException("Original HMI desktop is not ready");
        Container stage = findNamed((Container) ((DesktopManagerImpl) desktop).getScreen(), "ScreenAreaStage", 6);
        if (stage == null || !stage.is_visible()) throw new IllegalStateException("Original ScreenAreaStage is not ready");
        return stage;
    }

    private static String gridFilter() {
        ConfigurationManager configuration = service(ConfigurationManager.class);
        String name = configuration.isFeatureFlagSet(667) ? "DefaultSkodaSimpleGridMenuOrder" : "DefaultSimpleGridMenuOrder";
        if (configuration.getAppDefinitionDataProvider() != null) {
            for (CioFilterData data : configuration.getAppDefinitionDataProvider().getCioFilters()) {
                if (name.equals(data.getCioFilterName()) && data.getMode() == 1
                        && ACTION.equals(data.getCioIntentClassNameRef()) && USAGE.equals(data.getUsage())) {
                    return name;
                }
            }
        }
        throw new IllegalStateException("Active grid does not support dynamic MenuAction entries");
    }

    private static CioIntent find(CioIntent[] intents) {
        if (intents != null) {
            for (CioIntent intent : intents) if (INTENT.equals(intent.getCioIntentName())) return intent;
        }
        return null;
    }

    static Container findNamed(Container container, String name, int depth) {
        if (name.equals(container.get_name())) return container;
        if (depth > 0 && container.getChildren() != null) {
            for (WidgetModel child : container.getChildren()) {
                if (!(child instanceof Container)) continue;
                Container found = findNamed((Container) child, name, depth - 1);
                if (found != null) return found;
            }
        }
        return null;
    }

    @SuppressWarnings("unchecked")
    static <T> T service(Class<T> type) {
        ServiceReference reference;
        BundleContext context = ServiceManager.bundleContext;
        reference = context == null ? null : context.getServiceReference(type.getName());
        if (reference != null) {
            try {
                Object service = context.getService(reference);
                if (type.isInstance(service)) return (T) service;
            } finally {
                context.ungetService(reference);
            }
        }
        throw new IllegalStateException("Missing HMI service " + type.getSimpleName());
    }


    static void log(String message) {
        String line = "[BENCH_CONSOLE] " + message;
        System.out.println(line);
        try {
            java.nio.file.Files.write(java.nio.file.Paths.get("/tmp/bench-console.log"),
                    (line + "\n").getBytes(StandardCharsets.UTF_8),
                    java.nio.file.StandardOpenOption.CREATE, java.nio.file.StandardOpenOption.APPEND);
        } catch (Exception ignored) {
        }
    }

    static void dispatch(Runnable runnable) {
        ((Invoker) service(FrameworkEventDispatcher.class)).invoke(runnable);
    }

    static void later(Runnable runnable) {
        WORKERS.schedule(() -> {
            try {
                dispatch(runnable);
            } catch (Throwable error) {
                System.err.println("BENCH_CONSOLE DISPATCH_ERROR " + error);
            }
        }, 0, TimeUnit.MILLISECONDS);
    }
}
