# Sourced by BASH_ENV only for EnvPilot's scheduled component installers.
# On this host Bash reads BASH_ENV before it sets the script arguments.
_prepare_managed_update() {
    local arg component peer core latest peer_version record
    local -a invocation=()
    while IFS= read -r -d '' arg; do invocation+=("$arg"); done < "/proc/$$/cmdline"
    [[ ${invocation[1]##*/} == envpilot.sh && ${invocation[2]:-} == update ]] || return 0
    component=${invocation[3]:-}
    case "$component" in
        conda) peer=mamba ;;
        mamba) peer=conda ;;
        mihomo) _stage_mihomo "${invocation[@]:1}"; exit $? ;;
        *) return 0 ;;
    esac

    # Bare package names can be satisfied by the already installed version.
    # Constrain this solve only and keep the other base tool at least as new.
    core=$(cat "$ENVPILOT_CONFIG_DIR/core-path") || return 1
    latest=$("$core" latest-component --target "$component") || return 1
    [[ $latest =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || return 1
    local constraint="$component==$latest"
    for record in "$HOME/software/miniconda3/conda-meta/$peer"-[0-9]*.json; do
        [[ -f $record ]] || continue
        peer_version=${record##*/}
        peer_version=${peer_version#*-}
        peer_version=${peer_version%%-*}
        constraint+="&$peer>=$peer_version"
    done
    export CONDA_PINNED_PACKAGES="${CONDA_PINNED_PACKAGES:+$CONDA_PINNED_PACKAGES&}$constraint"
}

# The installer stops the running proxy before downloading. Stage and verify
# the official linux/amd64-compatible release first, then use its local input.
_stage_mihomo() (
    set -eo pipefail
    local core jq port work metadata tag file digest result=0 running=0
    core=$(cat "$ENVPILOT_CONFIG_DIR/core-path")
    jq="$ENVPILOT_CONFIG_DIR/updates/python-tools/jq"
    port=$("$core" show | "$jq" -er '.config.mihomo.proxy_port | tonumber')
    work=$(mktemp -d "${TMPDIR:-/tmp}/envpilot-stage.XXXXXXXX")
    trap 'rm -f -- "$work/release.json" "$work/${file:-unused}"; rmdir -- "$work"' EXIT
    fetch_release() {
        local -a opts=(-fsSL --proto '=https' --retry 1 --connect-timeout 10 --max-time 150 -o "$2")
        curl "${opts[@]}" -x "http://127.0.0.1:$port" --noproxy '' "$1" ||
            curl "${opts[@]}" --noproxy '*' "$1"
    }
    metadata="$work/release.json"
    fetch_release https://api.github.com/repos/MetaCubeX/mihomo/releases/latest "$metadata"
    tag=$("$jq" -er 'select(.draft == false and .prerelease == false) | .tag_name' "$metadata")
    [[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
    file="mihomo-linux-amd64-compatible-$tag.gz"
    digest=$("$jq" -er --arg name "$file" '.assets[] | select(.name == $name) | .digest' "$metadata")
    [[ $digest =~ ^sha256:[a-f0-9]{64}$ ]]
    fetch_release "https://github.com/MetaCubeX/mihomo/releases/download/$tag/$file" "$work/$file"
    printf '%s  %s\n' "${digest#sha256:}" "$work/$file" | sha256sum -c -
    gzip -t "$work/$file"
    if pgrep -u "$(id -u)" -x mihomo >/dev/null; then running=1; fi
    unset BASH_ENV
    /bin/bash "$@" --mode offline --asset-path "$work/$file" || result=$?
    if (( running )) && ! pgrep -u "$(id -u)" -x mihomo >/dev/null; then
        "$HOME/.local/bin/envpilot" mihomo start || result=1
    fi
    exit "$result"
)

if [[ ${ENVPILOT_UPDATE_ORIGIN:-} == automatic ]]; then
    _prepare_managed_update
    if [[ $? -ne 0 ]]; then exit 1; fi
fi
unset -f _prepare_managed_update _stage_mihomo
