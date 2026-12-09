"""Verify the console runtime, pinned firmware, Java 8 payloads and provenance."""

import argparse
import io
import json
from pathlib import Path
import tarfile
import zipfile

from build import FILES, PAYLOADS, ROOT, digest

EXPECTED = {*FILES, "build.json", *("hmi/" + name for name in PAYLOADS)}


def verify(path):
    data = path.read_bytes()
    if path.with_name(path.name + ".sha256").read_text(encoding="ascii") != f"{digest(data)}  {path.name}\n":
        raise ValueError("Package checksum mismatch")
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as archive:
        members = archive.getmembers()
        if len(members) != len(EXPECTED) or {m.name for m in members} != EXPECTED:
            raise ValueError("Unexpected package files; sources, descriptors and factory JARs must not ship")
        files = {}
        for member in members:
            expected_mode = 0o755 if member.name.endswith(".sh") else 0o644
            if not member.isfile() or member.mode != expected_mode:
                raise ValueError(f"Unexpected package file type or permissions: {member.name}")
            files[member.name] = archive.extractfile(member).read()
    for name in FILES:
        if files[name] != (ROOT / name).read_bytes():
            raise ValueError(f"Package file differs from source: {name}")
    record = json.loads(files["build.json"])
    manifest = json.loads(files["manifest.json"])
    profiles = json.loads(files["firmware.json"])
    if (record["id"], record["version"], record["java_class_major"], record["firmware_profiles"]) != (
        manifest["id"], manifest["version"], 52, profiles,
    ) or set(profiles) != set(manifest["supported_system_versions"]) or set(profiles) != {"3001"}:
        raise ValueError("Build identity or firmware profile differs")
    sources = {p.relative_to(ROOT).as_posix(): digest(p.read_bytes()) for p in sorted((ROOT / "source").rglob("*.java"))}
    if record["sources"] != sources:
        raise ValueError("Source provenance mismatch")
    for name, (attribute, entrypoint, _) in PAYLOADS.items():
        raw = files["hmi/" + name]
        if record["payload"][name] != digest(raw):
            raise ValueError("Payload digest mismatch")
        with zipfile.ZipFile(io.BytesIO(raw)) as jar:
            classes = {n for n in jar.namelist() if n.endswith(".class")}
            if (f"bench/console/{entrypoint}.class" not in classes
                    or any(not n.startswith("bench/console/") for n in classes)
                    or set(jar.namelist()) != {"META-INF/MANIFEST.MF", *classes}
                    or len(jar.namelist()) != len(set(jar.namelist()))):
                raise ValueError("Unexpected payload classes or resources")
            declaration = f"{attribute}: bench.console.{entrypoint}\n"
            if declaration not in jar.read("META-INF/MANIFEST.MF").decode("ascii"):
                raise ValueError("Missing Java entrypoint declaration")
            for name in classes:
                header = jar.read(name)[:8]
                if header[:4] != b"\xca\xfe\xba\xbe" or int.from_bytes(header[6:8], "big") != 52:
                    raise ValueError(f"Expected Java 8 bytecode: {name}")
    if b"bench.console.Launcher" not in files["hmi/load.sh"]:
        raise ValueError("Load script does not use the packaged launcher")
    print(f"Package OK: {path.name} ({digest(data)})")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("archive", type=Path)
    verify(parser.parse_args().archive)
