#!/usr/bin/env python3
"""Refresh bundled stable mihomo binaries and GeoIP data assets."""

from __future__ import annotations

import argparse
import gzip
import hashlib
import json
from http_utils import fetch_json, download as download_file, commit_files
import re
import shutil
import sys
import tempfile
import urllib.error
import urllib.request
import zipfile
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[1]
DOWNLOADS = ROOT / "downloads"
CACHE_INDEX = DOWNLOADS / "mihomo-cache.json"
API = "https://api.github.com/repos/MetaCubeX/mihomo/releases?per_page=100"
PRERELEASE_RE = re.compile(r"(^|[._+\-/])(alpha|beta|rc|pre|prerelease|nightly|snapshot)([0-9._+\-/]|$)", re.I)
RULES = (
    {
        "name": "linux-amd64",
        "regex": re.compile(r"^mihomo-linux-amd64-compatible-v[^/]+\.gz$"),
    },
    {
        "name": "windows-amd64",
        "regex": re.compile(r"^mihomo-windows-amd64-compatible-v[^/]+\.zip$"),
    },
)
GEO_ASSETS = (
    {
        "name": "country.mmdb",
        "label": "country-mmdb",
        "url": "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/country.mmdb",
    },
    {
        "name": "geoip.metadb",
        "label": "geoip-metadb",
        "url": "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geoip.metadb",
    },
)


def now_iso() -> str:
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def stable_release(releases: list[dict[str, Any]]) -> dict[str, Any]:
    for release in releases:
        tag = str(release.get("tag_name", ""))
        if release.get("draft") or release.get("prerelease"):
            continue
        if PRERELEASE_RE.search(tag):
            continue
        return release
    raise RuntimeError("No stable mihomo release found")


def select_asset(assets: list[dict[str, Any]], pattern: re.Pattern[str]) -> dict[str, Any]:
    for asset in assets:
        name = str(asset.get("name", ""))
        if PRERELEASE_RE.search(name):
            continue
        if pattern.match(name):
            return asset
    raise RuntimeError(f"No stable asset matched {pattern.pattern}")


def prune_old_assets(pattern: re.Pattern[str], keep: Path) -> None:
    for path in DOWNLOADS.glob("*"):
        if not path.is_file():
            continue
        if path == keep:
            continue
        if pattern.match(path.name):
            path.unlink()


def verify_payload(path: Path, expected: dict) -> None:
    if not path.is_file():
        raise RuntimeError(f"Missing cache file: {path.name}")
    size = path.stat().st_size
    if not size or size != expected["size"] or hashlib.sha256(path.read_bytes()).hexdigest() != expected["sha256"]:
        raise RuntimeError(f"Cache size or SHA-256 mismatch: {path.name}")
    if path.suffix == ".gz":
        with gzip.open(path, "rb") as stream:
            if stream.read(4) != b"\x7fELF":
                raise RuntimeError(f"Expected Linux binary in {path.name}")
            while stream.read(1 << 20):
                pass  # Read through EOF so gzip verifies its CRC and length.
    elif path.suffix == ".zip":
        with zipfile.ZipFile(path) as archive:
            members = [m for m in archive.infolist() if not m.is_dir()]
            if len(members) != 1 or not members[0].filename.lower().endswith(".exe"):
                raise RuntimeError(f"Expected a Windows executable in {path.name}")
            with archive.open(members[0]) as member:
                if member.read(2) != b"MZ" or archive.testzip() is not None:
                    raise RuntimeError(f"Invalid Windows binary archive: {path.name}")
    else:
        # Both country.mmdb and MetaCubeX's geoip.metadb use the MMDB format.
        with path.open("rb") as stream:
            stream.seek(max(0, size - 128 * 1024))
            marker = b"\xab\xcd\xefMaxMind.com"
            tail = stream.read().rpartition(marker)
            if not tail[1] or b"node_count" not in tail[2] or b"database_type" not in tail[2]:
                raise RuntimeError(f"Invalid MMDB metadata in {path.name}")


