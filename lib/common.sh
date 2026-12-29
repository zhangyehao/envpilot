#!/usr/bin/env bash

EP_MODE="${EP_MODE:-${ENVPILOT_MODE:-online}}"
EP_PREFIX="${EP_PREFIX:-${ENVPILOT_PREFIX:-${HOME:-}/software}}"
EP_ASSET_PATH="${EP_ASSET_PATH:-}"
EP_ASSUME_YES="${EP_ASSUME_YES:-0}"
EP_CONDA_DISTRIBUTION="${EP_CONDA_DISTRIBUTION:-miniconda}"
EP_COMMAND="${EP_COMMAND:-}"
EP_COMPONENT="${EP_COMPONENT:-all}"
EP_UPGRADE="${EP_UPGRADE:-0}"
EP_MIHOMO_ACTION="${EP_MIHOMO_ACTION:-status}"
EP_MIHOMO_PORT="${EP_MIHOMO_PORT:-}"
EP_MIHOMO_VALUE2="${EP_MIHOMO_VALUE2:-}"
EP_CODEX_ACTION="${EP_CODEX_ACTION:-status}"
EP_CODEX_VALUE="${EP_CODEX_VALUE:-}"
EP_RUN_ID=""
EP_CONFIG_DIR=""
EP_STATE_FILE=""
EP_REPORT_FILE=""
EP_REPORT_TEMP=""
EP_REPORT_COMMA=""
EP_REPORT_PENDING=""
EP_HISTORY_ID=""
EP_LOG_FILE=""
EP_ROLLBACK_LOG=""
EP_BASELINE_DIR=""
EP_BASELINE_FILE=""
EP_REPO_ROOT_FILE=""
EP_MIHOMO_TAKEOVER_REPORT_FILE=""

ep_timestamp()
{
    date +%Y%m%d%H%M%S
}

ep_iso_now()
{
    date -u +%Y-%m-%dT%H:%M:%SZ
}

ep_init()
{
    [ -n "${HOME:-}" ] || ep_die "HOME is not set"
    EP_RUN_ID="${EP_RUN_ID:-$(ep_timestamp)}"
    EP_CONFIG_DIR="${EP_CONFIG_DIR:-${ENVPILOT_CONFIG_DIR:-$HOME/.config/envpilot}}"
    EP_STATE_FILE="$EP_CONFIG_DIR/state"
    EP_REPORT_FILE="$EP_CONFIG_DIR/install-report.json"
    EP_LOG_FILE="$EP_CONFIG_DIR/logs/envpilot-$EP_RUN_ID.log"
    EP_ROLLBACK_LOG="$EP_CONFIG_DIR/rollback.log"
    EP_BASELINE_DIR="$EP_CONFIG_DIR/baseline"
    # Used by lib/baseline.sh after common.sh is sourced by envpilot.sh.
    # shellcheck disable=SC2034
    EP_BASELINE_FILE="$EP_BASELINE_DIR/baseline.tsv"
    EP_REPO_ROOT_FILE="$EP_CONFIG_DIR/repo-root"
    # shellcheck disable=SC2034  # consumed by the sourced Mihomo component
    EP_MIHOMO_TAKEOVER_REPORT_FILE="$EP_CONFIG_DIR/mihomo-takeover-report.json"
    case "${EP_COMMAND:-}" in doctor|plan|help) return 0 ;; esac
    mkdir -p "$EP_CONFIG_DIR/logs" "$EP_CONFIG_DIR/backups"
    if [ -n "${ENVPILOT_ROOT:-}" ] && [ -f "$ENVPILOT_ROOT/envpilot.sh" ]; then
        printf '%s\n' "$ENVPILOT_ROOT" > "$EP_REPO_ROOT_FILE.tmp"
        mv "$EP_REPO_ROOT_FILE.tmp" "$EP_REPO_ROOT_FILE"
    fi
    trap ep_on_interrupt INT TERM
}

ep_on_interrupt()
{
    printf '\n[WARN] Interrupted. Completed stages remain in %s; run resume or reset.\n' "$EP_STATE_FILE" >&2
    exit 130
}

ep_translate()
{
    local lang="${ENVPILOT_LANG:-auto}" core
    [ "$lang" != auto ] || lang="${LC_ALL:-${LC_MESSAGES:-${LANG:-en}}}"
    case "$lang" in
        zh* )
            if command -v ep_core_path >/dev/null 2>&1 && core="$(ep_core_path 2>/dev/null)"; then
                printf '%s' "$*" | "$core" message --lang zh-CN
                return
            fi ;;
    esac
    printf '%s' "$*"
}

