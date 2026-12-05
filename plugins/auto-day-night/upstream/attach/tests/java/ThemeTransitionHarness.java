import generated.de.vw.mib.appui.controlcenter.internal.view.ThemeTransition;
import de.vw.mib.graphics.*;
import de.vw.mib.graphics.display.DisplayManager;
import de.vw.mib.graphics.drawable.DrawableManager;
import de.vw.mib.graphics.drawable.offscreen.OffscreenDrawable;
import de.vw.mib.event.dispatcher.ViewEventDispatcher;
import de.vw.mib.timer.Timer;
import de.vw.mib.timer.TimerManager;
import de.vw.mib.widgets.internal.ServiceManager;
import de.vw.mib.widgets.models.*;
import de.vw.mib.widgets.ui.WidgetUI;
import java.lang.reflect.*;
import java.util.*;

/** Exercises the real helper against pinned HMI interfaces without a native renderer. */
public class ThemeTransitionHarness {
    static Runnable tick;
    static int completed, disposals, prepares, restores, state, draws, references, atlasPressureAttempts;
    static boolean failDraw;
    static boolean offscreenValid = true;
    static boolean alertVisible;
    static float blendWeight;
    static final List<Integer> paintedModes = new ArrayList<>();
    static final List<Integer> paintedStates = new ArrayList<>();
    static final Graphics3D.Blend.Factor[] initialFactors = {
        Graphics3D.Blend.Factor.SRC_ALPHA, Graphics3D.Blend.Factor.ONE_MINUS_SRC_ALPHA,
        Graphics3D.Blend.Factor.ONE, Graphics3D.Blend.Factor.ZERO};
    static Graphics3D.Blend.Factor[] factors = initialFactors.clone();
    static Graphics3D.Blend.Equation equationRGB = Graphics3D.Blend.Equation.SUBTRACT;
    static Graphics3D.Blend.Equation equationAlpha = Graphics3D.Blend.Equation.MAX;
    static Color4f blendColor = new Color4f(0.1f, 0.2f, 0.3f, 0.4f);
    static boolean blending;

    @SuppressWarnings("unchecked")
    static <T> T proxy(Class<T> type, InvocationHandler handler) {
        return (T) Proxy.newProxyInstance(type.getClassLoader(), new Class<?>[]{type}, (object, method, args) -> {
            if (method.getDeclaringClass() == Object.class) {
                if (method.getName().equals("hashCode")) return System.identityHashCode(object);
                if (method.getName().equals("equals")) return object == args[0];
                return type.getSimpleName();
            }
            Object value = handler.invoke(object, method, args);
            if (value != null || !method.getReturnType().isPrimitive()) return value;
            if (method.getReturnType() == boolean.class) return false;
            if (method.getReturnType() == int.class) return 0;
            if (method.getReturnType() == long.class) return 0L;
            if (method.getReturnType() == float.class) return 0f;
            if (method.getReturnType() == double.class) return 0d;
            return null;
        });
    }

    static class ScreenState implements InvocationHandler {
        WidgetUI current;
        ScreenModel screen;
        WidgetModel alert = proxy(WidgetModel.class, (object, method, args) -> {
            if (method.getName().equals("is_visible")) return alertVisible;
            return null;
        });
        ScreenState() {
            current = proxy(WidgetUI.class, (object, method, args) -> {
                if (method.getName().equals("paint")) {
                    paintedModes.add(Color.getDayNightMode().ordinal());
                    paintedStates.add(state);
                    if (Color.getDayNightMode().ordinal() == 0 && prepares > 0) {
                        atlasPressureAttempts++;
                        if (references == 0) offscreenValid = false;
                    }
                }
                if (method.getName().equals("getWidget")) return screen;
                return null;
            });
            screen = proxy(ScreenModel.class, this);
        }
        public Object invoke(Object object, Method method, Object[] args) {
            switch (method.getName()) {
                case "getUI": return current;
                case "setUI": current = (WidgetUI) args[0]; current.setWidget(screen); return null;
                case "get_width": return 1280;
                case "get_height": return 720;
                case "getChildCount": return 1;
                case "getChild": return alert;
                case "isPaintable": case "is_visible": return true;
                default: return null;
            }
        }
    }

    public static class Desktop {
        final ScreenState data = new ScreenState();
        ViewModel[] views = new ViewModel[]{data.screen};
        public ScreenModel getScreen() { return data.screen; }
        public ViewModel[] getCurrentViews() { return views; }
    }

    static void field(String name, Object value) throws Exception {
        Field field = ThemeTransition.class.getDeclaredField(name);
        field.setAccessible(true);
        field.set(null, value);
    }

