#!/usr/bin/env bash

ep_fetch_protected()
{
    local url="$1" destination="$2" core
    core="${ENVPILOT_CORE:-}"
    if [ -z "$core" ] && command -v ep_core_path >/dev/null 2>&1; then core="$(ep_core_path)"; fi
    [ -n "$core" ] || core="$ENVPILOT_ROOT/bin/envpilot-core"
    [ -x "$core" ] || ep_die 'The configuration tool is required for protected downloads; use the envpilot entrypoint.'
    printf '%s' "$url" | "$core" protected-download --target "$destination"
}

ep_download_note()
{
    printf '[INFO] %s\n' "$*" >&2
    if [ -n "${EP_LOG_FILE:-}" ]; then
        printf '[INFO] %s\n' "$*" >> "$EP_LOG_FILE" 2>/dev/null || true
    fi
}

ep_fetch_url()
(
    local url="$1" dest="$2" expected="${3:-}" work attempt code rc reason delay retry_after
    local parent max_time="${ENVPILOT_DOWNLOAD_MAX_TIME:-1800}" remaining
    parent="$(dirname "$dest")" || exit 1
    mkdir -p "$parent" || exit 1
    work="$(mktemp -d "$parent/.envpilot-download.XXXXXXXX")" || exit 1
    trap 'rm -rf -- "$work"' EXIT
    case "$max_time" in ''|0*|*[!0-9]*) ep_die 'ENVPILOT_DOWNLOAD_MAX_TIME must be a positive number of seconds.' ;; esac
    ep_download_note "Downloading: $url"
    ep_download_note "Destination: $dest"
    # A failed transfer may leave nonempty bytes. Start each attempt afresh,
    # and check the command's status even when the caller uses `if` or `||`.
    SECONDS=0
    reason=E_UPDATE_TIMEOUT
    for attempt in 1 2 3 4; do
        remaining=$((max_time - SECONDS))
        [ "$remaining" -gt 0 ] || break
        rm -f "$work/body" || exit 1
        : > "$work/headers" || exit 1
        rc=0
        if ep_command_exists curl; then
            code="$(curl -fsSL --connect-timeout 20 --max-time "$remaining" -D "$work/headers" \
                -w '%{http_code}' "$url" -o "$work/body")" || rc=$?
        elif ep_command_exists wget; then
            wget --tries=1 --timeout=20 --server-response "$url" -O "$work/body" 2>"$work/headers" || rc=$?
            code="$(awk '$1 ~ /^HTTP\// {code=$2} END {print code}' "$work/headers")"
        else
            ep_die "Neither curl nor wget is available. Install one or use --mode offline."
        fi
        if [ "$rc" = 0 ] && [ -s "$work/body" ]; then
            if [ -z "$expected" ] || [ "$(ep_core_sha256 "$work/body")" = "$expected" ]; then
                mv -f "$work/body" "$dest" || exit 1
                ep_download_note "Downloaded: $dest"
                exit 0
            fi
            reason=E_DOWNLOAD_CHECKSUM
        else
            reason="E_DOWNLOAD_TRANSFER (exit $rc)"
            case "$code" in
                408|429|500|502|503|504) reason="E_UPDATE_HTTP_$code" ;;
                4??|5??) reason="E_UPDATE_HTTP_$code"; break ;;
            esac
        fi
        [ "$attempt" -lt 4 ] || break
        delay=$((1 << (attempt - 1)))
        retry_after="$(awk '$1 ~ /^HTTP\// {wait=""} tolower($1)=="retry-after:" {wait=$2} END {sub(/\r$/, "", wait); print wait}' "$work/headers")"
        # Long waits and HTTP-date instructions belong to a later window.
        case "$retry_after" in
            '') ;;
            *[!0-9]*|???*) break ;;
            *) if [ "$retry_after" -gt 30 ]; then break; fi
               if [ "$retry_after" -gt "$delay" ]; then delay="$retry_after"; fi ;;
        esac
        [ "$delay" -lt "$((max_time - SECONDS))" ] || break
        ep_download_note "$reason · $attempt/4 · retry / 重试"
        sleep "$delay" || exit 1
    done
    ep_die "$reason: download failed / 下载失败 ($attempt/4)"
)

ep_find_cached_asset()
{
    local pattern="$1"
    local candidate

    candidate="$(find "$ENVPILOT_ROOT/downloads" -maxdepth 1 -type f -name "$pattern" 2>/dev/null | sort -r | head -n 1 || true)"
    [ -n "$candidate" ] || return 1
    printf '%s' "$candidate"
}

ep_find_offline_asset()
{
    local pattern="$1"
    local candidate

    if [ -n "${EP_ASSET_PATH:-}" ]; then
        [ -f "$EP_ASSET_PATH" ] || ep_die "--asset-path does not exist: $EP_ASSET_PATH"
        ep_download_note "Using explicit offline asset: $EP_ASSET_PATH"
        printf '%s' "$EP_ASSET_PATH"
        return 0
    fi

    candidate="$(ep_find_cached_asset "$pattern" 2>/dev/null || true)"
    [ -n "$candidate" ] || ep_die "Offline asset not found in downloads/: $pattern"
    ep_download_note "Using downloads/ offline asset: $candidate"
    printf '%s' "$candidate"
}

ep_download_or_offline()
{
    local url="$1"
    local offline_pattern="$2"
    local dest="$3"

    if [ "$EP_MODE" = "offline" ]; then
        local asset
        asset="$(ep_find_offline_asset "$offline_pattern")"
        cp "$asset" "$dest"
        printf '%s' "$asset"
        return 0
    fi

    ep_download_note "Source URL: $url"
    ep_fetch_url "$url" "$dest" || return 1
    printf '%s' "$url"
}

ep_github_asset_url()
{
    local owner="$1"
    local repo="$2"
    local asset_regex="$3"
    local api tmp url filter

    api="https://api.github.com/repos/$owner/$repo/releases"
    tmp="$(mktemp)"
    ep_download_note "Resolving stable GitHub asset: $api"
    ep_download_note "Asset regex: $asset_regex"
    ep_fetch_url "$api" "$tmp" || { rm -f "$tmp"; return 1; }

    # shellcheck disable=SC2016 # $re is a jq variable, not a shell variable.
    filter='[.[] | select(.draft == false) | select(.prerelease == false) | select((.tag_name | test("alpha|beta|rc|pre"; "i")) | not) | .assets[] | select(.name | test($re)) | select((.name | test("alpha|beta|rc|pre"; "i")) | not) | .browser_download_url][0] // empty'
    if ep_command_exists jq; then
        url="$(jq -r --arg re "$asset_regex" "$filter" "$tmp")"
    else
        url="$(
            grep -E '"browser_download_url":' "$tmp" |
                sed -E 's/.*"browser_download_url": "([^"]+)".*/\1/' |
                grep -E "$asset_regex" |
                grep -Evi 'alpha|beta|rc|pre' |
                head -n 1 || true
        )"
    fi

    rm -f "$tmp"
    [ -n "$url" ] || ep_die "Could not resolve stable GitHub asset for $owner/$repo matching $asset_regex"
    ep_download_note "Resolved asset URL: $url"
    printf '%s' "$url"
}
