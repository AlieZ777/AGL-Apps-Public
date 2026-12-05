import de.vw.mib.asl.clientapi.systembaseservices.SystemBaseAPI;
import de.vw.mib.asl.clientapi.systembaseservices.SystemBaseAPIService;
import de.vw.mib.asl.framework.internal.framework.ServiceManager;
import de.vw.mib.asl.internal.system.AslTargetSystemGeneral;
import de.vw.mib.asl.internal.system.SystemAccessor;
import de.vw.mib.asl.internal.system.clientapi.SystemBaseAPIServiceImpl;
import de.vw.mib.asl.internal.system.has.SystemHasBridge;
import de.vw.mib.asl.internal.system.has.SystemHasBridgeImpl;
import de.vw.mib.asl.systemcommon.persistence.SystemCommon;
import de.vw.mib.configuration.ConfigurationManagerDiag;
import generated.de.vw.mib.appui.controlcenter.internal.view.SystemTheme;
import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.lang.reflect.Field;
import java.lang.reflect.InvocationHandler;
import java.lang.reflect.Proxy;
import java.security.MessageDigest;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.List;
import java.util.Queue;
import java.util.concurrent.TimeUnit;
import lab.daynight.bridge.v1.RuntimeRegistry;

/** Executes the original OEM target methods with isolated persistence and publication endpoints. */
public final class FactorySourceHarness {
    private static final Queue<Runnable> asl = new ArrayDeque<>();
    private static final List<String> publications = new ArrayList<>();
    private static AslTargetSystemGeneral target;
    private static int saved = 2, mapSaved = 2, effective, has, mapMode = 2;
    private static boolean day = true, mapDay = true;

    private static Field field(Class<?> type, String name) throws Exception {
        Field field = type.getDeclaredField(name);
        field.setAccessible(true);
        return field;
    }

    private static Object allocate(Class<?> type) throws Exception {
        Class<?> unsafeType = Class.forName("sun.misc.Unsafe");
        Object unsafe = field(unsafeType, "theUnsafe").get(null);
        return unsafeType.getMethod("allocateInstance", Class.class).invoke(unsafe, type);
    }

    private static <T> T proxy(Class<T> type, InvocationHandler handler) {
        return type.cast(Proxy.newProxyInstance(type.getClassLoader(), new Class<?>[]{type}, (object, method, args) -> {
            if (method.getName().equals("hashCode")) return System.identityHashCode(object);
            if (method.getName().equals("equals")) return object == args[0];
            if (method.getName().equals("toString")) return "FactorySourceFixture(" + type.getName() + ")";
            Object result = handler.invoke(object, method, args);
            if (result != null || !method.getReturnType().isPrimitive() || method.getReturnType() == void.class) return result;
            if (method.getReturnType() == boolean.class) return false;
            if (method.getReturnType() == long.class) return 0L;
            if (method.getReturnType() == byte.class) return (byte) 0;
            if (method.getReturnType() == short.class) return (short) 0;
            if (method.getReturnType() == char.class) return (char) 0;
            if (method.getReturnType() == float.class) return 0F;
            if (method.getReturnType() == double.class) return 0D;
            return 0;
        }));
    }

    private static void initialize() throws Exception {
        target = (AslTargetSystemGeneral) allocate(AslTargetSystemGeneral.class);
        field(AslTargetSystemGeneral.class, "jIB").setInt(target, 2);
        field(AslTargetSystemGeneral.class, "jID").setInt(target, 2);
        field(AslTargetSystemGeneral.class, "jIE").setBoolean(target, true);
        field(AslTargetSystemGeneral.class, "jIz").setBoolean(target, true);
        field(AslTargetSystemGeneral.class, "jIF").setBoolean(target, true);
        field(AslTargetSystemGeneral.class, "jIC").setBoolean(target, true);
        field(AslTargetSystemGeneral.class, "configManagerDiag").set(target,
            proxy(ConfigurationManagerDiag.class, (object, method, args) -> null));
        field(AslTargetSystemGeneral.class, "jIK").set(target, proxy(SystemCommon.class, (object, method, args) -> {
            if (method.getName().equals("setDayNightMode")) saved = (Integer) args[0];
            if (method.getName().equals("setMapDayNightMode")) mapSaved = (Integer) args[0];
            return null;
        }));
        SystemBaseAPI.Listener listener = proxy(SystemBaseAPI.Listener.class, (object, method, args) -> {
            if (method.getName().equals("updateDayNightValue")) {
                require(Boolean.TRUE.equals(args[0]), "OEM system validity changed");
                day = (Boolean) args[1];
                publications.add("day=" + day);
            }
            if (method.getName().equals("updateDayNightMode")) {
                effective = (Integer) args[1];
                publications.add("mode=" + effective);
            }
            if (method.getName().equals("updateMapDayNightValue")) {
                mapDay = (Boolean) args[1];
                publications.add("mapDay=" + mapDay);
            }
            if (method.getName().equals("updateMapDayNightMode")) mapMode = (Integer) args[1];
            return null;
        });
        SystemBaseAPIServiceImpl api = (SystemBaseAPIServiceImpl) allocate(SystemBaseAPIServiceImpl.class);
        field(SystemBaseAPIServiceImpl.class, "jNn").set(api,
            proxy(SystemBaseAPIService.ServiceInitData.class, (object, method, args) ->
                method.getName().equals("getListener") ? listener : null));
        field(AslTargetSystemGeneral.class, "jIM").set(target, api);
        field(SystemHasBridgeImpl.class, "jOr").set(null, proxy(SystemHasBridge.class, (object, method, args) -> {
            if (method.getName().equals("setPropertyDayNightState")) {
                has = (Integer) args[0];
                publications.add("has=" + has);
            }
            return null;
        }));
        field(SystemAccessor.class, "jLl").set(null, target);
        ServiceManager.aslThreadSwitch = asl::add;
    }

