#!/usr/bin/env bash

ep_mamba_bin()
{
    local conda_path prefix candidate
    conda_path="$(ep_conda_bin 2>/dev/null || true)"
    if [ -n "$conda_path" ]; then
        prefix="$(ep_conda_prefix_from_bin "$conda_path" 2>/dev/null || true)"
        if [ -n "$prefix" ]; then
            for candidate in "$prefix/bin/mamba" "$prefix/condabin/mamba" "$prefix/Scripts/mamba.exe"; do
                [ -x "$candidate" ] && { printf '%s' "$candidate"; return 0; }
            done
        fi
    fi
    if [ -z "${BASHRC_CONDA_PRIMARY_PREFIX:-}" ] && ep_command_exists mamba; then command -v mamba; return 0; fi
    return 1
}

ep_mamba_version()
{
    ep_run_conda_clean "$1" --version 2>/dev/null
}

ep_doctor_mamba()
{
    local mamba_path
    if mamba_path="$(ep_mamba_bin 2>/dev/null)"; then
        ep_log "Mamba: found at $mamba_path"
    else
        ep_warn "Mamba: not found"
    fi
}

ep_install_mamba()
{
    ep_require_unix_runtime
    local conda_path conda_version mamba_path mamba_version="" install_status version action prompt solver_note
    local operation=install
    local -a conda_install_args
    action=installed
    if mamba_path="$(ep_mamba_bin 2>/dev/null)"; then
        mamba_version="$(ep_mamba_version "$mamba_path")" || mamba_version=""
        if [ -n "$mamba_version" ] && [ "$EP_UPGRADE" != "1" ]; then
            ep_log "Mamba already available: $mamba_path"
            ep_state_mark_done mamba
            ep_report_event mamba skipped "already installed; use update mamba to refresh" "$mamba_version" "" "$mamba_path"
            return 0
        fi
        action=updated
        if [ -n "$mamba_version" ]; then
            operation=update
            ep_log "Current Mamba: $mamba_version at $mamba_path"
        else
            ep_warn "Mamba exists at $mamba_path but cannot run; the Miniconda/Mamba base will be repaired."
        fi
    fi

    conda_path="$(ep_conda_bin 2>/dev/null || true)"
    [ -n "$conda_path" ] || ep_die "Conda is required before installing mamba. Run: bash envpilot.sh install conda"
    conda_version="$(ep_conda_version "$conda_path")"
    if ep_conda_needs_mamba_base_upgrade "$conda_path"; then
        ep_warn "Miniconda Conda $conda_version is below the tested Mamba bootstrap floor $EP_MAMBA_MIN_CONDA_VERSION."
        ep_log "A compatible official Miniconda installer will update the base in place before installing Mamba."
        ep_confirm "Upgrade Miniconda at $(ep_conda_prefix_from_bin "$conda_path") before installing Mamba?" "yes" || {
            ep_report_event mamba skipped "Miniconda compatibility upgrade declined" "$conda_version" "" "$conda_path"
            return 0
        }
        ep_upgrade_miniconda_for_mamba "$conda_path"
        conda_path="$(ep_conda_bin 2>/dev/null || true)"
        conda_version="$(ep_conda_version "$conda_path")"
    fi

    ep_log "Component: mamba"
    ep_log "Mamba will be installed into Conda base, not used for tmux."
    ep_log "Selected Conda: $conda_path (${conda_version:-unknown})"
    ep_log "Bootstrap channel: TUNA conda-forge only; bioconda is not needed for Mamba."
    ep_log "Conda will resolve Mamba dependencies in the current base environment."
    ep_log "Conda command environment: LD_LIBRARY_PATH, PYTHONHOME, and PYTHONPATH will be isolated."
    ep_log "Inherited Conda channels are overridden only for this transaction; $HOME/.condarc is preserved."
    prompt=Install
    [ "$action" = updated ] && prompt=Update
    ep_confirm "$prompt mamba using the TUNA conda-forge mirror?" "yes" || {
        ep_report_event mamba skipped "user declined" "" "" ""
        return 0
    }

    if [ -f "$HOME/.condarc" ]; then
        ep_log "Preserving existing Conda config: $HOME/.condarc"
    else
        ep_log "No $HOME/.condarc; explicit mirror channels will be used for this transaction."
    fi
    conda_install_args=(
        "$operation" -n base -y
        --override-channels
        -c "$EP_CONDA_FORGE_CHANNEL"
    )
    solver_note="$(ep_conda_preferred_solver "$conda_path")"
    conda_install_args+=(--solver "$solver_note")
    if [ "$solver_note" = "libmamba" ]; then
        ep_log "Conda libmamba solver is available; using it for the Mamba transaction."
    else
        ep_log "Using the Conda classic solver. The first solve may take several minutes."
    fi
    conda_install_args+=(mamba)
    ep_log "Conda bootstrap solver: $solver_note"
    if ep_run_conda_clean "$conda_path" "${conda_install_args[@]}"; then
        install_status=0
    else
        install_status=$?
    fi

    # A previously usable executable can survive a failed update.
    if [ "$operation" = update ] && [ "$install_status" -ne 0 ]; then
        ep_report_event mamba failed "conda update failed with exit $install_status" "$mamba_version" "$HOME/.condarc" "$mamba_path"
        ep_die "Mamba update failed (conda exit $install_status). Review the Conda error above."
    fi
    if ! mamba_path="$(ep_mamba_bin 2>/dev/null)" || ! version="$(ep_mamba_version "$mamba_path")" || [ -z "$version" ]; then
        ep_report_event mamba failed "Mamba version verification failed (conda exit $install_status)" "" "$HOME/.condarc" ""
        ep_die "Mamba version verification failed (conda exit $install_status). Review the Conda output above."
    fi
    if [ "$install_status" -ne 0 ]; then
        ep_warn "Conda returned exit $install_status after the transaction, but the installed mamba executable passed verification; continuing."
    fi

    ep_state_mark_done mamba
    if [ "$operation" = update ] && [ "$version" = "$mamba_version" ]; then
        ep_log "Mamba version unchanged: $version"
        ep_report_event mamba unchanged "Mamba version unchanged after conda update" "$version" "$HOME/.condarc" "$mamba_path"
        return 0
    fi
    ep_report_event mamba "$action" "verified Mamba in Conda base" "$version" "$HOME/.condarc" "$mamba_path"
}
