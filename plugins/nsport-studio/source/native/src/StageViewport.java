// SPDX-License-Identifier: GPL-3.0-only
// Adapted from AGL-Apps/plugins/ble-tpms; see ../SOURCES.md.
package bench.hmidemo;

import de.vw.mib.event.TouchEvent;
import de.vw.mib.graphics.Insets;
import de.vw.mib.widgets.Container;
import de.vw.mib.widgets.controller.DefaultViewController;
import de.vw.mib.widgets.event.touch.TouchDelegatorEvent;
import de.vw.mib.widgets.models.ScreenAreaModel;
import de.vw.mib.widgets.models.ViewModel;
import de.vw.mib.widgets.models.WidgetModel;
import de.vw.mib.widgets.params.ViewParams;

/** HMI demo bounds follow the native desktop content area; no native widgets are replaced. UI thread only. */
final class StageViewport {
    private static final String STAGE = "ScreenAreaStage";
    private static final String MAIN_BAR = "ScreenAreaMainBar";
    private static final String DESKTOP = "GenericDesktop3Layout";
    // The factory control center starts its pull-down gesture in the top 28 screen pixels.
    private static final int TOP_GESTURE_HEIGHT = 28;

    // Coordinates relative to the Screen, not absolute display coordinates.
    final int x, y, width, height;
    private final Container screen;
    private final Container parent;
    private final Container stage, mainBar;
    private final ViewModel originalContent;
    private final int screenWidth, screenHeight, mountX, mountY;
    private final int topTouchInset;

    static StageViewport forScreen(Container screen) {
        Container stage = namedArea(screen, STAGE);
        if (stage != null) return new StageViewport(screen, screen, stage);
        for (WidgetModel child : screen.getChildren()) {
            if (child instanceof Container && DESKTOP.equals(child.get_name())) {
                Container desktop = (Container) child;
                stage = namedArea(desktop, STAGE);
                if (stage != null) return new StageViewport(screen, desktop, stage);
            }
        }
        // Do not fall back to a full-screen overlay when the vehicle's desktop changes.
        throw new IllegalStateException("native ScreenAreaStage unavailable");
    }

    private StageViewport(Container screen, Container parent, Container stage) {
        this.screen = screen;
        this.parent = parent;
        this.stage = stage;
        screenWidth = screen.get_width();
        screenHeight = screen.get_height();
        x = stage.getAbsX() - screen.getAbsX();
        y = stage.getAbsY() - screen.getAbsY();
        topTouchInset = Math.max(0, TOP_GESTURE_HEIGHT - y);
        width = stage.get_width();
        height = stage.get_height();
        mountX = stage.get_x();
        mountY = stage.get_y();
        mainBar = namedArea(parent, MAIN_BAR);
        int barRight = barRight();
        // S2995 GLES trace records the 195-px left band and native stage [195,1560) x [0,700).
        int minLeft = screenWidth == 1560 && screenHeight == 700 ? 195 : 1;
        if (x < Math.max(minLeft, barRight) || y < 0 || width <= 0 || height <= 0
                || x + width > screenWidth || y + height > screenHeight
                || mountX < 0 || mountY < 0 || mountX + width > parent.get_width()
                || mountY + height > parent.get_height()) {
            throw new IllegalStateException("invalid native HMI demo viewport " + x + "," + y + " " + width + "x" + height);
        }
        originalContent = activeContent(stage);
    }

    /** Attach as a sibling of the Stage, not as a managed child within the Stage. */
    Container mountParent() { return parent; }

    /** Use the current child list; keep all native children in their original relative order. */
    WidgetModel[] childrenWithPage(ViewModel page) {
        WidgetModel[] children = parent.getChildren();
        int i = -1;
        for (int j = 0; j < children.length; j++) {
            if (children[j] == stage) i = j;
            if (children[j] == page) throw new IllegalStateException("HMI demo viewport already mounted");
        }
        if (i < 0 || !isCurrent(screen)) throw new IllegalStateException("native HMI demo stage changed before mount");
        WidgetModel[] result = new WidgetModel[children.length + 1];
        System.arraycopy(children, 0, result, 0, i + 1);
        result[i + 1] = page;
        System.arraycopy(children, i + 1, result, i + 2, children.length - i - 1);
        return result;
    }

    void applyTo(ViewParams params) {
        params.x = mountX;
        params.y = mountY;
        params.width = width;
        params.height = height;
        params.layoutable = false;
        params.touchInsets = new Insets(topTouchInset, 0, 0, 0);
        params.covering = false;
        params.opaque = false;
        params.inputNotificationMode = ViewModel.INPUT_NOTIFICATION_MODE_NONE;
        params.touchForwardingMode = ViewModel.TOUCH_FORWARDING_MODE_EXCLUSIVE;
    }

