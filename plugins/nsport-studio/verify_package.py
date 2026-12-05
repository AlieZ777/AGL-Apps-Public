#!/usr/bin/env python3
"""Verify the complete N-SPORT package, all exact native profiles and checksums."""
import argparse
import hashlib
import io
import json
from pathlib import Path, PurePosixPath
import tarfile
import zipfile

ROOT = Path(__file__).resolve().parent


def verify(path):
    profiles = json.loads((ROOT / "profiles.json").read_text())
    with tarfile.open(path, "r:gz") as archive:
        files = {}
        for member in archive:
            name = PurePosixPath(member.name)
            if not member.isfile() or name.is_absolute() or ".." in name.parts or member.name in files:
                raise ValueError("Unsafe or duplicate runtime entry")
            files[member.name] = archive.extractfile(member).read()
        manifest = json.loads(files["manifest.json"])
        if manifest["id"] != "nsport-studio" or manifest["supported_system_versions"] != list(profiles):
            raise ValueError("Package firmware declaration does not match its native profiles")
        namespaces = []
        for system, profile in profiles.items():
            prefix = "native/" + system + "/"
            record = json.loads(files[prefix + "build.json"])
            if record["system_version"] != system or record["hmi_sha256"] != profile["hmi_sha256"] or record["osgi_sha256"] != profile["osgi_sha256"]:
                raise ValueError("Wrong native profile identity: " + system)
            namespaces.append(record["namespace"])
            with zipfile.ZipFile(io.BytesIO(files[prefix + "hmi/agent.jar"])) as jar:
                classes = [name for name in jar.namelist() if name.endswith(".class")]
                if len(classes) < 40 or any(not name.startswith(record["namespace"].replace(".", "/") + "/") for name in classes):
                    raise ValueError("Foreign or incomplete Java classes")
                if any(jar.read(name)[:4] != b"\xca\xfe\xba\xbe" or jar.read(name)[6:8] != b"\x004" for name in classes):
                    raise ValueError("Expected Java 8 bytecode")
                launcher = jar.read(record["namespace"].replace(".", "/") + "/Launcher.class")
                if profile["hmi_filename"].encode() not in launcher or profile["hmi_sha256"].encode() not in launcher:
                    raise ValueError("Missing exact runtime dependency guard")
        if len(set(namespaces)) != len(profiles):
            raise ValueError("Native namespaces collide between firmware profiles")
        for prefix in ("", "native/", *("native/" + s + "/" for s in profiles)):
            checked = set()
            for line in files[prefix + "SHA256SUMS"].decode().splitlines():
                expected, name = line.split(None, 1)
                target = prefix + name
                if target in checked or hashlib.sha256(files[target]).hexdigest() != expected:
                    raise ValueError("Invalid or duplicate checksum: " + target)
                checked.add(target)
            expected_files = {n for n in files if n.startswith(prefix) and n != prefix + "SHA256SUMS"}
            if checked != expected_files:
                raise ValueError("Incomplete checksum coverage: " + prefix)
        if any("MIBHMI-" in n or n.endswith("osgi.jar") or n.endswith(".java") for n in files):
            raise ValueError("OEM inputs or source leaked into runtime package")
    return {"id": manifest["id"], "version": manifest["version"],
            "supported_system_versions": manifest["supported_system_versions"], "files": len(files),
            "sha256": hashlib.sha256(path.read_bytes()).hexdigest(), "result": "PASS"}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("package", type=Path)
    args = parser.parse_args()
    print(json.dumps(verify(args.package), ensure_ascii=False, indent=2))
