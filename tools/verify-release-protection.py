"""Fail closed on unstripped native binaries or unprotected embedded Java payloads."""
import argparse
import hashlib
import io
import json
from pathlib import Path
import struct
import sys
import tarfile
import zipfile

ATTACH = Path(__file__).resolve().parents[1] / 'plugins/auto-day-night/upstream/attach'
sys.path.insert(0, str(ATTACH))
from protection_checks import require, verify_elf
from protect import verify_jar


def embedded_jars(binary):
    position = 0
    while True:
        end = binary.find(b'PK\x05\x06', position)
        if end < 0:
            break
        position = end + 4
        if end + 22 > len(binary):
            continue
        size, offset, comment = struct.unpack_from('<IIH', binary, end + 12)
        start = end - size - offset
        if start < 0 or binary[start:start + 4] != b'PK\x03\x04':
            continue
        data = binary[start:end + 22 + comment]
        try:
            with zipfile.ZipFile(io.BytesIO(data)) as archive:
                manifest = archive.read('META-INF/MANIFEST.MF')
                if b'AGL-Protection: proguard' in manifest:
                    yield data
        except (KeyError, zipfile.BadZipFile):
            continue


def verify(path):
    expected_digest = hashlib.sha256(path.read_bytes()).hexdigest()
    require(path.with_name(path.name + '.sha256').read_text() == expected_digest + '  ' + path.name + '\n',
            'Package checksum differs')
    executables, java_payloads = [], 0
    with tarfile.open(path, 'r:gz') as archive:
        require(not any('mapping' in member.name.lower() or 'private-protection' in member.name for member in archive),
                'Private obfuscation evidence leaked into package')
        for member in archive:
            if not member.isfile():
                continue
            data = archive.extractfile(member).read()
            if not data.startswith(b'\x7fELF'):
                continue
            verify_elf(data)
            executables.append(member.name)
            if member.name.endswith('/daynight-patch'):
                jars = list(embedded_jars(data))
                require(len(jars) == 2, 'Missing protected Java payloads in ' + member.name)
                for jar in jars:
                    verify_jar(io.BytesIO(jar))
                java_payloads += len(jars)
    if path.name.startswith('auto-day-night-'):
        require(len(executables) == 3 and java_payloads == 4, 'Unexpected day/night payload count')
    else:
        require(len(executables) == 1 and java_payloads == 0, 'Unexpected SmartLight payload count')
    print(json.dumps({'package': path.name, 'stripped_arm64': executables, 'protected_java_jars': java_payloads, 'passed': True}))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('archive', type=Path)
    verify(parser.parse_args().archive)
