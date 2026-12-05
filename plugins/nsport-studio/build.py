#!/usr/bin/env python3
"""Build N-SPORT from the author's Go and Java source; never reuse runtime binaries."""
import argparse
import contextlib
import gzip
import hashlib
import io
import json
import os
from pathlib import Path
import runpy
import shutil
import struct
import subprocess
import tempfile
import tarfile

ROOT = Path(__file__).resolve().parent
SOURCE = ROOT / "source"
PROFILES = json.loads((ROOT / "profiles.json").read_text(encoding="utf-8"))


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def hashes(directory):
    return {p.relative_to(directory).as_posix(): digest(p)
            for p in sorted(directory.rglob("*")) if p.is_file()}


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def checksums(directory):
    paths = hashes(directory)
    paths.pop("SHA256SUMS", None)
    (directory / "SHA256SUMS").write_text(
        "".join(f"{value}  {name}\n" for name, value in paths.items()), encoding="utf-8")


def executable(path):
    data = path.read_bytes()
    # Target artifacts must be static ELF64 little-endian AArch64 executables.
    if data[:6] != b"\x7fELF\x02\x01" or struct.unpack_from("<H", data, 18)[0] != 183:
        raise ValueError("Expected a Linux ARM64 executable: " + str(path))
    offset = struct.unpack_from("<Q", data, 32)[0]
    size, count = struct.unpack_from("<HH", data, 54)
    for index in range(count):
        if struct.unpack_from("<I", data, offset + index * size)[0] in (2, 3):
            raise ValueError("Dynamic executable is not allowed: " + str(path))
    path.chmod(0o755)


def build_go(output):
    output.mkdir(parents=True)
    env = dict(os.environ, GO111MODULE="off", CGO_ENABLED="0", GOOS="linux", GOARCH="arm64")
    for name, cwd, target in (("nsport-studio", SOURCE / "audio/src", "."),
                              ("manager", SOURCE / "manager", "."),
                              ("timeout", SOURCE, "timeout.go")):
        path = output / name
        subprocess.run(["go", "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w",
                        "-o", str(path), target], cwd=cwd, env=env, check=True)
        executable(path)


def archive_runtime(runtime):
    result = io.BytesIO()
    with gzip.GzipFile(filename="", fileobj=result, mode="wb", mtime=0) as compressed:
        with tarfile.open(fileobj=compressed, mode="w", format=tarfile.USTAR_FORMAT) as tar:
            for name in sorted(hashes(runtime)):
                path = runtime / name
                data = path.read_bytes()
                member = tarfile.TarInfo(name)
                member.size = len(data)
                member.mode = 0o755 if path.stat().st_mode & 0o111 else 0o644
                tar.addfile(member, io.BytesIO(data))
    return result.getvalue()


