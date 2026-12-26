#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
fixture="$(mktemp -d)"
trap 'rm -rf "$fixture"' EXIT
export HOME="$fixture/home"
export ENVPILOT_ROOT="$ROOT"
mkdir -p "$HOME"
. "$ROOT/lib/common.sh"
. "$ROOT/lib/shell.sh"
ep_init
echo '[TEST] command setup preserves profiles and refuses unrelated commands'
printf 'keep profile\n' > "$HOME/.bashrc"
mkdir -p "$HOME/.local/bin"
printf 'foreign command\n' > "$HOME/.local/bin/envpilot"
if ep_setup_command; then exit 1; fi
grep -qx 'foreign command' "$HOME/.local/bin/envpilot"
rm "$HOME/.local/bin/envpilot"
ep_setup_command
grep -qx 'keep profile' "$HOME/.bashrc"

echo '[TEST] launcher forwards cwd, spaced arguments, exit codes and relocated registration'
repo="$fixture/repo with spaces"
mkdir -p "$repo/lib" "$repo/templates" "$fixture/caller"
cp "$ROOT/templates/envpilot-command.sh" "$repo/templates/"
touch "$repo/lib/common.sh"
cat > "$repo/envpilot.sh" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$PWD" "$@"
exit 23
EOF
ENVPILOT_ROOT="$repo" ep_setup_command
printf '%s\n' "$ROOT" > "$HOME/.config/envpilot/repo-root"
status=0
(cd "$fixture/caller"; bash "$HOME/.local/bin/envpilot" 'a b' '*.txt') > "$fixture/output" || status=$?
[ "$status" = 23 ]
[ "$(sed -n '1p' "$fixture/output")" = "$fixture/caller" ]
[ "$(sed -n '2p' "$fixture/output")" = 'a b' ]
[ "$(sed -n '3p' "$fixture/output")" = '*.txt' ]
mv "$repo" "$fixture/moved repo"
if bash "$HOME/.local/bin/envpilot" help; then exit 1; fi
ENVPILOT_ROOT="$fixture/moved repo" ep_setup_command
status=0
bash "$HOME/.local/bin/envpilot" help > /dev/null || status=$?
[ "$status" = 23 ]

if [ "$(uname -s)" != Linux ]; then
    echo '[TEST] real restart PID/socket integration requires Linux'
    exit 0
fi
echo '[TEST] restart replaces the matching Desktop server and preserves unrelated servers'
source_dir="$fixture/source"
runtime="/tmp/envpilot-restart-test-$$"
mkdir -p "$source_dir"
export CODEX_HOME="$HOME/.codex" ENVPILOT_CODEX_SOURCE_BIN="$source_dir"
export ENVPILOT_CODEX_RUNTIME_DIR="$runtime" ENVPILOT_CODEX_REMOTE_READY_TIMEOUT=5
ENVPILOT_TEST_PYTHON="$(command -v python3)"
export ENVPILOT_TEST_PYTHON
export ENVPILOT_CORE="${ENVPILOT_TEST_REAL_CORE:-$ROOT/bin/envpilot-core}"
export ENVPILOT_TEST_SERVER="$ROOT/tests/fake-codex-server.py"
cat > "$source_dir/codex" <<'EOF'
#!/usr/bin/env bash
if [ "${1:-}" = --version ]; then echo "codex-cli ${FAKE_CODEX_VERSION:-0.153.0}"; exit 0; fi
if [ "${2:-}" = daemon ]; then exit 2; fi
exec -a codex "$ENVPILOT_TEST_PYTHON" "$ENVPILOT_TEST_SERVER" app-server --listen unix://
EOF

