#!/usr/bin/env python3
"""构建 CarLife 全屏插件包。

用法：
    python3 build.py --output <输出目录> [--inputs <原厂 jar 目录>]

原厂 jar（viewhandler.jar、MIBHMI.jar）仅用于编译期类型检查，
不随运行包分发；可用 --inputs 或环境变量 HMI_JAR_DIR 指定。
"""
import argparse
import json
import os
import shutil
import subprocess
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent


def run(*args):
    subprocess.run(args, check=True)


def jar(manifest: Path, out: Path, classes: Path):
    run("jar", "cfm", str(out), str(manifest), "-C", str(classes), ".")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", required=True)
    parser.add_argument("--inputs", default=os.environ.get("HMI_JAR_DIR", ""))
    args = parser.parse_args()

    out = Path(args.output)
    out.mkdir(parents=True, exist_ok=True)
    version = json.loads((ROOT / "manifest.json").read_text(encoding="utf-8"))["version"]

    hmi = Path(args.inputs) if args.inputs else None
    if hmi is None or not (hmi / "viewhandler.jar").is_file():
        raise SystemExit("缺少原厂 jar：请用 --inputs 或 HMI_JAR_DIR 指向含 viewhandler.jar、MIBHMI.jar 的目录")

    with tempfile.TemporaryDirectory() as tmp:
        tmp_path = Path(tmp)
        agent_classes = tmp_path / "agent"
        loader_classes = tmp_path / "loader"
        agent_classes.mkdir()
        loader_classes.mkdir()

        run("javac", "--release", "8",
            "-cp", f"{hmi/'viewhandler.jar'}:{hmi/'MIBHMI.jar'}",
            "-d", str(agent_classes),
            str(ROOT / "source/agent/carlife/plugin/fullscreen/CarLifeAgent12.java"))

        agent_mf = tmp_path / "agent.mf"
        agent_mf.write_text(
            "Manifest-Version: 1.0\n"
            "Agent-Class: carlife.plugin.fullscreen.CarLifeAgent12\n"
            "Can-Redefine-Classes: false\n"
            "Can-Retransform-Classes: false\n\n",
            encoding="utf-8")
        agent_jar = tmp_path / "carlife-agent.jar"
        jar(agent_mf, agent_jar, agent_classes)

        run("javac", "-source", "8", "-target", "8",
            "-d", str(loader_classes),
            str(ROOT / "source/loader/carlife/loader/AttachLoader.java"))
        loader_mf = tmp_path / "loader.mf"
        loader_mf.write_text("Manifest-Version: 1.0\nMain-Class: carlife.loader.AttachLoader\n\n", encoding="utf-8")
        loader_jar = tmp_path / "attach-loader.jar"
        jar(loader_mf, loader_jar, loader_classes)

        pkg = tmp_path / "pkg"
        (pkg / "payload").mkdir(parents=True)
        for name in ("manifest.json", "run.sh", "cleanup.sh"):
            shutil.copy2(ROOT / name, pkg / name)
        (pkg / "run.sh").chmod(0o755)
        (pkg / "cleanup.sh").chmod(0o755)
        shutil.copy2(agent_jar, pkg / "payload/carlife-agent.jar")
        shutil.copy2(loader_jar, pkg / "payload/attach-loader.jar")

        archive = out / f"carlife-fullscreen-{version}.tar.gz"
        run("tar", "czf", str(archive), "-C", str(pkg), ".")
        digest = subprocess.check_output(["sha256sum", str(archive)]).decode().split()[0]
        (out / f"carlife-fullscreen-{version}.tar.gz.sha256").write_text(
            f"{digest}  carlife-fullscreen-{version}.tar.gz\n", encoding="utf-8")
        print(f"built {archive}")


if __name__ == "__main__":
    main()
