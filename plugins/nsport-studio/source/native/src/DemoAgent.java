// SPDX-License-Identifier: GPL-3.0-only
package bench.hmidemo;

import java.io.*;
import java.lang.instrument.Instrumentation;
import java.lang.management.ManagementFactory;
import java.nio.file.*;
import java.util.*;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicBoolean;

/** Manual learning example; no backend, DSI mutation or class redefinition. */
public final class DemoAgent {
    // Keep this key stable while the builder rewrites the Java package per source revision.
    private static final String OWNER = "bench." + "nsport.native.active.owner";
    private static final ExecutorService CONTROL = Executors.newSingleThreadExecutor(work -> daemon(work, "HMI demo lifecycle"));
    private static Session session;

    public static void agentmain(String requestPath, Instrumentation ignored) throws Exception {
        Path requestFile = Paths.get(requestPath);
        if (!requestFile.isAbsolute() || Files.isSymbolicLink(requestFile) || Files.size(requestFile) > 16384)
            throw new IllegalArgumentException("Invalid request path");
        Properties request = new Properties();
        try (InputStream input = Files.newInputStream(requestFile)) { request.load(input); }
        String action = request.getProperty("action", ""), token = request.getProperty("session.token", "");
        Path root = Paths.get(request.getProperty("root", "")).toRealPath();
        Path runtime = Paths.get(request.getProperty("runtime", "")).toRealPath();
        if (!"manual".equals(request.getProperty("mode")) || !action.matches("install|status|remove")
                || !token.matches("[a-f0-9]{32,128}") || !requestFile.toRealPath().getParent().equals(runtime)
                || !pid().equals(request.getProperty("target.pid")) || !startTicks().equals(request.getProperty("target.start")))
            throw new IllegalArgumentException("Invalid manual request identity");
        CONTROL.execute(() -> {
            Properties reply = new Properties();
            try {
                if ("install".equals(action)) install(root, runtime, token,request.getProperty("backend.pid",""),request.getProperty("backend.start",""));
                else if ("remove".equals(action)) remove(token);
                else {
                    if (session != null) session.check(token);
                    else if (System.getProperty(OWNER) != null) throw new IllegalStateException("Another build owns this demo");
                }
                reply.setProperty("ok", "true");
            } catch (Throwable failure) {
                reply.setProperty("ok", "false");
                reply.setProperty("error", describe(failure));
            }
            reply.setProperty("action", action); reply.setProperty("session.token", token);
            reply.setProperty("pid", pid()); reply.setProperty("start_ticks", startTicks());
            reply.setProperty("installed", String.valueOf(session != null));
            if (session != null) {
                reply.setProperty("menu", session.menu.isRegistered() ? "registered" : "absent");
                reply.setProperty("page", session.page == null ? "closed" : "open");
                reply.setProperty("last.error", session.lastError);
                reply.setProperty("page.close.reason", session.lastCloseReason);
            }
            try { write(requestFile.resolveSibling(requestFile.getFileName() + ".reply"), reply); }
            catch (IOException failure) { System.err.println("HMI_DEMO_REPLY_FAILED " + failure.getClass().getSimpleName()); }
        });
    }

    private static void install(Path root, Path runtime, String token,String backendPid,String backendStart) throws Exception {
        if(!backendPid.matches("[1-9][0-9]*")||!backendStart.matches("[0-9]+")||!alive(backendPid,backendStart))throw new IllegalStateException("Managed backend identity missing or stale");
        if (session != null) {
            session.check(token);
            if (!session.enabled || !session.root.equals(root) || !session.runtime.equals(runtime)
                    || !session.menu.isRegistered()) throw new IllegalStateException("Remove the incomplete session before reinstalling");
            return;
        }
        if (!new StudioClient().stationaryIdle()) throw new IllegalStateException("Fresh zero speed and stopped sound required");
        Properties global = System.getProperties();
        synchronized (global) {
            if (global.getProperty(OWNER) != null) throw new IllegalStateException("Another build owns this demo");
            global.setProperty(OWNER, token);
        }
        Session candidate; try{candidate=new Session(root,runtime,token,backendPid,backendStart);}catch(RuntimeException|LinkageError e){releaseOwner(token);throw e;}
        session = candidate; // Retain cleanup ownership even when registration fails or times out.
        try { candidate.start(); }
        catch (Exception | LinkageError failure) {
            try { candidate.close(); session = null; releaseOwner(token); }
            catch (Exception cleanup) { failure.addSuppressed(cleanup); }
            throw failure;
        }
    }

    private static void remove(String token) throws Exception {
        if (session == null) {
            if (System.getProperty(OWNER) != null) throw new IllegalStateException("Use the original build to remove its session");
            return;
        }
        session.check(token); session.close(); session = null; releaseOwner(token);
    }

    private static void releaseOwner(String token) {
        Properties global = System.getProperties();
        synchronized (global) { if (token.equals(global.getProperty(OWNER))) global.remove(OWNER); }
    }

