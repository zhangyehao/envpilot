#!/usr/bin/env bash
# Exercise an actual previous platform installation against the selected published release channel.
set -euo pipefail
archive="${1:?previous Linux amd64 package}" old="${2:?previous tag}" new="${3:?new tag}" source="${4:?release source}"
case "$source" in github|gitee) ;; *) exit 2 ;; esac
fixture="$(mktemp -d)"
trap 'rm -rf -- "$fixture"' EXIT
export HOME="$fixture/home" SHELL=/bin/bash PATH=/usr/bin:/bin ENVPILOT_LANG=en
unset XDG_CONFIG_HOME XDG_STATE_HOME ENVPILOT_CORE ENVPILOT_CONFIG_DIR ENVPILOT_CONFIG_FILE ENVPILOT_RELEASE_SOURCE ENVPILOT_ROOT ENVPILOT_MODE EP_PREFIX EP_MODE
mkdir -p "$HOME/.config/envpilot" "$fixture/caller"
tar -xzf "$archive" -C "$fixture"
package="$fixture/envpilot-${old#v}"
config="$HOME/.config/envpilot/config.yaml"
cat > "$config" <<YAML
# preserve this preference
version: 1
language: en
install:
  release_source: $source
updates:
  interval_days: 7
  auto_apply: false
YAML
# 0.6.0 wrote notify: false by default; an explicit preference must survive
# the new default, even while the rest of the schema is being filled in.
case "$old" in
    v0.[0-5].*) ;;
    *) printf '  notify: false\n' >> "$config" ;;
esac
bash "$package/envpilot.sh" setup-command --yes --non-interactive
export PATH="$HOME/.local/bin:$PATH"
cd "$fixture/caller"
test "$(envpilot version)" = "envpilot ${old#v}"
envpilot self-update --yes --non-interactive
test "$(envpilot version)" = "envpilot ${new#v}"
envpilot config validate
cp "$config" "$fixture/after-migration.yaml"
envpilot config validate
cmp "$fixture/after-migration.yaml" "$config"
history="$(envpilot updates history --component envpilot --json)"
python3 - "$history" "${old#v}" "${new#v}" <<'PY'
import json
import sys
events = json.loads(sys.argv[1])
assert any(e["before"] == sys.argv[2] and e["after"] == sys.argv[3] and e["status"] == "updated" for e in events), events
PY
grep -Eq '^[[:space:]]+network: +inherit' "$config"
case "$new" in
    v0.[0-6].*) ;;
    *) grep -Eq '^[[:space:]]+alert_after_windows: +3([[:space:]]|$)' "$config" ;;
esac
case "$old" in
    v0.[0-5].*) ;;
    *) grep -Eq '^[[:space:]]+notify: +false([[:space:]]|$)' "$config" ;;
esac
grep -Fqx '# preserve this preference' "$config"
case "$new" in
    v0.[0-7].*) ;;
    *)
        grep -Eq '^[[:space:]]+probe_mode: +full([[:space:]]|$)' "$config"
        grep -Eq '^[[:space:]]+full_probe_interval_days: +7([[:space:]]|$)' "$config" ;;
esac
grep -Eq 'interval_days: +7([[:space:]]|$)' "$config"
grep -Eq "release_source: +$source([[:space:]]|$)" "$config"
echo "Verified $source platform self-update $old -> $new"
