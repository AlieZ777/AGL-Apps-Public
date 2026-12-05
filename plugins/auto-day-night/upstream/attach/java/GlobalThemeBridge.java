package lab.daynight.bridge.v2;

import java.util.function.BiFunction;

/** Stable ABI in the system target loader, shared across isolated runtime builds. */
public final class GlobalThemeBridge {
    public static final String ABI = "daynight-global-source-v2-20261202";
    private static volatile Registration registration;

    private GlobalThemeBridge() {}

    public static synchronized void setFilter(String owner, BiFunction<Object, int[], Integer> filter) {
        if (owner == null || owner.isEmpty() || filter == null)
            throw new IllegalArgumentException("A source filter requires its owner and callback");
        if (registration != null && !registration.owner.equals(owner))
            throw new IllegalStateException("OWNER_MISMATCH: global source filter belongs to another session");
        registration = new Registration(owner, filter);
    }

    public static synchronized void removeFilter(String owner) {
        if (registration == null) return;
        if (!registration.owner.equals(owner))
            throw new IllegalStateException("OWNER_MISMATCH: cannot remove another global source filter");
        registration = null;
    }

    public static int filterSystem(Object target, int requested, int desired) {
        return filter(target, 0, requested, desired);
    }

    public static int filterMap(Object target, int requested, int desired) {
        return filter(target, 1, requested, desired);
    }

    private static int filter(Object target, int kind, int requested, int desired) {
        Registration active = registration;
        if (active == null) return desired;
        Integer filtered = active.filter.apply(target, new int[]{kind, requested, desired});
        if (filtered == null || filtered < 0 || filtered > 1)
            throw new IllegalStateException("Global theme filter returned an invalid effective mode");
        return filtered;
    }

    private static final class Registration {
        final String owner;
        final BiFunction<Object, int[], Integer> filter;

        Registration(String owner, BiFunction<Object, int[], Integer> filter) {
            this.owner = owner;
            this.filter = filter;
        }
    }
}