ep_log()
{
    local message
    message="$(ep_translate "$*")"
    printf '[INFO] %s\n' "$message"
    if [ -n "${EP_LOG_FILE:-}" ]; then
        printf '[INFO] %s\n' "$message" >> "$EP_LOG_FILE" 2>/dev/null || true
    fi
}

ep_warn()
{
    local message
    message="$(ep_translate "$*")"
    printf '[WARN] %s\n' "$message" >&2
    if [ -n "${EP_LOG_FILE:-}" ]; then
        printf '[WARN] %s\n' "$message" >> "$EP_LOG_FILE" 2>/dev/null || true
    fi
}

ep_die()
{
    local message
    message="$(ep_translate "$*")"
    printf '[ERROR] %s\n' "$message" >&2
    if [ -n "${EP_LOG_FILE:-}" ]; then
        printf '[ERROR] %s\n' "$message" >> "$EP_LOG_FILE" 2>/dev/null || true
    fi
    exit 1
}

ep_command_exists()
{
    command -v "$1" >/dev/null 2>&1
}

ep_confirm()
{
    local prompt="$1"
    prompt="$(ep_translate "$prompt")"
    local default="${2:-no}"
    local answer

    if [ "${EP_CONFIG_APPLY:-0}" = 1 ]; then [ "$default" = yes ]; return; fi
    if [ "${EP_NON_INTERACTIVE:-0}" = 1 ]; then
        [ "$EP_ASSUME_YES" = 1 ] && [ "$default" = yes ] && return 0
        ep_die "E_INPUT_REQUIRED: configuration or explicit approval is required: $prompt"
    fi

    if [ "$EP_ASSUME_YES" = "1" ] && [ "$default" = "yes" ]; then
        return 0
    fi

    while true; do
        if [ "$default" = "yes" ]; then
            printf '%s [Y/n]: ' "$prompt"
        else
            printf '%s [y/N]: ' "$prompt"
        fi
        IFS= read -r answer || return 1
        case "${answer:-}" in
            '')
                if [ "$default" = "yes" ]; then
                    return 0
                fi
                return 1
                ;;
            y|Y|yes|YES|Yes|是) return 0 ;;
            n|N|no|NO|No|否) return 1 ;;
            *) printf '%s\n' "$(ep_translate 'Please answer yes or no.')" ;;
        esac
    done
}

ep_prompt_nonempty()
{
    local var_name="$1"
    local prompt="$2"
    local value
    [ "${EP_NON_INTERACTIVE:-0}" != 1 ] || ep_die "E_INPUT_REQUIRED: $prompt"
    while true; do
        printf '%s: ' "$prompt"
        IFS= read -r value || return 1
        if [ -n "$value" ]; then
            printf -v "$var_name" '%s' "$value"
            return 0
        fi
        printf 'Value cannot be empty. Press Ctrl+C to cancel.\n'
    done
}

ep_prompt_optional_url()
{
    local var_name="$1"
    local prompt="$2"
    local value
    if [ "${EP_NON_INTERACTIVE:-0}" = 1 ] || [ "${EP_CONFIG_APPLY:-0}" = 1 ]; then
        printf -v "$var_name" '%s' ""
        return 0
    fi
    while true; do
        printf "%s (press Enter to skip): " "$prompt"
        IFS= read -r value || return 1
        if [ -z "$value" ]; then
            printf -v "$var_name" "%s" ""
            return 0
        fi
        case "$value" in
            http://*|https://*)
                printf -v "$var_name" "%s" "$value"
                return 0
                ;;
            *) printf "Please enter a URL beginning with http:// or https://, or press Enter to skip.\n" ;;
        esac
    done
}

ep_write_file_atomic()
{
    local target="$1"
    local tmp
    tmp="$(mktemp "${target}.tmp.XXXXXX")"
    cat > "$tmp"
    mv "$tmp" "$target"
}

ep_backup_file()
{
    local target="$1"
    local backup
    EP_LAST_BACKUP_FILE=""
    [ -e "$target" ] || return 0
    backup="$target.bak.$(ep_timestamp)"
    cp -p "$target" "$backup"
    printf '%s\t%s\n' "$target" "$backup" >> "$EP_ROLLBACK_LOG"
    # Consumed by profile installers after this shared helper returns.
    # shellcheck disable=SC2034
    EP_LAST_BACKUP_FILE="$backup"
    ep_log "Backed up $target -> $backup"
}

