package generated.de.vw.mib.appui.controlcenter.internal.view;

import de.vw.mib.graphics.Color;
import de.vw.mib.graphics.Color4f;
import de.vw.mib.graphics.Dimension;
import de.vw.mib.graphics.Graphics3D;
import de.vw.mib.graphics.Rectangle;
import de.vw.mib.graphics.display.DisplayManager;
import de.vw.mib.graphics.drawable.offscreen.OffscreenDrawable;
import de.vw.mib.graphics.image.Image;
import de.vw.mib.properties.values.ResourceDescriptor;
import de.vw.mib.timer.Timer;
import de.vw.mib.widgets.internal.ServiceManager;
import de.vw.mib.widgets.models.ContainerModel;
import de.vw.mib.widgets.models.ScreenModel;
import de.vw.mib.widgets.models.ViewModel;
import de.vw.mib.widgets.models.WidgetModel;
import de.vw.mib.widgets.ui.WidgetUI;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

/** UI-thread theme blending through the factory screen renderer. */
public final class ThemeTransition {
    private static Object desktop;
    private static Method screenMethod, viewsMethod;
    private static Thread uiThread;
    private static ScreenModel screen;
    private static ScreenUI wrapper;
    private static Timer timer;
    private static Runnable completed;
    private static boolean running, warned;
    private static long epoch;
    private static volatile boolean otherRenderThread;
    private static int targetMode;
    private static double startMix, currentMix;
    private static long startedNanos, durationNanos;
    private static Object[] initialViews;
    private static boolean[] initialVisibility;
    private static WidgetModel[] initialWidgets;
    private static boolean[] initialWidgetVisibility;
    private static long[] initialDisplayables;

    private ThemeTransition() {}

    public static void start(Object factoryDesktop) throws Exception {
        if (desktop != null) throw new IllegalStateException("Theme renderer is already active");
        epoch++;
        uiThread = Thread.currentThread();
        desktop = factoryDesktop;
        screenMethod = factoryDesktop.getClass().getMethod("getScreen");
        viewsMethod = factoryDesktop.getClass().getMethod("getCurrentViews");
        targetMode = Color.getDayNightMode().ordinal();
        currentMix = targetMode;
        otherRenderThread = false;
        warned = false;
        attachScreen();
    }

    public static void apply(int mode, int durationMS, Runnable onCompleted) {
        requireUI();
        if (mode < 0 || mode > 1) throw new IllegalArgumentException("Expected day or night");
        if (!validDuration(durationMS)) throw new IllegalArgumentException("Unsupported theme duration");
        long now = System.nanoTime();
        currentMix = mixAt(now);
        targetMode = mode;
        completed = onCompleted;
        setMode(mode);
        if (durationMS == 0 || otherRenderThread || wrapper == null || currentMix == mode) {
            finish();
            return;
        }
        try {
            startMix = currentMix;
            startedNanos = now;
            durationNanos = durationMS * 1000000L;
            captureScene();
            if (timer == null) {
                final long installedEpoch = epoch;
                timer = ServiceManager.timerManager.createTimer("BetterMebThemeTransition", 16, true,
                    () -> { if (installedEpoch == epoch) tick(); }, ServiceManager.eventDispatcher);
            }
            running = true;
            timer.start();
            redraw();
        } catch (Exception | LinkageError error) {
            fallback(error);
        }
    }

    public static void check() throws Exception {
        requireUI();
        ScreenModel latest = (ScreenModel) screenMethod.invoke(desktop);
        if (latest != screen) {
            if (running) finish();
            detachScreen();
            attachScreen();
        } else if (wrapper != null && screen.getUI() != wrapper) {
            if (running) finish();
            wrapper.disposeBuffer();
            wrapper = null;
        }
        if (otherRenderThread && running) finish();
    }

    public static void stop() {
        if (desktop == null) return;
        requireUI();
        epoch++;
        completed = null;
        running = false;
        if (timer != null) timer.stop();
        detachScreen();
        timer = null;
        desktop = null;
        screenMethod = null;
        viewsMethod = null;
        initialViews = null;
        initialVisibility = null;
        initialWidgets = null;
        initialWidgetVisibility = null;
        initialDisplayables = null;
        uiThread = null;
    }

    private static boolean validDuration(int duration) {
        return duration == 0 || duration == 200 || duration == 300 || duration == 500 || duration == 800;
    }

    private static void requireUI() {
        if (desktop == null || Thread.currentThread() != uiThread)
            throw new IllegalStateException("Theme operation requires the original UI dispatcher");
    }

    private static void attachScreen() throws Exception {
        screen = (ScreenModel) screenMethod.invoke(desktop);
        if (screen != null && screen.getUI() != null) {
            wrapper = new ScreenUI(screen.getUI());
            screen.setUI(wrapper);
        }
    }