chmod 700 "$source_dir/codex"
manager="$ROOT/templates/codex-remote.sh"
external=""
unknown=""
cleanup_servers() {
    local child
    bash "$manager" stop >/dev/null 2>&1 || true
    for child in "$external" "$unknown"; do
        if [ -n "$child" ]; then
            kill "$child" 2>/dev/null || true
            wait "$child" 2>/dev/null || true
        fi
    done
    rm -rf "$fixture" "$runtime"
}
trap cleanup_servers EXIT
bash "$manager" ready
pid_file="$CODEX_HOME/app-server-control/envpilot-app-server.pid"
old="$(cat "$pid_file")"
bash "$manager" restart
new="$(cat "$pid_file")"
[ "$old" != "$new" ]
kill -0 "$new"
if ps -p "$old" -o args= | grep -q 'app-server.*--listen'; then exit 1; fi
bash "$manager" stop
"$source_dir/codex" app-server --listen unix:// &
external=$!
sleep 1
bash "$manager" restart
wait "$external" 2>/dev/null || true
if kill -0 "$external" 2>/dev/null; then exit 1; fi
[ -s "$pid_file" ]
other_home="$fixture/other-codex"
CODEX_HOME="$other_home" "$source_dir/codex" app-server --listen unix:// &
external=$!
sleep 1
bash "$manager" restart
kill -0 "$external"
bash "$manager" stop
kill -0 "$external"
bash "$manager" ready
rm -f "$pid_file" "$pid_file.identity"
bash "$manager" stop
if ENVPILOT_CODEX_REMOTE_QUIET=1 bash "$manager" running; then exit 1; fi
# Two simultaneous requests serialize and leave one healthy instance.
export FAKE_CODEX_STARTS="$fixture/starts"
"$ENVPILOT_TEST_PYTHON" - "$CODEX_HOME/app-server-control/.envpilot-app-server-start.lock.flock" "$fixture" <<'PY' &
import fcntl, pathlib, sys, time
gate = pathlib.Path(sys.argv[2])
with open(sys.argv[1], "a") as lock:
    fcntl.flock(lock, fcntl.LOCK_EX)
    (gate / "lock-held").touch()
    for _ in range(100):
        if (gate / "unlock").exists():
            break
        time.sleep(0.05)
