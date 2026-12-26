#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=templates/mihomo_common.sh
. "$SCRIPT_DIR/mihomo_common.sh"
mihomo_init_runtime

mihomo_command_exists curl || mihomo_die "curl is required for Mihomo health checks"
if [ "${1:-}" = --restore-config ]; then
    source_config="${2:?missing previous node configuration}"
    MIHOMO_SOURCE_BIN="${3:-$MIHOMO_SOURCE_BIN}"
else
    source_config="$MIHOMO_SOURCE_CONFIG/config.yaml"
fi
[ -x "$MIHOMO_SOURCE_BIN" ] || mihomo_die "mihomo executable not found: $MIHOMO_SOURCE_BIN"
[ -s "$source_config" ] || mihomo_die "mihomo config not found: $source_config"

if ! mihomo_acquire_start_lock; then
    if mihomo_runtime_running && mihomo_api_healthy; then
        [ "${MIHOMO_QUIET_START:-0}" = "1" ] || printf '[OK] mihomo is already starting or healthy.\n'
        exit 0
    fi
    mihomo_die "another Mihomo start is in progress and did not become healthy within ${MIHOMO_START_LOCK_TIMEOUT:-${MIHOMO_STARTUP_TIMEOUT:-30}}s"
fi

if mihomo_runtime_running; then
    if mihomo_api_healthy; then
        if [ "${MIHOMO_QUIET_START:-0}" != "1" ]; then
            printf '[OK] mihomo is already running and healthy.\n'
            pgrep -u "$(id -u)" -f "$(mihomo_runtime_pattern)" || true
            printf '[OK] proxy: %s:%s\n' "$MIHOMO_PROXY_HOST" "$MIHOMO_PROXY_PORT"
            printf '[OK] API:   %s:%s\n' "$MIHOMO_PROXY_HOST" "$MIHOMO_API_PORT"
        fi
        exit 0
    fi

    printf '[WARN] mihomo process exists but its API health check failed.\n' >&2
    pgrep -u "$(id -u)" -f "$(mihomo_runtime_pattern)" >&2 || true
    if [ "${MIHOMO_FORCE_RESTART:-0}" != "1" ]; then
        mihomo_die "run envpilot mihomo stop first, or set MIHOMO_FORCE_RESTART=1"
    fi
    "$SCRIPT_DIR/stop_mihomo.sh"
fi

if mihomo_port_reachable "$MIHOMO_PROXY_PORT"; then
    mihomo_die "proxy port $MIHOMO_PROXY_HOST:$MIHOMO_PROXY_PORT is already in use"
fi
if mihomo_port_reachable "$MIHOMO_API_PORT"; then
    mihomo_die "API port $MIHOMO_PROXY_HOST:$MIHOMO_API_PORT is already in use"
fi

case "$MIHOMO_RUNTIME_DIR" in
    /tmp/*_mihomo_*) ;;
    *) mihomo_die "unsafe runtime directory: $MIHOMO_RUNTIME_DIR" ;;
esac
rm -rf -- "$MIHOMO_RUNTIME_DIR"
mkdir -m 700 "$MIHOMO_RUNTIME_DIR"

# Preserve auxiliary provider files without copying subscription references,
# stale backups, or files that could overwrite the engine, log or PID file.
shopt -s dotglob nullglob
for resource in "$MIHOMO_SOURCE_CONFIG"/*; do
    case "${resource##*/}" in
        mihomo|mihomo.log|mihomo.pid|cache.db*|config.yaml|config.yaml.*|subscription.url*) continue ;;
    esac
    [ "$resource" != "$MIHOMO_SUBSCRIPTION_FILE" ] && [ "$resource" != "${ENVPILOT_SUBSCRIPTION_FILE:-}" ] || continue
    cp -a "$resource" "$MIHOMO_RUNTIME_DIR/"
done
shopt -u dotglob nullglob
cp "$MIHOMO_SOURCE_BIN" "$MIHOMO_RUNTIME_BIN"
chmod 755 "$MIHOMO_RUNTIME_BIN"
cp -- "$source_config" "$MIHOMO_RUNTIME_DIR/config.yaml"
mihomo_apply_local_config "$MIHOMO_RUNTIME_DIR/config.yaml"

nohup "$MIHOMO_RUNTIME_BIN" \
    -d "$MIHOMO_RUNTIME_DIR" \
    >"$MIHOMO_RUNTIME_LOG" 2>&1 &
mihomo_pid=$!
printf '%s\n' "$mihomo_pid" > "$MIHOMO_PID_FILE"

count=0
while [ "$count" -lt "$MIHOMO_STARTUP_TIMEOUT" ]; do
    if ! kill -0 "$mihomo_pid" 2>/dev/null; then
        printf '[ERROR] mihomo exited during startup.\n' >&2
        printf '[ERROR] Log: %s\n' "$MIHOMO_RUNTIME_LOG" >&2
        exit 1
    fi
    if mihomo_api_healthy && mihomo_port_reachable "$MIHOMO_PROXY_PORT"; then
        if mihomo_core_path >/dev/null 2>&1; then
            mihomo_core_control selection-restore || printf '[WARN] Could not restore saved Mihomo selections; run envpilot mihomo select.\n' >&2
        fi
        if [ "${MIHOMO_QUIET_START:-0}" != "1" ]; then
            printf '[OK] mihomo is ready. PID=%s\n' "$mihomo_pid"
            printf '[OK] runtime: %s\n' "$MIHOMO_RUNTIME_DIR"
            printf '[OK] log:     %s\n' "$MIHOMO_RUNTIME_LOG"
            printf '[OK] proxy:   %s:%s\n' "$MIHOMO_PROXY_HOST" "$MIHOMO_PROXY_PORT"
            printf '[OK] API:     %s:%s\n' "$MIHOMO_PROXY_HOST" "$MIHOMO_API_PORT"
        fi
        exit 0
    fi
    sleep 1
    count=$((count + 1))
done

printf '[ERROR] mihomo process exists, but API %s:%s was not ready within %ss.\n' \
    "$MIHOMO_PROXY_HOST" "$MIHOMO_API_PORT" "$MIHOMO_STARTUP_TIMEOUT" >&2
printf '[ERROR] Log: %s\n' "$MIHOMO_RUNTIME_LOG" >&2
exit 1
