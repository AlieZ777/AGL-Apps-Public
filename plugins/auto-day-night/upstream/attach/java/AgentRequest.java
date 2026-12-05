package lab.daynight.attach;

import java.io.IOException;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.Paths;
import java.nio.file.StandardOpenOption;
import java.util.Arrays;

/** Reserve the result before touching HMI state, keeping the same open file until completion. */
final class AgentRequest implements AutoCloseable {
    final String action;
    final String session;
    final int transitionMS;
    final long cooldownMS;
    private final OutputStream output;

    private AgentRequest(String action, String session, int transitionMS, long cooldownMS, OutputStream output) {
        this.action = action;
        this.session = session;
        this.transitionMS = transitionMS;
        this.cooldownMS = cooldownMS;
        this.output = output;
    }

    static AgentRequest open(String options) throws IOException {
        String[] fields = options == null ? new String[0] : options.split("\\|", -1);
        String session = "";
        if (fields.length > 2 && fields[fields.length - 1].startsWith("session=")) {
            session = fields[fields.length - 1].substring(8);
            if (!session.matches("[a-f0-9]{32}")) throw new IllegalArgumentException("Invalid runtime session");
            fields = Arrays.copyOf(fields, fields.length - 1);
        }
        if ((fields.length != 2 && fields.length != 4)
                || !Arrays.asList("install", "configure", "remove", "status").contains(fields[0]))
            throw new IllegalArgumentException("Expected action|absolute-result-file[|transition-ms|cooldown-ms]");
        boolean settingsAction = "install".equals(fields[0]) || "configure".equals(fields[0]);
        if ((fields.length == 4 && !settingsAction) || ("configure".equals(fields[0]) && fields.length != 4))
            throw new IllegalArgumentException("Theme settings require install or configure");
        int transitionMS = fields.length == 4 ? Integer.parseInt(fields[2]) : 500;
        long cooldownMS = fields.length == 4 ? Long.parseLong(fields[3]) : 180000;
        if (!Arrays.asList(0, 200, 300, 500, 800).contains(transitionMS)
                || cooldownMS < 0 || cooldownMS > 3600000 || cooldownMS % 30000 != 0)
            throw new IllegalArgumentException("Invalid theme transition or cooldown");
        Path path = Paths.get(fields[1]);
        if (!path.isAbsolute()) throw new IOException("Result path must be absolute");
        return new AgentRequest(fields[0], session, transitionMS, cooldownMS, Files.newOutputStream(path,
            StandardOpenOption.CREATE_NEW, StandardOpenOption.WRITE));
    }

    void write(String json) throws IOException {
        output.write(json.getBytes(StandardCharsets.UTF_8));
        output.flush();
    }

    public void close() throws IOException { output.close(); }

    static String quote(String value) {
        StringBuilder escaped = new StringBuilder("\"");
        for (int i = 0; i < value.length(); i++) {
            char ch = value.charAt(i);
            if (ch == '\\' || ch == '"') escaped.append('\\').append(ch);
            else if (ch < 0x20) escaped.append(String.format("\\u%04x", (int)ch));
            else escaped.append(ch);
        }
        return escaped.append('"').toString();
    }
}
