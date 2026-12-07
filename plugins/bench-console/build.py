"""Build the bench-console BetterMEB package from checked-in runtime assets."""
import argparse
import gzip
import hashlib
import io
import json
import tarfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent
FILES = (
    "manifest.json",
    "plugin.json",
    "firmware.json",
    "run.sh",
    "cleanup.sh",
    "README.md",
    "hmi/load.sh",
    "hmi/agent.jar",
    "hmi/launcher.jar",
    "hmi/console.png",
)


def build(output: Path) -> None:
    if output.exists() or output.is_symlink():
        raise FileExistsError("Output must be a new directory")
    manifest = json.loads((ROOT / "manifest.json").read_text(encoding="utf-8"))
    raw = io.BytesIO()
    with gzip.GzipFile(filename="", fileobj=raw, mode="wb", mtime=0) as compressed:
        with tarfile.open(fileobj=compressed, mode="w", format=tarfile.USTAR_FORMAT) as tar:
            for name in FILES:
                content = (ROOT / name).read_bytes()
                member = tarfile.TarInfo(name)
                member.size = len(content)
                member.mode = 0o755 if name.endswith(".sh") else 0o644
                member.mtime = 0
                member.uid = member.gid = 0
                member.uname = member.gname = "root"
                tar.addfile(member, io.BytesIO(content))
    payload = raw.getvalue()
    output.mkdir(parents=True)
    name = f"{manifest['id']}-{manifest['version']}.tar.gz"
    (output / name).write_bytes(payload)
    digest = hashlib.sha256(payload).hexdigest()
    (output / (name + ".sha256")).write_text(f"{digest}  {name}\n", encoding="utf-8")
    print(json.dumps({"package": str(output / name), "sha256": digest}, indent=2))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, required=True)
    build(parser.parse_args().output)
