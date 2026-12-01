import hashlib
import importlib.util
import io
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

SCRIPTS = Path(__file__).resolve().parents[1] / "scripts"
sys.path.insert(0, str(SCRIPTS))


def module(name, file):
    spec = importlib.util.spec_from_file_location(name, SCRIPTS / file)
    loaded = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(loaded)
    return loaded


mirror = module("release_mirror", "mirror-release.py")
cache = module("mihomo_cache", "update-mihomo-cache.py")
metadata = module("release_metadata", "release-metadata.py")


class ReleaseNotesTests(unittest.TestCase):
    def test_exact_bilingual_section_and_missing_version_fallback(self):
        log = ("## 0.6.1 - 2026-12-02\nfuture\n## 0.6.0 - 2026-12-01\n\n"
               "### 中文\n- 更新\n\n### English\n- Update\n\n## 0.5.1 - 2026-11-19\nolder\n")
        self.assertEqual(metadata.changelog_section(log, "0.6.0"), "### 中文\n- 更新\n\n### English\n- Update")
        self.assertEqual(metadata.changelog_section(log, "0.4.9"), "")


class MirrorTests(unittest.TestCase):
    def setUp(self):
        self.target = "v0.6.0"
        self.tag = "v0.5.1"
        self.release = {"id": 12, "tag_name": self.target, "body": "notes", "name": "title"}
        self.data = b"archived"
        self.good = {"name": "old.zip", "size": len(self.data),
                     "digest": "sha256:" + hashlib.sha256(self.data).hexdigest()}
        self.old = {self.tag: ({"id": 7}, {"old.zip": dict(self.good, id=23)})}

    def test_quota_counts_only_missing_assets_on_resume(self):
        current = {"name": "current.zip", "size": 10}
        inventory = dict(self.old)
        inventory[self.target] = (self.release, {"current.zip": dict(current, id=24)})
        self.assertEqual(mirror.storage_plan(inventory, self.target,
                         {"current.zip": current, "SHA256SUMS": {"size": 2}}, 32),
                         (len(self.data) + 10, 2, ["SHA256SUMS"]))
        with self.assertRaisesRegex(ValueError, "new version alone"):
            mirror.storage_plan(inventory, self.target, {"current.zip": current}, 1)
        with self.assertRaisesRegex(ValueError, "Unexpected existing"):
            mirror.storage_plan(inventory, self.target, {}, 32)

    def test_cleanup_confirms_both_copies_before_recording_policy_then_deletes_only_upload(self):
        observations = []
        def read(url, expected):
            observations.append(url)
        def mutate(method, path, fields=None):
            observations.append((method, path))
            if fields:
                self.assertEqual(fields["body"], "notes\n\nmarker")
                self.assertEqual(fields["tag_name"], self.target)
        with patch.object(mirror, "gh_release", return_value={"assets": [self.good]}), patch.object(mirror, "assert_latest"), \
             patch.object(mirror, "public_bytes", side_effect=read), patch.object(mirror, "mutation", side_effect=mutate):
            mirror.cleanup(self.old, self.target, self.release, "marker")
        self.assertEqual(observations, [
            f"{mirror.ORIGIN}/releases/download/{self.tag}/old.zip",
            f"{mirror.MIRROR}/releases/download/{self.tag}/old.zip",
            ("PATCH", "releases/12"), ("DELETE", "releases/7/attach_files/23")])

    def test_cleanup_refuses_without_equivalent_recovery_and_preserves_all_files(self):
        for scenario in ("missing", "corrupt"):
            assets = [] if scenario == "missing" else [self.good]
            with self.subTest(scenario=scenario), patch.object(mirror, "gh_release", return_value={"assets": assets}), \
                 patch.object(mirror, "public_bytes", side_effect=ValueError("different bytes")), \
                 patch.object(mirror, "mutation") as mutate:
                with self.assertRaises(ValueError):
                    mirror.cleanup(self.old, self.target, self.release, "marker")
                mutate.assert_not_called()

    def test_public_readback_requires_hash_and_size(self):
        with patch.object(mirror, "request", side_effect=lambda *a, **k: io.BytesIO(self.data)):
            mirror.public_bytes("https://example.invalid", self.good)
            with self.assertRaisesRegex(ValueError, "mismatch"):
                mirror.public_bytes("https://example.invalid", dict(self.good, digest="sha256:" + "a" * 64))

    def test_cleanup_never_removes_target_or_newer_stable_release(self):
        target = {self.target: (self.release, {"old.zip": self.good})}
        self.assertEqual(mirror.prepare_cleanup(target, self.target), [])
        with self.assertRaisesRegex(ValueError, "newer"):
            mirror.prepare_cleanup({"v9.0.0": target[self.target]}, self.target)


class OfflineCacheTests(unittest.TestCase):
    def test_published_tree_and_failures(self):
        idx = json.loads(cache.CACHE_INDEX.read_text("utf-8"))
        cache.verify_cache(cache.DOWNLOADS, idx)
        with tempfile.TemporaryDirectory() as d:
            root = Path(d)
            with self.assertRaisesRegex(RuntimeError, "missing"):
                cache.verify_cache(root, idx)
            payload = root / "country.mmdb"
            payload.write_bytes(b"error page")
            expected = {"size": 10, "sha256": hashlib.sha256(payload.read_bytes()).hexdigest()}
            with self.assertRaisesRegex(RuntimeError, "metadata"):
                cache.verify_payload(payload, expected)
            expected["size"] += 1
            with self.assertRaisesRegex(RuntimeError, "size or SHA"):
                cache.verify_payload(payload, expected)


if __name__ == "__main__":
    unittest.main()
