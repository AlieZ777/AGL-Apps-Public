"""Artifact checks adapted from BetterMEB deploy/verify_protection.py."""
import struct

DEBUG_ATTRIBUTES = {'SourceFile', 'SourceDebugExtension', 'LineNumberTable',
                    'LocalVariableTable', 'LocalVariableTypeTable'}


def require(condition: bool, message: str) -> None:
    if not condition:
        raise ValueError(message)


def verify_elf(data: bytes) -> None:
    require(data[:6] == b'\x7fELF\x02\x01', 'Expected little-endian ELF64')
    require(struct.unpack_from('<H', data, 18)[0] == 183, 'Expected AArch64')
    phoff = struct.unpack_from('<Q', data, 32)[0]
    phsize, phcount = struct.unpack_from('<HH', data, 54)
    require(not any(struct.unpack_from('<I', data, phoff + i * phsize)[0] in (2, 3)
                    for i in range(phcount)), 'Expected a static executable')
    shoff = struct.unpack_from('<Q', data, 40)[0]
    shsize, shcount, string_index = struct.unpack_from('<HHH', data, 58)
    require(shcount > 0 and string_index < shcount and shsize >= 64, 'Missing ELF section headers')
    offset, size = struct.unpack_from('<QQ', data, shoff + string_index * shsize + 24)
    names = data[offset:offset + size]
    for i in range(shcount):
        name_offset, section_type = struct.unpack_from('<II', data, shoff + i * shsize)
        end = names.find(b'\0', name_offset)
        require(end >= name_offset, 'Invalid ELF section name')
        name = names[name_offset:end].decode('ascii')
        require(section_type != 2 and name not in {'.symtab', '.strtab'}, 'Go symbol table remains: ' + name)
        require(not name.startswith(('.debug', '.zdebug', '.stab')), 'Go debug information remains: ' + name)


def class_attributes(data: bytes) -> set[str]:
    """Read actual class/member/Code attributes, not coincidental string literals."""
    require(data[:4] == b'\xca\xfe\xba\xbe' and data[6:8] == b'\x004', 'Expected Java 8 class')
    count = struct.unpack_from('>H', data, 8)[0]
    pool = {}
    position, index = 10, 1
    while index < count:
        tag = data[position]
        position += 1
        if tag == 1:
            size = struct.unpack_from('>H', data, position)[0]
            position += 2
            pool[index] = data[position:position + size].decode('utf-8', errors='replace')
            position += size
        elif tag in (3, 4, 9, 10, 11, 12, 17, 18):
            position += 4
        elif tag in (5, 6):
            position += 8
            index += 1
        elif tag in (7, 8, 16, 19, 20):
            position += 2
        elif tag == 15:
            position += 3
        else:
            raise ValueError('Invalid class constant tag: ' + str(tag))
        index += 1
    found = set()

    def attributes(offset):
        total = struct.unpack_from('>H', data, offset)[0]
        offset += 2
        for _ in range(total):
            name_id, size = struct.unpack_from('>HI', data, offset)
            offset += 6
            name = pool[name_id]
            found.add(name)
            if name == 'Code':
                code_size = struct.unpack_from('>I', data, offset + 4)[0]
                exceptions_offset = offset + 8 + code_size
                exceptions = struct.unpack_from('>H', data, exceptions_offset)[0]
                attributes(exceptions_offset + 2 + exceptions * 8)
            offset += size
        return offset

    position += 6
    interfaces = struct.unpack_from('>H', data, position)[0]
    position += 2 + 2 * interfaces
    for _ in range(2):
        members = struct.unpack_from('>H', data, position)[0]
        position += 2
        for _ in range(members):
            position = attributes(position + 6)
    attributes(position)
    return found



def verify_mapping(mapping: str, classes: set[str]) -> dict[str, int]:
    counts = {'classes': 0, 'methods': 0, 'fields': 0}
    shipped = False
    for line in mapping.splitlines():
        if line and not line[0].isspace() and line.endswith(':') and ' -> ' in line:
            old, new = line[:-1].split(' -> ')
            shipped = new.replace('.', '/') + '.class' in classes
            counts['classes'] += int(shipped and old != new)
        elif shipped and ' -> ' in line:
            old, new = line.strip().split(' -> ')
            method = '(' in old
            old_name = old.split('(', 1)[0].split()[-1]
            counts['methods' if method else 'fields'] += int(old_name != new)
    require(all(counts.values()), 'Class, method or field obfuscation is missing')
    return counts