ep_state_mark_done()
{
    local component="$1"
    mkdir -p "$(dirname "$EP_STATE_FILE")"
    grep -v "^$component=" "$EP_STATE_FILE" 2>/dev/null > "$EP_STATE_FILE.tmp" || true
    printf '%s=done:%s\n' "$component" "$(ep_iso_now)" >> "$EP_STATE_FILE.tmp"
    mv "$EP_STATE_FILE.tmp" "$EP_STATE_FILE"
}

ep_state_is_done()
{
    local component="$1"
    grep -q "^$component=done:" "$EP_STATE_FILE" 2>/dev/null
}

ep_json_escape()
{
    # Filenames and tool output may contain tabs, carriage returns or ANSI
    # escapes. Encode all control bytes even on hosts without jq or Python.
    LC_ALL=C awk '
        BEGIN { for (i=1; i<32; i++) escape[sprintf("%c", i)] = sprintf("\\u%04x", i) }
        NR > 1 { printf "\\n" }
        { for (i=1; i<=length($0); i++) {
            c=substr($0,i,1)
            if (c == "\"" || c == "\\") printf "\\%s", c
            else if (c in escape) printf "%s", escape[c]
            else printf "%s", c
        } }'
}

ep_finish_on_exit()
{
    local status="$1"
    trap - EXIT
    if [ -n "$EP_REPORT_TEMP" ]; then
        if [ "$status" != 0 ] && [ -n "$EP_REPORT_PENDING" ]; then
            ep_report_event "$EP_REPORT_PENDING" failed "installer exited (code $status)" || true
        fi
        ep_report_finish || ep_warn "Could not finish install report"
    fi
    if [ -n "$EP_HISTORY_ID" ]; then ep_history_finish "$status" || true; fi
    exit "$status"
}

ep_report_start()
{
    local action="$1"
    local component="$2"
    mkdir -p "$(dirname "$EP_REPORT_FILE")"
    EP_REPORT_TEMP="$(mktemp "$EP_CONFIG_DIR/.install-report.XXXXXXXX")"
    EP_REPORT_COMMA=""
    EP_REPORT_PENDING=""
    cat > "$EP_REPORT_TEMP" <<EOF
{
  "run_id": "$EP_RUN_ID",
  "started_at": "$(ep_iso_now)",
  "action": "$action",
  "requested_component": "$(printf '%s' "$component" | ep_json_escape)",
  "mode": "$EP_MODE",
  "prefix": "$(printf '%s' "$EP_PREFIX" | ep_json_escape)",
  "platform": {
    "os": "${EP_OS:-unknown}",
    "arch": "${EP_ARCH:-unknown}",
    "libc": "${EP_LIBC:-unknown}",
    "glibc_version": "${EP_GLIBC_VERSION:-unknown}",
    "shell": "$(printf '%s' "${SHELL:-unknown}" | ep_json_escape)",
    "is_root": "${EP_IS_ROOT:-unknown}"
  },
  "events": [
EOF
    trap 'ep_finish_on_exit "$?"' EXIT
}

ep_report_pending()
{
    EP_REPORT_PENDING="$1"
}

ep_report_event()
{
    local component="$1"
    local status="$2"
    local message="$3"
    local version="${4:-}"
    local source="${5:-}"
    local path="${6:-}"
    [ -n "$EP_REPORT_TEMP" ] || return 0
    cat >> "$EP_REPORT_TEMP" <<EOF
$EP_REPORT_COMMA    {
      "component": "$(printf '%s' "$component" | ep_json_escape)",
      "status": "$(printf '%s' "$status" | ep_json_escape)",
      "message": "$(printf '%s' "$message" | ep_json_escape)",
      "version": "$(printf '%s' "$version" | ep_json_escape)",
      "source": "$(printf '%s' "$source" | ep_json_escape)",
      "path": "$(printf '%s' "$path" | ep_json_escape)",
      "time": "$(ep_iso_now)"
    }
EOF
    EP_REPORT_COMMA=","
    if [ "$EP_REPORT_PENDING" = "$component" ]; then EP_REPORT_PENDING=""; fi
}

ep_report_finish()
{
    local tmp="$EP_REPORT_TEMP"
    [ -n "$tmp" ] || return 0
    EP_REPORT_TEMP=""
    cat >> "$tmp" <<EOF || return 1
  ],
  "finished_at": "$(ep_iso_now)"
}
EOF
    mv -f "$tmp" "$EP_REPORT_FILE"
}

ep_symlink_or_copy()
{
    local source="$1"
    local target="$2"
    mkdir -p "$(dirname "$target")"
    rm -f "$target"
    if ln -s "$source" "$target" 2>/dev/null; then
        return 0
    fi
    cp "$source" "$target"
}
