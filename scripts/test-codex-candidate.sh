#!/usr/bin/env bash
# Without CI flags, resolve and test the supplied manifest (or the repository default).
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
asset=codex-package-x86_64-unknown-linux-musl.tar.gz
fixed_version=0.156.0
fixed_digest=e8b744b03adb90b296bf632c8a29167e75ea1b9d2980e49d3dfc6e84f5dba749
scratch="$(mktemp -d "${RUNNER_TEMP:-/tmp}/envpilot-fetch.XXXXXXXX")"
trap 'rm -rf -- "$scratch"' EXIT
trap 'exit 130' INT TERM
manifest="$root/manifests/codex.json"
case "${1:-}" in
    --resolve|--prefetch|--test-fixed|--test-candidate) cache="${RUNNER_TEMP:?CI runner directory required}/envpilot-codex" ;;
    --*) echo 'Unknown Codex test mode' >&2; exit 2 ;;
    *) cache="$scratch/cache"; manifest="${1:-$manifest}" ;;
esac
mkdir -p "$cache"
version="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["latest"]["version"])' "$manifest")"
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo 'Invalid stable Codex version' >&2; exit 1; }

# npm integrity identifies a different artifact. Resolve the official standalone
# digest independently of the cache, and never restore this metadata from it.
resolve() {
    local v="$1" attempt
    for attempt in 1 2 3; do
        if timeout 20 gh api "repos/openai/codex/releases/tags/rust-v$v" > "$scratch/release.json"; then
            python3 - "$scratch/release.json" "$v" "$asset" <<'PY'
import json, re, sys
with open(sys.argv[1]) as metadata:
    release = json.load(metadata)
if release["tag_name"] != "rust-v" + sys.argv[2] or release["prerelease"] or release["draft"]:
    raise SystemExit("Unpublished or mismatched Codex release")
items = [a for a in release["assets"] if a["name"] == sys.argv[3]]
if len(items) != 1 or not re.fullmatch(r"sha256:[a-f0-9]{64}", items[0].get("digest") or ""):
    raise SystemExit("Expected one official package with a published SHA-256")
if not isinstance(items[0]["id"], int) or items[0]["id"] <= 0:
    raise SystemExit("Invalid Codex release asset ID")
print(sys.argv[2], items[0]["digest"][7:], items[0]["id"])
PY
            return $?
        fi
        if [ "$attempt" -lt 3 ]; then sleep "$((attempt * 2))"; fi
    done
    return 1
}

verified() {
    [ -f "$1" ] && [ ! -L "$1" ] && [ "$(sha256sum < "$1" | cut -d' ' -f1)" = "$2" ]
}

prefetch() {
    local file="$1" v="$2" sha="$3" id="${4:-}" attempt meta other
    local part="$scratch/download.part"
    if verified "$file" "$sha"; then echo "Codex $v: verified cached SHA-256"; return; fi
    rm -f -- "$file"
    for attempt in 1 2 3 4; do
        rm -f -- "$part"
        echo "Codex $v: download attempt $attempt/4" >&2
        # If the release page is unreachable, try the GitHub API's asset path.
        # gh handles authentication; curl never receives a token or signed URL.
        if (( attempt % 2 == 0 )) && [ -z "$id" ] && meta="$(resolve "$v")"; then
            read -r _ other id <<< "$meta"
            [ "$other" = "$sha" ] || { echo 'Pinned SHA-256 differs from release' >&2; return 1; }
        fi
        if (( attempt % 2 == 0 )) && [ -n "$id" ]; then
            timeout 90 gh api -H 'Accept: application/octet-stream' "repos/openai/codex/releases/assets/$id" > "$part" || rm -f -- "$part"
        else
            curl -fsSL --proto '=https' --proto-redir '=https' --connect-timeout 15 --max-time 90 \
                "https://github.com/openai/codex/releases/download/rust-v$v/$asset" -o "$part" || rm -f -- "$part"
        fi
        if verified "$part" "$sha"; then
            mv -- "$part" "$file"
            echo "Codex $v: verified downloaded SHA-256"
            return
        fi
        if [ "$attempt" -lt 4 ]; then sleep "$((1 << attempt))"; fi
    done
    echo "No complete Codex $v package matching the official SHA-256" >&2
    return 1
}

test_package() {
    verified "$1" "$3" || { echo "Codex $2: missing or invalid archive" >&2; exit 1; }
    mkdir "$scratch/package"
    tar -xzf "$1" -C "$scratch/package"
    unset GH_TOKEN GITHUB_TOKEN
    bash "$root/tests/test-codex-real.sh" "$scratch/package" "$2"
}

case "${1:-}" in
    --test-fixed) test_package "$cache/fixed.tar.gz" "$fixed_version" "$fixed_digest"; exit ;;
    --prefetch|--test-candidate) metadata="${ENVPILOT_CI_CODEX:?Run --resolve first}" ;;
    *) metadata="$(resolve "$version")" ;;
esac
read -r resolved digest asset_id <<< "$metadata"
[[ "$resolved" = "$version" && "$digest" =~ ^[0-9a-f]{64}$ && "$asset_id" =~ ^[0-9]+$ ]] || exit 1
case "${1:-}" in
    --resolve)
        printf 'ENVPILOT_CI_CODEX=%s %s %s\n' "$resolved" "$digest" "$asset_id" >> "$GITHUB_ENV"
        printf 'fixed=%s\ncandidate=%s\n' "$fixed_digest" "$digest" ;;
    --prefetch)
        prefetch "$cache/fixed.tar.gz" "$fixed_version" "$fixed_digest"
        prefetch "$cache/candidate.tar.gz" "$version" "$digest" "$asset_id" ;;
    --test-candidate) test_package "$cache/candidate.tar.gz" "$version" "$digest" ;;
    *) prefetch "$cache/candidate.tar.gz" "$version" "$digest" "$asset_id"
       test_package "$cache/candidate.tar.gz" "$version" "$digest" ;;
esac
