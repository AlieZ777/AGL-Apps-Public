#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
"""Compile the manual native HMI demo; vendor inputs stay outside the output."""
from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import struct
import subprocess
import tempfile
import zipfile
import zlib

HERE = Path(__file__).resolve().parent
PROFILES = json.loads((HERE.parents[1] / "profiles.json").read_text(encoding="utf-8"))


def digest(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def icon() -> bytes:
    """Sporty black/green icon generated with Python stdlib; no OEM art."""
    size = 144
    pixels = bytearray(size * size * 4)

    def put(x: int, y: int, rgba):
        if 0 <= x < size and 0 <= y < size:
            off = (y * size + x) * 4
            pixels[off:off + 4] = bytes(rgba)

    def blend(a, b, t):
        return tuple(int(a[i] * (1 - t) + b[i] * t) for i in range(4))

    bg1 = (10, 14, 18, 255)
    bg2 = (22, 29, 36, 255)
    border = (41, 67, 53, 255)
    green1 = (137, 240, 161, 255)
    green2 = (84, 224, 123, 255)

    for y in range(size):
        for x in range(size):
            r = 22
            dx = min(x, size - 1 - x)
            dy = min(y, size - 1 - y)
            if dx < r and dy < r and (dx - r) ** 2 + (dy - r) ** 2 > r * r:
                continue
            t = min(1.0, max(0.0, (x * 0.55 + y * 0.45) / (size - 1)))
            color = blend(bg1, bg2, t)
            if dx <= 1 or dy <= 1:
                color = border
            put(x, y, color)

    # Racing monogram: slanted uprights, heavy diagonal, two fine speed lines.
    for y in range(35, 106):
        lean = (106-y)//4
        for x in range(20, 125):
            q=x-lean
            if 31 <= q < 46 or 87 <= q < 102 or (41 <= q <= 95 and abs(q-(41+(y-35)*50/70)) < 8):
                put(x,y,blend(green2,green1,(106-y)/71))
    for y in range(114,119):
        for x in range(29,100):
            if x<60 or x>66: put(x,y, (71, 184, 102,255))
    raw = b"".join(b"\0" + pixels[y * size * 4:(y + 1) * size * 4] for y in range(size))

    def chunk(kind: bytes, value: bytes) -> bytes:
        return struct.pack(">I", len(value)) + kind + value + struct.pack(">I", zlib.crc32(kind + value) & 0xffffffff)

    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", size, size, 8, 6, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(raw, 9)) + chunk(b"IEND", b""))


def build(hmi: Path, osgi: Path, output: Path, javac: str, system: str = "2961") -> Path:
    profile = PROFILES[system]
    if output.is_symlink():
        raise FileExistsError("Output must not be a symlink")
    hmi, osgi, output = hmi.resolve(strict=True), osgi.resolve(strict=True), output.resolve()
    if output.exists():
        raise FileExistsError("Use a new output directory: " + str(output))
    if digest(hmi) != profile["hmi_sha256"]:
        raise ValueError("HMI input differs from the exact " + system + "/" + profile["hmi_version"] + " JAR")
    if digest(osgi) != profile["osgi_sha256"]:
        raise ValueError("OSGi input differs from the exact vehicle-reported JAR")
    sources = sorted((HERE / "src").glob("*.java"))
    source_hashes = {path.name: digest(path) for path in sources}
    source_id = hashlib.sha256(json.dumps({"system":system,"profile":profile,"sources":source_hashes}, sort_keys=True).encode()).hexdigest()
    namespace = "bench.hmidemo.r" + source_id[:16]
    with tempfile.TemporaryDirectory(prefix="bettermeb-hmi-demo-") as temporary:
        work = Path(temporary)
        staged, classes = work / "src", work / "classes"
        staged.mkdir(); classes.mkdir()
        for path in sources:
            text = path.read_text().replace("bench.hmidemo", namespace)
            if path.name == "Launcher.java":
                # Compile a fixed, exact dependency guard for each independent API profile.
                template = PROFILES["2961"]
                for key in ("hmi_filename", "hmi_sha256", "osgi_sha256"):
                    text = text.replace(template[key], profile[key])
            (staged / path.name).write_text(text)
        subprocess.run([javac, "--release", "8", "-encoding", "UTF-8", "-cp", os.pathsep.join(map(str, (hmi, osgi))),
                        "-d", str(classes), *map(str, sorted(staged.glob("*.java")))], check=True)
        jar = work / "agent.jar"
        content = {"META-INF/MANIFEST.MF": ("Manifest-Version: 1.0\r\nAgent-Class: " + namespace + ".DemoAgent\r\n\r\n").encode()}
        for path in sorted(classes.rglob("*.class")):
            name = path.relative_to(classes).as_posix()
            data = path.read_bytes()
            if not name.startswith(namespace.replace(".", "/") + "/") or data[:4] != b"\xca\xfe\xba\xbe" or data[6:8] != b"\x004":
                raise ValueError("Unexpected class or bytecode: " + name)
            content[name] = data
        if len(content) < 7:
            raise ValueError("Incomplete compiled example")
        with zipfile.ZipFile(jar, "w", zipfile.ZIP_DEFLATED) as archive:
            for name, data in sorted(content.items()):
                info = zipfile.ZipInfo(name, (1980, 1, 1, 0, 0, 0))
                info.compress_type = zipfile.ZIP_DEFLATED
                info.external_attr = 0o644 << 16
                archive.writestr(info, data)
        runtime = work / ("nsport-" + system + "-preview-" + digest(jar)[:16])
        (runtime / "hmi").mkdir(parents=True)
        shutil.copyfile(jar, runtime / "hmi/agent.jar")
        (runtime / "hmi/demo-icon.png").write_bytes(icon())
        (runtime / "launcher.classname").write_text(namespace + ".Launcher\n")
        shutil.copyfile(HERE / "guest-demo.sh", runtime / "guest-demo.sh")
        (runtime / "guest-demo.sh").chmod(0o755)
        shutil.copyfile(HERE.parent / "LICENSE", runtime / "LICENSE")
        record = {
            "mode": "managed-functional-candidate", "system_version": system,
            "profile": profile["hmi_version"], "namespace": namespace,
            "hmi_filename": profile["hmi_filename"], "hmi_sha256": profile["hmi_sha256"], "osgi_sha256": digest(osgi),
            "sources": source_hashes,
            "compiled_sources": {p.name: digest(p) for p in sorted(staged.glob("*.java"))},
            "files": {p.relative_to(runtime).as_posix(): digest(p) for p in sorted(runtime.rglob("*")) if p.is_file()},
            "native_pixels_verified": False, "real_vehicle_verified": False,
        }
        (runtime / "build.json").write_text(json.dumps(record, ensure_ascii=False, indent=2) + "\n")
        output.mkdir(parents=True)
        result = output / runtime.name
        shutil.copytree(runtime, result)
    print(result)
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--hmi-jar", type=Path, required=True)
    parser.add_argument("--osgi-jar", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--javac", default="javac")
    parser.add_argument("--system", choices=PROFILES, default="2961")
    args = parser.parse_args()
    build(args.hmi_jar, args.osgi_jar, args.output, args.javac, args.system)
