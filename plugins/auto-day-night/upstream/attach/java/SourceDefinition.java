package lab.daynight.attach;

import java.io.ByteArrayInputStream;
import java.io.DataInputStream;
import java.io.IOException;
import java.security.MessageDigest;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.List;

/** Compare executable definitions despite JVMTI constant-pool and method-order normalization. */
final class SourceDefinition {
    private final int[] tags;
    private final Object[] constants;
    private final List<int[]> bootstraps = new ArrayList<>();

    private SourceDefinition(DataInputStream input) throws IOException {
        int count = input.readUnsignedShort();
        tags = new int[count];
        constants = new Object[count];
        for (int index = 1; index < count; index++) {
            int tag = tags[index] = input.readUnsignedByte();
            switch (tag) {
                case 1: constants[index] = input.readUTF(); break;
                case 3: case 4: constants[index] = input.readInt(); break;
                case 5: case 6: constants[index] = input.readLong(); index++; break;
                case 7: case 8: case 16: constants[index] = input.readUnsignedShort(); break;
                case 9: case 10: case 11: case 12: case 18:
                    constants[index] = new int[]{input.readUnsignedShort(), input.readUnsignedShort()}; break;
                case 15: constants[index] = new int[]{input.readUnsignedByte(), input.readUnsignedShort()}; break;
                default: throw new IOException("Unsupported source constant-pool tag " + tag);
            }
        }
    }

    static String fingerprint(byte[] bytes) throws Exception {
        DataInputStream input = new DataInputStream(new ByteArrayInputStream(bytes));
        if (input.readInt() != 0xcafebabe) throw new IOException("Invalid source class header");
        int minor = input.readUnsignedShort(), major = input.readUnsignedShort();
        SourceDefinition definition = new SourceDefinition(input);
        String header = minor + "/" + major + "/" + input.readUnsignedShort() + "/"
            + definition.constant(input.readUnsignedShort()) + "/" + definition.constant(input.readUnsignedShort());
        List<String> interfaces = new ArrayList<>();
        for (int count = input.readUnsignedShort(); count > 0; count--)
            interfaces.add(definition.constant(input.readUnsignedShort()));
        List<Member> fields = definition.members(input), methods = definition.members(input);
        List<Attribute> attributes = definition.attributes(input);
        if (input.available() != 0) throw new IOException("Trailing source class bytes");
        for (Attribute attribute : attributes) {
            if (!attribute.name.equals("BootstrapMethods")) continue;
            DataInputStream values = attribute.input();
            for (int count = values.readUnsignedShort(); count > 0; count--) {
                int method = values.readUnsignedShort(), arguments = values.readUnsignedShort();
                int[] bootstrap = new int[arguments + 1];
                bootstrap[0] = method;
                for (int index = 1; index < bootstrap.length; index++) bootstrap[index] = values.readUnsignedShort();
                definition.bootstraps.add(bootstrap);
            }
        }
        String text = header + interfaces + definition.canonicalMembers(fields)
            + definition.canonicalMembers(methods) + definition.canonicalAttributes(attributes);
        byte[] digest = MessageDigest.getInstance("SHA-256").digest(text.getBytes("UTF-8"));
        StringBuilder result = new StringBuilder();
        for (byte value : digest) result.append(String.format("%02x", value & 255));
        return result.toString();
    }

    private String constant(int index) throws IOException {
        if (index == 0) return "0";
        if (index < 0 || index >= tags.length || tags[index] == 0) throw new IOException("Invalid source constant");
        int tag = tags[index];
        Object value = constants[index];
        if (tag == 1) return "U" + ((String) value).length() + ":" + value;
        if (tag == 3 || tag == 4 || tag == 5 || tag == 6) return tag + ":" + value;
        if (value instanceof Integer) return tag + "(" + constant((Integer) value) + ")";
        int[] pair = (int[]) value;
        if (tag == 15) return "H" + pair[0] + "(" + constant(pair[1]) + ")";
        if (tag == 18) return "D(" + bootstrap(pair[0]) + "," + constant(pair[1]) + ")";
        return tag + "(" + constant(pair[0]) + "," + constant(pair[1]) + ")";
    }

