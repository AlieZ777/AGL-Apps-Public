"""Check rate-limit fallback and checksum enforcement for pinned build tools."""

import hashlib
import importlib.util
import io
from pathlib import Path
import unittest
from unittest.mock import patch
from urllib.error import HTTPError, URLError

SPEC = importlib.util.spec_from_file_location("setup_protection", Path(__file__).with_name("setup-protection.py"))
setup = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(setup)


class DownloadTest(unittest.TestCase):
    def setUp(self):
        self.data = b"verified build-only tool"
        self.item = {"filename": "tool.jar", "url": "https://repo.maven.apache.org/maven2/test/tool.jar",
                     "sha256": hashlib.sha256(self.data).hexdigest()}

    def test_rate_limited_central_uses_mirror_without_changing_the_checksum(self):
        error = HTTPError(self.item["url"], 429, "Too Many Requests", {}, None)
        with patch.object(setup.urllib.request, "urlopen", side_effect=[error, io.BytesIO(self.data)]) as request:
            self.assertEqual(setup.download(self.item), self.data)
        self.assertEqual(request.call_args_list[1].args[0].full_url,
                         "https://maven-central.storage-download.googleapis.com/maven2/test/tool.jar")

    def test_mirror_bytes_must_match_the_original_lock(self):
        with patch.object(setup.urllib.request, "urlopen", return_value=io.BytesIO(b"corrupt")), \
                self.assertRaisesRegex(RuntimeError, "checksum mismatch"):
            setup.download(self.item)

    def test_retries_are_bounded_and_fail_closed(self):
        with patch.object(setup.urllib.request, "urlopen", side_effect=URLError("offline")) as request, \
                patch.object(setup.time, "sleep") as sleep, \
                self.assertRaisesRegex(RuntimeError, "Cannot download"):
            setup.download(self.item)
        self.assertEqual(request.call_count, 6)
        self.assertEqual([call.args[0] for call in sleep.call_args_list], [1, 2])


if __name__ == "__main__":
    unittest.main()
