#!/usr/bin/env python3
"""Publish a source-free, immutable BetterMEB V2 catalog release."""

import argparse
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
import gzip
import hashlib
import importlib.util
import io
import json
import os
from pathlib import Path, PurePosixPath
import re
import subprocess
import sys
import tarfile
import tempfile
from urllib.parse import urlsplit


SPEC = importlib.util.spec_from_file_location("plugin_release", Path(__file__).with_name("plugin-release.py"))
shared = importlib.util.module_from_spec(SPEC)
sys.modules[SPEC.name] = shared
SPEC.loader.exec_module(shared)
ROOT = Path(__file__).resolve().parents[1]
ASSETS_BRANCH = "catalog-assets"
REPOSITORY_NAME = "AGL Apps Public"
FILES = ("catalog.tsv", "index.json", "catalog-release.json", "catalog-snapshot.tar.gz", "SHA256SUMS")
METADATA = ("author", "sponsor", "commerce", "min_bettermeb_version", "update_activation", "update_restart_reason")


def encode(value):
    return (json.dumps(value, ensure_ascii=False, indent=2) + "\n").encode("utf-8")


def digest(data):
    return hashlib.sha256(data).hexdigest()


def validate_settings(base_url, minimum):
    u = urlsplit(base_url)
    if (u.scheme != "https" or not u.hostname or u.username is not None or u.password is not None
            or u.query or u.fragment or any(part in (".", "..") for part in u.path.split("/"))):
        raise ValueError("download base URL must be an HTTPS origin/path without credentials, query or fragment")
    if not re.fullmatch(r"(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)", minimum):
        raise ValueError("minimum BetterMEB version must be a stable major.minor.patch version")


def asset_bytes(repo, asset_id):
    return subprocess.check_output([
        "gh", "api", f"repos/{repo}/releases/assets/{asset_id}",
        "--header", "Accept: application/octet-stream",
    ])


def mirror_bytes(base_url, path, accept="application/octet-stream"):
    return subprocess.check_output([
        "curl", "--fail", "--silent", "--show-error", "--location", "--max-time", "120",
        "--header", f"Accept: {accept}", base_url.rstrip("/") + path,
    ])


def catalog_packages():
    rows, packages = shared.catalog()
    known = {package.id for package in packages}
    for row in rows:
        if row[0] in known:
            continue
        directory = ROOT / "plugins" / row[0]
        descriptor = shared.read_json(directory / "plugin.json")
        metadata = directory / "catalog-entry.json"
        if descriptor.get("type") != "bettermeb" or not metadata.exists() or shared.read_json(metadata).get("external") is not True:
            raise ValueError(f"{row[0]}: V2 catalog requires a local or explicitly external process package")
        packages.append(shared.Package(row, directory / "plugin.json", descriptor, {
            "id": descriptor["id"], "version": descriptor["version"],
            "supported_system_versions": descriptor["supportedSystemVersions"],
        }))
    return rows, packages


def published_package(package):
    descriptor = package.descriptor
    return shared.Package(package.row, package.path, descriptor, {
        "id": descriptor["id"], "version": descriptor["version"],
        "supported_system_versions": descriptor["supportedSystemVersions"],
    })


def verified_package(repo, package, release):
    package = published_package(package)
    if release is None or release["draft"]:
        raise ValueError(f"{package.tag}: package release is missing or still a draft")
    expected = package.descriptor["sha256"]
    asset_id = shared.verify_release_assets(release, package.filename, expected)
    if package.descriptor.get("releaseAssetId") != asset_id:
        raise ValueError(f"{package.id}: descriptor does not match the published release asset ID")
    return archive_record(package, asset_bytes(repo, asset_id))


def archive_record(package, data):
    package = published_package(package)
    package.validate_archive(data)
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as archive:
        members = {PurePosixPath(m.name): m for m in archive if m.isfile()}
        name = PurePosixPath("manifest.json")
        if name not in members:
            root = next(iter({name.parts[0] for name in members}))
            name = PurePosixPath(root, "manifest.json")
        manifest = json.load(archive.extractfile(members[name]))
    return package, data, manifest


