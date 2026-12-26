#!/usr/bin/env bash

EP_LEGACY_MINICONDA_VERSION="${EP_LEGACY_MINICONDA_VERSION:-py312_24.11.1-0}"
EP_LEGACY_ANACONDA_VERSION="${EP_LEGACY_ANACONDA_VERSION:-2025.06-1}"
EP_MAMBA_MIN_CONDA_VERSION="${EP_MAMBA_MIN_CONDA_VERSION:-24.11.1}"
# This channel constant is consumed by the separately checked mamba component.
# shellcheck disable=SC2034
EP_CONDA_FORGE_CHANNEL="https://mirrors.tuna.tsinghua.edu.cn/anaconda/cloud/conda-forge"

ep_conda_bin()
{
    local candidate
    if [ -n "${BASHRC_CONDA_PRIMARY_PREFIX:-}" ]; then
        candidate="$BASHRC_CONDA_PRIMARY_PREFIX/bin/conda"
        [ -x "$candidate" ] || return 1
        printf '%s' "$candidate"
        return 0
    fi
    for candidate in \
        "$EP_PREFIX/miniconda3/bin/conda" \
        "$HOME/miniconda3/bin/conda" \
        "$HOME/software/miniconda3/bin/conda" \
        "$EP_PREFIX/anaconda3/bin/conda" \
        "$HOME/anaconda3/bin/conda" \
        "$HOME/software/anaconda3/bin/conda"; do
        [ -x "$candidate" ] && { printf '%s' "$candidate"; return 0; }
    done
    if ep_command_exists conda; then
        command -v conda
        return 0
    fi
    return 1
}

ep_requested_conda_bin()
{
    local candidate
    case "$(ep_conda_distribution)" in
        miniconda)
            for candidate in \
                "$EP_PREFIX/miniconda3/bin/conda" \
                "$HOME/miniconda3/bin/conda" \
                "$HOME/software/miniconda3/bin/conda"; do
                [ -x "$candidate" ] && { printf '%s' "$candidate"; return 0; }
            done
            ;;
        anaconda)
            for candidate in \
                "$EP_PREFIX/anaconda3/bin/conda" \
                "$HOME/anaconda3/bin/conda" \
                "$HOME/software/anaconda3/bin/conda"; do
                [ -x "$candidate" ] && { printf '%s' "$candidate"; return 0; }
            done
            ;;
    esac
    return 1
}

ep_conda_prefix_from_bin()
{
    local conda_path="$1"
    local bin_dir
    bin_dir="$(cd "$(dirname "$conda_path")" && pwd)"
    case "$(basename "$bin_dir")" in
        bin|condabin|Scripts) dirname "$bin_dir" ;;
        *) return 1 ;;
    esac
}

ep_run_conda_clean()
{
    ep_run_conda_with_config "$HOME/.condarc" "$@"
}

ep_run_conda_with_config()
{
    (
        unset LD_LIBRARY_PATH PYTHONHOME PYTHONPATH \
            CONDA_CHANNELS CONDA_DEFAULT_CHANNELS CONDA_CUSTOM_CHANNELS CONDA_SOLVER
        CONDARC="$1"
        shift
        export CONDARC
        "$@"
    )
}

ep_conda_version()
{
    ep_run_conda_clean "$1" --version 2>/dev/null | awk '
        NR == 1 {
            for (i = 1; i <= NF; i++) {
                if ($i ~ /^[0-9]/) {
                    print $i
                    exit
                }
            }
        }
    '
}

ep_conda_prefix_is_miniconda()
{
    local prefix
    prefix="$(ep_conda_prefix_from_bin "$1" 2>/dev/null || true)"
    [ -n "$prefix" ] || return 1
    case "$(basename "$prefix")" in
        miniconda|miniconda3|Miniconda*) return 0 ;;
        *) return 1 ;;
    esac
}

ep_conda_needs_mamba_base_upgrade()
{
    local conda_path="$1"
    local version
    ep_conda_prefix_is_miniconda "$conda_path" || return 1
    version="$(ep_conda_version "$conda_path")"
    [ -n "$version" ] || return 1
    ! ep_version_at_least "$version" "$EP_MAMBA_MIN_CONDA_VERSION"
}

