"""Verify the managed SmartLight package matches the public runtime manifest and defaults."""
import argparse
import hashlib
import json
from pathlib import Path
import tarfile
import sys


ROOT = Path(__file__).resolve().parents[1]
DEPLOY = ROOT / "plugins/smartlight-agl/deploy/plugins/smartlight-agl"
sys.path.insert(0, str(ROOT / 'plugins/auto-day-night/upstream/attach'))
from protection_checks import verify_elf


def verify(path):
    digest = hashlib.sha256(path.read_bytes()).hexdigest()
    expected = f"{digest}  {path.name}\n"
    if path.with_name(path.name + ".sha256").read_text() != expected:
        raise ValueError("SmartLight package checksum differs")
    with tarfile.open(path, "r:gz") as archive:
        for name in ("manifest.json", "config.json", "run.sh", "cleanup.sh"):
            content = archive.extractfile("smartlight-agl/" + name).read()
            if content != (DEPLOY / name).read_bytes():
                raise ValueError(f"Packaged {name} differs from source")
        manifest = json.load(archive.extractfile("smartlight-agl/manifest.json"))
        if "settings" in manifest:
            raise ValueError("SmartLight manifest differs from the public release schema")
        verify_elf(archive.extractfile("smartlight-agl/smartlight-agl").read())
    print(f"SmartLight {manifest['version']}: public manifest, default configuration and Linux ARM64 package verified")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("archive", type=Path)
    verify(parser.parse_args().archive)