def build(output, inputs=None, jdk=None, go_only=False):
    output = output.absolute()
    if output.exists() or output.is_symlink():
        raise FileExistsError("Output must be a new directory")
    manifest = json.loads((ROOT / "manifest.json").read_text(encoding="utf-8"))
    provenance = json.loads((ROOT / "UPSTREAM.json").read_text(encoding="utf-8"))
    if manifest["id"] != "nsport-studio" or manifest.get("author") != {"name": "兔"}:
        raise ValueError("Plugin identity or author differs from the imported source")
    if manifest.get("supported_system_versions") != list(PROFILES):
        raise ValueError("Manifest firmware list must match all exact native profiles")
    native = runpy.run_path(str(SOURCE / "native/build.py"))
    dependencies = {}
    if not go_only:
        if inputs is None:
            raise ValueError("Full source build requires --inputs containing 2961/2995/3001 HMI and OSGi JARs; "
                             "use --go-only for component verification without an installable package")
        for system, profile in PROFILES.items():
            hmi = (inputs / system / profile["hmi_filename"]).resolve(strict=True)
            osgi = (inputs / system / "osgi.jar").resolve(strict=True)
            for path, expected in ((hmi, profile["hmi_sha256"]), (osgi, profile["osgi_sha256"])):
                if digest(path) != expected:
                    raise ValueError("Unsupported OEM input: " + str(path))
            dependencies[system] = (hmi, osgi)
    javac = str(jdk / "bin/javac") if jdk else "javac"
    version = subprocess.check_output(["go", "version"], text=True).strip()
    source_hashes = hashes(SOURCE)
    with tempfile.TemporaryDirectory(prefix="nsport-source-build-") as temporary:
        work = Path(temporary)
        build_go(work / "bin")
        metadata = {"id": manifest["id"], "version": manifest["version"], "author": manifest["author"],
                    "supported_system_versions": manifest["supported_system_versions"],
                    "build_type": "go-components" if go_only else "full-source",
                    "go_version": version, "source_archive_sha256": provenance["sha256"],
                    "sources": source_hashes}
        if go_only:
            metadata["files"] = hashes(work / "bin")
            write_json(work / "local-build.json", metadata)
            shutil.copytree(work, output)
            print(json.dumps({"components": str(output / "bin"), "installable_package": False}, indent=2))
            return None
        runtime = work / "runtime"
        wrappers = SOURCE / "release-1.0.4"
        (runtime / "native").mkdir(parents=True)
        (runtime / "ui").mkdir()
        for name in ("run.sh", "cleanup.sh", "native-control.sh", "config.json", "README.txt", "ui/index.html"):
            shutil.copyfile(wrappers / name, runtime / name)
        readme = runtime / "README.txt"
        readme.write_text(
            f"源码重编版 {manifest['version']}：独立编译 2961/H48、2995/HCN1.1.134、3001/HCN1.1.153 原生组件。\n"
            "运行时核对当前 JVM 的 HMI 路径及 HMI/OSGi 摘要后选用；3001 为实验适配，实车音频仍待验证。\n"
            "下方保留作者 1.0.4 历史交接说明，其 H48 对应的是 2961。\n\n"
            + readme.read_text(encoding="utf-8"), encoding="utf-8")
        shutil.copyfile(ROOT / "manifest.json", runtime / "manifest.json")
        for name in ("nsport-studio", "manager"):
            shutil.copyfile(work / "bin" / name, runtime / name)
        shutil.copyfile(ROOT / "scripts/native-control.sh", runtime / "native-control.sh")
        for name in ("run.sh", "cleanup.sh", "native-control.sh", "nsport-studio", "manager"):
            (runtime / name).chmod(0o755)
        records = {}
        for system, (hmi, osgi) in dependencies.items():
            with contextlib.redirect_stdout(io.StringIO()):
                generated = native["build"](hmi, osgi, work / ("native-build-" + system), javac, system)
            profile_runtime = runtime / "native" / system
            (profile_runtime / "hmi").mkdir(parents=True)
            for name in ("hmi/agent.jar", "hmi/demo-icon.png", "launcher.classname", "LICENSE"):
                shutil.copyfile(generated / name, profile_runtime / name)
            shutil.copyfile(wrappers / "managed-preview.sh", profile_runtime / "preview.sh")
            shutil.copyfile(work / "bin/timeout", profile_runtime / "timeout")
            (profile_runtime / "preview.sh").chmod(0o755)
            (profile_runtime / "timeout").chmod(0o755)
            record = json.loads((generated / "build.json").read_text())
            record["files"] = hashes(profile_runtime)
            record["source_archive_sha256"] = provenance["sha256"]
            write_json(profile_runtime / "build.json", record)
            checksums(profile_runtime)
            records[system] = {"hmi_sha256": digest(hmi), "osgi_sha256": digest(osgi),
                               "namespace": record["namespace"], "agent_sha256": digest(profile_runtime / "hmi/agent.jar")}
        (runtime / "native/profiles.tsv").write_text("".join(
            "\t".join((system, p["hmi_filename"], p["hmi_sha256"], p["osgi_sha256"])) + "\n"
            for system, p in PROFILES.items()), encoding="utf-8")
        checksums(runtime / "native")
        checksums(runtime)
        raw = archive_runtime(runtime)
        filename = f"{manifest['id']}-{manifest['version']}-bettermeb.tar.gz"
        package_digest = hashlib.sha256(raw).hexdigest()
        metadata.update(package_sha256=package_digest, files=hashes(runtime),
                        profiles=records,
                        javac_version=subprocess.check_output([javac, "-version"], text=True, stderr=subprocess.STDOUT).strip())
        output.mkdir(parents=True)
        shutil.copytree(runtime, output / "runtime")
        (output / filename).write_bytes(raw)
        (output / (filename + ".sha256")).write_text(package_digest + "  " + filename + "\n")
        write_json(output / "local-build.json", metadata)
        print(json.dumps({"package": str(output / filename), "sha256": package_digest}, indent=2))
        return output / filename


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--inputs", type=Path, help="Root containing pinned 2961, 2995 and 3001 input directories")
    parser.add_argument("--jdk", type=Path)
    parser.add_argument("--go-only", action="store_true", help="Build three Go components only; produces no installable package")
    args = parser.parse_args()
    build(args.output, args.inputs, args.jdk, args.go_only)
