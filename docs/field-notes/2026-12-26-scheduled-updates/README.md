# EnvPilot v0.6.0 定时更新现场记录

2026 年 12 月 26 日，在一台使用共享家目录的 CentOS 7 x86_64 登录节点上复核了夜间更新。现场运行 `v0.6.0`（`23cc22b`），cron 每小时第 17 分钟唤醒，每个组件间隔 3 天检查，安装窗口为北京时间 03:00–05:00。

[现场脚本](scheduled-updates.sh) 是该节点的临时兼容实现，供维护者复现。脚本依赖 Linux `/proc`、Bash、`$HOME/software/miniconda3`、`$ENVPILOT_CONFIG_DIR/updates/python-tools/jq` 和 Mihomo 的 `linux-amd64-compatible` 发行包。仓库中的副本仅作为附件，实际加载由节点上的定时入口控制。

## Codex 已安装新版，控制服务仍运行旧版

12 月 24 日持久安装升级到 `0.180.0`，控制 socket 的握手和运行进程仍为 `0.172.0`。`envpilot codex remote verify` 还报告节点运行包缺少 `codex-code-mode-host`。

cron 的 `PATH` 包含 `$HOME/.local/bin:/usr/local/bin:/usr/bin:/bin`，`ss` 位于 `/usr/sbin`。在 procps-ng 3.3.10 上，`ps -u "$(id -u)" -o pid=,args=` 的输出中缺少识别服务所需的参数。加 `-ww` 或让 `ss` 可见后，管理器可以识别同一个监听进程。

现场将 `~/.local/bin/ss` 链接到 `/usr/sbin/ss`，确认服务空闲后通过 EnvPilot 切换并复核。

```bash
ln -s /usr/sbin/ss "$HOME/.local/bin/ss"
envpilot codex remote reconcile
envpilot codex remote verify
envpilot codex remote status
```

两个运行进程、节点文件和控制服务握手均为 `0.180.0`。在精简的 cron 环境里再次执行 `verify` 通过。

**后续回归**　检查 `internal/config/update_schedule.go` 和 `templates/codex-remote.sh`。覆盖精简 PATH、缺少 `ss`、长命令行和 socket 软链接。检查持久包、进程和握手的版本差异。活动任务或状态未知时应推迟切换，等待空闲后再验证。

## Conda 和 Mamba 求解成功但版本停滞

`components/conda.sh` 使用 `conda update -n base conda`，`components/mamba.sh` 使用 `conda install -n base ... mamba`。两条路径都返回已满足请求，EnvPilot 记录 `compatible`。普通联合更新也保留旧版，追加 `--update-deps` 的预演反而建议降级两个工具。

现场通过已有的清华 conda-forge 镜像和 libmamba 求解器联合指定 `conda=26.11.1 mamba=2.10.0 jsonpatch jsonpointer`，先预演再执行。后两个包用于保留求解器原计划移除的依赖。Conda 从 `26.1.1` 升至 `26.11.1`，Mamba 从 `2.3.2` 升至 `2.10.0`。实际事务与预演相符，base Python 为 `3.12.11`，其余 18 个环境的历史文件摘要一致。

后续定时更新采用单组件约束。脚本通过 `latest-component --target` 查询当前目标，把目标精确版本和另一工具的已装版本下限追加到该进程的 `CONDA_PINNED_PACKAGES`。用升级前的 201 条包记录分别重放两次 `--dry-run`，均能选中预期版本。该约束只保护另一管理工具的版本，维护者仍需检查事务中的依赖移除。

**后续回归**　覆盖已满足的裸包名、镜像滞后、用户已有约束和不可解事务。对比求解计划与安装后的实际版本，明确展示保留旧版的原因，并检查另一管理工具是否被降级。

## Mihomo 停服后直连下载失败

`components/mihomo.sh` 在获取在线安装包前停止现有代理。现场直连下载失败，先恢复 `1.19.35` 服务，再通过代理下载 `1.19.36`，校验官方 SHA-256 和 gzip 数据后，以 `--mode offline --asset-path` 交给原安装器。配置文件摘要一致，运行版本为 `1.19.36`，经代理访问 GitHub 和 npm 均返回 HTTP 200。

脚本在调用安装器前预取并校验发行包。模拟下载失败时，脚本返回非零，安装器尚未被调用。成功路径预取的文件解压后与已安装二进制逐字节相同。回退启动仅尝试恢复原来运行的服务，完整的二进制回滚仍需上游实现。

**后续回归**　覆盖直连不可用、摘要不符、压缩包损坏、启动失败和更新前服务已停止。切换前完成验证，切换失败时恢复旧版和原运行状态，并验证代理连通性。

## 现场接入与移除

节点原有 `updates/run.sh` 在 `envpilot updates tick` 前导出 `BASH_ENV="$ENVPILOT_CONFIG_DIR/updates/component-env.sh"`。现场把附件放在 `~/.config/envpilot/updates/scheduled-updates.sh`，并在 `component-env.sh` 末尾追加一行。

```bash
. "$HOME/.config/envpilot/updates/scheduled-updates.sh"
```

脚本仅在 `ENVPILOT_UPDATE_ORIGIN=automatic` 的目标安装进程中生效。以上验证包括实际手动升级、精简环境复核、求解预演和下载故障模拟。后续正式版本发布后，还需观察一次真实的跨版本夜间更新。

原生修复可用后，先在相同的 cron 环境中停用相应兼容逻辑并复验。全部通过后移除上述加载行和现场脚本，保留原有 Git、Python 配置。确认原生服务检测能独立工作后，核实 `~/.local/bin/ss` 仍是本次创建且指向 `/usr/sbin/ss` 的链接，再移除该链接。
