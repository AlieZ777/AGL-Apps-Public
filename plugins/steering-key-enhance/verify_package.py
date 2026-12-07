#!/usr/bin/env python3
"""Verify the steering runtime files, permissions and archive checksum."""

import argparse
import hashlib
import io
from pathlib import Path
import tarfile

ROOT = Path(__file__).resolve().parent
EXPECTED = {"manifest.json", "run.sh", "cleanup.sh", "manager/manager.sh",
            "daemon/ptt-phone-daemon.sh", "daemon/ok-media-daemon.sh", "README.md"}


def verify(path):
    data = path.read_bytes()
    if not 0 < len(data) <= 32 << 20:
        raise ValueError("Package exceeds the download limit")
    digest = hashlib.sha256(data).hexdigest()
    if path.with_name(path.name + ".sha256").read_text(encoding="ascii") != f"{digest}  {path.name}\n":
        raise ValueError("Package checksum mismatch")
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as archive:
        members = archive.getmembers()
        if (len(members) != len(EXPECTED) or {m.name for m in members} != EXPECTED
                or not all(m.isfile() for m in members)):
            raise ValueError("Unexpected package files")
        if sum(m.size for m in members) > 64 << 20:
            raise ValueError("Package exceeds the extraction limit")
        for member in members:
            expected_mode = 0o755 if member.name.endswith(".sh") else 0o644
            if member.mode != expected_mode:
                raise ValueError(f"Incorrect permissions: {member.name}")
            if archive.extractfile(member).read() != (ROOT / member.name).read_bytes():
                raise ValueError(f"Package file differs from source: {member.name}")
    print(f"Package OK: {path.name} ({digest})")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("archive", type=Path)
    args = parser.parse_args()
    try:
        verify(args.archive)
    except (OSError, ValueError, tarfile.TarError) as error:
        parser.exit(1, f"steering-key-enhance verification failed: {error}\n")
