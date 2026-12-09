package bench.console;

import de.vw.mib.event.TouchEvent;
import de.vw.mib.graphics.Color;
import de.vw.mib.graphics.font.FontAttribs;
import de.vw.mib.graphics.Color4b;
import de.vw.mib.widgets.Button;
import de.vw.mib.widgets.Container;
import de.vw.mib.widgets.TextArea;
import de.vw.mib.widgets.View;
import de.vw.mib.widgets.controller.AbstractWidgetController;
import de.vw.mib.widgets.controller.DefaultPushButtonController;
import de.vw.mib.widgets.controller.DefaultViewController;
import de.vw.mib.widgets.controller.WidgetController;
import de.vw.mib.widgets.event.OutEventAdapter;
import de.vw.mib.widgets.event.OutEventListener;
import de.vw.mib.widgets.models.WidgetModel;
import de.vw.mib.widgets.params.ButtonParams;
import de.vw.mib.widgets.params.TextAreaParams;
import de.vw.mib.widgets.params.ViewParams;
import de.vw.mib.widgets.params.WidgetParams;
import de.vw.mib.widgets.ui.ButtonUI;
import de.vw.mib.widgets.ui.TextAreaUI;
import de.vw.mib.widgets.ui.ViewUI;
import de.vw.mib.widgets.ui.WidgetUI;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Deque;
import java.util.List;
import java.util.concurrent.TimeUnit;

/** Minimal console page rendered with original HMI widgets. */
final class ConsolePage {
    private static final String FONT = "VWTextCarUI-Regular.ttf";
    private static final int LINES = 14;
    private static final int LINE_HEIGHT = 30;
    private static final Color BACKGROUND = color(8, 12, 18);
    private static final Color CONTROL = color(30, 42, 58);
    private static final Color ACTIVE = color(37, 93, 145);
    private static final Color WHITE = color(235, 244, 252);
    private static final Color MUTED = color(150, 175, 198);

    private final Container stage;
    private final View view;
    private final TextArea[] lines = new TextArea[LINES];
    private final TextArea status;
    private final StringBuilder input = new StringBuilder();
    private volatile boolean keyboardActive;
    private final Deque<String> buffer = new ArrayDeque<>();
    private int viewX;
    private int viewW;
    private int viewH;
    private boolean attached;
    private boolean busy;

    private ConsolePage(Container stage) {
        this.stage = stage;
        Container mainBar = ConsoleAgent.findNamed((Container) stage.getScreen(), "ScreenAreaMainBar", 6);
        int offset = mainBar == null ? 0 : Math.max(0, mainBar.getAbsX() + mainBar.get_width() - stage.getAbsX());
        int width = Math.max(1, stage.get_width() - offset);
        int height = Math.max(1, stage.get_height());
        this.viewX = offset;
        this.viewW = width;
        this.viewH = height;
        ViewParams params = geometry(new ViewParams(), offset, 0, width, height);
        params.colorBackground = BACKGROUND;
        params.backgroundType = 1;
        params.opaque = true;
        params.covering = true;
        params.touchForwardingMode = 0;
        this.view = new View();
        this.view.init((WidgetParams) params, "BenchConsole.View", -1);
        this.view.setUI((WidgetUI) new ViewUI());
        this.view.setController((WidgetController) new DefaultViewController() {
            public boolean consumeTouchEvent(TouchEvent touchEvent) {
                super.consumeTouchEvent(touchEvent);
                return view.is_activated();
            }
        });

        List<WidgetModel> children = new ArrayList<>();
        for (int i = 0; i < LINES; i++) {
            TextArea line = label("Line" + i, "", 24, 16 + i * LINE_HEIGHT, width - 48, LINE_HEIGHT, 19, WHITE);
            lines[i] = line;
            children.add((WidgetModel) line);
        }
        int barY = height - 84;
        children.add((WidgetModel) label("Hint", "Bench console - 原厂 HMI 进程内 shell", 24, barY - 30, width - 48, 28, 16, MUTED));
        button(children, "Run", "执行 id / uname", 24, barY, 360, 64, this::runDefault);
        button(children, "Ls", "ls /lge/app_ro", 400, barY, 300, 64, this::runLs);
        button(children, "Clear", "清屏", 716, barY, 220, 64, this::clear);
        button(children, "Close", "关闭", width - 244, barY, 220, 64, this::close);
        this.status = label("Prompt", "$ ", 24, barY - 96, width - 48, 36, 21, WHITE);
        children.add((WidgetModel) this.status);
        this.view.setChildren(children.toArray(new WidgetModel[0]));
    }

    static ConsolePage open(Container stage) {
        ConsolePage page = new ConsolePage(stage);
        WidgetModel[] current = stage.getChildren();
        WidgetModel[] next = Arrays.copyOf(current, current.length + 1);
        next[current.length] = page.view;
        page.attached = true;
        stage.setChildren(next);
        page.view.init();
        page.view.activate();
        page.startKeyboard();
        ConsoleAgent.log("page ready " + java.lang.management.ManagementFactory.getRuntimeMXBean().getName());
        ConsoleAgent.log("stage x=" + stage.getAbsX() + " y=" + stage.getAbsY() + " w=" + stage.get_width() + " h=" + stage.get_height() + " children=" + stage.getChildren().length + " visible=" + stage.is_visible());
        ConsoleAgent.log("view x=" + page.viewX + " w=" + page.viewW + " h=" + page.viewH + " visible=" + page.view.is_visible() + " activated=" + page.view.is_activated());
        return page;
    }

    boolean isMounted() {
        return attached && view.is_activated();
    }