ep_upgrade_miniconda_for_mamba()
{
    local conda_path="$1"
    local prefix installer url source pattern before_version after_version
    prefix="$(ep_conda_prefix_from_bin "$conda_path" 2>/dev/null || true)"
    [ -n "$prefix" ] || ep_die "Cannot determine the Miniconda prefix from: $conda_path"
    before_version="$(ep_conda_version "$conda_path")"
    installer="$(mktemp "${TMPDIR:-/tmp}/envpilot-miniconda-upgrade.XXXXXX.sh")"
    url="$(EP_CONDA_DISTRIBUTION=miniconda ep_conda_installer_url)"
    pattern="$(EP_CONDA_DISTRIBUTION=miniconda ep_conda_offline_pattern)"
    if [ "$EP_MODE" = "offline" ]; then
        source="$(ep_find_offline_asset "$pattern")"
        cp "$source" "$installer"
    else
        source="$url"
        ep_fetch_url "$source" "$installer"
    fi

    ep_log "Upgrading Miniconda in place before Mamba bootstrap."
    ep_log "Current Conda: ${before_version:-unknown}"
    ep_log "Source: $source"
    ep_log "Target: $prefix"
    ep_log "The official installer update mode preserves existing envs directories."
    if ! bash "$installer" -u -b -p "$prefix"; then
        rm -f "$installer"
        ep_die "Miniconda compatibility upgrade failed. The existing prefix remains at $prefix."
    fi
    rm -f "$installer"
    ep_prune_conda_default_seed_config "$prefix/bin/conda"
    after_version="$(ep_conda_version "$prefix/bin/conda")"
    if [ -z "$after_version" ] || ! ep_version_at_least "$after_version" "$EP_MAMBA_MIN_CONDA_VERSION"; then
        ep_die "Miniconda upgrade completed but Conda ${after_version:-unknown} is still below the Mamba bootstrap floor $EP_MAMBA_MIN_CONDA_VERSION."
    fi
    ep_log "Miniconda compatibility upgrade complete: ${before_version:-unknown} -> $after_version"
}

ep_conda_libmamba_solver_available()
{
    local conda_path="$1"
    local prefix candidate
    prefix="$(ep_conda_prefix_from_bin "$conda_path" 2>/dev/null || true)"
    [ -n "$prefix" ] || return 1
    for candidate in \
        "$prefix"/lib/python*/site-packages/conda_libmamba_solver \
        "$prefix"/Lib/site-packages/conda_libmamba_solver; do
        [ -d "$candidate" ] && return 0
    done
    return 1
}

ep_conda_preferred_solver()
{
    local conda_path="$1"
    if ep_conda_libmamba_solver_available "$conda_path"; then
        printf 'libmamba'
    else
        printf 'classic'
    fi
}

ep_prune_conda_default_seed_config()
{
    local conda_path="$1"
    local prefix prefix_condarc
    prefix="$(ep_conda_prefix_from_bin "$conda_path" 2>/dev/null || true)"
    [ -n "$prefix" ] || return 0
    prefix_condarc="$prefix/.condarc"
    [ -f "$prefix_condarc" ] || return 0

    if awk '
        /^[[:space:]]*(#.*)?$/ { next }
        /^[[:space:]]*channels:[[:space:]]*$/ { channels = 1; next }
        /^[[:space:]]*-[[:space:]]*defaults[[:space:]]*$/ { seeded = 1; next }
        /^[[:space:]]*-[[:space:]]*https?:\/\/repo\.anaconda\.com\/pkgs\/(main|r|msys2)\/?[[:space:]]*$/ {
            seeded = 1
            next
        }
        { other = 1 }
        END { exit !(channels && seeded && !other) }
    ' "$prefix_condarc"; then
        if [ -w "$prefix_condarc" ] && [ -w "$prefix" ]; then
            ep_backup_file "$prefix_condarc"
            rm -f "$prefix_condarc"
            ep_log "Removed installer-seeded channel config: $prefix_condarc"
        else
            ep_warn "Cannot remove installer-seeded channel config: $prefix_condarc"
        fi
    fi
}

ep_conda_distribution()
{
    case "${EP_CONDA_DISTRIBUTION:-miniconda}" in
        miniconda|anaconda) printf '%s' "$EP_CONDA_DISTRIBUTION" ;;
        *) ep_die "Unsupported Conda distribution: $EP_CONDA_DISTRIBUTION. Use miniconda or anaconda." ;;
    esac
}

ep_conda_distribution_label()
{
    case "$(ep_conda_distribution)" in
        miniconda) printf 'Miniconda' ;;
        anaconda) printf 'Anaconda' ;;
        *) printf 'Conda' ;;
    esac
}

ep_conda_install_target()
{
    case "$(ep_conda_distribution)" in
        miniconda) printf '%s/miniconda3' "$EP_PREFIX" ;;
        anaconda) printf '%s/anaconda3' "$EP_PREFIX" ;;
        *) ep_die "No Conda install target rule for $EP_OS/$EP_ARCH." ;;
    esac
}

