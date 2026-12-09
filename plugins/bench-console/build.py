"""Compile Java 8 payloads from source and build the bench-console package."""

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
FILES = ("manifest.json", "firmware.json", "run.sh", "cleanup.sh", "README.md",
         "LICENSE", "UPSTREAM.json", "hmi/load.sh", "hmi/console.png")
PAYLOADS = {
    "agent.jar": ("Agent-Class", "ConsoleAgent", ("ConsoleAgent.java", "ConsolePage.java", "KeyReader.java")),
    "launcher.jar": ("Main-Class", "Launcher", ("Launcher.java",)),
}


def digest(data):
    return hashlib.sha256(data).hexdigest()


def encode(value):
    return (json.dumps(value, ensure_ascii=False, indent=2) + "\n").encode("utf-8")


def firmware_inputs(inputs):
    profiles = json.loads((ROOT / "firmware.json").read_text())
    manifest = json.loads((ROOT / "manifest.json").read_text())
    if set(profiles) != set(manifest["supported_system_versions"]) or set(profiles) != {"3001"}:
        raise ValueError("bench-console requires the pinned SW3001 firmware profile")
    jars = []
    for item in profiles["3001"]["files"].values():
        path = inputs / "3001" / item["path"]
        data = path.read_bytes()
        if data.startswith(b"version https://git-lfs.github.com/spec/v1"):
            raise ValueError(f"LFS pointer instead of firmware JAR: {path}; run git lfs pull")
        if digest(data) != item["sha256"]:
            raise ValueError(f"Firmware SHA-256 mismatch: {path}")
        jars.append(path)
    return jars, profiles


def write_jar(path, classes, attribute, entrypoint):
    entries = {"META-INF/MANIFEST.MF": (
        f"Manifest-Version: 1.0\n{attribute}: bench.console.{entrypoint}\n\n"
    ).encode("ascii")}
    entries.update({p.relative_to(classes).as_posix(): p.read_bytes() for p in sorted(classes.rglob("*.class"))})
    with zipfile.ZipFile(path, "w", compression=zipfile.ZIP_DEFLATED) as archive:
        for name, data in sorted(entries.items()):
            member = zipfile.ZipInfo(name, (2026, 1, 1, 0, 0, 0))
            member.compress_type = zipfile.ZIP_DEFLATED
            member.create_system = 3
            member.external_attr = 0o100644 << 16
            archive.writestr(member, data)


def build(inputs, jdk, output):
    jars, profiles = firmware_inputs(inputs.resolve())
    javac = str(jdk.resolve() / "bin/javac") if jdk else shutil.which("javac")
    if not javac or not Path(javac).is_file():
        raise ValueError("javac not found; install JDK 21 or set --jdk/JAVA_HOME")
    manifest = json.loads((ROOT / "manifest.json").read_text(encoding="utf-8"))
    with tempfile.TemporaryDirectory() as temporary:
        work = Path(temporary)
        runtime = work / "runtime"
        (runtime / "hmi").mkdir(parents=True)
        for name, (attribute, entrypoint, sources) in PAYLOADS.items():
            classes = work / name
            classes.mkdir()
            subprocess.run([
                javac, "--release", "8", "-Xlint:-options", "-encoding", "UTF-8", "-g:none",
                "-cp", os.pathsep.join(map(str, jars)), "-d", str(classes),
                *(str(ROOT / "source/bench/console" / source) for source in sources),
            ], check=True)
            write_jar(runtime / "hmi" / name, classes, attribute, entrypoint)
        for name in FILES:
            shutil.copyfile(ROOT / name, runtime / name)
        record = {
            "id": manifest["id"], "version": manifest["version"], "java_class_major": 52,
            "firmware_profiles": profiles,
            "sources": {p.relative_to(ROOT).as_posix(): digest(p.read_bytes())
                        for p in sorted((ROOT / "source").rglob("*.java"))},
            "payload": {name: digest((runtime / "hmi" / name).read_bytes()) for name in PAYLOADS},
        }
        (runtime / "build.json").write_bytes(encode(record))
        output.mkdir(parents=True, exist_ok=True)
        archive = output / f"{manifest['id']}-{manifest['version']}.tar.gz"
        with archive.open("wb") as raw, gzip.GzipFile(filename="", fileobj=raw, mode="wb", mtime=0) as compressed:
            with tarfile.open(fileobj=compressed, mode="w", format=tarfile.USTAR_FORMAT) as tar:
                for path in sorted(runtime.rglob("*")):
                    if not path.is_file():
                        continue
                    content = path.read_bytes()
                    member = tarfile.TarInfo(path.relative_to(runtime).as_posix())
                    member.size = len(content)
                    member.mode = 0o755 if path.suffix == ".sh" else 0o644
                    tar.addfile(member, io.BytesIO(content))
    sha = digest(archive.read_bytes())
    archive.with_name(archive.name + ".sha256").write_text(f"{sha}  {archive.name}\n", encoding="ascii")
    print(f"Built {archive} ({sha})")
    return archive


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--inputs", type=Path, default=REPO / "source")
    parser.add_argument("--jdk", type=Path, default=os.environ.get("JAVA_HOME") or None)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    try:
        build(args.inputs, args.jdk, args.output.resolve())
    except (ValueError, OSError, subprocess.CalledProcessError) as error:
        parser.exit(1, f"Console build failed: {error}\n")
