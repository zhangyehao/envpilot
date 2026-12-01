#!/usr/bin/env python3
"""Resolve this tag's changelog and prevent modification of published release assets."""
import argparse
import os
from pathlib import Path
import re
import subprocess
import sys
import urllib.error

from http_utils import fetch_json
from release_layout import asset_names


def changelog_section(changelog, version):
    pattern = rf"^## {re.escape(version)}(?:[ \t]+-[^\n]*)?[ \t]*\n(.*?)(?=^## [^#]|\Z)"
    entry = re.search(pattern, changelog, re.MULTILINE | re.DOTALL)
    return entry.group(1).strip() if entry else ""


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("tag")
    parser.add_argument("--notes", required=True, type=Path)
    args = parser.parse_args()
    if not re.fullmatch(r"v\d+\.\d+\.\d+", args.tag):
        raise SystemExit("Expected stable release tag")
    version = args.tag[1:]
    def tagged_file(name):
        return subprocess.check_output(["git", "show", f"refs/tags/{args.tag}:{name}"]).decode("utf-8")
    if tagged_file("VERSION").strip() != version:
        raise SystemExit("Tag and VERSION differ")
    notes = changelog_section(tagged_file("CHANGELOG.md"), version)
    args.notes.write_text(notes + "\n" if notes else "", encoding="utf-8")
    repo = os.environ["GITHUB_REPOSITORY"]
    try:
        release = fetch_json(f"https://api.github.com/repos/{repo}/releases/tags/{args.tag}")
    except urllib.error.HTTPError as exc:
        if exc.code != 404:
            raise
        exists = False
    else:
        exists = True
        names = [a["name"] for a in release["assets"]]
        if (release["tag_name"] != args.tag or release["draft"] or release["prerelease"]
                or set(names) != asset_names(version) or len(names) != len(set(names))
                or any(not re.fullmatch(r"sha256:[0-9a-f]{64}", a.get("digest") or "") for a in release["assets"])):
            raise SystemExit("Existing release is incomplete or mismatched. Inspect it before retrying; no files were changed.")
    with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf-8") as out:
        out.write(f"published={str(exists).lower()}\n")
        latest = not exists or fetch_json(f"https://api.github.com/repos/{repo}/releases/latest")["tag_name"] == args.tag
        out.write(f"latest={str(latest).lower()}\n")
        out.write(f"notes={args.notes if notes else ''}\n")
    if exists:
        print("GitHub release is already published. Proceeding to public download verification.")


if __name__ == "__main__":
    main()
