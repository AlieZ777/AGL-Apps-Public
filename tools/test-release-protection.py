"""Negative regression checks adapted from BetterMEB release protection gates."""
from pathlib import Path
import struct
import sys
import io
import unittest
import zipfile

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "plugins/auto-day-night/upstream/attach"))
from protection_checks import class_attributes, verify_elf, verify_mapping
from protect import verify_jar

def elf_fixture(extra_sections=(), machine=183, dynamic=False):
    sections = [('', 0), ('.shstrtab', 3), ('.text', 1), *extra_sections]
    names = b'\0'
    offsets = [0]
    for name, _ in sections[1:]:
        offsets.append(len(names))
        names += name.encode() + b'\0'
    shoff = 64 + (56 if dynamic else 0)
    data = bytearray(shoff + 64 * len(sections))
    data[:6] = b'\x7fELF\x02\x01'
    struct.pack_into('<H', data, 18, machine)
    struct.pack_into('<Q', data, 40, shoff)
    struct.pack_into('<HHH', data, 58, 64, len(sections), 1)
    if dynamic:
        struct.pack_into('<Q', data, 32, 64)
        struct.pack_into('<HH', data, 54, 56, 1)
        struct.pack_into('<I', data, 64, 3)
    for index, ((_, kind), name_offset) in enumerate(zip(sections, offsets)):
        struct.pack_into('<II', data, shoff + 64 * index, name_offset, kind)
    struct.pack_into('<QQ', data, shoff + 64 + 24, len(data), len(names))
    return bytes(data) + names


def class_fixture(*, source=False, nested_debug=False):
    def u2(value):
        return struct.pack('>H', value)

    def attribute(index, value):
        return u2(index) + struct.pack('>I', len(value)) + value

    constants = ['Fixture', None, 'java/lang/Object', None, 'method', '()V',
                 'Code', 'LineNumberTable', 'SourceFile', 'Fixture.java', 'LocalVariableTable']
    pool = b''
    for index, value in enumerate(constants, 1):
        if value is None:
            pool += b'\x07' + u2(index - 1)
        else:
            pool += b'\x01' + u2(len(value)) + value.encode()
    nested = attribute(8, u2(1) + u2(0) + u2(1)) + attribute(11, u2(0)) if nested_debug else b''
    code = struct.pack('>HHI', 0, 0, 1) + b'\xb1' + u2(0) + u2(2 if nested_debug else 0) + nested
    method = struct.pack('>HHHH', 0x0009, 5, 6, 1) + attribute(7, code)
    return (b'\xca\xfe\xba\xbe' + struct.pack('>HHH', 0, 52, len(constants) + 1) + pool +
            struct.pack('>HHHHHH', 0x0021, 2, 4, 0, 0, 1) + method +
            u2(1 if source else 0) + (attribute(9, u2(10)) if source else b''))


class ReleaseProtectionTest(unittest.TestCase):
    def test_stripped_static_arm64_is_accepted(self):
        verify_elf(elf_fixture())

    def test_symbols_debug_sections_and_dynamic_programs_are_rejected(self):
        for name, data in (
            ('symbols', elf_fixture([('.symtab', 2), ('.strtab', 3)])),
            ('renamed symbols', elf_fixture([('.hidden', 2)])),
            ('DWARF', elf_fixture([('.debug_info', 1)])),
            ('compressed DWARF', elf_fixture([('.zdebug_line', 1)])),
            ('wrong architecture', elf_fixture(machine=62)),
            ('dynamic loader', elf_fixture(dynamic=True)),
        ):
            with self.subTest(name=name), self.assertRaises(ValueError):
                verify_elf(data)

    def test_class_attributes_include_debug_nested_in_code(self):
        self.assertEqual(class_attributes(class_fixture()), {'Code'})
        self.assertEqual(class_attributes(class_fixture(source=True)), {'Code', 'SourceFile'})
        self.assertEqual(class_attributes(class_fixture(nested_debug=True)),
                         {'Code', 'LineNumberTable', 'LocalVariableTable'})


class JavaProtectionTest(unittest.TestCase):
    def test_marker_cannot_hide_debug_attributes_or_fixtures(self):
        for debug, source, name, marker in (
            (False, False, 'lab/daynight/runtime/a.class', True),
            (True, False, 'lab/daynight/runtime/a.class', True),
            (False, True, 'lab/daynight/runtime/a.class', True),
            (False, False, 'lab/daynight/runtime/FixtureHarness.class', True),
            (False, False, 'lab/daynight/runtime/a.class', False),
        ):
            data = io.BytesIO()
            with zipfile.ZipFile(data, 'w') as archive:
                archive.writestr('META-INF/MANIFEST.MF', 'Manifest-Version: 1.0\n' + ('AGL-Protection: proguard\n' if marker else ''))
                archive.writestr(name, class_fixture(source=source, nested_debug=debug))
            data.seek(0)
            if debug or source or 'Harness' in name or not marker:
                with self.subTest(name=name, debug=debug, marker=marker), self.assertRaises(ValueError):
                    verify_jar(data)
            else:
                self.assertEqual(verify_jar(data), {name})

    def test_obfuscation_must_rename_classes_methods_and_fields(self):
        mapping = 'lab.daynight.Runtime -> lab.daynight.a:\n    int value -> a\n    void refresh() -> a\n'
        classes = {'lab/daynight/a.class'}
        self.assertEqual(verify_mapping(mapping, classes), {'classes': 1, 'methods': 1, 'fields': 1})
        for old, new in (('int value -> a', 'int value -> value'),
                         ('void refresh() -> a', 'void refresh() -> refresh'),
                         ('lab.daynight.Runtime', 'lab.daynight.a')):
            with self.assertRaises(ValueError):
                verify_mapping(mapping.replace(old, new), classes)


if __name__ == "__main__":
    unittest.main()