ep_conda_offline_pattern()
{
    case "$(ep_conda_distribution):$EP_OS" in
        miniconda:windows*) printf 'Miniconda3-*.exe' ;;
        miniconda:*) printf 'Miniconda3-*.sh' ;;
        anaconda:windows*) printf 'Anaconda3-*.exe' ;;
        anaconda:*) printf 'Anaconda3-*.sh' ;;
        *) ep_die "No Conda offline asset pattern for $EP_OS/$EP_ARCH." ;;
    esac
}

ep_conda_uses_legacy_miniconda()
{
    [ "$(ep_conda_distribution)" = "miniconda" ] || return 1
    [ "$EP_OS" = "linux" ] || return 1
    [ "$EP_LIBC" = "glibc" ] || return 1
    [ "$EP_GLIBC_VERSION" != "unknown" ] || return 1
    ! ep_version_at_least "$EP_GLIBC_VERSION" "2.28"
}

ep_conda_uses_legacy_anaconda()
{
    [ "$(ep_conda_distribution)" = "anaconda" ] || return 1
    [ "$EP_OS" = "linux" ] || return 1
    [ "$EP_LIBC" = "glibc" ] || return 1
    [ "$EP_GLIBC_VERSION" != "unknown" ] || return 1
    ! ep_version_at_least "$EP_GLIBC_VERSION" "2.28"
}

ep_conda_installer_url()
{
    local dist
    dist="$(ep_conda_distribution)"
    case "$EP_OS:$EP_ARCH:$dist" in
        linux:amd64:miniconda)
            if ep_conda_uses_legacy_miniconda; then
                printf 'https://repo.anaconda.com/miniconda/Miniconda3-%s-Linux-x86_64.sh' "$EP_LEGACY_MINICONDA_VERSION"
            else
                printf 'https://repo.anaconda.com/miniconda/Miniconda3-latest-Linux-x86_64.sh'
            fi
            ;;
        linux:arm64:miniconda)
            if ep_conda_uses_legacy_miniconda; then
                printf 'https://repo.anaconda.com/miniconda/Miniconda3-%s-Linux-aarch64.sh' "$EP_LEGACY_MINICONDA_VERSION"
            else
                printf 'https://repo.anaconda.com/miniconda/Miniconda3-latest-Linux-aarch64.sh'
            fi
            ;;
        linux:amd64:anaconda)
            if ep_conda_uses_legacy_anaconda; then
                printf 'https://repo.anaconda.com/archive/Anaconda3-%s-Linux-x86_64.sh' "$EP_LEGACY_ANACONDA_VERSION"
            else
                printf 'https://repo.anaconda.com/archive/Anaconda3-2025.12-2-Linux-x86_64.sh'
            fi
            ;;
        linux:arm64:anaconda)
            if ep_conda_uses_legacy_anaconda; then
                printf 'https://repo.anaconda.com/archive/Anaconda3-%s-Linux-aarch64.sh' "$EP_LEGACY_ANACONDA_VERSION"
            else
                printf 'https://repo.anaconda.com/archive/Anaconda3-2025.12-2-Linux-aarch64.sh'
            fi
            ;;
        darwin:amd64:miniconda) printf 'https://repo.anaconda.com/miniconda/Miniconda3-latest-MacOSX-x86_64.sh' ;;
        darwin:arm64:miniconda) printf 'https://repo.anaconda.com/miniconda/Miniconda3-latest-MacOSX-arm64.sh' ;;
        darwin:amd64:anaconda) printf 'https://repo.anaconda.com/archive/Anaconda3-%s-MacOSX-x86_64.sh' "$EP_LEGACY_ANACONDA_VERSION" ;;
        darwin:arm64:anaconda) printf 'https://repo.anaconda.com/archive/Anaconda3-2025.12-2-MacOSX-arm64.sh' ;;
        windows:amd64:miniconda) printf 'https://repo.anaconda.com/miniconda/Miniconda3-latest-Windows-x86_64.exe' ;;
        windows:amd64:anaconda) printf 'https://repo.anaconda.com/archive/Anaconda3-2025.12-2-Windows-x86_64.exe' ;;
        *) ep_die "No Conda installer rule for $EP_OS/$EP_ARCH/$dist. Use --mode offline --asset-path." ;;
    esac
}
ep_doctor_conda()
{
    local conda_path
    if conda_path="$(ep_conda_bin 2>/dev/null)"; then
        ep_log "Conda: found at $conda_path"
    else
        ep_warn "Conda: not found"
    fi
    if [ ! -f "$HOME/.condarc" ]; then
        ep_warn "Conda config: not found at $HOME/.condarc"
    elif cmp -s "$ENVPILOT_ROOT/templates/condarc" "$HOME/.condarc"; then
        ep_log "Conda config: envpilot-managed mirror configuration at $HOME/.condarc"
    else
        ep_log "Conda config: custom $HOME/.condarc (conda.condarc_policy=${ENVPILOT_CONDA_CONDARC_POLICY:-preserve})."
    fi
}