    private String bootstrap(int index) throws IOException {
        if (index < 0 || index >= bootstraps.size()) throw new IOException("Invalid source bootstrap");
        StringBuilder value = new StringBuilder();
        for (int item : bootstraps.get(index)) value.append('(').append(constant(item)).append(')');
        return value.toString();
    }

    private List<Member> members(DataInputStream input) throws IOException {
        List<Member> members = new ArrayList<>();
        for (int count = input.readUnsignedShort(); count > 0; count--) {
            Member member = new Member();
            member.header = input.readUnsignedShort() + "/" + constant(input.readUnsignedShort())
                + "/" + constant(input.readUnsignedShort());
            member.attributes = attributes(input);
            members.add(member);
        }
        return members;
    }

    private List<Attribute> attributes(DataInputStream input) throws IOException {
        List<Attribute> result = new ArrayList<>();
        for (int count = input.readUnsignedShort(); count > 0; count--) {
            String name = (String) constants[input.readUnsignedShort()];
            int length = input.readInt();
            if (length < 0 || length > input.available()) throw new IOException("Invalid source attribute size");
            byte[] value = new byte[length];
            input.readFully(value);
            result.add(new Attribute(name, value));
        }
        return result;
    }

    private String canonicalMembers(List<Member> members) throws IOException {
        List<String> result = new ArrayList<>();
        for (Member member : members) result.add(member.header + canonicalAttributes(member.attributes));
        Collections.sort(result);
        return result.toString();
    }

    private String canonicalAttributes(List<Attribute> attributes) throws IOException {
        List<String> result = new ArrayList<>();
        for (Attribute attribute : attributes) {
            String name = attribute.name;
            if (Arrays.asList("SourceFile", "SourceDebugExtension", "LineNumberTable", "LocalVariableTable",
                    "LocalVariableTypeTable", "StackMapTable", "MethodParameters").contains(name)) continue;
            DataInputStream input = attribute.input();
            StringBuilder value = new StringBuilder(name).append('(');
            switch (name) {
                case "Code": value.append(code(input)); break;
                case "ConstantValue": case "Signature": value.append(constant(input.readUnsignedShort())); break;
                case "Exceptions":
                    for (int count = input.readUnsignedShort(); count > 0; count--)
                        value.append(constant(input.readUnsignedShort()));
                    break;
                case "EnclosingMethod":
                    value.append(constant(input.readUnsignedShort())).append(constant(input.readUnsignedShort())); break;
                case "InnerClasses":
                    List<String> inner = new ArrayList<>();
                    for (int count = input.readUnsignedShort(); count > 0; count--)
                        inner.add(constant(input.readUnsignedShort()) + constant(input.readUnsignedShort())
                            + constant(input.readUnsignedShort()) + "/" + input.readUnsignedShort());
                    Collections.sort(inner);
                    value.append(inner); break;
                case "BootstrapMethods":
                    List<String> bootstrapValues = new ArrayList<>();
                    for (int index = 0; index < bootstraps.size(); index++) bootstrapValues.add(bootstrap(index));
                    Collections.sort(bootstrapValues);
                    value.append(bootstrapValues); input.skipBytes(input.available()); break;
                case "Synthetic": case "Deprecated": break;
                default: throw new IOException("Unsupported source attribute " + name);
            }
            if (input.available() != 0) throw new IOException("Incomplete source attribute " + name);
            result.add(value.append(')').toString());
        }
        Collections.sort(result);
        return result.toString();
    }

    private String code(DataInputStream input) throws IOException {
        int stack = input.readUnsignedShort(), locals = input.readUnsignedShort(), length = input.readInt();
        if (length < 0 || length > input.available()) throw new IOException("Invalid source code size");
        byte[] bytes = new byte[length];
        input.readFully(bytes);
        List<Instruction> instructions = instructions(bytes);
        int[] positions = new int[length + 1];
        Arrays.fill(positions, -1);
        for (int index = 0; index < instructions.size(); index++) positions[instructions.get(index).offset] = index;
        positions[length] = instructions.size();
        StringBuilder value = new StringBuilder().append(stack).append('/').append(locals).append('/');
        for (Instruction instruction : instructions) {
            value.append(instruction.body);
            for (int target : instruction.targets) value.append('@').append(position(positions, target));
            value.append(';');
        }
        for (int count = input.readUnsignedShort(); count > 0; count--)
            value.append("catch(").append(position(positions, input.readUnsignedShort())).append(',')
                .append(position(positions, input.readUnsignedShort())).append(',')
                .append(position(positions, input.readUnsignedShort())).append(',')
                .append(constant(input.readUnsignedShort())).append(')');
        return value.append(canonicalAttributes(attributes(input))).toString();
    }

