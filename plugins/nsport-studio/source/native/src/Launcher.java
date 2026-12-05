// SPDX-License-Identifier: GPL-3.0-only
// Adapted from AGL-Apps/plugins/ble-tpms; see ../SOURCES.md.
package bench.hmidemo;

import java.io.*;
import java.lang.reflect.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.Properties;
import java.util.Arrays;
import java.security.MessageDigest;

/** Java 8 Attach launcher: an exact original HMI PID and starttime are required. */
public final class Launcher {
    public static void main(String[] args) throws Exception {
        if (args.length != 6 || !"--manual".equals(args[0]))
            throw new IllegalArgumentException("Manual bench example requires --manual");
        args = Arrays.copyOfRange(args, 1, args.length);
        if (args.length != 5 || !args[0].matches("[1-9][0-9]*") || !args[1].matches("[0-9]+")
                || !args[3].matches("install|status|remove"))
            throw new IllegalArgumentException("Expected PID START_TICKS AGENT_JAR ACTION REQUEST_PROPERTIES");
        Path jar = Paths.get(args[2]).toRealPath(), request = Paths.get(args[4]).toRealPath();
        Properties values = new Properties();
        try (InputStream input = Files.newInputStream(request)) { values.load(input); }
        if (!args[3].equals(values.getProperty("action"))) throw new IllegalArgumentException("Action differs from request");
        if (!request.getParent().equals(Paths.get(values.getProperty("runtime", "")).toRealPath()))
            throw new IllegalArgumentException("Request is outside runtime");
        String token = values.getProperty("session.token", "");
        if (!token.matches("[a-f0-9]{32,128}")) throw new IllegalArgumentException("Missing session owner");
        verify(args[0], args[1]);
        String[] command = new String(Files.readAllBytes(Paths.get("/proc", args[0], "cmdline")), StandardCharsets.UTF_8).split("\u0000");
        if (!matchesBootClasspath(command, "/vw/hmi/jar/MIBHMI-STD-H48.6223.14-bin.jar"))
            throw new IllegalStateException("Native profile differs from the running JVM boot classpath");
        verifyDigest(Paths.get("/proc", args[0], "root/vw/hmi/jar/MIBHMI-STD-H48.6223.14-bin.jar"), "02b0bfbc10755cd7e83b8367dccb6f62f35b49c2e5fc9f82d26fa15fc4f8b073");
        verifyDigest(Paths.get("/proc", args[0], "root/vw/hmi/lib/osgi.jar"), "69a64d1a1c4dd99b292f9d52af0bb25ad9d6d6b1260f6ce03f7fc7608b43844b");
        verify(args[0], args[1]);
        if ("install".equals(args[3]) && !new StudioClient().stationaryIdle()) throw new IllegalStateException("Fresh zero speed and stopped sound required");
        Class<?> api = Class.forName("com.sun.tools.attach.VirtualMachine");
        System.out.println("HMI_ATTACH_ATTEMPT"); System.out.flush();
        Object vm = call(api.getMethod("attach", String.class), null, args[0]);
        try {
            Properties properties = (Properties) call(api.getMethod("getSystemProperties"), vm);
            String main = properties.getProperty("sun.java.command", "");
            if (!main.equals("de.vw.mib.MIBMain") && !main.startsWith("de.vw.mib.MIBMain "))
                throw new IllegalStateException("Expected original HMI main class");
            verify(args[0], args[1]);
            call(api.getMethod("loadAgent", String.class, String.class), vm, jar.toString(), request.toString());
        } finally { call(api.getMethod("detach"), vm); }
        Path response = request.resolveSibling(request.getFileName() + ".reply");
        long deadline = System.nanoTime() + 25000000000L;
        while (!Files.isRegularFile(response)) {
            if (System.nanoTime() > deadline) throw new IOException("Attach reply timed out; inspect ownership before retrying");
            Thread.sleep(50);
        }
        verify(args[0], args[1]);
        Properties reply = new Properties();
        try (InputStream input = Files.newInputStream(response)) { reply.load(input); }
        if (!token.equals(reply.getProperty("session.token")) || !args[3].equals(reply.getProperty("action"))
                || !args[0].equals(reply.getProperty("pid")) || !args[1].equals(reply.getProperty("start_ticks")))
            throw new IllegalStateException("Attach reply identity differs");
        if (!"true".equals(reply.getProperty("ok"))) throw new IllegalStateException(reply.getProperty("error", "Agent failed"));
        System.out.println("HMI_DEMO_ATTACH_OK action=" + args[3] + " installed=" + reply.getProperty("installed"));
    }
    static boolean matchesBootClasspath(String[] arguments, String expected) {
        int hmiCount = 0; boolean found = false;
        for (String argument : arguments) if (argument.startsWith("-Xbootclasspath/a:")) {
            for (String entry : argument.substring("-Xbootclasspath/a:".length()).split(":")) {
                if (entry.startsWith("/vw/hmi/jar/MIBHMI-STD-") && entry.endsWith(".jar")) hmiCount++;
                if (entry.equals(expected)) found = true;
            }
        }
        return found && hmiCount == 1;
    }
    private static void verifyDigest(Path original, String expected) throws Exception {
        MessageDigest digest = MessageDigest.getInstance("SHA-256");
        try (InputStream input = Files.newInputStream(original)) {
            byte[] buffer = new byte[65536]; int count;
            while ((count = input.read(buffer)) != -1) digest.update(buffer, 0, count);
        }
        StringBuilder hex = new StringBuilder();
        for (byte value : digest.digest()) hex.append(String.format("%02x", value & 255));
        if (!expected.equals(hex.toString())) throw new IllegalStateException("Unsupported dependency: " + original.getFileName());
    }
    static void verify(String pid, String start) throws Exception {
        String stat = new String(Files.readAllBytes(Paths.get("/proc", pid, "stat")), StandardCharsets.US_ASCII);
        int end = stat.lastIndexOf(')');
        if (end < 0) throw new IllegalStateException("Malformed HMI identity");
        String[] fields = stat.substring(end + 1).trim().split("\\s+");
        if (fields.length < 20 || !start.equals(fields[19])) throw new IllegalStateException("HMI PID/starttime changed");
        for (String namespace : new String[]{"pid", "mnt"})
            if (!Files.readSymbolicLink(Paths.get("/proc", pid, "ns", namespace)).equals(Files.readSymbolicLink(Paths.get("/proc/self/ns", namespace))))
                throw new IllegalStateException("HMI namespace differs");
    }
    private static Object call(Method method, Object target, Object... args) throws Exception {
        try { return method.invoke(target, args); }
        catch (InvocationTargetException failure) {
            Throwable cause = failure.getCause();
            if (cause instanceof Exception) throw (Exception) cause;
            if (cause instanceof Error) throw (Error) cause;
            throw failure;
        }
    }
}
