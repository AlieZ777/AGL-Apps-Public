"""Exercise immutable V2 catalog generation and source-free publication."""

import hashlib
import contextlib
import importlib.util
import io
import json
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile
import unittest
from unittest.mock import patch


SPEC = importlib.util.spec_from_file_location("catalog_release", Path(__file__).with_name("catalog-release.py"))
catalog = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(catalog)


class CatalogReleaseTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.row = ["demo", "示例", "系统工具", "1.0.0", "box", "测试摘要", "测试详情"]
        self.manifest = {
            "id": "demo", "version": "1.0.0", "supported_system_versions": ["2995"],
            "author": {"name": "作者"}, "min_bettermeb_version": "3.1.23",
            "update_activation": "hmi_restart", "update_restart_reason": "重启后生效",
            "sponsor": {"message": "自愿赞助"},
        }
        with io.BytesIO() as buffer:
            with tarfile.open(fileobj=buffer, mode="w:gz") as archive:
                raw = json.dumps(self.manifest).encode()
                member = tarfile.TarInfo("manifest.json")
                member.size = len(raw)
                archive.addfile(member, io.BytesIO(raw))
                nested = b'{"id":"internal-payload","version":"99.0.0"}'
                member = tarfile.TarInfo("payload/manifest.json")
                member.size = len(nested)
                archive.addfile(member, io.BytesIO(nested))
            self.data = buffer.getvalue()
        self.sha = catalog.digest(self.data)
        self.descriptor = {
            "manifestVersion": 2, "apiVersion": 2, "type": "bettermeb", "id": "demo", "version": "1.0.0",
            "supportedSystemVersions": ["2995"],
            "downloadUrl": "https://api.github.com/repos/example/apps/contents/packages/demo-1.0.0.tar.gz?ref=" + "a" * 40,
            "releaseAssetId": 51, "sha256": self.sha,
        }
        self.package = catalog.shared.Package(self.row, self.root / "plugin.json", self.descriptor, self.manifest)
        self.records = [(self.package, self.data, self.manifest)]
        self.release = {
            "tag_name": "demo-v1.0.0", "draft": False,
            "assets": [
                {"id": 51, "name": "demo-1.0.0.tar.gz", "state": "uploaded", "digest": "sha256:" + self.sha},
                {"id": 52, "name": "demo-1.0.0.tar.gz.sha256", "state": "uploaded",
                 "digest": "sha256:" + catalog.digest(catalog.shared.checksum(self.sha, "demo-1.0.0.tar.gz"))},
            ],
        }

    def contents(self):
        return catalog.snapshot_contents([self.row], self.records, "https://vw.nullying.com", "3.2.0", "example/apps", "https://assets.nullying.com")

    def test_complete_snapshot_preserves_runtime_metadata_and_only_release_downloads(self):
        files = catalog.build_snapshot(self.contents(), 1, "2026-12-04T00:00:00Z")
        index = json.loads(files["index.json"])
        self.assertEqual((index["schema_version"], index["catalog_version"], index["min_bettermeb_version"]), (2, 1, "3.2.0"))
        item = index["plugins"][0]
        self.assertEqual(item["download_url"], "https://vw.nullying.com/repos/example/apps/releases/assets/51")
        for field in ("author", "min_bettermeb_version", "update_activation", "update_restart_reason", "sponsor"):
            self.assertEqual(item[field], self.manifest[field])
        self.assertNotIn("installed", item)
        self.assertEqual(set(files), set(catalog.FILES))
        with tarfile.open(fileobj=io.BytesIO(files["catalog-snapshot.tar.gz"]), mode="r:gz") as archive:
            self.assertEqual(set(archive.getnames()), {"catalog.tsv", "index.json", "plugins/demo/plugin.json"})
            public = json.load(archive.extractfile("plugins/demo/plugin.json"))
        self.assertNotIn("releaseAssetId", public)
        self.assertNotIn("private-source", public["downloadUrl"])
        self.assertEqual(public["downloadUrl"], item["download_url"])
        for line in files["SHA256SUMS"].decode().splitlines():
            sha, name = line.split("  ")
            self.assertEqual(sha, hashlib.sha256(files[name]).hexdigest())

    def test_deterministic_archives_and_fingerprint_ignore_version_and_time(self):
        contents = self.contents()
        one = catalog.build_snapshot(contents, 1, "2026-12-04T00:00:00Z")
        self.assertEqual(one, catalog.build_snapshot(contents, 1, "2026-12-04T00:00:00Z"))
        two = catalog.build_snapshot(contents, 2, "2026-12-04T00:01:00Z")
        self.assertEqual(json.loads(one["catalog-release.json"])["content_sha256"], json.loads(two["catalog-release.json"])["content_sha256"])
        self.descriptor["author"] = {"name": "另一作者"}
        self.assertNotEqual(contents[3], self.contents()[3])

    def test_unpublished_asset_mismatch_and_wrong_archive_are_rejected(self):
        with self.assertRaisesRegex(ValueError, "missing or still a draft"):
            catalog.verified_package("example/apps", self.package, None)
        self.descriptor["releaseAssetId"] = 99
        with self.assertRaisesRegex(ValueError, "asset ID"):
            catalog.verified_package("example/apps", self.package, self.release)
        self.descriptor["releaseAssetId"] = 51
        with patch.object(catalog, "asset_bytes", return_value=b"not gzip"), self.assertRaises(tarfile.TarError):
            catalog.verified_package("example/apps", self.package, self.release)
        altered = bytearray(self.data)
        altered[4] ^= 1
        with patch.object(catalog, "asset_bytes", return_value=bytes(altered)), self.assertRaisesRegex(ValueError, "SHA-256"):
            catalog.verified_package("example/apps", self.package, self.release)
        self.manifest = dict(self.manifest, version="1.0.1")
        pending = catalog.shared.Package(self.row, self.root / "plugin.json", self.descriptor, self.manifest)
        with patch.object(catalog, "asset_bytes", return_value=self.data):
            _, data, manifest = catalog.verified_package("example/apps", pending, self.release)
        self.assertEqual(data, self.data)
        self.assertEqual(manifest["version"], "1.0.0")

    def test_repeated_publication_verifies_existing_assets_without_creating_another_release(self):
        files = catalog.build_snapshot(self.contents(), 1, "2026-12-04T00:00:00Z")
        assets = [{"id": i, "name": name, "state": "uploaded", "digest": "sha256:" + catalog.digest(raw)}
                  for i, (name, raw) in enumerate(files.items(), 100)]
        saved = {"id": 1, "tag_name": "catalog-v1", "draft": False, "html_url": "https://github.com/example/apps/releases/tag/catalog-v1", "assets": assets}
        data = {a["id"]: files[a["name"]] for a in assets}
        with patch.object(catalog.shared, "catalog", return_value=([self.row], [self.package])), \
                patch.object(catalog.shared, "releases", return_value={self.package.tag: self.release, "catalog-v1": saved}), \
                patch.object(catalog, "verified_package", return_value=self.records[0]), \
                patch.object(catalog, "asset_bytes", side_effect=lambda repo, asset: data[asset]), \
                patch.object(catalog, "store_snapshot") as store, \
                patch.object(catalog.shared, "run") as run, contextlib.redirect_stdout(io.StringIO()):
            catalog.publish("example/apps", self.root / "output", "https://vw.nullying.com", "3.2.0", "https://assets.nullying.com")
        store.assert_not_called()
        run.assert_not_called()
        self.assertEqual((self.root / "output/index.json").read_bytes(), files["index.json"])

    def test_initial_catalog_version_can_continue_existing_client_numbering(self):
        with patch.object(catalog.shared, "catalog", return_value=([self.row], [self.package])), \
                patch.object(catalog.shared, "releases", return_value={self.package.tag: self.release}), \
                patch.object(catalog, "verified_package", return_value=self.records[0]), \
                contextlib.redirect_stdout(io.StringIO()):
            catalog.publish("example/apps", self.root / "output", "https://api.github.com", "3.2.0",
                            "https://release-assets.githubusercontent.com", prepare_only=True, initial_version=3)
        self.assertEqual(json.loads((self.root / "output/index.json").read_text())["catalog_version"], 3)
        for invalid in (0, -1, True, "3"):
            with self.subTest(initial_version=invalid), self.assertRaisesRegex(ValueError, "positive integer"):
                catalog.publish("example/apps", self.root / "invalid", "https://api.github.com", "3.2.0",
                                "https://release-assets.githubusercontent.com", prepare_only=True, initial_version=invalid)

    def test_missing_draft_metadata_resumes_from_immutable_snapshot_commit(self):
        draft = {"tag_name": "catalog-v1", "draft": True, "target_commitish": "a" * 40, "assets": []}
        raw = catalog.build_snapshot(self.contents(), 1, "2026-12-04T00:00:00Z")["catalog-release.json"]
        with patch.object(catalog.shared, "run"), patch.object(catalog.shared, "git", return_value=raw):
            metadata = catalog.release_metadata("example/apps", draft)
        self.assertEqual(metadata["catalog_version"], 1)
        draft["draft"] = False
        with self.assertRaisesRegex(ValueError, "metadata is missing"):
            catalog.release_metadata("example/apps", draft)

    def test_snapshot_branch_has_no_source_ancestors(self):
        source, remote = self.root / "source", self.root / "remote.git"
        subprocess.run(["git", "init", "--bare", "--quiet", str(remote)], check=True)
        subprocess.run(["git", "init", "--quiet", str(source)], check=True)
        def git(*args):
            return subprocess.check_output(["git", "-C", str(source), *args], stderr=subprocess.DEVNULL).decode().strip()
        git("config", "user.name", "Catalog test")
        git("config", "user.email", "catalog@example.test")
        git("remote", "add", "origin", str(remote))
        (source / "private-source.py").write_text("private implementation")
        git("add", ".")
        git("commit", "-qm", "Private source")
        private = git("rev-parse", "HEAD")
        files = catalog.build_snapshot(self.contents(), 1, "2026-12-04T00:00:00Z")
        previous = os.getcwd()
        try:
            os.chdir(source)
            revision = catalog.store_snapshot(files, None)
        finally:
            os.chdir(previous)
        self.assertEqual(set(git("ls-tree", "--name-only", revision).splitlines()), set(catalog.FILES))
        self.assertEqual(git("rev-list", "--count", revision), "1")
        ancestor = subprocess.run(["git", "-C", str(source), "merge-base", "--is-ancestor", private, revision])
        self.assertEqual(ancestor.returncode, 1)

    def test_rejects_unsafe_download_origins_or_missing_minimum_version(self):
        for address in ("http://host.test", "https://user:password@host.test", "https://host.test/path?token=value", "https://host.test/../private"):
            with self.subTest(address=address), self.assertRaises(ValueError):
                catalog.validate_settings(address, "3.2.0")
        for version in ("", "3.2", "3.2.0-dev", "03.2.0"):
            with self.subTest(version=version), self.assertRaises(ValueError):
                catalog.validate_settings("https://vw.nullying.com", version)

    def test_external_catalog_entry_is_included_without_importing_its_source(self):
        directory = self.root / "plugins/demo"
        directory.mkdir(parents=True)
        (directory / "plugin.json").write_text(json.dumps(self.descriptor))
        (directory / "catalog-entry.json").write_text('{"external":true}')
        with patch.object(catalog, "ROOT", self.root), patch.object(catalog.shared, "catalog", return_value=([self.row], [])):
            rows, packages = catalog.catalog_packages()
        self.assertEqual(rows, [self.row])
        self.assertEqual([(p.id, p.version) for p in packages], [("demo", "1.0.0")])
        self.assertFalse((directory / "manifest.json").exists())

    def test_external_package_uses_the_real_repository_and_requires_no_cross_repository_token(self):
        self.descriptor["downloadUrl"] = self.descriptor["downloadUrl"].replace("example/apps", "example/upstream")
        def mirror(base, path, accept="application/octet-stream"):
            if path == "/repos/example/upstream/releases/assets/51":
                return self.data
            self.fail("Unexpected mirror path: " + path)
        with patch.object(catalog, "catalog_packages", return_value=([self.row], [self.package])), \
                patch.object(catalog.shared, "releases", return_value={}) as releases, \
                patch.object(catalog, "mirror_bytes", side_effect=mirror), \
                patch.object(catalog, "asset_bytes") as direct, \
                patch.object(catalog, "store_snapshot") as store, contextlib.redirect_stdout(io.StringIO()):
            catalog.publish("example/apps", self.root / "external", "https://vw.nullying.com", "3.2.0", "https://assets.nullying.com", prepare_only=True)
        releases.assert_called_once_with("example/apps")
        direct.assert_not_called()
        store.assert_not_called()
        index = json.loads((self.root / "external/index.json").read_bytes())
        self.assertEqual(index["repository"], "AGL Apps Public")
        self.assertEqual(index["plugins"][0]["download_url"], "https://vw.nullying.com/repos/example/upstream/releases/assets/51")


if __name__ == "__main__":
    unittest.main()