    private void startKeyboard() {
        keyboardActive = true;
        KeyReader.start(ch -> ConsoleAgent.later(() -> handleKey(ch)));
    }

    private void handleKey(char ch) {
        if (!keyboardActive || !attached) return;
        if (ch == '\n') {
            String command = input.toString().trim();
            input.setLength(0);
            refreshPrompt();
            if (!command.isEmpty()) execute(command);
            return;
        }
        if (ch == '\b') {
            if (input.length() > 0) input.setLength(input.length() - 1);
        } else if (ch >= 32) {
            input.append(ch);
        }
        refreshPrompt();
    }

    private void refreshPrompt() {
        status.set_text("$ " + input);
    }

    boolean isAttached() {
        if (!attached) return false;
        WidgetModel[] children = stage.getChildren();
        if (children == null) return false;
        for (WidgetModel child : children) {
            if (child == view) return true;
        }
        return false;
    }

    void close() {
        if (!attached) return;
        try {
            if (view.is_activated()) view.deActivate();
        } finally {
            WidgetModel[] next = Arrays.stream(stage.getChildren())
                    .filter(widget -> widget != view).toArray(WidgetModel[]::new);
            stage.setChildren(next);
            attached = false;
            keyboardActive = false;
            view.deInit();
        }
    }

    private void runDefault() {
        execute("id; uname -a; cat /etc/version 2>/dev/null; echo ---; ls /lge");
    }

    private void runLs() {
        execute("ls -l /lge/app_ro | head -20");
    }

    private void clear() {
        buffer.clear();
        refresh();
    }

    private void execute(String command) {
        if (busy) return;
        busy = true;
        status.set_text("执行中: " + command);
        log("$ " + command);
        ConsoleAgent.later(() -> { });
        Thread worker = new Thread(() -> {
            StringBuilder out = new StringBuilder();
            try {
                ProcessBuilder builder = new ProcessBuilder("/bin/sh", "-c", command);
                builder.redirectErrorStream(true);
                Process process = builder.start();
                try (BufferedReader reader = new BufferedReader(
                        new InputStreamReader(process.getInputStream(), StandardCharsets.UTF_8))) {
                    String line;
                    while ((line = reader.readLine()) != null) out.append(line).append('\n');
                }
                process.waitFor(20, TimeUnit.SECONDS);
            } catch (Exception error) {
                out.append("ERROR ").append(error).append('\n');
            }
            final String text = out.toString();
            ConsoleAgent.later(() -> {
                for (String line : text.split("\n")) log(line);
                status.set_text("完成，退出码见上");
                busy = false;
            });
        }, "BenchConsole-Shell");
        worker.setDaemon(true);
        worker.start();
    }

    private void log(String text) {
        if (text == null) return;
        buffer.addLast(text);
        while (buffer.size() > LINES) buffer.removeFirst();
        refresh();
    }

    private void refresh() {
        String[] snapshot = buffer.toArray(new String[0]);
        int start = LINES - snapshot.length;
        for (int i = 0; i < LINES; i++) {
            lines[i].set_text(i < start ? "" : snapshot[i - start]);
        }
    }

    private void button(List<WidgetModel> children, String name, String caption, int x, int y, int w, int h, Runnable action) {
        ButtonParams params = geometry(new ButtonParams(), x, y, w, h);
        params.interactive = true;
        params.eventSender = "BenchConsole." + name;
        params.colorsBackground = colors(CONTROL, ACTIVE);
        Button button = new Button();
        button.init((WidgetParams) params, "BenchConsole." + name, -1);
        button.setUI((WidgetUI) new ButtonUI());
        DefaultPushButtonController controller = new DefaultPushButtonController();
        button.setController((WidgetController) controller);
        children.add((WidgetModel) button);
        TextArea label = label(name + "Label", caption, x, y, w, h, 21, WHITE);
        label.set_alignmentHorizontal(1);
        label.set_colorBackground(CONTROL);
        controller.addOutEventListener((OutEventListener) new OutEventAdapter() {
            public void outHMIEventFired(String event) {
                if ("pressed".equals(event)) label.set_colorBackground(ACTIVE);
            }
        });
        controller.addOutEventListener((OutEventListener) new OutEventAdapter() {
            public void outHMIEventFired(String event) {
                if ("released".equals(event) || event.endsWith(".released")) {
                    label.set_colorBackground(CONTROL);
                    try {
                        action.run();
                    } catch (Throwable error) {
                        System.err.println("BENCH_CONSOLE ACTION_ERROR " + error);
                    }
                }
            }
        });
        children.add((WidgetModel) label);
    }

    private static TextArea label(String name, String text, int x, int y, int w, int h, int size, Color color) {
        TextAreaParams params = geometry(new TextAreaParams(), x, y, w, h);
        params.font = new FontAttribs(FONT, size);
        params.colorBackground = new Color(new Color4b(0, 0, 0, 0));
        params.colorForeground = color;
        params.text = text;
        params.alignmentVertical = 1;
        params.visualLineCount = 1;
        TextArea area = new TextArea();
        area.init((WidgetParams) params, "BenchConsole." + name, -1);
        area.setUI((WidgetUI) new TextAreaUI());
        return area;
    }

    private static <T extends WidgetParams> T geometry(T params, int x, int y, int w, int h) {
        params.x = x;
        params.y = y;
        params.width = w;
        params.height = h;
        params.visible = true;
        params.enabled = true;
        params.availableInVariant = true;
        params.layoutable = false;
        return params;
    }

    private static Color[] colors(Color normal, Color active) {
        return new Color[] { normal, active, active, normal, normal, active };
    }

    private static Color color(int r, int g, int b) {
        return new Color(new Color4b(r, g, b));
    }
}