    /** Identity of the native content below this overlay. */
    ViewModel nativeContent() { return originalContent; }

    /** Detect native context and geometry changes on the UI queue. */
    boolean isCurrent(Container currentScreen) {
        return currentScreen == screen && screen.get_width() == screenWidth && screen.get_height() == screenHeight
                && (parent == screen || parent.getParent() == screen) && stage.getParent() == parent
                && stage.is_visible() && stage.getAbsX() - screen.getAbsX() == x
                && stage.getAbsY() - screen.getAbsY() == y && stage.get_width() == width && stage.get_height() == height
                && namedArea(parent, MAIN_BAR) == mainBar && x >= barRight()
                && activeContent(stage) == originalContent;
    }

    private int barRight() { return mainBar == null ? 0 : mainBar.getAbsX() - screen.getAbsX() + mainBar.get_width(); }

    DefaultViewController newController(java.util.function.IntConsumer swipe, java.util.function.BiPredicate<Integer,Integer> slider, java.util.function.IntConsumer slide) {
        return new DefaultViewController() {
            private boolean ownsPress, cancelled, swiping, sliding, suppressTail;
            private int sx, sy;
            private void cancelButton() {super.consumeTouchEvent(new TouchDelegatorEvent(TouchEvent.CANCEL, 0, 0));}
            @Override public boolean consumeTouchEvent(TouchEvent event) {
                WidgetModel page = getWidget(); int type = event.getType();
                if(type==TouchEvent.CANCEL){boolean owned=ownsPress||suppressTail;ownsPress=cancelled=swiping=sliding=suppressTail=false;return super.consumeTouchEvent(event)||owned;}
                if(page==null||!page.is_activated())return false;
                int localX=event.getX()-page.getAbsX(),localY=event.getY()-page.getAbsY();
                boolean inside=contains(localX,localY),current=isCurrent(screen),end=type==TouchEvent.CLICK||type==TouchEvent.RELEASE;
                if(type==TouchEvent.PRESS){ownsPress=inside&&current;cancelled=swiping=sliding=suppressTail=false;sx=localX;sy=localY;if(!ownsPress)return false;sliding=slider.test(localX,localY);if(sliding)return true;}
                else if(suppressTail)return true;
                else if(ownsPress&&(!current||cancelled||(tracksPointer(type)&&!inside)||type==TouchEvent.PRESS2||type==TouchEvent.DRAG2)){
                    if(!cancelled&&!sliding&&!swiping)cancelButton();cancelled=true;if(end){ownsPress=false;suppressTail=true;}return true;
                } else if(!ownsPress&&(!inside||!current))return false;
                if(ownsPress&&type!=TouchEvent.PRESS&&tracksPointer(type)&&sy>height*100/700){
                    int dx=localX-sx,dy=localY-sy;
                    if(!swiping&&Math.abs(dy)>height*55/700&&Math.abs(dy)>Math.abs(dx)*1.4){if(!sliding)cancelButton();sliding=false;swiping=true;}
                    if(swiping){if(end||type==TouchEvent.FLICK){ownsPress=false;suppressTail=true;swiping=false;swipe.accept(dy<0?1:-1);}return true;}
                    if(sliding){if(end){ownsPress=false;suppressTail=true;sliding=false;slide.accept(localX);}return true;}
                }
                if(sliding)return true;
                if(end)ownsPress=cancelled=false;
                super.consumeTouchEvent(event);return true;
            }
        };
    }

    private static boolean tracksPointer(int type) {
        // The native root delegator produces a coordinate-less HOLD (0,0); it belongs to the
        // existing press and must not be mistaken for a drag into the left rail.
        return type == TouchEvent.DRAG || type == TouchEvent.FLICK || type == TouchEvent.PRESS2
                || type == TouchEvent.DRAG2 || type == TouchEvent.CLICK || type == TouchEvent.RELEASE;
    }

    private boolean contains(int localX, int localY) {
        return localX >= 0 && localX < width && localY >= topTouchInset && localY < height;
    }

    private static Container namedArea(Container parent, String name) {
        for (WidgetModel w : parent.getChildren())
            if (w instanceof ScreenAreaModel && w instanceof Container && name.equals(w.get_name()))
                return (Container) w;
        return null;
    }

    private static ViewModel activeContent(Container stage) {
        WidgetModel[] children = stage.getChildren();
        for (int i = children.length - 1; i >= 0; i--)
            if (children[i] instanceof ViewModel && children[i].is_activated() && children[i].is_visible())
                return (ViewModel) children[i];
        return null;
    }
}
