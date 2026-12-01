#!/usr/bin/env python3
"""Plan, resume and verify the Gitee mirror of the latest stable GitHub release."""
from __future__ import annotations

import argparse
from collections import deque
from concurrent.futures import FIRST_COMPLETED, ThreadPoolExecutor, wait
from contextlib import nullcontext
import hashlib
import http.client
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid

from http_utils import fetch_json, request
from release_layout import asset_names

GITHUB = "https://api.github.com/repos/zhangyehao/envpilot"
GITEE = "https://gitee.com/api/v5/repos/zhangyehao0422/envpilot"
MIRROR = "https://gitee.com/zhangyehao0422/envpilot"
ORIGIN = "https://github.com/zhangyehao/envpilot"
ROOT = Path(__file__).resolve().parents[1]
STABLE = re.compile(r"^v(\d+)\.(\d+)\.(\d+)$")
NAME = re.compile(r"^[a-zA-Z0-9][a-zA-Z0-9_+.\-]*$")
DIGEST = re.compile(r"^sha256:[a-f0-9]{64}$")
MIB = 1024 ** 2


def version(tag):
    match = STABLE.fullmatch(tag)
    if not match:
        raise ValueError(f"Invalid stable tag {tag!r}")
    return tuple(map(int, match.groups()))


def gh_release(tag):
    release = fetch_json(f"{GITHUB}/releases/tags/{urllib.parse.quote(tag, safe='')}")
    if release["tag_name"] != tag or release["draft"]:
        raise ValueError("GitHub release is not published at the requested tag")
    return release


def by_name(assets):
    result = {}
    for asset in assets:
        name = asset["name"]
        if not NAME.fullmatch(name) or name in result or asset["size"] <= 0:
            raise ValueError(f"Invalid or duplicate release attachment: {name!r}")
        result[name] = asset
    return result


class ReadbackFailure(ValueError):
    """A publicly served body or signed redirect can be retried from the origin."""


def read_public_attempt(url, expected, output):
    try:
        response = request(url, timeout=100)
    except urllib.error.HTTPError as exc:
        # Storage can reject an expired signed redirect. Always resolve a fresh
        # redirect from the release URL, never retry or print the signed URL.
        host = urllib.parse.urlsplit(exc.geturl()).hostname
        exc.close()
        message = f"HTTP {exc.code} from {host}"
        if exc.code in (400, 401, 403, 410) and host != urllib.parse.urlsplit(url).hostname:
            raise ReadbackFailure(message) from None
        raise RuntimeError(f"{expected['name']}: {message}") from None
    except (OSError, http.client.HTTPException) as exc:
        raise RuntimeError(f"{expected['name']}: request to {urllib.parse.urlsplit(url).hostname} failed ({type(exc).__name__})") from None

    digest = hashlib.sha256()
    size = 0
    reason = ""
    with response:
        headers = getattr(response, "headers", {})
        media = headers.get("Content-Type", "").split(";")[0].strip().lower()
        # Filter response metadata: a signed redirect URL and arbitrary header
        # parameters can contain credentials. Record only the serving host, a
        # bounded decimal length and recognized public media types.
        host = urllib.parse.urlsplit(response.geturl() if hasattr(response, "geturl") else url).hostname
        length = headers.get("Content-Length", "").strip()
        if not re.fullmatch(r"[0-9]{1,20}", length):
            length = "unknown"
        recognized = ("application/octet-stream", "application/gzip", "application/x-gzip",
                      "application/x-tar", "application/zip", "application/x-zip-compressed",
                      "text/plain", "text/html", "application/xhtml+xml", "application/xml",
                      "text/xml", "application/json")
        kind = media if media in recognized else "unspecified"
        status = getattr(response, "status", None) or 200
        while size <= expected["size"]:
            try:
                chunk = response.read(min(MIB, expected["size"] - size + 1))
            except (OSError, http.client.HTTPException) as exc:
                reason = f"interrupted ({type(exc).__name__})"
                break
            if not chunk:
                break
            if size == 0 and chunk[:128].lstrip().lower().startswith((b"<!doctype html", b"<html")):
                kind = "HTML"
            size += len(chunk)
            digest.update(chunk)
            if output is not None:
                output.write(chunk)
    actual = "sha256:" + digest.hexdigest()
    if reason or size != expected["size"] or actual != expected["digest"]:
        raise ReadbackFailure(
            f"{reason or 'size or SHA-256 mismatch'}; HTTP {status} from {host}, "
            f"{kind}, Content-Length={length}; "
            f"read {size}/{expected['size']} bytes, received {actual}, expected {expected['digest']}")


