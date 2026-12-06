#!/usr/bin/env python3
"""Verify the installable package, Java 8 payloads and build provenance."""

import argparse
import hashlib
import io
import json
from pathlib import Path
import tarfile
import zipfile

ROOT = Path(__file__).resolve().parent
EXPECTED = {"manifest.json", "run.sh", "cleanup.sh", "lifecycle.sh", "README.md", "build.json",
            "payload/carlife-agent.jar", "payload/attach-loader.jar"}


def verify(path):
    data = path.read_bytes()
    digest = hashlib.sha256(data).hexdigest()
    if path.with_name(path.name + ".sha256").read_text(encoding="ascii") != f"{digest}  {path.name}\n":
        raise ValueError("Package checksum mismatch")
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as archive:
        members = archive.getmembers()
        if len(members) != len(EXPECTED) or {m.name for m in members} != EXPECTED or not all(m.isfile() for m in members):
            raise ValueError("Unexpected package files (factory JARs and sources must not ship)")
        files = {m.name: archive.extractfile(m).read() for m in members}
        for member in members:
            if member.name.endswith(".sh") and member.mode & 0o111 != 0o111:
                raise ValueError("Shell entrypoint is not executable")
    manifest = json.loads(files["manifest.json"])
    if manifest != json.loads((ROOT / "manifest.json").read_text(encoding="utf-8")):
        raise ValueError("Package manifest differs from source")
    record = json.loads(files["build.json"])
    profiles = json.loads((ROOT / "firmware.json").read_text(encoding="utf-8"))
    if (record["firmware_profiles"] != profiles or record["compatibility"] != "pinned-runtime-reflection"
            or set(manifest["supported_system_versions"]) != set(profiles) or "*" in profiles):
        raise ValueError("Every supported firmware must have a pinned JAR profile")
    sources = {p.relative_to(ROOT).as_posix(): hashlib.sha256(p.read_bytes()).hexdigest()
               for p in sorted((ROOT / "source").rglob("*.java"))}
    if record["sources"] != sources:
        raise ValueError("Source provenance mismatch")
    for name, namespace, entrypoint, attribute in (
        ("carlife-agent.jar", "carlife/plugin/fullscreen/v011/", "CarLifeAgent12", "Agent-Class"),
        ("attach-loader.jar", "carlife/loader/", "AttachLoader", "Main-Class"),
    ):
        raw = files["payload/" + name]
        if record["payload"][name] != hashlib.sha256(raw).hexdigest():
            raise ValueError("Payload digest mismatch")
        with zipfile.ZipFile(io.BytesIO(raw)) as jar:
            classes = [n for n in jar.namelist() if n.endswith(".class")]
            expected_entry = namespace + entrypoint + ".class"
            resources = {"META-INF/carlife-firmware.properties"} if name == "carlife-agent.jar" else set()
            if (expected_entry not in classes or any(not n.startswith(namespace) for n in classes)
                    or set(jar.namelist()) != {"META-INF/MANIFEST.MF", *classes, *resources}
                    or len(jar.namelist()) != len(set(jar.namelist()))):
                raise ValueError("Unexpected classes in payload")
            if resources:
                expected_profiles = "".join(version + "=" + profile["files"]["hmi_jar"]["sha256"] + "\n"
                                            for version, profile in sorted(profiles.items()))
                if jar.read("META-INF/carlife-firmware.properties").decode("ascii") != expected_profiles:
                    raise ValueError("Runtime firmware allowlist differs from pinned JARs")
            declaration = f"{attribute}: {namespace.replace('/', '.')}{entrypoint}\n"
            if declaration not in jar.read("META-INF/MANIFEST.MF").decode("utf-8"):
                raise ValueError("Missing Java entrypoint declaration")
            for entry in classes:
                bytecode = jar.read(entry)
                if b"de/vw/" in bytecode:
                    raise ValueError("Payload has a linked factory class dependency")
                header = bytecode[:8]
                if header[:4] != b"\xca\xfe\xba\xbe" or int.from_bytes(header[6:8], "big") != 52:
                    raise ValueError(f"Expected Java 8 bytecode: {entry}")
    print(f"Package OK: {path.name} ({digest})")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("archive", type=Path)
    verify(parser.parse_args().archive)