ep_write_condarc()
{
    local condarc="$HOME/.condarc"
    local conda_path="${1:-}"
    if [ -f "$condarc" ] && [ "${ENVPILOT_CONDA_CONDARC_POLICY:-preserve}" = preserve ]; then
        ep_log "Using existing Conda channels: $condarc"
        return 0
    elif [ -f "$condarc" ] && cmp -s "$ENVPILOT_ROOT/templates/condarc" "$condarc"; then
        ep_log "Conda channels already match envpilot: $condarc"
    else
        ep_backup_file "$condarc"
        local tmp
        tmp="$(mktemp "$HOME/.condarc.envpilot.XXXXXXXX")" || return 1
        if ! cp "$ENVPILOT_ROOT/templates/condarc" "$tmp" || ! mv "$tmp" "$condarc"; then
            rm -f "$tmp"
            return 1
        fi
        ep_log "Wrote Conda channels: $condarc"
    fi
    if [ -n "$conda_path" ]; then ep_prune_conda_default_seed_config "$conda_path"; fi
}

ep_base_conda_version()
{
    local output
    output="$(ep_run_conda_clean "$1" --version 2>/dev/null)" || return 1
    [[ "$output" =~ ^conda[[:space:]]+([0-9]+([.][0-9]+)+[[:alnum:]_.!+-]*)[[:space:]]*$ ]] || return 1
    printf 'conda %s' "${BASH_REMATCH[1]}"
}

ep_update_conda()
{
    local conda_path="$1"
    local before_version after_version solver preview_config
    if ! before_version="$(ep_base_conda_version "$conda_path")"; then
        ep_report_event conda failed "could not verify Conda version before update" "" "$HOME/.condarc" "$conda_path"
        ep_die "Could not verify the Conda version before the update."
    fi
    ep_log "Component: conda"
    ep_log "Current Conda: $before_version at $conda_path"
    ep_log "Conda will resolve dependencies for the base conda package."
    solver="$(ep_conda_preferred_solver "$conda_path")"
    ep_log "Conda update solver: $solver"

    if [ "$EP_MODE" = "offline" ]; then
        ep_warn "Offline mode cannot resolve a newer Conda package; keeping ${before_version:-the current version}."
        ep_state_mark_done conda
        ep_report_event conda skipped "offline update requires a prepared package cache" "$before_version" "$HOME/.condarc" "$conda_path"
        return 0
    fi

    preview_config="$HOME/.condarc"
    if [ ! -f "$preview_config" ] || [ "${ENVPILOT_CONDA_CONDARC_POLICY:-preserve}" = template ]; then
        preview_config="$ENVPILOT_ROOT/templates/condarc"
        ep_core conda-preview -- condarc "$preview_config" || ep_die "Could not preview .condarc."
    else
        ep_log "Conda update uses your existing .condarc."
    fi
    if ! (set -o pipefail
        ep_run_conda_with_config "$preview_config" "$conda_path" update -n base -y --solver "$solver" conda --dry-run --json 2>/dev/null |
            ep_core conda-preview -- packages
    ); then
        ep_die "Conda could not preview the base transaction. Run conda update -n base conda --dry-run to inspect the solver on this host."
    fi
    ep_confirm "Update the conda package in base?" "yes" || {
        ep_report_event conda skipped "user declined update" "$before_version" "" "$conda_path"
        return 0
    }
    ep_write_condarc "$conda_path" || ep_die "Could not write .condarc."
    if ! ep_run_conda_clean "$conda_path" update -n base -y --solver "$solver" conda; then
        ep_report_event conda failed "conda self-update failed" "$before_version" "$HOME/.condarc" "$conda_path"
        ep_die "Conda update failed. The existing installation remains at $conda_path."
    fi
    if ! after_version="$(ep_base_conda_version "$conda_path")"; then
        ep_report_event conda failed "could not verify Conda version after update" "" "$HOME/.condarc" "$conda_path"
        ep_die "Could not verify the Conda version after the update."
    fi
    ep_state_mark_done conda
    if [ "$after_version" = "$before_version" ]; then
        ep_report_event conda unchanged "Conda version unchanged after conda update" "$after_version" "$HOME/.condarc" "$conda_path"
        ep_log "Conda version unchanged: $after_version"
        return 0
    fi
    ep_report_event conda updated "verified Conda version change in base" "$after_version" "$HOME/.condarc" "$conda_path"
    ep_log "Conda update complete: $before_version -> $after_version"
}