    private static void detachScreen() {
        if (wrapper != null) {
            if (screen.getUI() == wrapper) screen.setUI(wrapper.original);
            wrapper.disposeBuffer();
            wrapper = null;
        }
        screen = null;
    }

    private static void setMode(int mode) {
        Color.setDayNightMode(mode);
        Image.setDayNightMode(mode);
        ResourceDescriptor.setDayNightMode(mode);
    }

    private static double mixAt(long now) {
        if (!running) return currentMix;
        double progress = Math.min(1.0, Math.max(0.0, (double) (now - startedNanos) / durationNanos));
        double eased = progress * progress * (3.0 - 2.0 * progress);
        return startMix + (targetMode - startMix) * eased;
    }

    private static void tick() {
        if (!running) return;
        try {
            if (otherRenderThread || screen.getUI() != wrapper || sceneChanged() || !screen.isPaintable()) {
                finish();
                return;
            }
            currentMix = mixAt(System.nanoTime());
            redraw();
            // A hidden/replaced screen may never paint the last frame.
            if (System.nanoTime() - startedNanos > durationNanos + 1000000000L) finish();
        } catch (Exception | LinkageError error) {
            fallback(error);
        }
    }

    private static void redraw() {
        if (screen != null) {
            screen.invalidate();
            screen.repaint();
        }
    }

    private static void finish() {
        running = false;
        currentMix = targetMode;
        setMode(targetMode);
        if (timer != null) timer.stop();
        if (wrapper != null) wrapper.disposeBuffer();
        redraw();
        Runnable callback = completed;
        completed = null;
        if (callback != null) callback.run();
    }

    private static void fallback(Throwable error) {
        if (!warned) {
            warned = true;
            System.err.println("DAYNIGHT_ATTACH theme blending unavailable: " + error);
        }
        finish();
    }

    private static void captureScene() throws Exception {
        initialViews = ((Object[]) viewsMethod.invoke(desktop)).clone();
        initialVisibility = new boolean[initialViews.length];
        for (int index = 0; index < initialViews.length; index++)
            initialVisibility[index] = ((ViewModel) initialViews[index]).is_visible();
        List<WidgetModel> widgets = new ArrayList<>();
        collectWidgets(screen, widgets);
        initialWidgets = widgets.toArray(new WidgetModel[widgets.size()]);
        initialWidgetVisibility = new boolean[initialWidgets.length];
        for (int index = 0; index < initialWidgets.length; index++)
            initialWidgetVisibility[index] = initialWidgets[index].is_visible();
        initialDisplayables = displayables();
    }

    private static boolean sceneChanged() throws Exception {
        Object[] latest = (Object[]) viewsMethod.invoke(desktop);
        if (latest.length != initialViews.length) return true;
        for (int index = 0; index < latest.length; index++)
            if (latest[index] != initialViews[index]
                    || ((ViewModel) latest[index]).is_visible() != initialVisibility[index]) return true;
        List<WidgetModel> widgets = new ArrayList<>();
        collectWidgets(screen, widgets);
        if (widgets.size() != initialWidgets.length) return true;
        for (int index = 0; index < initialWidgets.length; index++)
            if (widgets.get(index) != initialWidgets[index]
                    || widgets.get(index).is_visible() != initialWidgetVisibility[index]) return true;
        return !Arrays.equals(initialDisplayables, displayables());
    }

    private static void collectWidgets(WidgetModel widget, List<WidgetModel> destination) {
        destination.add(widget);
        if (widget instanceof ContainerModel) {
            ContainerModel container = (ContainerModel) widget;
            for (int index = 0; index < container.getChildCount(); index++)
                collectWidgets(container.getChild(index), destination);
        }
    }

    private static long[] displayables() throws Exception {
        DisplayManager manager = ServiceManager.displayManager;
        if (manager == null) return new long[0];
        int display = screen.getDisplayId();
        int[] active = manager.getActiveDisplayables(display).clone();
        Arrays.sort(active);
        long[] state = new long[active.length * 3];
        for (int index = 0; index < active.length; index++) {
            int id = active[index];
            state[index * 3] = id;
            state[index * 3 + 1] = manager.getDisplayableZLevel(display, id);
            state[index * 3 + 2] = Float.floatToIntBits(manager.getDisplayableOpacity(display, id));
        }
        return state;
    }

    private static final class ScreenUI implements WidgetUI {
        final WidgetUI original;
        private OffscreenDrawable buffer;

        ScreenUI(WidgetUI original) { this.original = original; }
        public void init() { original.init(); }
        public void deInit() { disposeBuffer(); original.deInit(); }
        public WidgetModel getWidget() { return original.getWidget(); }
        public void setWidget(WidgetModel widget) { original.setWidget(widget); }

        void disposeBuffer() {
            if (buffer != null) {
                buffer.dispose();
                buffer = null;
            }
        }

