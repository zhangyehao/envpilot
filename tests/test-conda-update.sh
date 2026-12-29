#!/usr/bin/env bash
set -euo pipefail
case "$(uname -s)" in Linux|Darwin) ;; *) exit 0 ;; esac
echo '[TEST] Conda/Mamba base transactions verify both versions and distinguish conflicts from failures'
root="$(cd "${BASH_SOURCE[0]%/*}/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
export HOME="$tmp" ENVPILOT_CONFIG_DIR="$tmp/cfg" ENVPILOT_MAINTENANCE_ROUTE=direct
export CONDA_PINNED_PACKAGES='python=3.11' CONDA_SOLVER=bad-inherited-solver PYTHONPATH=bad-python
export ENVPILOT_LANG=en
base="$tmp/chosen base"
mkdir -p "$base/bin" "$base/conda-meta" "$tmp/cfg" "$tmp/miniconda3/bin"
printf 'version: 1\nconda:\n  prefix: "%s"\n' "$base" > "$tmp/cfg/config.yaml"
printf 'channels: [local]\n' > "$tmp/.condarc"
cp "$tmp/.condarc" "$tmp/original"
touch "$base/conda-meta/jsonpatch-1.33-py_0.json" "$base/conda-meta/jsonpointer-3.0.0-py_0.json"
printf '25.1.0\n' > "$tmp/conda"
printf '1.5.12\n' > "$tmp/mamba"
cat > "$base/bin/mamba" <<'EOF'
#!/usr/bin/env bash
case "$SCENARIO" in
    bad_version) echo 'conda 25.1.0'; exit 0 ;;
    bad_exit) echo '2.8.0'; exit 52 ;;
esac
printf 'mamba %s\nconda %s\n' "$(cat "$HOME/mamba")" "$(cat "$HOME/conda")"
EOF
cat > "$base/bin/conda" <<'EOF'
#!/usr/bin/env bash
set -eu
test -z "${CONDA_SOLVER-}${PYTHONPATH-}"
test "$CONDA_PINNED_PACKAGES" = python=3.11
test "$CONDARC" = "$HOME/.condarc"
case "$1" in
    --version) printf 'conda %s\n' "$(cat "$HOME/conda")"; exit 0 ;;
    info)
        if [ "$SCENARIO" = pre_plugin ] || { [ "$SCENARIO" = plugin ] && [ -f "$HOME/applied" ]; }; then
            echo 'Error while loading conda entry point: conda-anaconda-telemetry (cannot import name private-value)' >&2
        fi
        printf '{"conda_version":"%s"}\n' "$(cat "$HOME/conda")"; exit 0 ;;
    install) printf '%s\n' "$*" >> "$HOME/log" ;;
    *) exit 91 ;;
esac
case "$SCENARIO" in
    conflict) echo '{"exception_name":"LibMambaUnsatisfiableError","error":"private-value"}'; exit 1 ;;
    missing) echo '{"exception_name":"PackagesNotFoundError"}'; exit 1 ;;
    noop) echo '{"success":true}'; exit 0 ;;
    network) echo '{"exception_name":"CondaHTTPError","error":"private-value"}'; exit 1 ;;
    invalid_json) echo 'private-value'; exit 0 ;;
    unknown) echo '{"exception_name":"private-value","error":"private-value"}'; exit 1 ;;
esac
build=py_0
if [[ "$*" != *--dry-run* ]]; then
    touch "$HOME/applied"
    case "$SCENARIO" in
        failure) echo private-value >&2; exit 39 ;;
        unchanged) ;;
        downgrade) echo 1.4.0 > "$HOME/mamba" ;;
        *) echo 2.10.0 > "$HOME/mamba"; echo 26.3.0 > "$HOME/conda" ;;
    esac
elif [[ "$SCENARIO" = drift && "$*" = *--use-index-cache* ]]; then
    build=py_1
fi
printf '{"success":true,"actions":{"LINK":[{"name":"mamba","version":"2.10.0","build_string":"%s","channel":"private-value"},{"name":"conda","version":"26.3.0","build_string":"py_0"}],"UNLINK":[{"name":"mamba","version":"1.5.12"},{"name":"conda","version":"25.1.0"}]}}\n' "$build"
EOF
chmod +x "$base/bin/conda" "$base/bin/mamba"
cat > "$tmp/miniconda3/bin/conda" <<'EOF'
#!/usr/bin/env bash
touch "$HOME/wrong-base"
exit 98
EOF
chmod +x "$tmp/miniconda3/bin/conda"

run_case() {
    local code=0
    rm -f "$tmp/applied"
    printf '25.1.0\n' > "$tmp/conda"
    printf '1.5.12\n' > "$tmp/mamba"
    SCENARIO="$1" ENVPILOT_UPDATE_ORIGIN="${5:-manual}" bash "$root/envpilot.sh" update "$2" --yes --non-interactive > "$tmp/output" 2>&1 || code=$?
    if [ "$code" != "$3" ] || ! grep -Fq "$4" "$tmp/output" || grep -q private-value "$tmp/output"; then
        cat "$tmp/output" >&2
        echo "Unexpected result for $1: exit $code" >&2
        exit 1
    fi
    cmp "$tmp/original" "$tmp/.condarc"
    test ! -e "$tmp/wrong-base"
    if [ "$code" = 79 ]; then
        "${PYTHON_BIN:-python3}" - "$tmp/cfg/install-report.json" "$2" <<'PY'
import json, pathlib, sys
body = pathlib.Path(sys.argv[1]).read_text()
assert "private-value" not in body
report = json.loads(body)
assert report["finished_at"] and len(report["events"]) == 1
event = report["events"][0]
assert event["component"] == sys.argv[2] and event["status"] == "failed" and "79" in event["message"]
PY
    fi
}
run_case conflict mamba 0 E_CONDA_CONSTRAINTS
run_case conflict mamba 77 E_CONDA_CONSTRAINTS automatic
run_case missing conda 82 E_CONDA_NO_CANDIDATE automatic
run_case noop mamba 0 E_CONDA_NO_CANDIDATE
run_case network conda 79 E_CONDA_PLAN automatic
grep -Eq 'preview: http .*exit 1, .*peer: check_only' "$tmp/output"
run_case invalid_json conda 79 E_CONDA_PLAN
run_case unknown conda 79 E_CONDA_PLAN
run_case bad_version mamba 81 E_CONDA_VERIFY
run_case bad_exit mamba 81 E_CONDA_VERIFY
run_case drift mamba 79 E_CONDA_PLAN
grep -Eq 'recheck: plan_changed .*exit 0,' "$tmp/output"
test ! -e "$tmp/applied"
run_case pre_plugin mamba 84 E_CONDA_PLUGIN
test ! -e "$tmp/applied"
run_case failure mamba 80 E_CONDA_APPLY
test -e "$tmp/applied"
run_case unchanged mamba 81 E_CONDA_VERIFY
run_case downgrade mamba 81 E_CONDA_VERIFY
run_case plugin conda 84 E_CONDA_PLUGIN
run_case restricted mamba 83 E_CONDA_BASE_CHANGE automatic
test ! -e "$tmp/applied"
grep -Fq 'conda==25.1.0' "$tmp/log"
run_case success mamba 0 '1.5.12 -> 2.10.0'
grep -Fq 'install -n base -y --json mamba>1.5.12 jsonpatch>=1.33 jsonpointer>=3.0.0 conda>=25.1.0 --dry-run' "$tmp/log"
grep -Fq 'install -n base -y --json mamba=2.10.0=py_0' "$tmp/log"
test "$(cat "$tmp/conda")" = 26.3.0
test "$(cat "$tmp/mamba")" = 2.10.0
"${PYTHON_BIN:-python3}" - "$tmp/cfg/updates/history" <<'PY'
import json, pathlib, sys
history = [json.loads(p.read_text()) for p in pathlib.Path(sys.argv[1]).glob("event-*.json")]
assert "private-value" not in json.dumps(history)
assert {e["component"] for e in history if e["status"] == "updated"} == {"conda", "mamba"}, history
assert sum(e["status"] == "updated" for e in history) == 2, history
assert any(e["status"] == "blocked" and e["error_code"] == "E_CONDA_CONSTRAINTS" for e in history)
assert any(e["status"] == "failed" and e["error_code"] == "E_CONDA_APPLY" for e in history)
last = [e["diagnostics"][-1] for e in history]
observations = {(d["stage"], d["reason"], d.get("exit_code")) for d in last}
assert {
    ("preview", "http", 1), ("preview", "other", 1), ("preview", "invalid_json", 0),
    ("preview", "constraints", 1), ("recheck", "plan_changed", 0), ("apply", "exit", 39),
    ("verify", "version_mismatch", 0), ("plugins", "plugin", 0), ("verify_plugins", "plugin", 0),
} <= observations, observations
assert all(d["duration_ms"] >= 0 for d in last)
assert any(d.get("peer_policy") == "check_only" and d["reason"] == "http" and d["timeout_ms"] > 0 for d in last)
assert any(d.get("peer_policy") == "manual" and d["reason"] == "plan_changed" for d in last)
assert any(e["origin"] == "automatic" and e["status"] == "blocked" and e["error_code"] == "E_CONDA_CONSTRAINTS" for e in history)
updated = next(e for e in history if e["component"] == "mamba" and e["status"] == "updated")
steps = [d["stage"] for d in updated["diagnostics"]]
assert steps.index("preview") < steps.index("plugins") < steps.index("recheck") < steps.index("apply") < steps.index("verify_plugins")
PY