    private static void require(boolean condition, String message) {
        if (!condition) throw new AssertionError(message + " publications=" + publications);
    }

    private static void drain() {
        int count = 0;
        while (!asl.isEmpty()) {
            if (++count > 100) throw new AssertionError("Unbounded source work");
            asl.remove().run();
        }
    }

    private static void signal(boolean night) {
        asl.add(() -> target.dsiGeneralVehicleStatesUpdateDisplayDayNightDesign(night, 1));
        drain();
    }

    private static void mainTheme(int mode) throws Exception {
        require(day == (mode == 0) && effective == mode && has == mode, "OEM system outputs disagree");
        require(field(AslTargetSystemGeneral.class, "jIz").getBoolean(target) == (mode == 0),
            "OEM published boolean cache bypassed gate");
    }

    private static void assertTargetBytes(String expected) throws Exception {
        String path = "/de/vw/mib/asl/internal/system/AslTargetSystemGeneral.class";
        byte[] bytes;
        try (InputStream input = AslTargetSystemGeneral.class.getResourceAsStream(path);
                ByteArrayOutputStream output = new ByteArrayOutputStream()) {
            byte[] block = new byte[8192];
            int count;
            while ((count = input.read(block)) >= 0) output.write(block, 0, count);
            bytes = output.toByteArray();
        }
        StringBuilder digest = new StringBuilder();
        for (byte value : MessageDigest.getInstance("SHA-256").digest(bytes)) digest.append(String.format("%02x", value & 255));
        require(expected.equals(digest.toString()), "Executed target differs from pinned class bytes");
    }

    private static void original() throws Exception {
        signal(true);
        mainTheme(1);
        require(!mapDay && saved == 2 && mapSaved == 2, "OEM AUTO baseline did not follow raw signal");
        require(publications.indexOf("day=false") < publications.indexOf("mode=1")
            && publications.indexOf("mode=1") < publications.indexOf("has=1"), "OEM main publication order changed");
        signal(false);
        mainTheme(0);
        require(mapDay, "OEM map baseline did not return to day");
    }

    private static void patched() throws Exception {
        RuntimeRegistry.claim("factory-source-test", "fixed-bundle", "factory-source-owner");
        SystemTheme source = new SystemTheme(0, 500, 180000);
        source.start();
        drain();
        source.awaitStarted();
        signal(true);
        mainTheme(1);
        require(!mapDay, "Patched OEM map failed first AUTO change");
        source.onRendered(1, source.renderToken(1));
        drain();
        signal(false);
        mainTheme(1);
        require(!mapDay && mapMode == 2 && saved == 2 && mapSaved == 2,
            "OEM system/map publications bypass cooldown or overwrite AUTO");
        require(!field(AslTargetSystemGeneral.class, "jIA").getBoolean(target), "OEM raw sensor was overwritten");
        Field completed = field(SystemTheme.class, "lastCompleted");
        completed.setLong(source, System.nanoTime() - TimeUnit.MILLISECONDS.toNanos(180001));
        source.poll();
        drain();
        mainTheme(0);
        require(mapDay, "Cooldown replay skipped OEM map publication");
        source.onRendered(0, source.renderToken(0));
        drain();
        target.setMapDayNightMode(1);
        signal(false);
        mainTheme(0);
        require(!mapDay && mapSaved == 1 && mapMode == 1, "OEM manual map mode was overwritten by system gate");
        target.setMapDayNightMode(2);
        require(mapDay && mapSaved == 2 && mapMode == 2, "OEM map did not return to AUTO");
        signal(true);
        mainTheme(0);
        target.setDayNightMode(1);
        mainTheme(1);
        require(saved == 1, "OEM explicit manual selection did not persist");
        source.onRendered(1, source.renderToken(1));
        drain();
        target.setDayNightMode(2);
        signal(false);
        mainTheme(1);
        require(saved == 2 && mapSaved == 2, "Returning to AUTO overwrote original choices");
        source.stop();
        drain();
        source.awaitStopped();
        mainTheme(0);
        require(mapDay, "Removing filter skipped original raw map replay");
        signal(true);
        mainTheme(1);
        require(!mapDay && saved == 2 && mapSaved == 2, "Factory source did not resume after cleanup");
    }

    public static void main(String[] args) throws Exception {
        assertTargetBytes(args[1]);
        initialize();
        if (args[0].equals("original")) original();
        else patched();
        System.out.println("PASS OEM " + args[0]);
    }
}