    private static final class Session {
        final Path root, runtime;
        final String token, backendPid, backendStart;
        final MenuModule menu = MenuModule.create();
        final ScheduledExecutorService clock = Executors.newScheduledThreadPool(2, work -> daemon(work, "HMI preview watcher"));
        final AtomicBoolean pending = new AtomicBoolean();
        volatile boolean enabled;
        final AtomicBoolean expiring = new AtomicBoolean();
        volatile long deadline, lastParked;
        volatile DemoPage page;
        volatile String lastError = "";
        volatile String lastCloseReason = "";
        Session(Path root, Path runtime, String token,String backendPid,String backendStart) { this.root = root; this.runtime = runtime; this.token = token;this.backendPid=backendPid;this.backendStart=backendStart; }
        void check(String value) { if (!token.equals(value)) throw new IllegalStateException("Session owner differs"); }
        void start() throws Exception {
            deadline = Long.MAX_VALUE;
            lastParked = System.nanoTime();
            enabled = true; menu.install(root, this::open);
            clock.scheduleWithFixedDelay(() -> {
                if (!enabled) return;
                try {
                    if (!alive(backendPid,backendStart)) { expire(); return; }
                    if(new StudioClient().read().parked)lastParked=System.nanoTime();else lastParked=0;
                } catch (Exception | LinkageError failure) { lastParked=0; if(!alive(backendPid,backendStart))expire(); }
            }, 0, 350, TimeUnit.MILLISECONDS);
            clock.scheduleWithFixedDelay(() -> {
                if (!enabled || !pending.compareAndSet(false, true)) return;
                try { MenuModule.ui().invoke(() -> {
                    try { if (page != null) {
                        String reason = !enabled ? "disabled" : !page.isMounted() ? "native-context-changed"
                            : System.nanoTime() >= deadline ? "deadline"
                            : (lastParked==0||System.nanoTime()-lastParked > 1500000000L) ? "stationary-data-unavailable" : "";
                        if (!reason.isEmpty()) { lastCloseReason=reason; System.out.println("NSPORT_PAGE_CLOSED " + reason); closePage(); }
                    } }
                    catch (RuntimeException failure) { lastError = describe(failure); }
                    finally { pending.set(false); }
                }); } catch (RuntimeException failure) { pending.set(false); }
            }, 250, 250, TimeUnit.MILLISECONDS);
        }
        void expire() {
            enabled = false;
            if (expiring.compareAndSet(false,true)) CONTROL.execute(() -> {
                try { if (session == this) remove(token); }
                catch (Exception | LinkageError failure) { lastError = "Automatic cleanup failed: " + failure.getClass().getSimpleName(); }
            });
        }
        void open() {
            if (!enabled) return;
            if(lastParked==0||System.nanoTime()-lastParked>1000000000L)return;
            try {
                if (page != null && page.isMounted()) return;
                closePage(); page = DemoPage.open(); lastError = ""; lastCloseReason = "";
            } catch (RuntimeException | LinkageError failure) { lastError = describe(failure); }
        }
        void closePage() { if (page != null) { page.close(); page = null; } }
        void close() throws Exception {
            enabled = false; clock.shutdownNow();
            Exception error = null;
            FutureTask<Void> close = new FutureTask<>(() -> { closePage(); return null; });
            try { MenuModule.ui().invoke(close); close.get(4, TimeUnit.SECONDS); }
            catch (Exception failure) { /* Keep own queued cleanup alive; do not drop session ownership. */ error = failure; }
            // Page cleanup failure must not skip menu withdrawal.
            try { menu.remove(); }
            catch (Exception failure) { if (error == null) error = failure; else error.addSuppressed(failure); }
            if (error != null) throw error;
        }
    }

    private static boolean alive(String p,String ticks){try{String st=new String(Files.readAllBytes(Paths.get("/proc",p,"stat")),"US-ASCII");String[] fields=st.substring(st.lastIndexOf(')')+1).trim().split("\\s+");return fields.length>19&&!"Z".equals(fields[0])&&ticks.equals(fields[19]);}catch(Exception e){return false;}}
    private static String describe(Throwable t){String s=t.getClass().getSimpleName()+": "+String.valueOf(t.getMessage());if(t.getCause()!=null)s+=" / "+t.getCause().getClass().getSimpleName()+": "+String.valueOf(t.getCause().getMessage());return s.length()>500?s.substring(0,500):s;}
    private static Thread daemon(Runnable work, String name) { Thread thread = new Thread(work, name); thread.setDaemon(true); return thread; }
    private static String pid() { return ManagementFactory.getRuntimeMXBean().getName().split("@", 2)[0]; }
    private static String startTicks() {
        try {
            String stat = new String(Files.readAllBytes(Paths.get("/proc/self/stat")), "US-ASCII");
            return stat.substring(stat.lastIndexOf(')') + 1).trim().split("\\s+")[19];
        } catch (IOException failure) { return "unavailable"; }
    }
    private static void write(Path output, Properties reply) throws IOException {
        Path temporary = Files.createTempFile(output.getParent(), ".demo-reply-", ".tmp");
        try {
            try (OutputStream stream = Files.newOutputStream(temporary)) { reply.store(stream, "Manual HMI demo"); }
            Files.move(temporary, output, StandardCopyOption.ATOMIC_MOVE, StandardCopyOption.REPLACE_EXISTING);
        } finally { Files.deleteIfExists(temporary); }
    }
}