PY
gate_pid=$!
for _ in {1..100}; do [ -e "$fixture/lock-held" ] && break; sleep 0.05; done
[ -e "$fixture/lock-held" ]
bash "$manager" ready >"$fixture/ready-first.log" 2>&1 &
first=$!
bash "$manager" ready >"$fixture/ready-second.log" 2>&1 &
second=$!
sleep 0.4
[ ! -e "$FAKE_CODEX_STARTS" ]
touch "$fixture/unlock"
wait "$gate_pid"
wait "$first"
wait "$second"
[ "$(wc -l < "$FAKE_CODEX_STARTS")" -eq 1 ] || { cat "$fixture"/ready-*.log >&2; exit 1; }
[ "$(cat "$FAKE_CODEX_STARTS")" = "$(cat "$pid_file")" ]
unset FAKE_CODEX_STARTS
assert_no_daemon_lock_fd() {
    local pid fd lock="$CODEX_HOME/app-server-control/.envpilot-app-server-start.lock.flock"
    pid="$(cat "$pid_file")"
    for fd in "/proc/$pid"/fd/*; do
        [ "$(readlink "$fd" 2>/dev/null || true)" != "$lock" ] || { echo "Daemon inherited lifecycle lock" >&2; return 1; }
    done
}
assert_no_daemon_lock_fd
bash "$manager" running
echo '[TEST] updates invalidate runtime and restart repairs a corrupt cache'
before="$(cat "$pid_file")"
sed 's/0.153.0/0.154.0/g' "$source_dir/codex" > "$source_dir/codex.new"
mv "$source_dir/codex.new" "$source_dir/codex"
chmod 700 "$source_dir/codex"
export FAKE_CODEX_VERSION=0.154.0
echo '[TEST] external upgrade is detected without a pending marker'
test ! -e "$runtime/.pending-switch"
drift=0
bash "$manager" verify-if-running || drift=$?
[ "$drift" = 76 ]
echo '[TEST] updating prepares a generation but keeps active/unknown tasks on the previous runtime'
original_gen="$(readlink "$runtime/current")"
for state in active unknown; do
    printf '%s\n' "$state" > "$CODEX_HOME/app-server-control/test-activity"
    ret=0
    bash "$manager" reconcile || ret=$?
    [ "$ret" = 75 ]
    [ "$(cat "$pid_file")" = "$before" ]
    [ "$(readlink "$runtime/current")" = "$original_gen" ]
    [ -s "$runtime/.pending-switch" ]
done
printf 'idle\n' > "$CODEX_HOME/app-server-control/test-activity"
bash "$manager" reconcile
test ! -f "$runtime/.pending-switch"
[ "$(cat "$pid_file")" != "$before" ]
[ "$("$runtime/current/bin/codex" --version)" = 'codex-cli 0.154.0' ]
before="$(cat "$pid_file")"
printf '#!/bin/sh\nexit 1\n' > "$runtime/current/bin/codex"
bash "$manager" restart
[ "$(cat "$pid_file")" != "$before" ]
[ "$("$runtime/current/bin/codex" --version)" = 'codex-cli 0.154.0' ]
echo '[TEST] a staged executable failing app-server startup rolls back the actual serving binary'
cp "$source_dir/codex" "$fixture/healthy-codex"
good_generation="$(readlink "$runtime/current")"
cat > "$source_dir/codex" <<'EOF'
#!/usr/bin/env bash
if [ "${1:-}" = --version ]; then echo 'codex-cli 0.155.0'; exit 0; fi
exit 1
EOF
chmod 700 "$source_dir/codex"
if bash "$manager" update; then exit 1; fi
[ "$(readlink "$runtime/current")" = "$good_generation" ]
[ "$("$ENVPILOT_CORE" probe --socket "$CODEX_HOME/app-server-control/app-server-control.sock" --format version)" = '0.154.0' ]
cp "$fixture/healthy-codex" "$source_dir/codex"
bash "$manager" reconcile
echo '[TEST] an invalid new source preserves the healthy running server'
mkdir -p "$fixture/bad-source"
printf '#!/bin/sh\nexit 1\n' > "$fixture/bad-source/codex"
chmod 700 "$fixture/bad-source/codex"
before="$(cat "$pid_file")"
if ENVPILOT_CODEX_SOURCE_BIN="$fixture/bad-source" bash "$manager" restart; then exit 1; fi
kill -0 "$before"
[ "$(cat "$pid_file")" = "$before" ]
bash "$manager" stop
echo '[TEST] reconciling after an intentional stop leaves the service stopped'
bash "$manager" reconcile
test ! -e "$pid_file"
if bash "$manager" running; then exit 1; fi
echo '[TEST] cron discovers the actual listener without ss, wide ps or a PID file'
cron_tools="$fixture/cron-bin"
mkdir "$cron_tools"
for tool in awk bash basename cat chmod date dirname env grep head hostname id mkdir mv nohup readlink rm sed sleep stat timeout tr uname; do
    ln -s "$(command -v "$tool")" "$cron_tools/$tool"
done
cat > "$cron_tools/ps" <<'EOF'
#!/bin/bash
case "$*" in
    *args=*) printf '%s\n' '  1 /very/long/truncated/path/to/the/process' ;;
    *) exec /bin/ps "$@" ;;
esac
EOF
chmod 700 "$cron_tools/ps"
cron_manager() {
    env -i HOME="$HOME" PATH="$cron_tools" CODEX_HOME="$CODEX_HOME" ENVPILOT_LANG=en \
        ENVPILOT_CODEX_SOURCE_BIN="$source_dir" ENVPILOT_CODEX_RUNTIME_DIR="$runtime" \
        ENVPILOT_CORE="$ENVPILOT_CORE" ENVPILOT_CODEX_REMOTE_READY_TIMEOUT=5 \
        ENVPILOT_TEST_PYTHON="$ENVPILOT_TEST_PYTHON" ENVPILOT_TEST_SERVER="$ENVPILOT_TEST_SERVER" \
        FAKE_CODEX_VERSION="$FAKE_CODEX_VERSION" FAKE_CODEX_SOCKET_SYMLINK=relative \
        bash "$manager" "$@"
}
long_binary="$fixture/$(printf '%150s' '' | tr ' ' a)/codex"
FAKE_CODEX_SOCKET_SYMLINK=relative bash -c 'exec -a "$1" "$2" "$3" app-server --listen unix://' \
    _ "$long_binary" "$ENVPILOT_TEST_PYTHON" "$ENVPILOT_TEST_SERVER" &
unknown=$!
for _ in {1..100}; do
    if [ -S "$CODEX_HOME/app-server-control/app-server-control.sock" ]; then break; fi
    sleep 0.05
done
cron_manager running
cron_manager status > "$fixture/cron-status"
grep -F "matching Desktop/SSH PID $unknown" "$fixture/cron-status"
grep -F "Control socket handshake version: $FAKE_CODEX_VERSION" "$fixture/cron-status"
ret=0
cron_manager verify-if-running || ret=$?
[ "$ret" = 76 ]
cron_manager reconcile
wait "$unknown" 2>/dev/null || true
unknown=""
cron_manager verify-if-running
cron_manager stop
kill -0 "$external"
echo '[TEST] socket symlinks are resolved for readiness, ownership and lifecycle'
for link_mode in absolute relative; do
    export FAKE_CODEX_SOCKET_SYMLINK="$link_mode"
    bash "$manager" ready
    socket="$CODEX_HOME/app-server-control/app-server-control.sock"
    test -L "$socket"
    bash "$manager" status | grep -F 'socket: READY' >/dev/null
    before="$(cat "$pid_file")"
    bash "$manager" ready
    [ "$(cat "$pid_file")" = "$before" ]
    bash "$manager" restart
    [ "$(cat "$pid_file")" != "$before" ]
    # Desktop-like ownership discovery must work without envpilot's PID files.
    rm -f "$pid_file" "$pid_file.identity"
    bash "$manager" stop
    test ! -L "$socket"
    bash "$manager" ready
    bash "$manager" stop
    # A dangling public alias is stale; removing it must not touch its target.
    ln -s "$fixture/missing-$link_mode" "$socket"
    bash "$manager" ready
    bash "$manager" stop
done
echo '[TEST] an unidentified live symlink socket is preserved'
CODEX_HOME="$CODEX_HOME" "$ENVPILOT_TEST_PYTHON" "$ENVPILOT_TEST_SERVER" &
unknown=$!
sleep 1
if bash "$manager" restart; then kill "$unknown"; exit 1; fi
kill -0 "$unknown"
test -L "$socket"
"$ENVPILOT_CORE" probe --socket "$socket" >/dev/null
kill "$unknown"
wait "$unknown" 2>/dev/null || true
unknown=""
unset FAKE_CODEX_SOCKET_SYMLINK
echo '[TEST] a Codex process with another home cannot be stopped through a shared socket alias'
selected_home="$CODEX_HOME"
CODEX_HOME="$other_home" FAKE_CODEX_SOCKET_HOME="$selected_home" "$source_dir/codex" app-server --listen unix:// &
unknown=$!
sleep 1
if bash "$manager" stop; then exit 1; fi
if bash "$manager" restart; then exit 1; fi
kill -0 "$unknown"
kill "$unknown"
wait "$unknown" 2>/dev/null || true
unknown=""
echo '[TEST] native lifecycle adapter is used when its fixed path matches the runtime'
export FAKE_NATIVE_STATE="$fixture/native"
mkdir -p "$CODEX_HOME/packages/standalone/current"
ln -s "$runtime/current/bin/codex" "$CODEX_HOME/packages/standalone/current/codex"
cat > "$source_dir/codex" <<'EOF'
#!/usr/bin/env bash
if [ "${1:-}" = --version ]; then echo 'codex-cli 0.154.0'; exit 0; fi
if [ "${2:-}" = daemon ]; then
    case "${3:-}" in
        --help) echo 'start stop restart version'; exit 0 ;;
        start)
            echo start >> "$FAKE_NATIVE_STATE.calls"
            nohup "$0" app-server --listen unix:// >/dev/null 2>&1 < /dev/null &
            echo "$!" > "$FAKE_NATIVE_STATE.pid"
            exit 0 ;;
        stop)
            echo stop >> "$FAKE_NATIVE_STATE.calls"
            if [ -f "$FAKE_NATIVE_STATE.pid" ]; then kill -TERM "$(cat "$FAKE_NATIVE_STATE.pid")" 2>/dev/null || true; fi
            exit 0 ;;
    esac
fi
exec -a codex "$ENVPILOT_TEST_PYTHON" "$ENVPILOT_TEST_SERVER" app-server --listen unix://
EOF
chmod 700 "$source_dir/codex"
bash "$manager" ready
assert_no_daemon_lock_fd
bash "$manager" restart
bash "$manager" stop
grep -q '^start$' "$FAKE_NATIVE_STATE.calls"
grep -q '^stop$' "$FAKE_NATIVE_STATE.calls"
test ! -d "$CODEX_HOME/app-server-control/.envpilot-app-server-start.lock"