def snapshot_contents(rows, records, base_url, minimum, repo, assets_base_url):
    validate_settings(base_url, minimum)
    validate_settings(assets_base_url, minimum)
    catalog = ("hmi-plugin-catalog-v1\n" + "".join("\t".join(row) + "\n" for row in rows)).encode("utf-8")
    descriptions, plugins = {}, []
    by_id = {p.id: (p, data, manifest) for p, data, manifest in records}
    for row in rows:
        package, data, manifest = by_id[row[0]]
        descriptor = package.descriptor
        if descriptor.get("type") != "bettermeb" or descriptor.get("manifestVersion") != 2 or descriptor.get("apiVersion") != 2:
            raise ValueError(f"{package.id}: V2 catalog only supports BetterMEB process descriptors")
        origin = shared.origin_repo(descriptor)
        url = f"{base_url.rstrip('/')}/repos/{origin}/releases/assets/{descriptor['releaseAssetId']}"
        public = {key: value for key, value in descriptor.items() if key not in ("downloadUrl", "releaseAssetId")}
        public["downloadUrl"] = url
        item = {
            "id": package.id, "name": row[1], "category": row[2], "version": descriptor["version"],
            "icon": row[4], "description": row[5], "details": row[6],
            "supported_system_versions": descriptor["supportedSystemVersions"],
            "download_url": url, "sha256": descriptor["sha256"], "size_bytes": len(data),
        }
        for key in METADATA:
            value = descriptor.get(key, manifest.get(key))
            if value is not None:
                item[key] = value
                public[key] = value
        plugins.append(item)
        descriptions[f"plugins/{package.id}/plugin.json"] = encode(public)
    content = {
        "schema_version": 2, "repository": REPOSITORY_NAME, "min_bettermeb_version": minimum,
        "release_asset_mirror": assets_base_url.rstrip('/'),
        "plugins": plugins,
    }
    fingerprint = digest(encode({"index": content, "catalog": catalog.decode("utf-8"),
                                "descriptors": {name: raw.decode("utf-8") for name, raw in descriptions.items()}}))
    return catalog, content, descriptions, fingerprint


def build_snapshot(contents, version, published_at):
    catalog, content, descriptions, fingerprint = contents
    if type(version) is not int or version < 1:
        raise ValueError("catalog version must be a positive integer")
    index = encode(dict(content, catalog_version=version, updated_at=published_at))
    files = {"catalog.tsv": catalog, "index.json": index}
    with io.BytesIO() as buffer:
        with gzip.GzipFile(fileobj=buffer, mode="wb", mtime=0, filename="") as compressed:
            with tarfile.open(fileobj=compressed, mode="w", format=tarfile.USTAR_FORMAT) as archive:
                for name, raw in sorted(dict(files, **descriptions).items()):
                    info = tarfile.TarInfo(name)
                    info.size, info.mode = len(raw), 0o644
                    archive.addfile(info, io.BytesIO(raw))
        files["catalog-snapshot.tar.gz"] = buffer.getvalue()
    files["catalog-release.json"] = encode({
        "schema_version": 2, "catalog_version": version,
        "min_bettermeb_version": content["min_bettermeb_version"],
        "published_at": published_at, "plugin_count": len(content["plugins"]),
        "content_sha256": fingerprint,
        "files": {name: {"sha256": digest(raw), "size_bytes": len(raw)} for name, raw in files.items()},
    })
    files["SHA256SUMS"] = "".join(f"{digest(raw)}  {name}\n" for name, raw in sorted(files.items())).encode("ascii")
    return files


