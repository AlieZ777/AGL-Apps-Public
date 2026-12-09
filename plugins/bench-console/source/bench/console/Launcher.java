/*
 * Java Attach helper: hands an agent JAR to a running HMI JVM.
 *
 * Usage: java -cp tools.jar:launcher.jar com.example.console.Launcher PID OP AGENT_JAR REPLY_FILE
 *
 * The agent receives "OP\nREPLY_FILE\nAGENT_JAR" through agentmain and writes its
 * reply into REPLY_FILE. Requires the JVM's own tools.jar (Java 8) because the
 * attach API lives there.
 */
package bench.console;

import java.lang.reflect.Method;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.Paths;

public final class Launcher {
    private Launcher() {}

    public static void main(String[] args) throws Exception {
        if (args.length != 4) {
            throw new IllegalArgumentException("Usage: Launcher PID OP AGENT_JAR REPLY_FILE");
        }
        String pid = args[0];
        String op = args[1];
        Path agent = Paths.get(args[2]).toRealPath();
        Path reply = Paths.get(args[3]).toAbsolutePath().normalize();
        if (!pid.matches("[1-9][0-9]*")) {
            throw new IllegalArgumentException("PID must be numeric");
        }
        Files.deleteIfExists(reply);

        Class<?> vmClass = Class.forName("com.sun.tools.attach.VirtualMachine");
        Method attach = vmClass.getMethod("attach", String.class);
        Method loadAgent = vmClass.getMethod("loadAgent", String.class, String.class);
        Method detach = vmClass.getMethod("detach");
        Object vm = attach.invoke(null, pid);
        try {
            loadAgent.invoke(vm, agent.toString(), op + "\n" + reply + "\n" + agent);
        } finally {
            detach.invoke(vm);
        }
    }
}