    static Object field(String name) throws Exception {
        Field field = ThemeTransition.class.getDeclaredField(name);
        field.setAccessible(true);
        return field.get(null);
    }

    static void assertTrue(boolean value, String reason) {
        if (!value) throw new AssertionError(reason);
    }

    static Graphics3D graphics() {
        OffscreenDrawable buffer = proxy(OffscreenDrawable.class, (object, method, args) -> {
            switch (method.getName()) {
                case "getSourceWidth": return 1280;
                case "getSourceHeight": return 720;
                case "isValid": return offscreenValid;
                case "prepareGraphics": prepares++; offscreenValid = true; return null;
                case "restoreGraphics": restores++; return null;
                case "reference": references++; return null;
                case "dispose":
                    if (references > 0) references--;
                    else disposals++;
                    return null;
                case "draw":
                    draws++;
                    assertTrue(offscreenValid, "Day-theme rendering evicted the retained night texture");
                    assertTrue(factors[0] == Graphics3D.Blend.Factor.CONSTANT_ALPHA
                        && factors[1] == Graphics3D.Blend.Factor.ONE_MINUS_CONSTANT_ALPHA,
                        "Offscreen blend did not use constant interpolation factors");
                    if (failDraw) throw new IllegalStateException("injected draw failure");
                    return null;
                default: return null;
            }
        });
        DrawableManager drawables = proxy(DrawableManager.class, (object, method, args) -> {
            if (method.getName().equals("getMaxOffscreenDrawableSize")) {
                ((Dimension) args[0]).setSize(4096, 4096);
            }
            if (method.getName().equals("createOffscreenDrawable")) {
                assertTrue(Boolean.TRUE.equals(args[2]), "Offscreen rendering must preserve the original projection");
                return buffer;
            }
            return null;
        });
        return proxy(Graphics3D.class, (object, method, args) -> {
            switch (method.getName()) {
                case "isFrameBuffersSupported": case "isBlendColorAvailable": return true;
                case "getDrawableManager": return drawables;
                case "getBlendFactorSourceRGB": return factors[0];
                case "getBlendFactorDestinationRGB": return factors[1];
                case "getBlendFactorSourceAlpha": return factors[2];
                case "getBlendFactorDestinationAlpha": return factors[3];
                case "setBlendFactorsSeparate":
                    factors = new Graphics3D.Blend.Factor[]{(Graphics3D.Blend.Factor) args[0],
                        (Graphics3D.Blend.Factor) args[1], (Graphics3D.Blend.Factor) args[2],
                        (Graphics3D.Blend.Factor) args[3]};
                    return null;
                case "getBlendEquationRGB": return equationRGB;
                case "getBlendEquationAlpha": return equationAlpha;
                case "setBlendEquationSeparate":
                    equationRGB = (Graphics3D.Blend.Equation) args[0];
                    equationAlpha = (Graphics3D.Blend.Equation) args[1]; return null;
                case "getBlendColor": ((Color4f) args[0]).set(blendColor); return null;
                case "isBlendingEnabled": return blending;
                case "setBlendingEnabled": blending = (Boolean) args[0]; return null;
                case "setBlendColor":
                    if (args.length == 4) {
                        blendWeight = (Float) args[3];
                        blendColor = new Color4f((Float) args[0], (Float) args[1], (Float) args[2], (Float) args[3]);
                    } else blendColor = new Color4f((Color4f) args[0]);
                    return null;
                default: return null;
            }
        });
    }

    static void paint(Desktop desktop, Graphics3D graphics) {
        Rectangle bounds = new Rectangle(0, 0, 1280, 720);
        desktop.data.current.paint(graphics, desktop.data.screen, desktop.data.screen,
            bounds, bounds, false, 1f, 0);
    }

    static void assertGraphicsRestored() {
        assertTrue(Arrays.equals(factors, initialFactors), "Blend factors leaked after paint");
        assertTrue(equationRGB == Graphics3D.Blend.Equation.SUBTRACT
            && equationAlpha == Graphics3D.Blend.Equation.MAX, "Blend equation leaked after paint");
        assertTrue(!blending && blendColor.equals(new Color4f(0.1f, 0.2f, 0.3f, 0.4f)),
            "Blend color or enable state leaked after paint");
    }

