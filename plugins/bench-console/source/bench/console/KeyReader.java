package bench.console;

import java.io.FileInputStream;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.Paths;
import java.util.function.Consumer;

/** Reads a Linux evdev keyboard and turns key presses into characters (US layout). */
final class KeyReader {
    private static final int EV_KEY = 1;
    private static final int EV_SYN = 0;
    private static final int SIZE = 24;
    private static final int SHIFT_LEFT = 42;
    private static final int SHIFT_RIGHT = 54;

    private static final char[] PLAIN = new char[128];
    private static final char[] SHIFTED = new char[128];

    static {
        String row1 = "1234567890";
        String row2 = "qwertyuiop";
        String row3 = "asdfghjkl";
        String row4 = "zxcvbnm";
        String shift1 = "!@#$%^&*()";
        for (int i = 0; i < row1.length(); i++) {
            PLAIN[2 + i] = row1.charAt(i);
            SHIFTED[2 + i] = shift1.charAt(i);
        }
        for (int i = 0; i < row2.length(); i++) PLAIN[16 + i] = row2.charAt(i);
        for (int i = 0; i < row3.length(); i++) PLAIN[30 + i] = row3.charAt(i);
        for (int i = 0; i < row4.length(); i++) PLAIN[44 + i] = row4.charAt(i);
        for (int i = 16; i < 26; i++) SHIFTED[i] = Character.toUpperCase(PLAIN[i]);
        for (int i = 30; i < 39; i++) SHIFTED[i] = Character.toUpperCase(PLAIN[i]);
        for (int i = 44; i < 51; i++) SHIFTED[i] = Character.toUpperCase(PLAIN[i]);
        PLAIN[57] = ' ';
        PLAIN[12] = '-'; SHIFTED[12] = '_';
        PLAIN[13] = '='; SHIFTED[13] = '+';
        PLAIN[51] = ','; SHIFTED[51] = '<';
        PLAIN[52] = '.'; SHIFTED[52] = '>';
        PLAIN[53] = '/'; SHIFTED[53] = '?';
        PLAIN[39] = ';'; SHIFTED[39] = ':';
        PLAIN[40] = '\''; SHIFTED[40] = '"';
        PLAIN[43] = '\\'; SHIFTED[43] = '|';
        PLAIN[41] = '`'; SHIFTED[41] = '~';
    }

    private KeyReader() {}

    static String findKeyboard() {
        try {
            String text = new String(Files.readAllBytes(Paths.get("/proc/bus/input/devices")),
                    StandardCharsets.US_ASCII);
            String event = null;
            for (String line : text.split("\n")) {
                if (line.startsWith("H:")) {
                    if (line.contains("kbd")) {
                        for (String token : line.split("\\s+")) {
                            if (token.matches("event\\d+")) event = "/dev/input/" + token;
                        }
                    }
                }
                if (line.trim().isEmpty()) event = null;
                if (event != null && line.startsWith("H:")) return event;
            }
        } catch (Exception ignored) {
        }
        return null;
    }

    static void start(Consumer<Character> sink) {
        Thread thread = new Thread(() -> {
            String device = findKeyboard();
            if (device == null) {
                ConsoleAgent.log("keyboard device not found");
                return;
            }
            ConsoleAgent.log("keyboard device " + device);
            try (InputStream in = new FileInputStream(device)) {
                byte[] buffer = new byte[SIZE];
                boolean shift = false;
                while (true) {
                    int read = in.read(buffer);
                    if (read < SIZE) return;
                    int type = (buffer[16] & 0xFF) | ((buffer[17] & 0xFF) << 8);
                    int code = (buffer[18] & 0xFF) | ((buffer[19] & 0xFF) << 8);
                    int value = buffer[20] | (buffer[21] << 8) | (buffer[22] << 16) | (buffer[23] << 24);
                    if (type != EV_KEY) continue;
                    if (code == SHIFT_LEFT || code == SHIFT_RIGHT) {
                        shift = value != 0;
                        continue;
                    }
                    if (value != 1) continue;
                    char ch = 0;
                    if (code == 28) ch = '\n';
                    else if (code == 14) ch = '\b';
                    else if (code < 128) ch = shift ? SHIFTED[code] : PLAIN[code];
                    if (ch == 0) continue;
                    sink.accept(ch);
                }
            } catch (Exception error) {
                ConsoleAgent.log("keyboard read failed: " + error);
            }
        }, "BenchConsole-Keys");
        thread.setDaemon(true);
        thread.start();
    }
}