def public_bytes(url, expected, destination=None):
    if not DIGEST.fullmatch(expected.get("digest") or ""):
        raise ValueError(f"No published SHA-256 for {expected['name']}")
    source = urllib.parse.urlsplit(url)
    label = f"{source.hostname}/{expected['name']}"
    # Keep incomplete attempts private. An existing destination is replaced
    # only after both size and hash match, on the same filesystem.
    staging = tempfile.TemporaryDirectory(dir=destination.parent) if destination is not None else nullcontext()
    with staging as directory:
        candidate = Path(directory) / "download" if directory is not None else None
        attempt_url = url
        for attempt in range(1, 4):
            try:
                with candidate.open("wb") if candidate is not None else nullcontext() as output:
                    read_public_attempt(attempt_url, expected, output)
            except ReadbackFailure as exc:
                message = f"{label} (attempt {attempt}/3): {exc}"
                if attempt == 3:
                    raise ValueError(message) from None
                print(f"{message}; retrying from the public release URL", file=sys.stderr, flush=True)
                time.sleep(2 ** (attempt - 1))
                if source.hostname in ("gitee.com", "github.com") and not source.query:
                    attempt_url = source._replace(query="envpilot_retry=" + uuid.uuid4().hex).geturl()
                continue
            if candidate is not None:
                candidate.replace(destination)
            return


def attachment_url(site, tag, name):
    return f"{site}/releases/download/{urllib.parse.quote(tag, safe='')}/{urllib.parse.quote(name, safe='')}"


def download_release(tag, assets, directory):
    directory.mkdir()
    for name, asset in assets.items():
        public_bytes(attachment_url(ORIGIN, tag, name), asset, directory / name)
    expected = {k: a["digest"][7:] for k, a in assets.items() if k != "SHA256SUMS"}
    sums = {}
    for row in (directory / "SHA256SUMS").read_text(encoding="utf-8").splitlines():
        digest, name = row.split()
        if name in sums:
            raise ValueError("Duplicate SHA256SUMS entry")
        sums[name] = digest
    if sums != expected or f"envpilot-{tag[1:]}-linux-amd64.tar.gz" not in expected:
        raise ValueError("SHA256SUMS and GitHub's release asset inventory disagree")


def pages(path):
    page = 1
    while True:
        rows = fetch_json(f"{GITEE}/{path}?per_page=100&page={page}")
        if not isinstance(rows, list):
            raise ValueError("Unexpected public Gitee listing")
        yield from rows
        if len(rows) < 100:
            return
        page += 1


def mirror_inventory():
    releases = {}
    for release in pages("releases"):
        tag = release["tag_name"]
        if tag in releases:
            raise ValueError("Duplicate Gitee release tag")
        # The attachment API omits Gitee's automatically generated source archives.
        files = by_name(pages(f"releases/{int(release['id'])}/attach_files"))
        releases[tag] = (release, files)
    return releases


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


class QuotaFull(RuntimeError):
    pass


class UploadFailure(RuntimeError):
    def __init__(self, message, retryable=True, retry_after=0):
        super().__init__(message)
        self.retryable = retryable
        self.retry_after = retry_after


class UploadTransportError(OSError):
    def __init__(self, phase, error):
        kind = "timeout" if isinstance(error, TimeoutError) else type(error).__name__
        super().__init__(f"{phase}: {kind}")


class UploadConnection(http.client.HTTPSConnection):
    def connect(self):
        transfer_timeout = self.timeout
        self.timeout = min(30, transfer_timeout)
        try:
            super().connect()
        except OSError as exc:
            raise UploadTransportError("connecting", exc) from None
        finally:
            self.timeout = transfer_timeout
        self.sock.settimeout(transfer_timeout)

    def send(self, data):
        try:
            super().send(data)
        except UploadTransportError:
            raise
        except OSError as exc:
            raise UploadTransportError("sending upload", exc) from None

    def getresponse(self):
        try:
            if self.sock is not None:
                self.sock.settimeout(180)
            return super().getresponse()
        except (OSError, http.client.HTTPException) as exc:
            raise UploadTransportError("waiting for upload confirmation", exc) from None


