#!/usr/bin/env python3
"""Build the SW2995 CarLife package with pinned, build-only firmware inputs."""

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
    directory = inputs / "2995" if (inputs / "2995").is_dir() else inputs
    lock = json.loads((REPO / "source/2995/inputs.json").read_text(encoding="utf-8"))
    jars = []
    for key in ("view_jar", "hmi_jar"):
        item = lock["files"][key]
        path = directory / item["path"]
        if key == "hmi_jar" and not path.is_file():
            path = directory / "MIBHMI.jar"
        if not path.is_file():
            raise ValueError(f"Missing firmware input: {path}; run git lfs pull or set --inputs/HMI_JAR_DIR")
        data = path.read_bytes()
        if data.startswith(b"version https://git-lfs.github.com/spec/v1"):
            raise ValueError(f"LFS pointer instead of firmware JAR: {path}; run git lfs pull")
        if digest(data) != item["sha256"]:
            raise ValueError(f"Firmware SHA-256 mismatch: {path}")
        jars.append(path)
    return jars, {key: lock["files"][key] for key in ("view_jar", "hmi_jar")}


def jar(path, manifest, classes):
    with zipfile.ZipFile(path, "w", compression=zipfile.ZIP_DEFLATED) as archive:
        entries = {"META-INF/MANIFEST.MF": manifest.encode("utf-8")}
        entries.update({p.relative_to(classes).as_posix(): p.read_bytes() for p in sorted(classes.rglob("*.class"))})
        for name, data in sorted(entries.items()):
            info = zipfile.ZipInfo(name, (2026, 1, 1, 0, 0, 0))
            info.compress_type = zipfile.ZIP_DEFLATED
            info.create_system = 3
            info.external_attr = 0o100644 << 16
            archive.writestr(info, data)


def build(inputs, jdk, output):
    jars, provenance = firmware_inputs(inputs.resolve())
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
        for kind, target, attributes in (
            ("agent", "carlife-agent.jar", "Agent-Class: carlife.plugin.fullscreen.CarLifeAgent12\n"
             "Can-Redefine-Classes: false\nCan-Retransform-Classes: false\n"),
            ("loader", "attach-loader.jar", "Main-Class: carlife.loader.AttachLoader\n"),
        ):
            classes = tmp / kind
            classes.mkdir()
            sources = sorted((ROOT / "source" / kind).rglob("*.java"))
            options = ["--release", "8", "-Xlint:-options", "-cp", os.pathsep.join(map(str, jars))] if kind == "agent" else [
                "-source", "8", "-target", "8", "-Xlint:-options",
            ]
            # --release 8 hides the JDK-specific Attach API used by the loader.
            subprocess.run([javac, "-encoding", "UTF-8", "-g:none", *options, "-d", str(classes), *map(str, sources)], check=True)
            jar(runtime / "payload" / target, "Manifest-Version: 1.0\n" + attributes + "\n", classes)
    for name in ("manifest.json", "run.sh", "cleanup.sh", "README.md"):
        shutil.copyfile(ROOT / name, runtime / name)
        (runtime / name).chmod(0o755 if name.endswith(".sh") else 0o644)
    (runtime / "build.json").write_bytes(encode({
        "id": manifest["id"], "version": manifest["version"], "firmware_version": "2995",
        "java_class_major": 52, "inputs": provenance,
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
    parser.add_argument("--inputs", type=Path, default=Path(os.environ.get("HMI_JAR_DIR") or REPO / "source"))
    parser.add_argument("--jdk", type=Path, default=os.environ.get("JAVA_HOME") or None)
    args = parser.parse_args()
    try:
        build(args.inputs, args.jdk, args.output.resolve())
    except (ValueError, OSError, subprocess.CalledProcessError) as error:
        parser.exit(1, f"CarLife build failed: {error}\n")


if __name__ == "__main__":
    main()
