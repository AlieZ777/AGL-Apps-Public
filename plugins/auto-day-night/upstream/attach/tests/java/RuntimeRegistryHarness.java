import lab.daynight.bridge.v1.RuntimeRegistry;
import java.util.concurrent.*;
import java.util.concurrent.atomic.*;

public final class RuntimeRegistryHarness {
    interface Work { void run() throws Exception; }
    static void refused(Work work, String message) throws Exception {
        try { work.run(); throw new AssertionError("accepted " + message); }
        catch (IllegalStateException expected) { if (!expected.getMessage().contains(message)) throw expected; }
    }
    public static void main(String[] args) throws Exception {
        long first = RuntimeRegistry.claim("a", "hash-a", "owner-a");
        refused(() -> RuntimeRegistry.claim("b", "hash-b", "owner-b"), "RUNTIME_BUSY");
        java.util.concurrent.atomic.AtomicBoolean checked = new java.util.concurrent.atomic.AtomicBoolean();
        RuntimeRegistry.register("owner-a", first, () -> {
            RuntimeRegistry.transition("owner-a", first, "RESTORING");
            RuntimeRegistry.transition("owner-a", first, "ORIGINAL");
            return null;
        }, () -> { checked.set(true); return null; });
        RuntimeRegistry.transition("owner-a", first, "INSTALLED");
        RuntimeRegistry.check();
        if (!checked.get()) throw new AssertionError("health hook not called");
        refused(() -> RuntimeRegistry.transition("owner-b", first, "RESTORING"), "OWNER_MISMATCH");
        RuntimeRegistry.transition("owner-a", first, "RESTORING");
        RuntimeRegistry.transition("owner-a", first, "RECOVERY_REQUIRED");
        refused(() -> RuntimeRegistry.claim("b", "hash-b", "owner-b"), "RUNTIME_BUSY");
        RuntimeRegistry.transition("owner-a", first, "RESTORING");
        RuntimeRegistry.transition("owner-a", first, "ORIGINAL");
        refused(() -> RuntimeRegistry.claim("a", "other-bytes", "owner-x"), "BUNDLE_ID_MISMATCH");
        long second = RuntimeRegistry.claim("a", "hash-a", "owner-a2");
        if (second <= first) throw new AssertionError("generation reused");
        refused(() -> RuntimeRegistry.transition("owner-a", first, "RESTORING"), "OWNER_MISMATCH");
        RuntimeRegistry.register("owner-a2", second, () -> {
            RuntimeRegistry.transition("owner-a2", second, "RESTORING");
            RuntimeRegistry.transition("owner-a2", second, "ORIGINAL");
            return null;
        }, () -> null);
        refused(() -> RuntimeRegistry.remove("owner-a"), "OWNER_MISMATCH");
        RuntimeRegistry.remove("owner-a2");
        CountDownLatch ready = new CountDownLatch(2), start = new CountDownLatch(1);
        AtomicInteger admitted = new AtomicInteger(), blocked = new AtomicInteger();
        Runnable racer = () -> { ready.countDown(); try { start.await();
            RuntimeRegistry.claim("race", "same", Thread.currentThread().getName()); admitted.incrementAndGet();
        } catch (IllegalStateException expected) { blocked.incrementAndGet(); }
          catch (Exception error) { throw new RuntimeException(error); } };
        Thread left = new Thread(racer, "left"), right = new Thread(racer, "right");
        left.start(); right.start(); ready.await(); start.countDown(); left.join(); right.join();
        if (admitted.get() != 1 || blocked.get() != 1) throw new AssertionError("multiple runtime owners");
        System.out.println("PASS owner isolation, recovery fence, bundle identity and concurrent admission");
    }
}
