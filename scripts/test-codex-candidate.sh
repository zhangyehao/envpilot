#!/usr/bin/env bash
# Run the real protocol/lifecycle test against the official stable package in the candidate manifest.
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
version="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["latest"]["version"])' "${1:-$root/manifests/codex.json}")"
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo 'Invalid stable Codex version' >&2; exit 1; }
fixture="$(mktemp -d)"
trap 'rm -rf -- "$fixture"' EXIT
asset=codex-package-x86_64-unknown-linux-musl.tar.gz
# The npm manifest's integrity describes the npm tarball. Verify the standalone package against its own release.
gh api "repos/openai/codex/releases/tags/rust-v$version" > "$fixture/release.json"
digest="$(python3 - "$fixture/release.json" "$version" "$asset" <<'PY'
import json, re, sys
with open(sys.argv[1]) as metadata:
    release = json.load(metadata)
if release["tag_name"] != "rust-v" + sys.argv[2] or release["prerelease"] or release["draft"]:
    raise SystemExit("Unpublished or mismatched Codex release")
digests = [a["digest"] for a in release["assets"] if a["name"] == sys.argv[3]]
if len(digests) != 1 or not re.fullmatch(r"sha256:[a-f0-9]{64}", digests[0] or ""):
    raise SystemExit("Expected one official package with a published SHA-256")
print(digests[0][7:])
PY
)"
mkdir "$fixture/package"
curl -fsSL --proto '=https' --connect-timeout 15 --max-time 240 --retry 3 \
  "https://github.com/openai/codex/releases/download/rust-v$version/$asset" -o "$fixture/$asset"
(cd "$fixture" && echo "$digest  $asset" | sha256sum -c -)
tar -xzf "$fixture/$asset" -C "$fixture/package"
bash "$root/tests/test-codex-real.sh" "$fixture/package" "$version"