    public static void main(String[] args) throws Exception {
        Timer timer = proxy(Timer.class, (object, method, values) -> null);
        ServiceManager.timerManager = proxy(TimerManager.class, (object, method, values) -> {
            if (method.getName().equals("createTimer")) { tick = (Runnable) values[3]; return timer; }
            return null;
        });
        ServiceManager.eventDispatcher = proxy(ViewEventDispatcher.class, (object, method, values) -> {
            if (method.getName().equals("invoke")) ((Runnable) values[0]).run();
            return null;
        });
        ServiceManager.displayManager = proxy(DisplayManager.class, (object, method, values) -> {
            if (method.getName().equals("getActiveDisplayables")) return new int[]{42};
            if (method.getName().equals("getDisplayableOpacity")) return 1f;
            return null;
        });
        Color.setDayNightMode(0);
        Desktop desktop = new Desktop();
        WidgetUI original = desktop.data.current;
        Graphics3D graphics = graphics();
        ThemeTransition.start(desktop);
        ThemeTransition.apply(1, 500, () -> completed++);
        field("startedNanos", System.nanoTime() - 250000000L);
        state = 7;
        paint(desktop, graphics);
        assertTrue(paintedModes.equals(Arrays.asList(1, 0)), "Both themes must render the live state");
        assertTrue(paintedStates.equals(Arrays.asList(7, 7)), "Rendering froze the widget state");
        assertTrue(blendWeight > 0.4f && blendWeight < 0.6f, "Incorrect halfway blend weight");
        assertTrue(Color.getDayNightMode().ordinal() == 1, "Renderer leaked the temporary day mode");
        assertTrue(atlasPressureAttempts > 0, "Atlas-pressure regression did not exercise the day pass");
        assertGraphicsRestored();
        state = 8;
        paint(desktop, graphics);
        assertTrue(paintedStates.subList(2, 4).equals(Arrays.asList(8, 8)),
            "Later transition frame reused a frozen screenshot");
        double oldMix = (Double) field("currentMix");
        ThemeTransition.apply(0, 300, () -> completed++);
        assertTrue(Math.abs((Double) field("startMix") - oldMix) < 0.1, "Reversal jumped to an endpoint");
        field("startedNanos", System.nanoTime() - 400000000L);
        paint(desktop, graphics);
        assertTrue(completed == 1, "Final visible frame did not complete exactly once");
        assertTrue(prepares == restores && disposals == 1, "Offscreen resource was not balanced");
        assertTrue(references == 0, "Offscreen atlas reservation leaked after reversal");

        ThemeTransition.apply(1, 800, () -> completed++);
        desktop.views = new ViewModel[]{desktop.data.screen, proxy(ViewModel.class, (object, method, values) -> null)};
        tick.run();
        assertTrue(completed == 2 && !(Boolean) field("running"), "New priority view did not end blending");
        desktop.views = new ViewModel[]{desktop.data.screen};

        ThemeTransition.apply(0, 200, () -> completed++);
        failDraw = true;
        field("startedNanos", System.nanoTime() - 100000000L);
        paint(desktop, graphics);
        assertTrue(completed == 3 && Color.getDayNightMode().ordinal() == 0, "Draw failure did not restore target theme");
        assertTrue(prepares == restores, "Draw failure leaked framebuffer state");
        assertGraphicsRestored();
        failDraw = false;

        ThemeTransition.apply(1, 300, () -> completed++);
        alertVisible = true;
        tick.run();
        assertTrue(completed == 4 && !(Boolean) field("running"),
            "Alert becoming visible within the existing view did not end blending");

        ThemeTransition.apply(0, 500, () -> completed++);
        Thread renderer = new Thread(() -> paint(desktop, graphics));
        renderer.start(); renderer.join();
        tick.run();
        assertTrue(completed == 5 && !(Boolean) field("running"), "Foreign renderer thread did not disable blending");
        ThemeTransition.apply(1, 0, () -> completed++);
        assertTrue(completed == 6 && Color.getDayNightMode().ordinal() == 1, "Disabled blending did not commit immediately");
        ThemeTransition.stop();
        assertTrue(desktop.data.current == original, "Stop did not restore the original screen UI");
        ThemeTransition.start(desktop);
        ThemeTransition.apply(0, 500, () -> completed++);
        field("startedNanos", System.nanoTime() - 250000000L);
        paint(desktop, graphics);
        int beforeStop = disposals;
        ThemeTransition.stop();
        tick.run();
        assertTrue(completed == 6 && disposals == beforeStop + 1,
            "Stop leaked an active buffer or delivered a stale completion");
        assertTrue(desktop.data.current == original, "Active stop did not restore the original screen UI");
        System.out.println("PASS theme rendering, reversal, priority, failure, thread confinement and cleanup");
    }
}
