#!/usr/bin/env python3
"""Build CarLife against every explicitly supported, pinned firmware profile."""

import argparse
import gzip
import hashlib
import io
import json
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parent
REPO = ROOT.parents[1]


def encode(value):
    return (json.dumps(value, ensure_ascii=False, indent=2) + "\n").encode("utf-8")


def digest(data):
    return hashlib.sha256(data).hexdigest()


def firmware_inputs(inputs):
    profiles = json.loads((ROOT / "firmware.json").read_text(encoding="utf-8"))
    manifest = json.loads((ROOT / "manifest.json").read_text(encoding="utf-8"))
    if set(manifest["supported_system_versions"]) != set(profiles) or "*" in profiles:
        raise ValueError("CarLife requires one pinned JAR profile for each supported firmware; wildcard is not allowed")
    jars = {}
    for version, profile in profiles.items():
        jars[version] = []
        for item in profile["files"].values():
            path = inputs / version / item["path"]
            if not path.is_file():
                raise ValueError(f"Missing firmware input: {path}; run git lfs pull")
            data = path.read_bytes()
            if data.startswith(b"version https://git-lfs.github.com/spec/v1"):
                raise ValueError(f"LFS pointer instead of firmware JAR: {path}; run git lfs pull")
            if digest(data) != item["sha256"]:
                raise ValueError(f"Firmware SHA-256 mismatch: {path}")
            jars[version].append(path)
    return jars, profiles


def jar(path, manifest, classes, resources=None):
    with zipfile.ZipFile(path, "w", compression=zipfile.ZIP_DEFLATED) as archive:
        entries = {"META-INF/MANIFEST.MF": manifest.encode("utf-8")}
        entries.update(resources or {})
        entries.update({p.relative_to(classes).as_posix(): p.read_bytes() for p in sorted(classes.rglob("*.class"))})
        for name, data in sorted(entries.items()):
            info = zipfile.ZipInfo(name, (2026, 1, 1, 0, 0, 0))
            info.compress_type = zipfile.ZIP_DEFLATED
            info.create_system = 3
            info.external_attr = 0o100644 << 16
            archive.writestr(info, data)


def build(inputs, jdk, output):
    jars, profiles = firmware_inputs(inputs.resolve())
    javac = str(jdk.resolve() / "bin/javac") if jdk else shutil.which("javac")
    if not javac or not Path(javac).is_file():
        raise ValueError("javac not found; install JDK 21 or set --jdk/JAVA_HOME")
    output.mkdir(parents=True, exist_ok=True)
    runtime = output / "runtime"
    if runtime.exists():
        shutil.rmtree(runtime)
    (runtime / "payload").mkdir(parents=True)
    manifest = json.loads((ROOT / "manifest.json").read_text(encoding="utf-8"))
    with tempfile.TemporaryDirectory() as temporary:
        tmp = Path(temporary)
        for version, classpath in jars.items():
            probe = tmp / ("probe-" + version)
            probe.mkdir()
            subprocess.run([javac, "--release", "8", "-Xlint:-options", "-encoding", "UTF-8", "-g:none",
                            "-cp", os.pathsep.join(map(str, classpath)), "-d", str(probe),
                            str(ROOT / "tests/java/FirmwareApiProbe.java")], check=True)
        for kind, target, attributes in (
            ("agent", "carlife-agent.jar", "Agent-Class: carlife.plugin.fullscreen.v012.CarLifeAgent12\n"
             "Can-Redefine-Classes: false\nCan-Retransform-Classes: false\n"),
            ("loader", "attach-loader.jar", "Main-Class: carlife.loader.AttachLoader\n"),
        ):
            classes = tmp / kind
            classes.mkdir()
            sources = sorted((ROOT / "source" / kind).rglob("*.java"))
            options = ["--release", "8", "-Xlint:-options"] if kind == "agent" else [
                "-source", "8", "-target", "8", "-Xlint:-options",
            ]
            # --release 8 hides the JDK-specific Attach API used by the loader.
            subprocess.run([javac, "-encoding", "UTF-8", "-g:none", *options, "-d", str(classes), *map(str, sources)], check=True)
            resources = {"META-INF/carlife-firmware.properties": "".join(
                version + "=" + profile["files"]["hmi_jar"]["sha256"] + "\n"
                for version, profile in sorted(profiles.items())).encode("ascii")} if kind == "agent" else None
            jar(runtime / "payload" / target, "Manifest-Version: 1.0\n" + attributes + "\n", classes, resources)
    for name in ("manifest.json", "run.sh", "cleanup.sh", "lifecycle.sh", "README.md"):
        shutil.copyfile(ROOT / name, runtime / name)
        (runtime / name).chmod(0o755 if name.endswith(".sh") else 0o644)
    (runtime / "build.json").write_bytes(encode({
        "id": manifest["id"], "version": manifest["version"], "supported_system_versions": manifest["supported_system_versions"],
        "java_class_major": 52, "firmware_profiles": profiles, "compatibility": "pinned-runtime-reflection",
        "sources": {p.relative_to(ROOT).as_posix(): digest(p.read_bytes()) for p in sorted((ROOT / "source").rglob("*.java"))},
        "payload": {p.name: digest(p.read_bytes()) for p in sorted((runtime / "payload").glob("*.jar"))},
    }))
    archive = output / f"{manifest['id']}-{manifest['version']}.tar.gz"
    with archive.open("wb") as raw, gzip.GzipFile(fileobj=raw, mode="wb", filename="", mtime=0) as compressed:
        with tarfile.open(fileobj=compressed, mode="w", format=tarfile.USTAR_FORMAT) as tar:
            for path in sorted(runtime.rglob("*")):
                if path.is_file():
                    data = path.read_bytes()
                    info = tarfile.TarInfo(path.relative_to(runtime).as_posix())
                    info.size = len(data)
                    info.mode = 0o755 if path.suffix == ".sh" else 0o644
                    tar.addfile(info, io.BytesIO(data))
    archive.with_name(archive.name + ".sha256").write_text(f"{digest(archive.read_bytes())}  {archive.name}\n", encoding="ascii")
    print(f"Built {archive}")
    return archive


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", required=True, type=Path)
    parser.add_argument("--inputs", type=Path, default=REPO / "source")
    parser.add_argument("--jdk", type=Path, default=os.environ.get("JAVA_HOME") or None)
    args = parser.parse_args()
    try:
        build(args.inputs, args.jdk, args.output.resolve())
    except (ValueError, OSError, subprocess.CalledProcessError) as error:
        parser.exit(1, f"CarLife build failed: {error}\n")


if __name__ == "__main__":
    main()
