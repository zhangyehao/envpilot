#!/usr/bin/env bash
set -euo pipefail

ENVPILOT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# shellcheck source=lib/common.sh
. "$ENVPILOT_ROOT/lib/common.sh"
# shellcheck source=lib/platform.sh
. "$ENVPILOT_ROOT/lib/platform.sh"
# shellcheck source=lib/download.sh
. "$ENVPILOT_ROOT/lib/download.sh"
# shellcheck source=lib/manifest.sh
. "$ENVPILOT_ROOT/lib/manifest.sh"
# shellcheck source=lib/shell.sh
. "$ENVPILOT_ROOT/lib/shell.sh"
# shellcheck source=lib/rollback.sh
. "$ENVPILOT_ROOT/lib/rollback.sh"
# shellcheck source=lib/baseline.sh
. "$ENVPILOT_ROOT/lib/baseline.sh"
# shellcheck source=lib/config.sh
. "$ENVPILOT_ROOT/lib/config.sh"

for __envpilot_component in "$ENVPILOT_ROOT"/components/*.sh; do
    # shellcheck source=/dev/null
    . "$__envpilot_component"
done
unset __envpilot_component

usage()
{
    if [ "${ENVPILOT_LANG:-${LANG:-}}" = zh-CN ] || [[ "${ENVPILOT_LANG:-${LANG:-}}" == zh_* ]]; then
        cat <<'EOF'
envpilot — 用户态环境安装与维护

  envpilot init                         创建统一配置
  envpilot version                      查看 envpilot 版本（-v、-V、--version）
  envpilot help                         查看帮助（-h、-help、--help）
  envpilot config edit|validate|show     编辑、校验或查看配置
  envpilot config migrate --preview     预览新增字段；用 --yes 写入主配置
  envpilot config export --portable     导出可迁移的偏好 YAML
  envpilot preflight [git|python|network] [--json] 检查主机、安装条件或维护网络
  envpilot completion bash|zsh|powershell 生成 Tab 补全脚本
  envpilot codex models status|refresh  查看或刷新模型目录
  envpilot plan                         查看拟议变更
  envpilot apply [--yes --non-interactive] 应用配置
  envpilot install|update [组件]         安装或更新组件
  envpilot doctor                       只诊断，不覆盖恢复点
  envpilot snapshot                     创建恢复快照
  envpilot restore [快照路径] [--preview] 预览或恢复快照
  envpilot resume                       续跑最近一次中断安装的剩余步骤
  envpilot apply-shell                  接入 Shell，保留原 profile
  envpilot shell remove                 移除受管加载块
  envpilot run -- 命令 参数              在选定环境中运行子进程
  envpilot codex remote status|enable|verify|ready|restart|stop|repair|disable
  envpilot mihomo start|stop|restart|status|nodes|select|test
  envpilot mihomo update-subscription [--network auto|direct|proxy]
                                       更新订阅；--file 路径可导入本地配置
  envpilot self-update                  更新 envpilot 和受管脚本
  envpilot updates check|run|status|history|notices|enable|disable
                                       检查更新、按配置运行或管理定时任务

通用选项：--config 路径，--lang auto|en|zh-CN，--mode online|offline，
          --prefix 路径，--yes，--non-interactive，--help
EOF
        return
    fi
    cat <<'EOF'
envpilot - cross-platform user-space environment bootstrapper

Configuration workflow:
  envpilot init                         Create configuration without overwriting it.
  envpilot version                      Show the application version (-v, -V, --version).
  envpilot help                         Show help (-h, -help, --help).
  envpilot config edit|validate|show     Edit, validate or inspect configuration.
  envpilot config migrate --preview     Preview new fields; --yes writes missing defaults.
  envpilot config export --portable     Export preferences for another host.
  envpilot preflight [git|python|network] [--json]  Check the host, managed tools or update sources.
  envpilot completion bash|zsh|powershell  Print the Tab completion script.
  envpilot codex models status|refresh  Inspect or refresh model catalogs.
  envpilot plan                         Preview changes.
  envpilot apply [--yes --non-interactive] Apply configured components and integration.
  envpilot snapshot                     Create an immutable recovery point.
  envpilot shell remove                 Remove only the managed profile block.
  envpilot run -- COMMAND [ARGS...]      Run a child with the configured environment.
  envpilot self-update                  Update envpilot and installed management scripts.
  envpilot updates check|run|status|history|notices|enable|disable
                                       Check releases, run the configured policy, or manage scheduling.

Usage:
  envpilot doctor             Diagnose the installation without replacing recovery snapshots.
  envpilot install [all|git|python|mihomo|conda|mamba|codex|github|tmux] [--mode online|offline] [--prefix PATH] [--asset-path PATH] [--upgrade] [--yes]
                                      Install the selected component(s). Online is the default.
  envpilot update [all|git|python|mihomo|conda|mamba|codex|github|tmux]
                                       Re-check compatible latest versions and update existing envpilot components.
  envpilot apply-shell [--yes]
                                      Back up changes and update only the managed profile block.
  envpilot setup-command      Install ~/.local/bin/envpilot without replacing the shell profile.
  envpilot rollback           Restore the most recent envpilot-managed backup.
  envpilot restore [SNAPSHOT] [--preview]  Preview or restore a managed-file snapshot.
  envpilot mihomo [start|stop|restart|status|port PORT|ports PROXY_PORT API_PORT|update-subscription [URL]]
  envpilot mihomo nodes [GROUP]          List groups and available nodes.
  envpilot mihomo select [GROUP] [NODE]  Select interactively or by exact name; remember per host.
  envpilot mihomo test [GROUP] [NODE]    Test reachability without changing the selection.
  envpilot mihomo update-subscription [URL] [--network auto|direct|proxy]
  envpilot mihomo update-subscription --file PATH
                                       Refresh online or import a complete local Clash/Mihomo YAML.
                                      Manage Mihomo, its two local ports, and subscription config.
  envpilot codex remote [status|enable|stage|verify|ready|warm|restart|stop|repair|disable]
                                      Stage Codex on node-local storage and manage app-server warmup.
  envpilot resume             Continue an interrupted install using saved state.
  envpilot reset              Clear saved state so install steps can run again.
  envpilot update-manifests   Refresh manifest latest metadata from upstream.
  envpilot update-mihomo-cache
                                      Refresh the bundled stable mihomo assets in downloads/.
  envpilot self-test          Run the repo test suite.

Options:
  --mode online|offline   Prefer live downloads or local downloads/ assets. Default: online.
  --prefix PATH           User-space install root. Default: $HOME/software.
  --asset-path PATH       Explicit offline asset path for the selected component.
  --conda-distribution miniconda|anaconda
                         Conda distribution to install. Default: miniconda.
  --upgrade               Re-evaluate installed components instead of honoring completed state.
  --yes                   Accept low-risk confirmations. Profile/config writes still summarize first.
  -h, --help              Show this help.
EOF
}

show_version()
{
    printf 'envpilot %s\n' "$(tr -d '\r\n' < "$ENVPILOT_ROOT/VERSION")"
}

parse_args()
{
    local arg
    EP_COMMAND="${1:-help}"
    EP_COMMAND="${EP_COMMAND%$'\r'}"
    case "$EP_COMMAND" in
        -v|-V|-version|--version) EP_COMMAND=version ;;
        -h|-H|-help|--help) EP_COMMAND=help ;;
    esac
    shift || true

    EP_COMPONENT="all"
    EP_ACTION=""
    EP_RUN_ARGS=()
    EP_UPDATE_FORMAT=text
    EP_HISTORY_DAYS=30
    EP_HISTORY_HOST=""
    EP_HISTORY_SCOPE=""
    EP_HISTORY_COMPONENT=""
    EP_MIHOMO_FILE=""
    EP_INIT_POLICY=""
    EP_PREVIEW=0
    EP_PORTABLE=0
    EP_CODEX_PREFERENCES=0
    case "$EP_COMMAND" in
        config|shell|restore|updates|completion|preflight)
            if [ -n "${1:-}" ] && [[ "$1" != -* ]]; then EP_ACTION="$1"; shift; fi ;;
    esac
    if { [ "$EP_COMMAND" = "install" ] || [ "$EP_COMMAND" = "update" ] || [ "$EP_COMMAND" = "upgrade" ]; } && [ "${1:-}" != "" ]; then
        arg="${1%$'\r'}"
        if [ "${arg#-}" = "$arg" ]; then
            EP_COMPONENT="$arg"
            shift
        fi
    fi
    if [ "$EP_COMMAND" = "mihomo" ] && [ "${1:-}" != "" ]; then
        arg="${1%$'\r'}"
        if [ "${arg#-}" = "$arg" ]; then
            EP_MIHOMO_ACTION="$arg"
            shift
        fi
    fi
    if [ "$EP_COMMAND" = "mihomo" ]; then
        EP_MIHOMO_PORT=""
        EP_MIHOMO_VALUE2=""
    fi
    if [ "$EP_COMMAND" = "codex" ] && [ "${1:-}" != "" ]; then
        arg="${1%$'\r'}"
        if [ "${arg#-}" = "$arg" ]; then
            EP_CODEX_ACTION="$arg"
            shift
        fi
    fi
    if [ "$EP_COMMAND" = "codex" ] && [ "${1:-}" != "" ]; then
        arg="${1%$'\r'}"
        if [ "${arg#-}" = "$arg" ]; then
            EP_CODEX_VALUE="$arg"
            shift
        fi
    fi

    while [ "$#" -gt 0 ]; do
        arg="${1%$'\r'}"
        case "$arg" in
            --policy)
                [ "$EP_COMMAND" = init ] || ep_die '--policy requires init'
                case "${2:-}" in check|nightly) ;; *) ep_die '--policy requires check or nightly' ;; esac
                EP_INIT_POLICY="$2"; shift 2 ;;
            --preview)
                [ "$EP_COMMAND:$EP_ACTION" = config:migrate ] || [ "$EP_COMMAND" = restore ] || ep_die 'Use config migrate --preview or restore --preview'
                EP_PREVIEW=1; shift ;;
            --codex-preferences)
                [ "$EP_COMMAND:$EP_ACTION" = config:export ] || ep_die 'Use config export --codex-preferences'
                EP_CODEX_PREFERENCES=1; shift ;;
            --portable)
                [ "$EP_COMMAND:$EP_ACTION" = config:export ] || ep_die 'Use config export --portable'
                EP_PORTABLE=1; shift ;;
            --network)
                case "$EP_COMMAND:$EP_MIHOMO_ACTION" in
                    mihomo:update-subscription|mihomo:subscription) ;;
                    *) ep_die '--network is for mihomo update-subscription' ;;
                esac
                case "${2:-}" in auto|direct|proxy) ;; *) ep_die '--network requires auto, direct or proxy' ;; esac
                export ENVPILOT_SUBSCRIPTION_NETWORK="$2"
                unset ENVPILOT_MANAGED_ENVPILOT_SUBSCRIPTION_NETWORK
                shift 2 ;;
            --file)
                case "$EP_COMMAND:$EP_MIHOMO_ACTION" in
                    mihomo:update-subscription|mihomo:subscription) ;;
                    *) ep_die '--file is for mihomo update-subscription' ;;
                esac
                [ -n "${2:-}" ] || ep_die '--file requires a path'
                export EP_MIHOMO_FILE="$2"; shift 2 ;;
            --host|--scope)
                [ "$EP_COMMAND:$EP_ACTION" = updates:history ] || ep_die "$arg requires updates history"
                [ -n "${2:-}" ] || ep_die "$arg requires a value"
                if [ "$arg" = --host ]; then EP_HISTORY_HOST="$2"; else EP_HISTORY_SCOPE="$2"; fi
                shift 2 ;;
            --days)
                [ -n "${2:-}" ] || ep_die '--days requires a value'
                EP_HISTORY_DAYS="$2"; shift 2 ;;
            --component)
                [ -n "${2:-}" ] || ep_die '--component requires a value'
                EP_HISTORY_COMPONENT="$2"; shift 2 ;;
            --json) EP_UPDATE_FORMAT=json; shift ;;
            --mode)
                EP_MODE="${2:-}"
                EP_MODE="${EP_MODE%$'\r'}"
                [ "$EP_MODE" = "online" ] || [ "$EP_MODE" = "offline" ] || ep_die "--mode must be online or offline"
                export ENVPILOT_MODE="$EP_MODE"
                unset ENVPILOT_MANAGED_ENVPILOT_MODE
                shift 2
                ;;
            --prefix)
                EP_PREFIX="${2:-}"
                EP_PREFIX="${EP_PREFIX%$'\r'}"
                [ -n "$EP_PREFIX" ] || ep_die "--prefix requires a path"
                export ENVPILOT_PREFIX="$EP_PREFIX"
                unset ENVPILOT_MANAGED_ENVPILOT_PREFIX
                shift 2
                ;;
            --asset-path)
                EP_ASSET_PATH="${2:-}"
                EP_ASSET_PATH="${EP_ASSET_PATH%$'\r'}"
                [ -n "$EP_ASSET_PATH" ] || ep_die "--asset-path requires a path"
                shift 2
                ;;
            --conda-distribution)
                EP_CONDA_DISTRIBUTION="${2:-}"
                EP_CONDA_DISTRIBUTION="${EP_CONDA_DISTRIBUTION%$'\r'}"
                case "$EP_CONDA_DISTRIBUTION" in
                    miniconda|anaconda) ;;
                    *) ep_die "--conda-distribution must be miniconda or anaconda" ;;
                esac
                export ENVPILOT_CONDA_DISTRIBUTION="$EP_CONDA_DISTRIBUTION"
                unset ENVPILOT_MANAGED_ENVPILOT_CONDA_DISTRIBUTION
                shift 2
                ;;
            --upgrade|-u)
                EP_UPGRADE="1"
                shift
                ;;
            --yes|-y)
                EP_ASSUME_YES="1"
                shift
                ;;
            --lang)
                [ -n "${2:-}" ] || ep_die '--lang requires a value'
                export ENVPILOT_LANG="$2"; unset ENVPILOT_MANAGED_ENVPILOT_LANG; shift 2 ;;
            --config)
                [ -n "${2:-}" ] || ep_die '--config requires a path'
                EP_CONFIG_FILE="$2"; shift 2 ;;
            --non-interactive)
                EP_NON_INTERACTIVE=1; export EP_NON_INTERACTIVE; shift ;;
            --)
                shift
                if [ "$EP_COMMAND" = mihomo ]; then
                    while [ "$#" -gt 0 ]; do parse_mihomo_value "$1"; shift; done
                else
                    EP_RUN_ARGS=("$@")
                fi
                break ;;
            -h|-H|-help|--help)
                usage
                exit 0
                ;;
            -v|-V|-version|--version)
                show_version
                exit 0
                ;;
            *)
                if [ "$EP_COMMAND" = mihomo ] && [[ "$arg" != -* ]]; then
                    parse_mihomo_value "$arg"; shift
                else
                    # Arguments may contain subscription credentials; never echo
                    # unrecognized input into terminal output or log files.
                    ep_die "Unknown option or unexpected argument; run envpilot help."
                fi
                ;;
        esac
    done
}

parse_mihomo_value()
{
    case "$EP_MIHOMO_ACTION" in
        nodes|port|update-subscription|subscription)
            [ -z "$EP_MIHOMO_PORT" ] || ep_die "Unexpected extra argument for Mihomo; argument values are not displayed."
            EP_MIHOMO_PORT="$1" ;;
        select|test|ports)
            if [ -z "$EP_MIHOMO_PORT" ]; then
                EP_MIHOMO_PORT="$1"
            elif [ -z "$EP_MIHOMO_VALUE2" ]; then
                EP_MIHOMO_VALUE2="$1"
            else
                ep_die "Unexpected extra argument for Mihomo; argument values are not displayed."
            fi ;;
        *) ep_die "This Mihomo action takes no positional arguments; run envpilot help." ;;
    esac
}

run_doctor()
{
    ep_init
    ep_platform_detect
    ep_log "envpilot doctor"
    ep_platform_print
    ep_doctor_command
    ep_doctor_git
    ep_doctor_python
    ep_doctor_conda
    ep_doctor_mamba
    ep_doctor_mihomo
    ep_doctor_codex
    ep_doctor_github
    ep_doctor_tmux
}

install_one()
{
    local component="$1"
    ep_report_pending "$component"
    ep_history_begin "$component"
    if [ "${EP_UPGRADE:-0}" = 1 ] && [ "${EP_MODE:-online}" = online ]; then
        case "$component" in
            git)
                if [ -x "$(ep_git_managed_bin)" ] || [[ " ${ENVPILOT_PREFER_MANAGED_TOOLS:-} " == *" git "* ]]; then
                    EP_GIT_VERSION="$(ep_core latest-component --target git)"
                fi ;;
            tmux) EP_TMUX_VERSION="$(ep_core latest-component --target tmux)" ;;
        esac
        export EP_GIT_VERSION EP_PYTHON_VERSION EP_TMUX_VERSION
    fi
    case "$component" in
        git) ep_install_git ;;
        python) ep_install_python ;;
        conda) ep_install_conda ;;
        mamba) ep_install_mamba ;;
        mihomo) ep_install_mihomo ;;
        codex) ep_install_codex ;;
        github) ep_install_github ;;
        tmux) ep_install_tmux ;;
        *) ep_die "Unknown component: $component" ;;
    esac
    ep_history_finish 0
    ep_install_progress_done "$component"
}

ep_install_no_proxy_add()
{
    local value="${1:-}"
    [ -n "$value" ] || return 0
    no_proxy="${no_proxy:-${NO_PROXY:-}}"
    case ",${no_proxy:-}," in
        *",$value,"*) ;;
        *) no_proxy="${no_proxy:+$no_proxy,}$value" ;;
    esac
    export no_proxy
    export NO_PROXY="$no_proxy"
}

ep_prepare_install_proxy()
{
    # The maintenance process has already selected and exported its network route.
    case "${ENVPILOT_MAINTENANCE_ROUTE:-}" in direct|proxy) return 0 ;; esac
    local config proxy_port
    config="$(ep_mihomo_config_file 2>/dev/null || true)"
    [ -s "$config" ] || {
        ep_warn "Install proxy unavailable: Mihomo config not found at ${config:-$HOME/.config/mihomo/config.yaml}; continuing without proxy."
        return 1
    }

    proxy_port="$(ep_mihomo_proxy_port)"
    if ! ep_proxy_port_is_listening 127.0.0.1 "$proxy_port"; then
        ep_log "Preparing envpilot-managed Mihomo before the next installation step."
        if ! MIHOMO_PROXY_PORT="$proxy_port" MIHOMO_API_PORT="$(ep_mihomo_api_port)" ep_start_mihomo; then
            ep_warn "Mihomo could not be started on 127.0.0.1:$proxy_port; subsequent downloads will use direct network if available."
            return 1
        fi
    fi
    if ! ep_proxy_port_is_listening 127.0.0.1 "$proxy_port"; then
        ep_warn "Mihomo proxy port 127.0.0.1:$proxy_port is not listening; continuing without proxy."
        return 1
    fi

    export http_proxy="http://127.0.0.1:$proxy_port"
    export https_proxy="$http_proxy"
    export HTTP_PROXY="$http_proxy"
    export HTTPS_PROXY="$https_proxy"
    if [ "${BASHRC_PROXY_ENABLE_SOCKS:-0}" = "1" ]; then
        export all_proxy="socks5h://127.0.0.1:$proxy_port"
        export ALL_PROXY="$all_proxy"
    else
        unset all_proxy ALL_PROXY
    fi
    ep_install_no_proxy_add localhost
    ep_install_no_proxy_add 127.0.0.1
    ep_install_no_proxy_add ::1
    ep_log "Proxy ready for subsequent installation steps: http://127.0.0.1:$proxy_port"
    return 0
}

run_install()
{
    local action="install" component proxy_attempted
    [ "$EP_UPGRADE" = "1" ] && action="update"
    ep_init
    ep_platform_detect
    if [ "${EP_CONFIG_APPLY:-0}" != 1 ]; then
        ep_snapshot
        local -a stages=("$EP_COMPONENT")
        if [ "$EP_COMPONENT" = all ]; then stages=(mihomo git python conda mamba codex github tmux); fi
        EP_INSTALL_OPERATION="$(ep_core install-progress -- start "$action" "asset=${EP_ASSET_PATH:-}" "${stages[@]}")"
    fi
    local own_report=0
    if [ -z "$EP_REPORT_TEMP" ]; then
        ep_report_start "$action" "$EP_COMPONENT"
        own_report=1
    fi

    case "$EP_COMPONENT" in
        all)
            proxy_attempted=0
            for component in mihomo git python conda mamba codex github tmux; do
                if [ "$component" != "mihomo" ] && [ "$proxy_attempted" = "0" ]; then
                    ep_prepare_install_proxy || true
                    proxy_attempted=1
                fi
                if ep_state_is_done "$component" && [ "$EP_UPGRADE" != "1" ]; then
                    ep_log "Skip $component: already marked done. Use update or --upgrade to re-check versions."
                    ep_report_event "$component" "skipped" "already marked done" "" "" ""
                    ep_install_progress_done "$component"
                    continue
                fi
                if ep_state_is_done "$component"; then
                    ep_log "Re-checking installed $component for compatible updates."
                fi
                install_one "$component"
                if [ "$component" = "mihomo" ]; then
                    ep_prepare_install_proxy || true
                    proxy_attempted=1
                fi
            done
            ;;
        git|python|mihomo|conda|mamba|codex|github|tmux)
            if [ "$EP_COMPONENT" != "mihomo" ]; then
                ep_prepare_install_proxy || true
            fi
            install_one "$EP_COMPONENT"
            ;;
        *)
            ep_die "Unknown component: $EP_COMPONENT"
            ;;
    esac

    if [ "$own_report" = 1 ]; then
        ep_report_finish
        ep_log "Install report: $EP_REPORT_FILE"
    fi
}

run_update()
{
    EP_UPGRADE="1"
    run_install
}

run_apply_shell()
{
    ep_init
    ep_platform_detect
    ep_apply_shell_profile
}

run_resume()
{
    local -a options=(resume)
    if [ "${EP_ASSUME_YES:-0}" = 1 ]; then options+=(--yes); fi
    if [ "${EP_NON_INTERACTIVE:-0}" = 1 ]; then options+=(--non-interactive); fi
    ep_core install-progress -- "${options[@]}"
}

run_restore()
{
    if [ -n "${EP_ACTION:-}" ] || [ -r "${ENVPILOT_CONFIG_DIR:-$HOME/.config/envpilot}/latest-snapshot" ]; then
        local -a restore_args=()
        if [ -n "${EP_ACTION:-}" ]; then restore_args+=("$EP_ACTION"); fi
        if [ "$EP_PREVIEW" = 1 ]; then restore_args+=(--preview); fi
        ep_core restore ${restore_args[@]+"${restore_args[@]}"}
    else
        [ "$EP_PREVIEW" != 1 ] || ep_die 'Preview requires a versioned snapshot.'
        ep_init
        ep_platform_detect
        ep_config_load || return
        ep_restore_doctor_baseline
    fi
}

run_mihomo()
{
    ep_init
    ep_platform_detect
    ENVPILOT_CORE="$(ep_core_path)"
    export ENVPILOT_CORE
    case "$EP_MIHOMO_ACTION" in
        nodes|select|test)
            MIHOMO_RUNTIME_DIR="$(ep_mihomo_runtime_dir)"
            export MIHOMO_RUNTIME_DIR
            # Empty arrays are unset under nounset in Bash 3.2/4.2. Positional
            # parameters preserve zero, one or two optional names on all Bash versions.
            set -- "$EP_MIHOMO_ACTION"
            [ -z "$EP_MIHOMO_PORT" ] || set -- "$@" "$EP_MIHOMO_PORT"
            [ -z "$EP_MIHOMO_VALUE2" ] || set -- "$@" "$EP_MIHOMO_VALUE2"
            ep_core mihomo --format "$EP_UPDATE_FORMAT" -- "$@"
            return ;;
    esac
    if [ "${ENVPILOT_LANG:-auto}" = zh-CN ]; then
        ep_mihomo_cli "$EP_MIHOMO_ACTION" "$EP_MIHOMO_PORT" "$EP_MIHOMO_VALUE2" | "$(ep_core_path)" message --stream --lang zh-CN
    else
        ep_mihomo_cli "$EP_MIHOMO_ACTION" "$EP_MIHOMO_PORT" "$EP_MIHOMO_VALUE2"
    fi
}

run_codex()
{
    ep_init
    ep_platform_detect
    ep_codex_remote_cli "$EP_CODEX_ACTION" "$EP_CODEX_VALUE" "$EP_UPDATE_FORMAT"
}

run_reset()
{
    ep_init
    ep_core install-progress -- reset
    if [ -e "$EP_STATE_FILE" ]; then
        rm -f "$EP_STATE_FILE"
        ep_log "Removed state file: $EP_STATE_FILE"
    else
        ep_log "No state file to remove."
    fi
}

run_update_manifests()
{
    ep_update_manifests
}

run_update_mihomo_cache()
{
    local python
    python="$(command -v python3 || command -v python || true)"
    [ -n "$python" ] || ep_die "python3 or python is required to refresh the mihomo cache"
    "$python" "$ENVPILOT_ROOT/scripts/update-mihomo-cache.py"
}

run_self_test()
{
    bash "$ENVPILOT_ROOT/tests/run-tests.sh"
}

ep_unknown_command()
{
    local word="$1" helper suggestion=""
    shift
    if [[ "$word" =~ ^[A-Za-z-]{1,48}$ ]] && helper="$(ep_core_path)"; then
        suggestion="$("$helper" suggest "word=$word" "$@" | head -n 1)"
    fi
    case "${ENVPILOT_LANG:-${LANG:-}}" in
        zh*) printf '未知命令。%s\n' "${suggestion:+你想输入 $suggestion 吗？}" >&2 ;;
        *) printf 'Unknown command. %s\n' "${suggestion:+Did you mean $suggestion?}" >&2 ;;
    esac
    return 2
}

main()
{
    local original_args=("$@")
    parse_args "$@"
    case "$EP_COMMAND" in
        help|-h|--help|self-test|update-manifests|update-mihomo-cache) ;;
        version) show_version; return ;;
        init)
            local policy="${EP_INIT_POLICY:-check}"
            if [ ! -f "${EP_CONFIG_FILE:-${ENVPILOT_CONFIG_DIR:-$HOME/.config/envpilot}/config.yaml}" ] && [ -z "$EP_INIT_POLICY" ] && [ "${EP_NON_INTERACTIVE:-0}" != 1 ] && [ "${EP_ASSUME_YES:-0}" != 1 ] && [ -t 0 ]; then
                case "${ENVPILOT_LANG:-${LANG:-}}" in
                    zh*) printf '%s' '维护策略 [1 仅检查 / 2 夜间安装 03:00–05:00，默认 1] ' >&2 ;;
                    *) printf '%s' 'Maintenance [1 check only / 2 install at 03:00–05:00, default 1] ' >&2 ;;
                esac
                local answer
                IFS= read -r answer || return 1
                case "$answer" in 1|'') ;; 2) policy=nightly ;; *) ep_die 'Use 1 or 2.' ;; esac
            fi
            ep_core init --policy "$policy" --lang "${ENVPILOT_LANG:-auto}"; return ;;
        config)
            case "${EP_ACTION:-show}" in
                edit) ep_core config-edit ;;
                show|validate) ep_core "${EP_ACTION:-show}" ;;
                migrate)
                    if [ "$EP_PREVIEW" != 1 ] && [ "${EP_ASSUME_YES:-0}" = 1 ]; then ep_core config-migrate --apply
                    else ep_core config-migrate --preview; fi ;;
                export)
                    case "$EP_PORTABLE:$EP_CODEX_PREFERENCES" in
                        1:0) ep_core config-portable ;; 0:1) ep_core config-codex-preferences ;;
                        *) ep_die 'Choose --portable or --codex-preferences' ;;
                    esac ;;
                *) ep_unknown_command "$EP_ACTION" config ;;
            esac
            return ;;
        completion) ep_core completion "$EP_ACTION"; return ;;
        preflight) ep_core host-preflight --target "$EP_ACTION" --format "$EP_UPDATE_FORMAT"; return ;;
        doctor) ep_core updates status --format "$EP_UPDATE_FORMAT" || return; if [ "$EP_UPDATE_FORMAT" = json ]; then return; fi; ep_config_load || return ;;
        updates)
            ep_core updates "${EP_ACTION:-status}" --format "$EP_UPDATE_FORMAT" --days "$EP_HISTORY_DAYS" --component "$EP_HISTORY_COMPONENT" --host "$EP_HISTORY_HOST" --scope "$EP_HISTORY_SCOPE"; return ;;
        plan) ep_plan_config; return ;;
        restore) run_restore; return ;;

        apply|apply-shell|install|update|upgrade|setup-command|rollback|shell|self-update|snapshot|run|mihomo|codex|resume|reset) ep_config_load || return ;;
        *) ep_unknown_command "$EP_COMMAND" ;;
    esac
    case "$EP_COMMAND" in
        mihomo)
            case "$EP_MIHOMO_ACTION" in
                start|stop|restart|select|port|ports|update-subscription|subscription)
                    if [ "${ENVPILOT_UPDATE_LOCK_HELD:-0}" != 1 ]; then
                        "$(ep_core_path)" update-lock -- bash "$ENVPILOT_ROOT/envpilot.sh" "${original_args[@]}"
                        return
                    fi ;;
            esac ;;
        install|update|upgrade|self-update|apply|resume|reset)
            if [ "${ENVPILOT_UPDATE_LOCK_HELD:-0}" != 1 ]; then
                "$(ep_core_path)" update-lock -- bash "$ENVPILOT_ROOT/envpilot.sh" "${original_args[@]}"
                return
            fi ;;
    esac
    case "$EP_COMMAND" in
        apply) ep_apply_config ;;
        snapshot) ep_snapshot ;;
        run)
            # Let the core report a missing command, including on older Bash.
            "$(ep_core_path)" run --config "${EP_CONFIG_FILE:-${ENVPILOT_CONFIG_DIR:-$HOME/.config/envpilot}/config.yaml}" -- ${EP_RUN_ARGS[@]+"${EP_RUN_ARGS[@]}"}
            ;;
        shell) ep_init; ep_platform_detect; ep_core shell "${EP_ACTION:-install}" --shell "$(basename "${SHELL:-bash}")" ;;
        self-update) ep_history_begin envpilot; ep_self_update; ep_history_finish 0 ;;
        doctor) run_doctor ;;
        install) run_install ;;
        update|upgrade) run_update ;;
        apply-shell) run_apply_shell ;;
        setup-command) ep_init; ep_setup_command ;;
        rollback) ep_init; ep_rollback_latest ;;
        mihomo)
            case "$EP_MIHOMO_ACTION" in
                update-subscription|subscription)
                    ep_history_begin subscription
                    run_mihomo
                    ep_history_finish 0 ;;
                *) run_mihomo ;;
            esac ;;
        codex) run_codex ;;
        resume) run_resume ;;
        reset) run_reset ;;
        update-manifests) run_update_manifests ;;
        update-mihomo-cache) run_update_mihomo_cache ;;
        self-test) run_self_test ;;
        help|-h|--help) usage ;;
        *) usage; exit 2 ;;
    esac
}

main "$@"