def release_metadata(repo, release):
    assets = {a["name"]: a for a in release["assets"] if a["state"] == "uploaded"}
    asset = assets.get("catalog-release.json")
    if asset is None and not release["draft"]:
        raise ValueError(f"{release['tag_name']}: catalog metadata is missing")
    if asset is None:
        revision = release["target_commitish"]
        if not shared.COMMIT.fullmatch(revision):
            raise ValueError("catalog draft must target an immutable snapshot commit")
        shared.run("git", "fetch", "origin", ASSETS_BRANCH)
        raw = shared.git("show", f"{revision}:catalog-release.json")
    else:
        raw = asset_bytes(repo, asset["id"])
        if asset.get("digest") != "sha256:" + digest(raw):
            raise ValueError(f"{release['tag_name']}: catalog metadata digest mismatch")
    metadata = json.loads(raw)
    if metadata.get("schema_version") != 2 or release["tag_name"] != f"catalog-v{metadata.get('catalog_version')}":
        raise ValueError(f"{release['tag_name']}: invalid catalog release metadata")
    return metadata


def store_snapshot(files, parent):
    with tempfile.TemporaryDirectory() as directory:
        env = dict(os.environ, GIT_INDEX_FILE=str(Path(directory) / "index"))
        shared.git("read-tree", "--empty", env=env)
        for name, raw in files.items():
            oid = shared.git_text("hash-object", "-w", "--stdin", input=raw)
            shared.git("update-index", "--add", "--cacheinfo", f"100644,{oid},{name}", env=env)
        tree = shared.git_text("write-tree", env=env)
    parents = ["-p", parent] if parent else []
    revision = shared.git_text("commit-tree", tree, *parents, "-m", "Publish BetterMEB V2 catalog snapshot")
    shared.run("git", "push", "origin", f"{revision}:refs/heads/{ASSETS_BRANCH}")
    return revision


def verify_snapshot_assets(repo, release, files):
    assets = {a["name"]: a for a in release["assets"] if a["state"] == "uploaded"}
    if set(assets) != set(FILES):
        raise ValueError(f"{release['tag_name']}: unexpected or missing snapshot assets")
    for name, raw in files.items():
        asset = assets[name]
        if asset.get("digest") != "sha256:" + digest(raw) or asset_bytes(repo, asset["id"]) != raw:
            raise ValueError(f"{release['tag_name']}: snapshot asset verification failed: {name}")


