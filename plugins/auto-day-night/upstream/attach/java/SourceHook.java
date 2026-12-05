package lab.daynight.attach;

import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.lang.instrument.ClassFileTransformer;
import java.lang.instrument.Instrumentation;
import java.lang.reflect.Method;
import java.nio.file.Path;
import java.security.MessageDigest;
import java.security.ProtectionDomain;
import java.util.Arrays;
import java.util.List;
import java.util.Properties;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;

/** Own one verified system source retransformation, retaining recovery state until restored. */
final class SourceHook {
    private static final String TARGET = "de.vw.mib.asl.internal.system.AslTargetSystemGeneral";
    private static final String BRIDGE = "lab.daynight.bridge.v2.GlobalThemeBridge";
    private static Instrumentation instrumentation;
    private static Class<?> target;
    private static ClassFileTransformer transformer;
    private static String owner;
    private static boolean transformerRegistered, restorationRequired;
    private static volatile Throwable transformationFailure;

    private SourceHook() {}

    static void install(Instrumentation inst, Path helperJar, ClassLoader targetLoader, String session) throws Exception {
        if (restorationRequired) throw new IllegalStateException("CLEANUP_INCOMPLETE: system source hook requires removal");
        if (!inst.isRetransformClassesSupported())
            throw new IllegalStateException("SOURCE_HOOK_UNAVAILABLE: JVM did not grant class retransformation");
        Class<?> selected = Class.forName(TARGET, false, targetLoader);
        if (selected.getClassLoader() != targetLoader || !inst.isModifiableClass(selected))
            throw new IllegalStateException("SOURCE_HOOK_UNAVAILABLE: system target is not modifiable in its original loader");
        Properties pins = new Properties();
        try (InputStream input = resource("source-hook.properties")) { pins.load(input); }
        byte[] original = read(selected.getResourceAsStream("/" + TARGET.replace('.', '/') + ".class"));
        if (!sha(original).equals(pins.getProperty("original.sha256")))
            throw new SecurityException("Unknown original day/night system target");
        final byte[] patched = read(resource("source-hook/AslTargetSystemGeneral.class"));
        if (!sha(patched).equals(pins.getProperty("patched.sha256")))
            throw new SecurityException("System source patch digest mismatch");
        defineBridge(helperJar, targetLoader);
        final String expected = SourceDefinition.fingerprint(original);
        final Throwable[] failure = new Throwable[1];
        final boolean[] applied = new boolean[1];
        instrumentation = inst;
        target = selected;
        owner = session;
        transformationFailure = null;
        transformer = new ClassFileTransformer() {
            public byte[] transform(ClassLoader loader, String name, Class<?> type,
                    ProtectionDomain domain, byte[] bytes) {
                if (type != target || loader != targetLoader || !TARGET.replace('.', '/').equals(name)) return null;
                try {
                    if (!expected.equals(SourceDefinition.fingerprint(bytes)))
                        throw new SecurityException("System source definition differs from the pinned original");
                    applied[0] = true;
                    return patched.clone();
                } catch (Throwable error) { failure[0] = error; transformationFailure = error; return null; }
            }
        };
        inst.addTransformer(transformer, true);
        transformerRegistered = true;
        restorationRequired = true;
        try {
            inst.retransformClasses(selected);
            if (failure[0] != null) throw new SecurityException("System source hook admission failed", failure[0]);
            if (!applied[0]) throw new IllegalStateException("System source hook was not applied");
        } catch (Throwable error) {
            try { remove(session); } catch (Throwable cleanup) { error.addSuppressed(cleanup); }
            throwFailure(error);
        }
    }

    static void remove(String session) throws Exception {
        if (!restorationRequired) return;
        if (!owner.equals(session)) throw new IllegalStateException("OWNER_MISMATCH: system source hook belongs to another session");
        if (transformerRegistered) {
            if (!instrumentation.removeTransformer(transformer))
                throw new IllegalStateException("CLEANUP_INCOMPLETE: system source transformer removal was rejected");
            transformerRegistered = false;
        }
        instrumentation.retransformClasses(target);
        restorationRequired = false;
        instrumentation = null;
        target = null;
        transformer = null;
        owner = null;
        transformationFailure = null;
    }

    static void check() {
        if (!restorationRequired || !transformerRegistered)
            throw new IllegalStateException("CLEANUP_INCOMPLETE: system source hook is not installed");
        if (transformationFailure != null)
            throw new IllegalStateException("System source hook was displaced by another transformation", transformationFailure);
    }

    private static void defineBridge(Path helperJar, ClassLoader loader) throws Exception {
        synchronized (loader) {
            try {
                Class<?> existing = Class.forName(BRIDGE, false, loader);
                if (existing.getClassLoader() != loader
                        || !"daynight-global-source-v2-20261202".equals(existing.getField("ABI").get(null)))
                    throw new SecurityException("PROTOCOL_MISMATCH: incompatible global source bridge");
                return;
            } catch (ClassNotFoundException missing) { }
            Method define = ClassLoader.class.getDeclaredMethod("defineClass", String.class, byte[].class, int.class, int.class);
            define.setAccessible(true);
            List<String> names = Arrays.asList("GlobalThemeBridge$Registration", "GlobalThemeBridge");
            try (JarFile jar = new JarFile(helperJar.toFile())) {
                for (String simple : names) {
                    String name = "lab.daynight.bridge.v2." + simple;
                    try {
                        Class<?> existing = Class.forName(name, false, loader);
                        if (existing.getClassLoader() != loader)
                            throw new SecurityException("PROTOCOL_MISMATCH: global source helper belongs to another loader");
                        continue;
                    } catch (ClassNotFoundException missing) { }
                    JarEntry entry = jar.getJarEntry(name.replace('.', '/') + ".class");
                    if (entry == null) throw new SecurityException("Missing global source bridge " + name);
                    byte[] bytes = read(jar.getInputStream(entry));
                    define.invoke(loader, name, bytes, 0, bytes.length);
                }
            }
        }
    }

    private static InputStream resource(String name) throws Exception {
        Path self = java.nio.file.Paths.get(SourceHook.class.getProtectionDomain().getCodeSource().getLocation().toURI());
        try (JarFile jar = new JarFile(self.toFile())) {
            JarEntry entry = jar.getJarEntry(name);
            if (entry == null) throw new IllegalStateException("Missing system source resource " + name);
            return new java.io.ByteArrayInputStream(read(jar.getInputStream(entry)));
        }
    }

    private static byte[] read(InputStream input) throws Exception {
        if (input == null) throw new IllegalStateException("Missing system source class bytes");
        try (InputStream source = input; ByteArrayOutputStream output = new ByteArrayOutputStream()) {
            byte[] block = new byte[16384];
            int length;
            while ((length = source.read(block)) != -1) output.write(block, 0, length);
            return output.toByteArray();
        }
    }

    private static String sha(byte[] bytes) throws Exception {
        StringBuilder output = new StringBuilder();
        for (byte value : MessageDigest.getInstance("SHA-256").digest(bytes))
            output.append(String.format("%02x", value & 255));
        return output.toString();
    }

    private static void throwFailure(Throwable failure) throws Exception {
        if (failure instanceof Error) throw (Error) failure;
        if (failure instanceof Exception) throw (Exception) failure;
        throw new RuntimeException(failure);
    }
}