    private static int position(int[] positions, int offset) throws IOException {
        if (offset < 0 || offset >= positions.length || positions[offset] < 0)
            throw new IOException("Invalid source branch offset");
        return positions[offset];
    }

    private List<Instruction> instructions(byte[] code) throws IOException {
        List<Instruction> result = new ArrayList<>();
        int offset = 0;
        while (offset < code.length) {
            int start = offset, opcode = code[offset++] & 255;
            StringBuilder body = new StringBuilder().append(opcode == 19 ? 18 : opcode).append(':');
            List<Integer> targets = new ArrayList<>();
            if (opcode == 18) body.append(constant(code[offset++] & 255));
            else if (opcode == 19 || opcode == 20 || (opcode >= 178 && opcode <= 187)
                    || opcode == 189 || opcode == 192 || opcode == 193 || opcode == 197) {
                body.append(constant(unsignedShort(code, offset))); offset += 2;
                if (opcode == 185 || opcode == 186) { body.append('/').append(unsignedShort(code, offset)); offset += 2; }
                if (opcode == 197) body.append('/').append(code[offset++] & 255);
            } else if ((opcode >= 153 && opcode <= 168) || opcode == 198 || opcode == 199) {
                targets.add(start + (short) unsignedShort(code, offset)); offset += 2;
            } else if (opcode == 200 || opcode == 201) { targets.add(start + integer(code, offset)); offset += 4; }
            else if (opcode == 170 || opcode == 171) {
                while (offset % 4 != 0) offset++;
                targets.add(start + integer(code, offset)); offset += 4;
                int first = integer(code, offset); offset += 4;
                body.append(first).append('/');
                int entries = first;
                if (opcode == 170) {
                    int last = integer(code, offset); offset += 4;
                    body.append(last).append('/'); entries = last - first + 1;
                }
                if (entries < 0 || entries > code.length) throw new IOException("Invalid source switch");
                for (int index = 0; index < entries; index++) {
                    if (opcode == 171) { body.append(integer(code, offset)).append('/'); offset += 4; }
                    targets.add(start + integer(code, offset)); offset += 4;
                }
            } else if (opcode == 196) {
                int wideOpcode = code[offset++] & 255;
                body.append(wideOpcode).append('/').append(unsignedShort(code, offset)); offset += 2;
                if (wideOpcode == 132) { body.append('/').append(unsignedShort(code, offset)); offset += 2; }
            } else {
                int operands = opcode == 17 || opcode == 132 ? 2
                    : opcode == 16 || (opcode >= 21 && opcode <= 25) || (opcode >= 54 && opcode <= 58)
                        || opcode == 169 || opcode == 188 ? 1 : 0;
                for (int index = 0; index < operands; index++) body.append(code[offset++] & 255).append('/');
                if (opcode > 201) throw new IOException("Unsupported source opcode " + opcode);
            }
            Instruction instruction = new Instruction();
            instruction.offset = start;
            instruction.body = body.toString();
            instruction.targets = targets;
            result.add(instruction);
        }
        if (offset != code.length) throw new IOException("Truncated source instruction");
        return result;
    }

    private static int unsignedShort(byte[] bytes, int offset) throws IOException {
        if (offset < 0 || offset + 2 > bytes.length) throw new IOException("Truncated source operand");
        return (bytes[offset] & 255) << 8 | bytes[offset + 1] & 255;
    }

    private static int integer(byte[] bytes, int offset) throws IOException {
        return unsignedShort(bytes, offset) << 16 | unsignedShort(bytes, offset + 2);
    }

    private static final class Member {
        String header;
        List<Attribute> attributes;
    }

    private static final class Attribute {
        final String name;
        final byte[] bytes;
        Attribute(String name, byte[] bytes) { this.name = name; this.bytes = bytes; }
        DataInputStream input() { return new DataInputStream(new ByteArrayInputStream(bytes)); }
    }

    private static final class Instruction {
        int offset;
        String body;
        List<Integer> targets;
    }
}
