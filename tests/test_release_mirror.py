from contextlib import redirect_stderr
import hashlib
import http.client
import importlib.util
import io
import json
from pathlib import Path
import sys
import tempfile
import threading
import urllib.error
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

    def test_public_readback_recovers_from_error_page_short_body_and_interruption(self):
        class Interrupted(io.BytesIO):
            def read(self, n):
                if self.tell():
                    raise http.client.IncompleteRead(b"private")
                return super().read(3)
        url = mirror.attachment_url(mirror.MIRROR, self.target, self.good["name"])
        for bad, detail in ((io.BytesIO(b"<html>signed-secret</html>"), "HTML"),
                            (io.BytesIO(self.data[:3]), "read 3/8"),
                            (Interrupted(self.data), "interrupted (IncompleteRead)")):
            attempts = []
            bad.headers = {"Content-Length": "private-credential"}
            with self.subTest(detail=detail), tempfile.TemporaryDirectory() as tmp:
                target = Path(tmp) / self.good["name"]
                target.write_bytes(b"previous")
                def fetch(location, **kwargs):
                    attempts.append(location)
                    self.assertEqual(target.read_bytes(), b"previous")
                    return bad if len(attempts) == 1 else io.BytesIO(self.data)
                log = io.StringIO()
                with patch.object(mirror, "request", side_effect=fetch), patch.object(mirror.time, "sleep"), redirect_stderr(log):
                    mirror.public_bytes(url, self.good, target)
                self.assertEqual(attempts[0], url)
                self.assertTrue(attempts[1].startswith(url + "?envpilot_retry="))
                self.assertIn(detail, log.getvalue())
                self.assertNotIn("signed-secret", log.getvalue())
                self.assertIn("Content-Length=unknown", log.getvalue())
                self.assertNotIn("private-credential", log.getvalue())
                self.assertEqual(target.read_bytes(), self.data)
                self.assertEqual(list(Path(tmp).iterdir()), [target])

    def test_public_readback_persistent_corruption_preserves_destination(self):
        url = mirror.attachment_url(mirror.MIRROR, self.target, self.good["name"])
        corrupt = b"wrong!!!"
        def response(*args, **kwargs):
            stream = io.BytesIO(corrupt)
            stream.headers = {"Content-Type": "application/gzip; private-parameter", "Content-Length": "8"}
            stream.geturl = lambda: "https://cdn.example/private-path?sig=private-query"
            return stream
        with tempfile.TemporaryDirectory() as tmp:
            target = Path(tmp) / "existing"
            target.write_bytes(b"previous")
            with patch.object(mirror, "request", side_effect=response) as fetch, \
                    patch.object(mirror.time, "sleep"), redirect_stderr(io.StringIO()), self.assertRaises(ValueError) as err:
                mirror.public_bytes(url, self.good, target)
            self.assertEqual(fetch.call_count, 3)
            self.assertIn("attempt 3/3", str(err.exception))
            self.assertIn("HTTP 200 from cdn.example, application/gzip, Content-Length=8", str(err.exception))
            self.assertNotIn("private-", str(err.exception))
            self.assertIn("read 8/8", str(err.exception))
            self.assertIn(hashlib.sha256(corrupt).hexdigest(), str(err.exception))
            self.assertIn(self.good["digest"], str(err.exception))
            self.assertEqual(target.read_bytes(), b"previous")
            self.assertEqual(list(Path(tmp).iterdir()), [target])

    def test_signed_redirect_errors_never_disclose_urls_or_bodies(self):
        url = mirror.attachment_url(mirror.MIRROR, self.target, self.good["name"])
        expired = urllib.error.HTTPError("https://cdn.example/secret?sig=private-signature", 403,
                                         "private-reason", {}, io.BytesIO(b"private-error"))
        log = io.StringIO()
        with patch.object(mirror, "request", side_effect=[expired, io.BytesIO(self.data)]) as fetch, \
                patch.object(mirror.time, "sleep"), redirect_stderr(log):
            mirror.public_bytes(url, self.good)
        self.assertEqual(fetch.call_count, 2)
        self.assertIn("HTTP 403 from cdn.example", log.getvalue())
        self.assertNotIn("private-", log.getvalue())
        missing = urllib.error.HTTPError(url + "?token=private-key", 404, "private-reason", {}, io.BytesIO())
        with patch.object(mirror, "request", side_effect=missing) as fetch, self.assertRaises(RuntimeError) as err:
            mirror.public_bytes(url, self.good)
        self.assertEqual(fetch.call_count, 1)
        self.assertIn("404", str(err.exception))
        self.assertNotIn("private-", str(err.exception))

    def test_slow_upload_timeout_and_transport_diagnostics(self):
        self.assertGreaterEqual(mirror.upload_timeout(12 * mirror.MIB), 500)
        self.assertGreater(mirror.upload_timeout(50 * mirror.MIB), mirror.upload_timeout(12 * mirror.MIB))
        self.assertLessEqual(mirror.upload_timeout(10**12), 2400)
        self.assertEqual(str(mirror.UploadTransportError("sending upload", TimeoutError("secret value"))),
                         "sending upload: timeout")
        self.assertEqual(str(mirror.UploadTransportError("connecting", ConnectionRefusedError("secret value"))),
                         "connecting: ConnectionRefusedError")

    def test_lost_upload_response_recovers_and_never_reposts_a_listed_file(self):
        path = Path(self.good["name"])
        expected_url = mirror.attachment_url(mirror.MIRROR, self.target, path.name)
        for mismatch in ("none", "size", "digest"):
            remote = dict(self.good, size=self.good["size"] + int(mismatch == "size"))
            verify_error = ValueError("SHA-256 mismatch") if mismatch == "digest" else None
            with self.subTest(mismatch=mismatch), patch.object(mirror, "mutation", side_effect=mirror.UploadFailure("timeout")) as post, \
                 patch.object(mirror, "pages", return_value=[remote]) as inventory, patch.object(mirror.time, "sleep"), \
                 patch.object(mirror, "public_bytes", side_effect=verify_error) as check:
                if mismatch == "none":
                    mirror.upload_asset(self.target, 12, path, self.good)
                else:
                    with self.assertRaises(ValueError):
                        mirror.upload_asset(self.target, 12, path, self.good)
                post.assert_called_once_with("POST", "releases/12/attach_files", upload=path)
                inventory.assert_called_once_with("releases/12/attach_files")
                if mismatch != "size":
                    check.assert_called_once_with(expected_url, self.good)

    def test_mutation_is_retried_only_after_a_successful_absent_inventory(self):
        events = []
        def post(method, path, *, upload):
            events.append(method)
            if events.count("POST") == 1:
                raise mirror.UploadFailure("timeout")
        def listing(path):
            events.append("GET")
            return []
        with patch.object(mirror, "mutation", side_effect=post), patch.object(mirror, "pages", side_effect=listing), \
             patch.object(mirror.time, "sleep"):
            mirror.upload_asset(self.target, 12, Path(self.good["name"]), self.good)
            self.assertEqual(events, ["POST", "GET", "POST"])
        for fault, inventory, attempts, outcome in (
                (mirror.UploadFailure("repeated"), [], 3, mirror.UploadFailure),
                (mirror.UploadFailure("invalid scope", False), [], 1, mirror.UploadFailure),
                (mirror.QuotaFull("no space"), [], 1, mirror.QuotaFull),
                (mirror.UploadFailure("lost response"), OSError("listing unavailable"), 1, OSError)):
            with self.subTest(fault=fault, inventory=inventory), patch.object(mirror, "mutation", side_effect=fault) as post_call, \
                 patch.object(mirror, "pages", side_effect=inventory if isinstance(inventory, Exception) else None, return_value=[]), \
                 patch.object(mirror.time, "sleep"):
                with self.assertRaises(outcome):
                    mirror.upload_asset(self.target, 12, Path(self.good["name"]), self.good)
                self.assertEqual(post_call.call_count, attempts)

    def test_parallel_upload_limit_and_checksum_last(self):
        names = ["a", "b", "c", "d", "e", "SHA256SUMS"]
        started = []
        done = []
        active = 0
        peak = 0
        gate = threading.Barrier(3, timeout=5)
        lock = threading.Lock()
        def upload(tag, release, file, asset):
            nonlocal active, peak
            with lock:
                started.append(file.name)
                active += 1
                peak = max(active, peak)
                if file.name == "SHA256SUMS":
                    self.assertEqual(set(done), set(names[:-1]))
            if file.name in ("a", "b", "c"):
                gate.wait()
            with lock:
                active -= 1
                done.append(file.name)
        with patch.object(mirror, "upload_asset", side_effect=upload):
            mirror.upload_missing(self.target, 12, Path("."), dict.fromkeys(names), names, 3)
        self.assertEqual(peak, 3)
        self.assertCountEqual(started, names)
        self.assertEqual(done[-1], "SHA256SUMS")

    def test_quota_drains_peers_and_rechecks_before_resuming(self):
        names = ["a", "b", "c", "d", "SHA256SUMS"]
        assets = {n: dict(self.good, name=n) for n in names}
        peers_may_finish = threading.Event()
        completed = set()
        attempts = []
        checks = []
        cleaned = []
        lock = threading.Lock()
        real_wait = mirror.wait
        def wait_for_peers(pending, return_when):
            done, pending = real_wait(pending, return_when=return_when)
            if any(isinstance(f.exception(), mirror.QuotaFull) for f in done):
                peers_may_finish.set()
            return done, pending
        def upload(tag, release, file, asset):
            with lock:
                attempts.append(file.name)
            if not cleaned and file.name == "a":
                raise mirror.QuotaFull("quota")
            if not cleaned and file.name in ("b", "c"):
                self.assertTrue(peers_may_finish.wait(5))
            with lock:
                completed.add(file.name)
        def inventory():
            self.assertEqual(completed, {"b", "c"})
            return {self.target: (self.release, {n: assets[n] for n in completed})}
        def cleanup(*unused):
            self.assertCountEqual(checks, ["b", "c"])
            cleaned.append(True)
        with patch.object(mirror, "upload_asset", side_effect=upload), patch.object(mirror, "wait", side_effect=wait_for_peers), \
             patch.object(mirror, "mirror_inventory", side_effect=inventory), patch.object(mirror, "assert_latest"), \
             patch.object(mirror, "public_bytes", side_effect=lambda url, a: checks.append(a["name"])), \
             patch.object(mirror, "cleanup", side_effect=cleanup):
            self.assertTrue(mirror.publish_missing(self.target, self.release, Path("."), assets, names, 1000, False, "marker", 3))
        self.assertEqual(cleaned, [True])
        self.assertCountEqual(attempts, ["a", *names])
        self.assertEqual(attempts[-1], "SHA256SUMS")

    def test_size_or_digest_failure_stops_resume_without_cleanup_or_overwrite(self):
        assets = {"a": dict(self.good, name="a")}
        inventory = {self.target: (self.release, assets)}
        with patch.object(mirror, "upload_missing", side_effect=mirror.QuotaFull("quota")) as wave, \
             patch.object(mirror, "mirror_inventory", return_value=inventory), patch.object(mirror, "assert_latest"), \
             patch.object(mirror, "public_bytes", side_effect=ValueError("mismatch")), patch.object(mirror, "cleanup") as cleanup:
            with self.assertRaisesRegex(ValueError, "mismatch"):
                mirror.publish_missing(self.target, self.release, Path("."), assets, ["a"], 1000, False, "marker", 3)
            self.assertEqual(wave.call_count, 1)
            cleanup.assert_not_called()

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
