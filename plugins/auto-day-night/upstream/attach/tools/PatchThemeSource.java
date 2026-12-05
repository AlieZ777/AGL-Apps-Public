import java.nio.file.Files;
import java.nio.file.Paths;
import jdk.internal.org.objectweb.asm.ClassReader;
import jdk.internal.org.objectweb.asm.ClassWriter;
import jdk.internal.org.objectweb.asm.Opcodes;
import jdk.internal.org.objectweb.asm.tree.AbstractInsnNode;
import jdk.internal.org.objectweb.asm.tree.ClassNode;
import jdk.internal.org.objectweb.asm.tree.InsnList;
import jdk.internal.org.objectweb.asm.tree.MethodInsnNode;
import jdk.internal.org.objectweb.asm.tree.MethodNode;
import jdk.internal.org.objectweb.asm.tree.VarInsnNode;

/** Insert an effective-value gate after factory persistence and before all consumers. */
public final class PatchThemeSource {
    private static final String TARGET = "de/vw/mib/asl/internal/system/AslTargetSystemGeneral";
    private static final String BRIDGE = "lab/daynight/bridge/v2/GlobalThemeBridge";
    private static final String PERSISTENCE = "de/vw/mib/asl/systemcommon/persistence/SystemCommon";

    public static void main(String[] args) throws Exception {
        if (args.length != 2) throw new IllegalArgumentException("Expected original class and patched class paths");
        ClassReader reader = new ClassReader(Files.readAllBytes(Paths.get(args[0])));
        ClassNode node = new ClassNode(Opcodes.ASM7);
        reader.accept(node, ClassReader.SKIP_DEBUG);
        if (!TARGET.equals(node.name)) throw new IllegalArgumentException("Unexpected source target " + node.name);
        patch(node, "Oq", "setDayNightMode", "filterSystem");
        patch(node, "Or", "setMapDayNightMode", "filterMap");
        ClassWriter writer = new ClassWriter(reader, 0);
        node.accept(writer);
        Files.write(Paths.get(args[1]), writer.toByteArray());
    }

    private static void patch(ClassNode node, String name, String persistence, String filter) {
        int methods = 0, hooks = 0;
        for (MethodNode method : node.methods) {
            if (!name.equals(method.name) || !"(I)V".equals(method.desc)) continue;
            if ((method.access & Opcodes.ACC_PRIVATE) == 0 || (method.access & Opcodes.ACC_STATIC) != 0)
                throw new IllegalStateException("Unexpected source method access " + name);
            methods++;
            for (AbstractInsnNode instruction = method.instructions.getFirst(); instruction != null;
                    instruction = instruction.getNext()) {
                if (!(instruction instanceof MethodInsnNode)) continue;
                MethodInsnNode call = (MethodInsnNode) instruction;
                if (call.getOpcode() != Opcodes.INVOKEINTERFACE || !PERSISTENCE.equals(call.owner)
                        || !persistence.equals(call.name) || !"(I)V".equals(call.desc)) continue;
                InsnList hook = new InsnList();
                hook.add(new VarInsnNode(Opcodes.ALOAD, 0));
                hook.add(new VarInsnNode(Opcodes.ILOAD, 1));
                hook.add(new VarInsnNode(Opcodes.ILOAD, 2));
                hook.add(new MethodInsnNode(Opcodes.INVOKESTATIC, BRIDGE, filter, "(Ljava/lang/Object;II)I", false));
                hook.add(new VarInsnNode(Opcodes.ISTORE, 2));
                method.instructions.insert(instruction, hook);
                method.maxStack = Math.max(method.maxStack, 3);
                hooks++;
            }
        }
        if (methods != 1 || hooks != 1)
            throw new IllegalStateException("Expected exactly one persisted source gate for " + name + ", got " + methods + "/" + hooks);
    }
}