ep_install_conda()
{
    ep_require_unix_runtime

    local target target_conda existing_conda installer url source label pattern glibc_version conda_version
    target="$(ep_conda_install_target)"
    if [ -n "${BASHRC_CONDA_PRIMARY_PREFIX:-}" ]; then
        target="$BASHRC_CONDA_PRIMARY_PREFIX"
        [ -x "$target/bin/conda" ] || ep_die "conda.prefix must point to an existing installation with bin/conda."
    fi
    target_conda="$target/bin/conda"

    if [ -x "$target_conda" ]; then
        if [ "$EP_UPGRADE" = "1" ]; then
            ep_update_conda "$target_conda"
            return 0
        fi
        ep_log "Conda already available at requested target: $target_conda"
        ep_write_condarc "$target_conda"
        ep_state_mark_done conda
        ep_report_event conda skipped "already installed" "$(ep_run_conda_clean "$target_conda" --version 2>/dev/null || true)" "" "$target_conda"
        return 0
    fi

    if [ -e "$target" ]; then
        ep_die "Conda target exists but does not contain bin/conda: $target. Move it aside or rerun with --prefix."
    fi

    if existing_conda="$(ep_requested_conda_bin 2>/dev/null)"; then
        if [ "$EP_UPGRADE" = "1" ]; then
            ep_update_conda "$existing_conda"
            return 0
        fi
        ep_log "$(ep_conda_distribution_label) already available: $existing_conda"
        ep_write_condarc "$existing_conda"
        ep_state_mark_done conda
        ep_report_event conda skipped "already installed" "$(ep_run_conda_clean "$existing_conda" --version 2>/dev/null || true)" "" "$existing_conda"
        return 0
    fi

    if existing_conda="$(ep_conda_bin 2>/dev/null)"; then
        if [ "$EP_UPGRADE" = "1" ]; then
            ep_update_conda "$existing_conda"
            return 0
        fi
        ep_log "Conda already available at $existing_conda; requested $(ep_conda_distribution_label) target is missing, so installation will continue side by side."
    fi
    installer="$(mktemp "${TMPDIR:-/tmp}/envpilot-conda.XXXXXX.sh")"
    url="$(ep_conda_installer_url)"
    label="$(ep_conda_distribution_label)"
    pattern="$(ep_conda_offline_pattern)"
    glibc_version="$(ep_linux_glibc_version)"
    if [ "$EP_MODE" = "offline" ]; then
        source="$(ep_find_offline_asset "$pattern")"
    else
        source="$url"
    fi

    ep_log "Component: conda"
    ep_log "Selected $label installer for $EP_OS/$EP_ARCH"
    if ep_conda_uses_legacy_miniconda; then
        ep_log "Compatibility note: glibc $glibc_version is below current Miniconda's Linux installer floor; using archived Miniconda $EP_LEGACY_MINICONDA_VERSION."
    fi
    if ep_conda_uses_legacy_anaconda; then
        ep_log "Compatibility note: glibc $glibc_version is below current Anaconda's Linux installer floor; using archived Anaconda $EP_LEGACY_ANACONDA_VERSION."
    elif [ "$label" = "Anaconda" ] && [ "$EP_OS" = "darwin" ] && [ "$EP_ARCH" = "amd64" ]; then
        ep_log "Compatibility note: Anaconda no longer ships a current macOS Intel installer; using archived Anaconda $EP_LEGACY_ANACONDA_VERSION."
    fi
    ep_log "Plan: install $label"
    ep_log "Source: $source"
    ep_log "Target: $target"
    ep_log "Will write: $HOME/.condarc"
    ep_log "Conda shell integration will be enabled by the managed profile for interactive TTYs; base auto-activation is disabled."
    ep_confirm "Install $label from $source to $target?" "yes" || {
        ep_report_event conda skipped "user declined" "" "$source" "$target"
        return 0
    }

    if [ "$EP_MODE" = "offline" ]; then
        cp "$source" "$installer"
    else
        ep_fetch_url "$source" "$installer"
    fi
    bash "$installer" -b -p "$target"
    rm -f "$installer"
    ep_write_condarc "$target_conda"
    ep_state_mark_done conda
    conda_version="$(ep_run_conda_clean "$target_conda" --version 2>/dev/null || true)"
    ep_report_event conda installed "installed $label" "$conda_version" "$source" "$target"
}