class UploadHandler(urllib.request.HTTPSHandler):
    def https_open(self, req):
        return self.do_open(UploadConnection, req, context=self._context)


def upload_timeout(size):
    # Allow a slow 32 KiB/s international uplink plus two minutes of margin.
    return max(420, min(2400, 120 + (size + 32767) // 32768))


def mutation(method, path, fields=None, upload=None):
    token = os.environ.get("GITEE_RELEASE_TOKEN", "")
    if not token:
        raise RuntimeError("Set GITEE_RELEASE_TOKEN in the local publisher's environment")
    fields = dict(fields or {})
    headers = {"Authorization": "Bearer " + token, "User-Agent": "envpilot-release"}
    data = None
    if upload is not None:
        boundary = "envpilot" + uuid.uuid4().hex
        header = (f'--{boundary}\r\nContent-Disposition: form-data; name="access_token"\r\n\r\n{token}\r\n'
                  f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="{upload.name}"\r\n'
                  'Content-Type: application/octet-stream\r\n\r\n')
        data = header.encode() + upload.read_bytes() + f"\r\n--{boundary}--\r\n".encode()
        headers["Content-Type"] = "multipart/form-data; boundary=" + boundary
    elif fields:
        fields["access_token"] = token
        data = urllib.parse.urlencode(fields).encode()
        headers["Content-Type"] = "application/x-www-form-urlencoded"
    url = f"{GITEE}/{path}"
    if method == "DELETE":
        # Gitee v5 declares access_token as a query parameter for attachment DELETE.
        # Only send it to the fixed HTTPS API origin; never redirect or print the URL.
        url += "?" + urllib.parse.urlencode({"access_token": token})
    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    try:
        handlers = [NoRedirect()]
        timeout = 180
        if upload is not None:
            handlers.append(UploadHandler())
            timeout = upload_timeout(upload.stat().st_size)
        with urllib.request.build_opener(*handlers).open(req, timeout=timeout) as response:
            payload = response.read()
            return json.loads(payload) if payload.strip() else None
    except urllib.error.HTTPError as exc:
        body = exc.read(4096).decode("utf-8", "replace").lower()
        if upload is not None and exc.code in (400, 403, 413, 422) and any(
                msg in body for msg in ("附件总容量", "附件总大小", "仓库附件容量", "total attachment size", "attachment storage quota")):
            raise QuotaFull("Gitee reports insufficient repository attachment capacity") from None
        if upload is not None:
            delay = exc.headers.get("Retry-After", "")
            retry_after = int(delay) if delay.isdigit() else 0
            transient = exc.code in (408, 429, 500, 502, 503, 504) and retry_after <= 120
            raise UploadFailure(f"Gitee upload returned HTTP {exc.code}", transient, retry_after) from None
        raise RuntimeError(f"Gitee {method} {path} returned HTTP {exc.code}; rerun to resume") from None
    except (OSError, http.client.HTTPException, ValueError) as exc:
        if upload is not None:
            cause = exc.reason if isinstance(exc, urllib.error.URLError) else exc
            detail = str(cause) if isinstance(cause, UploadTransportError) else type(cause).__name__
            raise UploadFailure(f"Gitee upload failed ({detail})") from None
        raise RuntimeError(f"Gitee {method} {path}: {type(exc).__name__}; rerun to resume") from None


def upload_asset(tag, release_id, file, asset):
    path = f"releases/{int(release_id)}/attach_files"
    for attempt in range(1, 4):
        print(f"Uploading {file.name} (attempt {attempt}/3, send timeout {upload_timeout(asset['size'])}s)", flush=True)
        try:
            mutation("POST", path, upload=file)
            return
        except (UploadFailure, QuotaFull) as failure:
            print(f"{file.name}: {failure}. Checking Gitee before another write.", flush=True)
            retry = isinstance(failure, UploadFailure) and failure.retryable and attempt < 3
            if retry:
                time.sleep(max(5 * attempt, failure.retry_after))
            # A lost response can mean success. Never repost a listed file,
            # including one that has an unexpected length or digest.
            present = by_name(pages(path)).get(file.name)
            if present is not None:
                if present["size"] != asset["size"]:
                    raise ValueError(f"Gitee upload size mismatch for {file.name}; existing attachment preserved") from None
                public_bytes(attachment_url(MIRROR, tag, file.name), asset)
                print(f"Confirmed previously uploaded {file.name}", flush=True)
                return
            if not retry:
                raise


def upload_missing(tag, release_id, payload, assets, missing, workers):
    names = deque(sorted(name for name in missing if name != "SHA256SUMS"))
    pending = set()
    failure = None
    with ThreadPoolExecutor(max_workers=workers) as pool:
        while names or pending:
            while names and len(pending) < workers and failure is None:
                name = names.popleft()
                pending.add(pool.submit(upload_asset, tag, release_id, payload / name, assets[name]))
            if not pending:
                break
            completed, pending = wait(pending, return_when=FIRST_COMPLETED)
            for future in completed:
                error = future.exception()
                if error is not None and (failure is None or isinstance(failure, QuotaFull)):
                    failure = error
    # All in-flight writes must finish before quota reconciliation or a retry.
    if failure is not None:
        raise failure
    if "SHA256SUMS" in missing:
        upload_asset(tag, release_id, payload / "SHA256SUMS", assets["SHA256SUMS"])


def publish_missing(tag, existing, payload, assets, missing, quota, prune, marker, workers):
    try:
        upload_missing(tag, existing["id"], payload, assets, missing, workers)
    except QuotaFull:
        if prune:
            raise
        # Peers may have finished after the first quota error. Read back that
        # exact release before the coordinator removes anything or resubmits.
        assert_latest(tag)
        current = mirror_inventory()
        record, uploaded = current[tag]
        if record["id"] != existing["id"]:
            raise ValueError("Gitee release identity changed during upload")
        _, _, remaining = storage_plan(current, tag, assets, quota)
        for name in uploaded:
            public_bytes(attachment_url(MIRROR, tag, name), assets[name])
        cleanup(current, tag, record, marker)
        upload_missing(tag, record["id"], payload, assets, remaining, workers)
        return True
    return prune


def prepare_cleanup(releases, target):
    deletions = []
    for tag, (release, files) in releases.items():
        if tag == target or not files:
            continue
        if STABLE.fullmatch(tag) and version(tag) >= version(target):
            raise ValueError("Refusing to clean attachments belonging to a newer stable version")
        official = by_name(gh_release(tag)["assets"])
        for name, file in files.items():
            asset = official.get(name)
            if not asset or asset["size"] != file["size"]:
                raise ValueError(f"No equivalent GitHub attachment: {tag}/{name}")
            print(f"Checking recovery copy of {tag}/{name}", flush=True)
            public_bytes(attachment_url(ORIGIN, tag, name), asset)
            public_bytes(attachment_url(MIRROR, tag, name), asset)
            deletions.append((int(release["id"]), int(file["id"])))
    return deletions


def cleanup(releases, target, release, marker):
    # Verify *every* old file at both sites before the first deletion.
    items = prepare_cleanup(releases, target)
    assert_latest(target)  # Checking large recovery copies can span a new release.
    if marker not in (release.get("body") or ""):
        body = (release.get("body") or "") + "\n\n" + marker
        mutation("PATCH", f"releases/{int(release['id'])}", {
            "tag_name": target, "name": release["name"], "body": body, "prerelease": "false"})
    for release_id, asset_id in items:
        mutation("DELETE", f"releases/{release_id}/attach_files/{asset_id}")


def finish_cleanup(target, marker):
    # Fetch fresh notes so completing an interrupted run preserves the maintainer's edits.
    row = fetch_json(f"{GITEE}/releases/tags/{target}")
    body = row.get("body") or ""
    if marker in body:
        mutation("PATCH", f"releases/{int(row['id'])}", {
            "tag_name": target, "name": row["name"], "body": body.replace("\n\n" + marker, "").replace(marker, ""),
            "prerelease": "false"})


def storage_plan(releases, target, assets, quota):
    existing = releases.get(target, ({}, {}))[1]
    unknown = set(existing) - set(assets)
    if unknown:
        raise ValueError(f"Unexpected existing attachments for {target}: {sorted(unknown)}")
    used = sum(a["size"] for _, files in releases.values() for a in files.values())
    missing = [name for name in assets if name not in existing]
    required = sum(assets[name]["size"] for name in missing)
    if sum(a["size"] for a in assets.values()) > quota:
        raise ValueError("The new version alone exceeds the configured Gitee capacity")
    return used, required, missing


def git(*args, env=None):
    return subprocess.check_output(["git", *args], cwd=ROOT, env=env, text=True).strip()


def ensure_refs(tag, directory, apply):
    tracked = ["refs/heads/main", f"refs/tags/{tag}", f"refs/tags/{tag}^{{}}"]
    def refs(url):
        return {ref: value for line in git("ls-remote", url + ".git", *tracked).splitlines()
                for value, ref in [line.split()]}
    primary = refs(ORIGIN)
    mirror = refs(MIRROR)
    if "refs/heads/main" not in primary or f"refs/tags/{tag}" not in primary:
        raise ValueError("Missing published GitHub main or release tag")
    if git("rev-parse", tracked[1]) != primary[tracked[1]]:
        raise ValueError("Local immutable tag does not match GitHub")
    if mirror.get(tracked[1], primary[tracked[1]]) != primary[tracked[1]]:
        raise ValueError("Existing Gitee release tag differs from GitHub")
    if mirror == primary:
        return
    if not apply:
        raise ValueError("Gitee main/tag references differ from GitHub")
    askpass = directory / "askpass.sh"
    askpass.write_text('#!/bin/sh\ncase "$1" in *sername*) echo "${GITEE_RELEASE_USER:-zhangyehao0422}" ;; *) echo "$GITEE_RELEASE_TOKEN" ;; esac\n')
    askpass.chmod(0o700)
    git("fetch", ORIGIN + ".git", "refs/heads/main")
    if git("rev-parse", "FETCH_HEAD") != primary[tracked[0]]:
        raise ValueError("GitHub main changed during the release; rerun")
    auth = dict(os.environ, GIT_ASKPASS=str(askpass), GIT_TERMINAL_PROMPT="0")
    git("-c", "credential.helper=", "push", "--atomic", MIRROR + ".git",
        f"{primary[tracked[0]]}:{tracked[0]}", f"{tracked[1]}:{tracked[1]}", env=auth)
    if refs(MIRROR) != primary:
        raise ValueError("Published Gitee main/tag differ from GitHub")


def previous_release(tag):
    candidates = []
    page = 1
    while True:
        rs = fetch_json(f"{GITHUB}/releases?per_page=100&page={page}")
        for r in rs:
            t = r["tag_name"]
            if not r["draft"] and not r["prerelease"] and STABLE.fullmatch(t) and version(t) < version(tag):
                candidates.append((version(t), t))
        if len(rs) < 100:
            break
        page += 1
    return max(candidates)[1] if candidates else None


def assert_latest(tag):
    if fetch_json(f"{GITHUB}/releases/latest")["tag_name"] != tag:
        raise ValueError("Only GitHub's latest stable release may replace the Gitee mirror")


def mirror(tag, mode, quota, workers=3):
    if not 1 <= workers <= 6:
        raise ValueError("Expected 1 to 6 concurrent Gitee uploads")
    version(tag)
    release = gh_release(tag)
    if release["prerelease"]:
        raise ValueError("Expected a stable release")
    assets = by_name(release["assets"])
    if set(assets) != asset_names(tag[1:]):
        raise ValueError("GitHub's published attachments differ from the supported release matrix")
    inventory = mirror_inventory()
    used, required, missing = storage_plan(inventory, tag, assets, quota)
    existing, uploaded = inventory.get(tag, ({}, {}))
    marker = f"<!-- envpilot latest-only {tag} -->"
    prune = used + required > quota or marker in (existing.get("body") or "")
    print(f"{tag}: release attachments use {used} bytes, {required} bytes to upload, "
          f"configured capacity {quota} bytes; {len(missing)} missing files; "
          f"remove older uploaded attachments: {prune}", flush=True)
    if mode == "plan":
        return
    apply = mode == "apply"
    if apply and not os.environ.get("GITEE_RELEASE_TOKEN"):
        raise RuntimeError("Set GITEE_RELEASE_TOKEN on the publishing machine, or upload through the signed-in local browser")
    assert_latest(tag)
    with tempfile.TemporaryDirectory(prefix="envpilot-mirror-") as work:
        directory = Path(work)
        ensure_refs(tag, directory, apply)
        payload = directory / "release"
        download_release(tag, assets, payload)
        if not apply and (not existing or missing):
            raise RuntimeError("Gitee release or attachments are incomplete")
        if existing and existing.get("prerelease"):
            raise ValueError("The existing Gitee release is a prerelease")
        if not existing:
            existing = mutation("POST", "releases", {
                "tag_name": tag, "name": release["name"] or tag, "body": release["body"] or tag,
                "target_commitish": git("rev-parse", f"{tag}^{{}}"), "prerelease": "false"})
            if existing["tag_name"] != tag:
                raise ValueError("Unexpected Gitee release identity")
        # Local publication checks existing files before any cleanup or write.
        # The read-only audit checks every asset once below.
        if apply:
            for name in uploaded:
                public_bytes(attachment_url(MIRROR, tag, name), assets[name])
        if apply and prune:
            assert_latest(tag)
            cleanup(inventory, tag, existing, marker)
        if apply and missing:
            prune = publish_missing(tag, existing, payload, assets, missing, quota, prune, marker, workers)
        # Verify has made no writes; the public downloads below still check every asset.
        final = mirror_inventory() if apply else inventory
        if set(final[tag][1]) != set(assets):
            raise RuntimeError("Gitee asset names differ from GitHub")
        if prune and any(files for t, (_, files) in final.items() if t != tag):
            raise RuntimeError("Old uploaded attachments remain after latest-only retention")
        if prune:
            for old_tag, (old_release, _) in inventory.items():
                if old_tag == tag:
                    continue
                retained = final[old_tag][0]
                if any(old_release.get(key) != retained.get(key) for key in ("id", "name", "tag_name", "body")):
                    raise RuntimeError(f"Historical release metadata changed at {old_tag}")
        def verify_public(name):
            asset = assets[name]
            public_bytes(attachment_url(MIRROR, tag, name), asset)
            print(f"Verified at both sites: {name}", flush=True)
        with ThreadPoolExecutor(max_workers=3) as pool:
            for _ in pool.map(verify_public, assets):
                pass
        prior = previous_release(tag)
        if prior:
            name = f"envpilot-{prior[1:]}-linux-amd64.tar.gz"
            asset = by_name(gh_release(prior)["assets"])[name]
            old = directory / name
            public_bytes(attachment_url(ORIGIN, prior, name), asset, old)
            for source in ("github", "gitee"):
                child_env = {k: v for k, v in os.environ.items() if k not in
                             ("GH_TOKEN", "GITHUB_TOKEN", "GITEE_RELEASE_TOKEN", "GIT_ASKPASS")}
                subprocess.run(["bash", str(ROOT / "scripts/test-published-upgrade.sh"),
                                str(old), prior, tag, source], env=child_env, check=True)
        if apply and prune:
            finish_cleanup(tag, marker)
        print(f"Mirror verified: {tag}, {len(assets)} assets, {sum(a['size'] for a in assets.values())} bytes.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("tag")
    parser.add_argument("--mode", choices=("plan", "apply", "verify"), default="plan")
    parser.add_argument("--quota", type=int, default=int(os.environ.get("GITEE_ATTACHMENT_LIMIT_BYTES") or (1 << 30)))
    parser.add_argument("--upload-workers", type=int, choices=range(1, 7), default=3,
                        help="parallel Gitee payload uploads (default: 3); SHA256SUMS is uploaded last")
    options = parser.parse_args()
    try:
        mirror(options.tag, options.mode, options.quota, options.upload_workers)
    except (RuntimeError, ValueError, OSError, KeyError, subprocess.CalledProcessError) as exc:
        sys.exit(f"Mirror failed: {exc}")