        public void paint(Graphics3D graphics, ViewModel view, WidgetModel widget,
                Rectangle clipping, Rectangle bounds, boolean drawBounds, float alpha, int z) {
            if (Thread.currentThread() != uiThread) {
                otherRenderThread = true;
                original.paint(graphics, view, widget, clipping, bounds, drawBounds, alpha, z);
                return;
            }
            if (!running) {
                original.paint(graphics, view, widget, clipping, bounds, drawBounds, alpha, z);
                return;
            }
            currentMix = mixAt(System.nanoTime());
            if (currentMix == targetMode) {
                setMode(targetMode);
                widget.invalidate();
                original.paint(graphics, view, widget, clipping, bounds, drawBounds, alpha, z);
                finish();
                return;
            }
            try {
                if (!graphics.isFrameBuffersSupported() || !graphics.isBlendColorAvailable())
                    throw new IllegalStateException("Framebuffer or constant-alpha blending is unavailable");
                Dimension maximum = new Dimension();
                graphics.getDrawableManager().getMaxOffscreenDrawableSize(maximum);
                if (bounds.width <= 0 || bounds.height <= 0
                        || bounds.width > maximum.width || bounds.height > maximum.height)
                    throw new IllegalStateException("Screen exceeds the original offscreen limits");
                if (buffer == null || buffer.getSourceWidth() != bounds.width
                        || buffer.getSourceHeight() != bounds.height) {
                    disposeBuffer();
                    buffer = graphics.getDrawableManager().createOffscreenDrawable(bounds.width, bounds.height, true);
                    buffer.setName("BetterMebDayNightTransition");
                }
                // Both passes draw the current widget state, including touch feedback and alerts.
                OffscreenDrawable retained = buffer;
                retained.reference();
                try {
                    setMode(1);
                    widget.invalidate();
                    retained.prepareGraphics(graphics, bounds, Color4f.BLACK_TRANSPARENT);
                    try {
                        original.paint(graphics, view, widget, bounds, bounds, drawBounds, alpha, z);
                    } finally {
                        retained.restoreGraphics(graphics, bounds);
                    }
                    if (!retained.isValid()) throw new IllegalStateException("Original offscreen atlas is full");
                    setMode(0);
                    widget.invalidate();
                    original.paint(graphics, view, widget, clipping, bounds, drawBounds, alpha, z);
                    if (!retained.isValid()) throw new IllegalStateException("Original offscreen content was evicted");
                    blend(graphics, bounds, (float) currentMix);
                } finally {
                    retained.dispose();
                }
            } catch (Exception | LinkageError error) {
                setMode(targetMode);
                widget.invalidate();
                original.paint(graphics, view, widget, clipping, bounds, drawBounds, alpha, z);
                fallback(error);
            } finally {
                setMode(targetMode);
                widget.invalidate();
            }
        }

        private void blend(Graphics3D graphics, Rectangle bounds, float mix) throws Exception {
            Graphics3D.Blend.Factor sourceRGB = graphics.getBlendFactorSourceRGB();
            Graphics3D.Blend.Factor destinationRGB = graphics.getBlendFactorDestinationRGB();
            Graphics3D.Blend.Factor sourceAlpha = graphics.getBlendFactorSourceAlpha();
            Graphics3D.Blend.Factor destinationAlpha = graphics.getBlendFactorDestinationAlpha();
            Graphics3D.Blend.Equation equationRGB = graphics.getBlendEquationRGB();
            Graphics3D.Blend.Equation equationAlpha = graphics.getBlendEquationAlpha();
            Color4f color = new Color4f(0f, 0f, 0f, 0f);
            graphics.getBlendColor(color);
            boolean blending = graphics.isBlendingEnabled();
            try {
                graphics.setBlendingEnabled(true);
                graphics.setBlendColor(1f, 1f, 1f, mix);
                graphics.setBlendEquationSeparate(Graphics3D.Blend.Equation.ADD, Graphics3D.Blend.Equation.ADD);
                graphics.setBlendFactorsSeparate(Graphics3D.Blend.Factor.CONSTANT_ALPHA,
                    Graphics3D.Blend.Factor.ONE_MINUS_CONSTANT_ALPHA, Graphics3D.Blend.Factor.CONSTANT_ALPHA,
                    Graphics3D.Blend.Factor.ONE_MINUS_CONSTANT_ALPHA);
                buffer.setAlpha(1f);
                buffer.setDestinationWidth(bounds.width);
                buffer.setDestinationHeight(bounds.height);
                buffer.draw(0f, 0f);
            } finally {
                graphics.setBlendFactorsSeparate(sourceRGB, destinationRGB, sourceAlpha, destinationAlpha);
                graphics.setBlendEquationSeparate(equationRGB, equationAlpha);
                graphics.setBlendColor(color);
                graphics.setBlendingEnabled(blending);
            }
        }
    }
}
