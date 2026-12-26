#!/usr/bin/env bash
# One-time bridge for 0.3.0 (which has no self-update command).
set -euo pipefail
umask 077
root="${1:-$HOME/envpilot}"
config_dir="${ENVPILOT_CONFIG_DIR:-$HOME/.config/envpilot}"
config_file="${ENVPILOT_CONFIG_FILE:-$config_dir/config.yaml}"
if [ ! -f "$root/envpilot.sh" ] || [ ! -f "$root/VERSION" ]; then
    printf 'Not an envpilot source checkout / 不是 envpilot 源码目录: %s\n' "$root" >&2; exit 1
fi
root="$(cd "$root" && pwd -P)"
# This bridge also runs on systems where cron's Git lacks -C and --sort.
git_bin="${ENVPILOT_PREFIX:-$HOME/software}/git/current/bin/git"
repo_git() (cd "$root" && "$git_bin" "$@")
if [ ! -x "$git_bin" ] || [ "$(repo_git rev-parse --show-toplevel 2>/dev/null)" != "$root" ]; then
    git_bin="$(command -v git)" || { printf 'Git required / 未找到可用的 Git。\n' >&2; exit 1; }
fi
[ "$(repo_git rev-parse --show-toplevel)" = "$root" ] || {
    printf 'Invalid checkout root / 目录不是仓库根目录。\n' >&2; exit 1
}
status="$(repo_git status --porcelain)"
[ -z "$status" ] || {
    printf 'Save local changes first / 请先保存源码中的未提交修改。\n' >&2; exit 1
}
release="$(repo_git ls-remote --tags origin | awk '$2 ~ /^refs\/tags\/v[0-9]+\.[0-9]+\.[0-9]+$/ {print substr($2,12), $1}' |
    LC_ALL=C sort -t. -k1,1nr -k2,2nr -k3,3nr | sed -n '1p')"
[ -n "$release" ] || { printf 'No stable release / 未找到稳定版。\n' >&2; exit 1; }
read -r version object <<< "$release"
ref="refs/tags/v$version"
repo_git fetch --no-tags origin "$ref"
if [ "$(repo_git rev-parse --verify FETCH_HEAD)" != "$object" ] || [ "$(repo_git show "$object:VERSION")" != "$version" ]; then
    printf 'Release mismatch / 标签与获取的版本不符。\n' >&2; exit 1
fi
if existing="$(repo_git rev-parse --verify "$ref" 2>/dev/null)"; then
    [ "$existing" = "$object" ] || { printf 'Local tag conflict / 本地标签冲突。\n' >&2; exit 1; }
else
    repo_git update-ref "$ref" "$object" ""
fi
repo_git merge-base --is-ancestor HEAD "$ref" || {
    printf 'Checkout is ahead or diverged; preserved / 当前源码超前或有分叉，已保留。\n' >&2; exit 1
}
# Preserve the pre-migration files even when the old installer has no snapshots.
backup="$config_dir/upgrade-backups/$(date -u +%Y%m%dT%H%M%S)-$$"
mkdir -p "$backup"
for relative in .bashrc .zshrc .config/envpilot/shell.local .config/envpilot/config.yaml .local/bin/envpilot; do
    if [ -f "$HOME/$relative" ]; then
        mkdir -p "$backup/$(dirname "$relative")"
        cp -p "$HOME/$relative" "$backup/$relative"
    fi
done
repo_git rev-parse HEAD > "$backup/source-commit"
repo_git merge --ff-only "$ref"
bash "$root/envpilot.sh" setup-command --config "$config_file"
if [ ! -e "$config_file" ]; then bash "$root/envpilot.sh" init --config "$config_file"; fi
bash "$root/envpilot.sh" config validate --config "$config_file"
bash "$root/envpilot.sh" apply-shell --yes --non-interactive --config "$config_file"
# Refresh copied component managers using the new helper.
core_path="$config_dir/core-path"
[ -r "$core_path" ] || exit 1
IFS= read -r core < "$core_path"
"$core" refresh --root "$root" --config "$config_file"
bash "$root/envpilot.sh" version
printf 'Upgrade backup / 升级前备份: %s\n' "$backup"
printf 'Next / 后续: envpilot self-update; envpilot updates enable\n'
