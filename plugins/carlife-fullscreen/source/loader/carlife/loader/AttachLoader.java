package carlife.loader;

import com.sun.tools.attach.VirtualMachine;
import java.io.File;

/** Minimal Attach API loader: attaches to the HMI JVM and loads the fullscreen agent. */
public final class AttachLoader {
    public static void main(String[] args) throws Exception {
        String pid = null, agent = null, options = null;
        for (int i = 0; i < args.length; i++) {
            switch (args[i]) {
                case "--pid": pid = args[++i]; break;
                case "--agent": agent = args[++i]; break;
                case "--options": options = args[++i]; break;
                default: throw new IllegalArgumentException("unknown argument: " + args[i]);
            }
        }
        if (pid == null || agent == null) throw new IllegalArgumentException("--pid and --agent are required");
        VirtualMachine vm = VirtualMachine.attach(pid);
        try {
            vm.loadAgent(new File(agent).getAbsolutePath(), options == null ? "" : options);
        } finally {
            vm.detach();
        }
    }
}