def publish(repo, output, base_url, minimum, assets_base_url, prepare_only=False, *, initial_version=1):
    if type(initial_version) is not int or initial_version < 1:
        raise ValueError("initial catalog version must be a positive integer")
    shared.ROOT = ROOT
    rows, packages = catalog_packages()
    # Snapshot published descriptors, even when source manifests already contain a pending version.
    published = [shared.Package(p.row, p.path, p.descriptor, {
        "id": p.id, "version": p.descriptor["version"],
        "supported_system_versions": p.descriptor["supportedSystemVersions"],
    }) for p in packages]
    existing = shared.releases(repo)
    def verify(package):
        origin = shared.origin_repo(package.descriptor)
        if origin.lower() != repo.lower():
            # External descriptors already pin a real release asset and SHA-256.
            # Verify the actual bytes without giving this CI access to upstream source.
            asset = package.descriptor["releaseAssetId"]
            return archive_record(package, mirror_bytes(base_url, f"/repos/{origin}/releases/assets/{asset}"))
        return verified_package(repo, package, existing.get(package.tag))

    with ThreadPoolExecutor(max_workers=4) as pool:
        records = list(pool.map(verify, published))
    contents = snapshot_contents(rows, records, base_url, minimum, repo, assets_base_url)
    candidates = sorted((int(match.group(1)), item) for tag, item in existing.items()
                        if (match := re.fullmatch(r"catalog-v([1-9][0-9]*)", tag)))
    version, selected, metadata = initial_version, None, None
    if candidates:
        number, latest = candidates[-1]
        metadata = release_metadata(repo, latest)
        if metadata["content_sha256"] == contents[3]:
            version, selected = number, latest
        elif latest["draft"]:
            raise ValueError("unfinished catalog draft has different contents; resume that publication first")
        else:
            version, metadata = number + 1, None
    timestamp = metadata["published_at"] if metadata else datetime.now(timezone.utc).isoformat(timespec="seconds").replace("+00:00", "Z")
    files = build_snapshot(contents, version, timestamp)
    output.mkdir(parents=True, exist_ok=True)
    for name, raw in files.items():
        (output / name).write_bytes(raw)
    if prepare_only:
        print(f"Prepared catalog-v{version}: {len(records)} verified packages in {output}")
        return
    if selected and not selected["draft"]:
        verify_snapshot_assets(repo, selected, files)
        print(f"Catalog unchanged: {selected['html_url']}")
        return
    if selected is None:
        parent = shared.git_text("ls-remote", "origin", f"refs/heads/{ASSETS_BRANCH}").split()
        if parent:
            shared.run("git", "fetch", "origin", ASSETS_BRANCH)
        revision = store_snapshot(files, parent[0] if parent else None)
        tag = f"catalog-v{version}"
        selected = shared.github_json(
            "--method", "POST", f"repos/{repo}/releases", "-f", f"tag_name={tag}",
            "-f", f"target_commitish={revision}", "-f", f"name={REPOSITORY_NAME} catalog v{version}",
            "-F", "draft=true", "-F", "prerelease=false", "-f", "make_latest=false",
            "-f", f"body=BetterMEB V2 catalog snapshot. Requires BetterMEB {minimum} or later with catalog protocol 2.\n\nIncludes {len(records)} published Linux ARM64 plugins. Source code is not included in these catalog assets.\n\nRelease API mirror: {base_url}\nRelease asset mirror: {assets_base_url}\n\nThis release publishes the catalog contract; BetterMEB V2 support and Nginx access rules are deployed separately. Verify SHA256SUMS before use.",
        )
    assets = {a["name"]: a for a in selected["assets"]}
    for name, raw in files.items():
        if name in assets:
            if assets[name].get("digest") != "sha256:" + digest(raw):
                raise ValueError(f"draft asset differs: {name}")
            continue
        asset = shared.github_json(
            "--method", "POST", f"https://uploads.github.com/repos/{repo}/releases/{selected['id']}/assets?name={name}",
            "--header", "Content-Type: application/octet-stream", "--input", str(output / name),
        )
        selected["assets"].append(asset)
    verify_snapshot_assets(repo, selected, files)
    shared.run("gh", "api", "--method", "PATCH", f"repos/{repo}/releases/{selected['id']}",
               "-F", "draft=false", "-f", "make_latest=true", "--silent")
    print(f"Published https://github.com/{repo}/releases/tag/catalog-v{version}")


def main():
    config = json.loads((ROOT / "catalog-publish.json").read_text(encoding="utf-8"))
    if config.get("schema_version") != 2:
        raise ValueError("catalog publication requires schema_version 2")
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo", default=os.getenv("GITHUB_REPOSITORY", "vw-id-headunit-lab/AGL-Apps-Public"))
    parser.add_argument("--base-url", default=os.getenv("AGL_CATALOG_BASE_URL", config["api_base_url"]))
    parser.add_argument("--assets-base-url", default=os.getenv("AGL_CATALOG_ASSETS_BASE_URL", config["assets_base_url"]))
    parser.add_argument("--min-bettermeb-version", default=os.getenv("AGL_CATALOG_MIN_BETTERMEB_VERSION", config["min_bettermeb_version"]))
    parser.add_argument("--output", type=Path, default=ROOT / "build/catalog-release")
    parser.add_argument("--prepare-only", action="store_true", help="download/verify packages and generate assets without remote writes")
    parser.add_argument("--initial-version", type=int, default=config.get("initial_catalog_version", 1))
    args = parser.parse_args()
    os.chdir(ROOT)
    try:
        validate_settings(args.base_url, args.min_bettermeb_version)
        publish(args.repo, args.output, args.base_url, args.min_bettermeb_version, args.assets_base_url, args.prepare_only,
                initial_version=args.initial_version)
    except (ValueError, KeyError, OSError, subprocess.CalledProcessError, tarfile.TarError) as error:
        parser.exit(1, f"Catalog release failed: {error}\n")


if __name__ == "__main__":
    main()
