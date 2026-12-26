#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=templates/mihomo_common.sh
. "$SCRIPT_DIR/mihomo_common.sh"
mihomo_init_runtime

subscription_url="${1:-${ENVPILOT_MIHOMO_SUBSCRIPTION_URL:-}}"
import_file="${ENVPILOT_MIHOMO_IMPORT_FILE:-}"
save_url=0
if [ -n "$import_file" ]; then
    [ -z "${1:-}" ] || mihomo_die 'Use a subscription URL or --file, not both.'
    subscription_url=""
fi
if [ -z "$import_file" ]; then
    if [ -n "$subscription_url" ]; then
        save_url=1
    elif [ -n "${ENVPILOT_SUBSCRIPTION_ENV:-}" ]; then
        subscription_url="$(printenv "$ENVPILOT_SUBSCRIPTION_ENV" 2>/dev/null || true)"
        [ -n "$subscription_url" ] || mihomo_die 'E_SUBSCRIPTION: configured environment variable is empty'
    elif [ -n "${ENVPILOT_SUBSCRIPTION_FILE:-}" ] && [ -e "$ENVPILOT_SUBSCRIPTION_FILE" ]; then
        mihomo_subscription_file_is_safe "$ENVPILOT_SUBSCRIPTION_FILE" ||
            mihomo_die 'E_SUBSCRIPTION: require a current-user file with mode 600 or 400'
        IFS= read -r subscription_url < "$ENVPILOT_SUBSCRIPTION_FILE" || true
    elif [ -z "${ENVPILOT_SUBSCRIPTION_FILE:-}" ]; then
        subscription_url="$(mihomo_saved_subscription_url 2>/dev/null || true)"
    fi
    if [ -z "$subscription_url" ] && [ -t 0 ] && [ "${EP_NON_INTERACTIVE:-0}" != 1 ] && [ "${EP_CONFIG_APPLY:-0}" != 1 ]; then
        printf 'Paste Clash/Mihomo subscription URL: '
        IFS= read -rs subscription_url
        printf '\n'
        save_url=1
    fi
    case "$subscription_url" in
        http://*|https://*) ;;
        *) mihomo_die "provide a Clash/Mihomo subscription URL beginning with http:// or https://" ;;
    esac
fi

mkdir -p "$MIHOMO_SOURCE_CONFIG"
chmod 700 "$MIHOMO_SOURCE_CONFIG"
new_config="$(mktemp "$MIHOMO_SOURCE_CONFIG/config.yaml.new.XXXXXX")"
backup=""
was_running="0"
trap 'rm -f "$new_config"' EXIT

core="${ENVPILOT_CORE:-}"
if [ -z "$core" ] && [ -r "${ENVPILOT_CONFIG_DIR:-$HOME/.config/envpilot}/core-path" ]; then
    IFS= read -r core < "${ENVPILOT_CONFIG_DIR:-$HOME/.config/envpilot}/core-path" || true
fi
[ -x "$core" ] || mihomo_die 'envpilot-core is required; run envpilot setup-command first'
config_file="${ENVPILOT_CONFIG_FILE:-${ENVPILOT_CONFIG_DIR:-$HOME/.config/envpilot}/config.yaml}"
if [ -n "$import_file" ]; then
    "$core" subscription-import --config "$config_file" --source "$import_file" --target "$new_config"
else
    printf '%s' "$subscription_url" | "$core" protected-download --config "$config_file" --target "$new_config"
fi

[ -s "$new_config" ] || mihomo_die "downloaded subscription config is empty"
if grep -qiE '^[[:space:]]*<(html|!doctype)' "$new_config"; then
    mihomo_die "downloaded content looks like HTML, not a Mihomo configuration"
fi
mihomo_apply_local_config "$new_config"
chmod 600 "$new_config"
"$core" mihomo-validate --config "$config_file" --target "$new_config"

if [ -f "$MIHOMO_SOURCE_CONFIG/config.yaml" ] && cmp -s "$new_config" "$MIHOMO_SOURCE_CONFIG/config.yaml"; then
    if mihomo_runtime_running && ! cmp -s "$new_config" "$MIHOMO_RUNTIME_DIR/config.yaml"; then
        # A different host may already have updated the shared home. Repair
        # only this node and keep a private recovery copy until it is ready.
        rm -f "$new_config"
        if [ -s "$MIHOMO_RUNTIME_DIR/config.yaml" ]; then
            new_config="$(mktemp "${TMPDIR:-/tmp}/envpilot-mihomo-recovery.XXXXXX")"
            cp "$MIHOMO_RUNTIME_DIR/config.yaml" "$new_config"
            backup="$new_config"
        fi
        "$SCRIPT_DIR/stop_mihomo.sh"
        if ! "$SCRIPT_DIR/start_mihomo.sh"; then
            ENVPILOT_MIHOMO_SKIP_SELECTION_SAVE=1 "$SCRIPT_DIR/stop_mihomo.sh" || true
            if [ -n "$backup" ]; then "$SCRIPT_DIR/start_mihomo.sh" --restore-config "$backup" || true; fi
            exit 1
        fi
        printf '[OK] Reloaded the updated shared subscription on this node.\n'
    else
        printf '[OK] Mihomo subscription unchanged.\n'
    fi
    if [ "$save_url" = 1 ]; then mihomo_save_subscription_url "$subscription_url"; fi
    exit 0
fi
if [ -e "$MIHOMO_SOURCE_CONFIG/config.yaml" ]; then
    backup="$MIHOMO_SOURCE_CONFIG/config.yaml.bak.$(date +%Y%m%d%H%M%S)"
    cp -p "$MIHOMO_SOURCE_CONFIG/config.yaml" "$backup"
    printf '[INFO] backup: %s\n' "$backup"
fi
if mihomo_runtime_running; then
    was_running="1"
    "$SCRIPT_DIR/stop_mihomo.sh"
fi
mv "$new_config" "$MIHOMO_SOURCE_CONFIG/config.yaml"
trap - EXIT

if [ "$was_running" = "1" ]; then
    if ! "$SCRIPT_DIR/start_mihomo.sh"; then
        ENVPILOT_MIHOMO_SKIP_SELECTION_SAVE=1 "$SCRIPT_DIR/stop_mihomo.sh" || true
        if [ -n "$backup" ] && [ -f "$backup" ]; then
            cp -p "$backup" "$MIHOMO_SOURCE_CONFIG/config.yaml"
            printf '[WARN] restored previous subscription after restart failure.\n' >&2
            "$SCRIPT_DIR/start_mihomo.sh" || true
        fi
        exit 1
    fi
fi

if [ "$save_url" = 1 ]; then
    mihomo_save_subscription_url "$subscription_url"
fi

printf '[OK] Mihomo subscription updated.\n'
if [ "$save_url" = 1 ]; then
    printf '[OK] subscription source saved at %s (value not displayed).\n' "$MIHOMO_SUBSCRIPTION_FILE"
fi
printf '[OK] View nodes: envpilot mihomo nodes; choose a node: envpilot mihomo select\n'
if [ "$was_running" != 1 ]; then
    printf '[OK] Mihomo is stopped. Run envpilot mihomo start before selecting a node.\n'
fi
printf '[OK] proxy: %s:%s\n' "$MIHOMO_PROXY_HOST" "$MIHOMO_PROXY_PORT"
printf '[OK] API:   %s:%s\n' "$MIHOMO_PROXY_HOST" "$MIHOMO_API_PORT"