def verify_cache(directory: Path, index: dict) -> None:
    tag = index["tag"]
    if not re.fullmatch(r"v\d+\.\d+\.\d+", tag):
        raise RuntimeError("Invalid cache release version")
    names = {item["name"] for item in GEO_ASSETS}
    for rule in RULES:
        matches = [p.name for p in directory.iterdir() if rule["regex"].fullmatch(p.name)]
        if len(matches) != 1 or not matches[0].endswith((f"-{tag}.gz", f"-{tag}.zip")):
            raise RuntimeError(f"{rule['name']}: missing, duplicate or incorrect version (expected {tag})")
        names.add(matches[0])
    if set(index["files"]) != names:
        raise RuntimeError("Cache inventory differs from the required binaries and databases")
    for name in sorted(names):
        verify_payload(directory / name, index["files"][name])


def upstream_record(asset: dict) -> dict:
    digest = str(asset.get("digest", ""))
    if not re.fullmatch(r"sha256:[a-f0-9]{64}", digest) or not isinstance(asset.get("size"), int):
        raise RuntimeError(f"Missing upstream SHA-256 or size for {asset.get('name')}")
    return {"size": asset["size"], "sha256": digest[7:]}


def refresh_cache() -> int:
    releases = fetch_json(API)
    if not isinstance(releases, list):
        raise RuntimeError("GitHub releases API returned unexpected data")

    release = stable_release(releases)
    tag = str(release.get("tag_name", ""))
    assets = release.get("assets") or []
    if not isinstance(assets, list):
        raise RuntimeError("Release assets payload is invalid")

    print(f"stable release: {tag}")
    DOWNLOADS.mkdir(parents=True, exist_ok=True)

    with tempfile.TemporaryDirectory(prefix=".envpilot-cache-", dir=DOWNLOADS) as work:
        pending = []
        keep = []
        index = {"tag": tag, "files": {}}
        for rule in RULES:
            asset = select_asset(assets, rule["regex"])
            name = str(asset.get("name", ""))
            if Path(name).name != name or not name:
                raise RuntimeError("Invalid upstream asset name")
            url = str(asset.get("browser_download_url", ""))
            if not url:
                raise RuntimeError(f"Asset missing download URL: {name}")
            staged = Path(work) / name
            print(f"{rule['name']}: {name}")
            download_file(url, staged)
            index["files"][name] = upstream_record(asset)
            pending.append((staged, DOWNLOADS / name))
            keep.append((rule["regex"], DOWNLOADS / name))
        geodata = fetch_json("https://api.github.com/repos/MetaCubeX/meta-rules-dat/releases/tags/latest")
        geo_assets = {a["name"]: a for a in geodata["assets"]}
        for item in GEO_ASSETS:
            name = str(item["name"])
            staged = Path(work) / name
            print(f"{item['label']}: {name}")
            download_file(str(item["url"]), staged)
            index["files"][name] = upstream_record(geo_assets[name])
            pending.append((staged, DOWNLOADS / name))
        verify_cache(Path(work), index)
        receipt = Path(work) / "mihomo-cache.json"
        receipt.write_text(json.dumps(index, indent=2, sort_keys=True) + "\n", encoding="utf-8")
        pending.append((receipt, CACHE_INDEX))
        commit_files(pending)
        for pattern, dest in keep:
            prune_old_assets(pattern, dest)

    print(f"updated_at: {now_iso()}")
    return 0


def check_cache() -> int:
    print("mihomo cache check")
    for rule in RULES:
        matches = sorted(DOWNLOADS.glob("*"), key=lambda path: path.name, reverse=True)
        found = [path.name for path in matches if path.is_file() and rule["regex"].match(path.name)]
        if found:
            print(f"{rule['name']}: {found[0]}")
        else:
            print(f"{rule['name']}: missing")
    for item in GEO_ASSETS:
        path = DOWNLOADS / str(item["name"])
        if path.is_file():
            print(f"{item['label']}: {path.name}")
        else:
            print(f"{item['label']}: missing")
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="Inspect local mihomo cache files without fetching upstream metadata.")
    parser.add_argument("--strict", action="store_true", help="Verify all offline cache files against the tracked release inventory.")
    args = parser.parse_args()

    try:
        if args.strict:
            verify_cache(DOWNLOADS, json.loads(CACHE_INDEX.read_text(encoding="utf-8")))
            print("Verified both Mihomo archives and both GeoIP databases.")
            return 0
        return check_cache() if args.check else refresh_cache()
    except (OSError, EOFError, zipfile.BadZipFile, RuntimeError, KeyError, ValueError) as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
