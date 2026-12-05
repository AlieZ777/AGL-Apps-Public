"""Run the imported day/night tests with verified external firmware inputs."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys


ROOT = Path(__file__).resolve().parents[1]
PLUGIN = ROOT / "plugins/auto-day-night"


def check(inputs, jdk):
    for version in ("2995", "3001"):
        destination = PLUGIN / "upstream/source" / version
        spec = json.loads((destination / "inputs.json").read_text())
        for entry in spec["files"].values():
            source = inputs / version / entry["path"]
            if hashlib.sha256(source.read_bytes()).hexdigest() != entry["sha256"]:
                raise ValueError(f"Firmware input mismatch: {source}")
            shutil.copy2(source, destination / entry["path"])
    for directory in (PLUGIN / "manager", PLUGIN / "upstream/attach"):
        subprocess.run(["go", "test", "-race", "./..."], cwd=directory, check=True)
        subprocess.run(["go", "vet", "./..."], cwd=directory, check=True)
    subprocess.run(["sh", "-n", PLUGIN / "run.sh", PLUGIN / "cleanup.sh"], check=True)
    subprocess.run(
        [sys.executable, "-B", "-m", "unittest", "discover", "-s", PLUGIN / "upstream/attach/tests", "-v"],
        env=dict(os.environ, DAYNIGHT_TEST_JDK=str(jdk.resolve()), DAYNIGHT_TEST_INPUTS=str(inputs.resolve())),
        check=True,
    )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--inputs", type=Path, default=ROOT / "source")
    parser.add_argument("--jdk", type=Path, required=True)
    args = parser.parse_args()
    check(args.inputs, args.jdk)
