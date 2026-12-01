# envpilot

[English](README.en.md) · [GitHub](https://github.com/zhangyehao/envpilot) · [Gitee](https://gitee.com/zhangyehao0422/envpilot)

为工作站、HPC 和远程 SSH 环境安装、配置和维护用户态工具。一个 YAML 管理安装、Shell 接入、代理、Codex 运行环境与定时更新；保留原 profile、认证和会话。

## 快速开始与更新

### 第一次使用

```bash
git clone https://github.com/zhangyehao/envpilot.git "$HOME/envpilot"
cd "$HOME/envpilot"
bash envpilot.sh setup-command
export PATH="$PATH:$HOME/.local/bin"
envpilot init --lang zh-CN
envpilot config edit
envpilot plan
envpilot apply
```

国内可将仓库地址换为 `https://gitee.com/zhangyehao0422/envpilot.git`。源码安装会获取并校验匹配的配置工具，无需 Go/Python/Node。离线使用 [Release 平台包](https://github.com/zhangyehao/envpilot/releases/latest)，并准备组件本身的离线资源。

`bootstrap.sh` 仍支持 partial clone 与 sparse-checkout，只获取匹配架构的已有 Mihomo 缓存，适合需要减少克隆体积的用户。

`init` 不覆盖已有配置。初始 `install.components: []` 不安装组件；改成例如 `[mihomo, codex, git]` 后执行 `plan → apply`。登录由对应软件处理。新用户默认只接入 envpilot，代理、Conda、module 和旧快捷命令需主动开启。

从 **0.3.0** 起，确认执行 `apply-shell` 会安装 `~/.local/bin/envpilot`；`setup-command` 可独立登记入口。PATH 生效后，在任意目录运行 `envpilot ...`，等价于 `bash /仓库路径/envpilot.sh ...`。移动仓库后重新登记。

Windows PowerShell，在源码或平台包目录执行：

```powershell
.\envpilot.ps1 setup-command
$env:PATH += ';' + (Join-Path $HOME '.local/bin')
envpilot init -Lang zh-CN
envpilot config edit
envpilot plan
envpilot apply
```

### 更新已有安装

**0.6.0** 可恢复损坏的主配置、续跑原安装步骤，并在夜间识别 Codex 节点上的旧服务。先运行 `envpilot self-update` 和 `envpilot version`；用 `envpilot doctor` 查看尚未恢复的故障，用 `envpilot preflight network` 检查定时任务的网络路径。相同的 Mihomo 订阅会保留当前连接。新建 Codex 配置使用 512000 个上下文 token，达到 450000 个 token 时触发自动压缩。[更新与恢复](docs/UPGRADE.zh-CN.md) · [完整配置](examples/config.example.zh-CN.yaml)

**0.5.1** 在受管 Git 构建前探测本机工具链，独立 Python 解压前校验下载文件的 SHA-256。在 Linux/macOS 维护节点运行 `envpilot preflight git` 和 `envpilot preflight python` 检查安装条件。已有 Anaconda 开发库的旧集群可配置 `git.dependency_prefix: ~/anaconda3`。[Git 和 Python](docs/GIT-PYTHON.zh-CN.md)

**0.5.0** 将自动维护放进 `envpilot doctor`。升级时会为已有主配置补上新增字段、默认值和说明，保留已有值和注释。升级后打开新终端，可用 Tab 补全命令，例如输入 `envpilot codex mo` 后按 Tab 得到 `models`。

**0.4.0 及以上：**

```bash
envpilot self-update                 # 更新 envpilot、配置工具和管理脚本
envpilot version
envpilot update codex                # 更新组件，也可换成 git、mihomo 等
envpilot codex remote status
```

`envpilot codex remote status` 可对照上次检查到的上游稳定版、持久安装、节点运行副本以及控制 socket 握手返回的版本。更新遇到正在执行的任务或无法确认空闲时，会把切换延后。用 `envpilot codex models refresh` 获取当前供应商、CLI 内置及运行服务的目录，再用 `envpilot codex models status` 查看各自的结果和最近成功时间。

**0.3.0** 没有 `self-update`，先运行一次升级桥接脚本。它检查源码修改/分叉、备份旧文件、拉取稳定标签并迁移配置，不强制重置仓库：

```bash
curl -fL --retry 3 https://raw.githubusercontent.com/zhangyehao/envpilot/main/scripts/upgrade.sh -o /tmp/envpilot-upgrade.sh
bash /tmp/envpilot-upgrade.sh "$HOME/envpilot"
export PATH="$PATH:$HOME/.local/bin"
envpilot version
```

也可以手动更新已有源码，**拉取成功后**再登记入口：

```bash
cd "$HOME/envpilot" && git pull --ff-only origin main
bash envpilot.sh setup-command
envpilot apply-shell
envpilot codex remote enable         # 仅已使用 Codex 远程服务时需要
```

Git 自更新要求工作区干净、可快进至稳定标签；平台包自更新校验 SHA-256，并切换到新版本目录。[升级与恢复](docs/UPGRADE.zh-CN.md) 包含完整平台包命令和恢复方法。

### 更新代理订阅与选择节点

0.4.5 起，不需要手写控制接口命令：

```bash
envpilot mihomo update-subscription  # 从受保护引用读取链接，先直连、再尝试代理
envpilot mihomo start                # 原来停止时需要
envpilot mihomo select               # 按编号选择策略组和节点，自动保存
envpilot mihomo status
```

`nodes` 查看候选项，`test "策略组"` 测试组内直接代理节点，`restart` 重启后恢复有效选择。嵌套组和 DIRECT/REJECT 需用 `test "策略组" "成员名"` 明确指定。无法在服务器下载订阅时，可上传完整 Clash YAML，先执行 `chmod 600 ~/subscription.yaml`，再执行 `envpilot mihomo update-subscription --file ~/subscription.yaml`。[Mihomo 使用说明](docs/MIHOMO.zh-CN.md) 包含 PowerShell 选项、指定网络路径和恢复流程。

希望“烟火云”显示在策略组菜单前面时，运行 `envpilot config edit`，将下面字段合并到已有的 `mihomo` 段：

```yaml
mihomo:
  group_order: ["烟火云"]
```

保存后，下次 `nodes` 和 `select` 即采用这个组顺序。默认 `[]` 按名称排序；指定组优先，其余组仍按名称排序，暂不存在的组名忽略。这个设置只调整组的显示顺序，不改变组内节点顺序、当前选择或代理路由，无需重启服务。

### 定时检查与夜间自动安装

已登记的任务每次唤醒都会读取主配置。只让 Git 检查版本时，在已有的 `updates.policies.git` 下设 `auto_apply: false`。保存后运行 `envpilot doctor` 即可查看生效策略和登记情况。首次登记或切换主配置文件路径时执行 `envpilot updates enable`。

首次运行 `envpilot init` 时选择「仅检查」或「夜间安装」。脚本中可显式运行 `envpilot init --policy check --non-interactive` 或将 `check` 换为 `nightly`。默认每 3 天检查，安装窗口为本机时间 03:00–05:00。**选择策略后，还要在负责维护的服务器上执行一次 `envpilot updates enable` 登记定时任务。**

例如，要在共享 home 的 `login02` 上每天检查并更新 Codex、每 3 天夜间刷新订阅，而 Conda 和 Mamba 只提示，编辑主配置里已有的对应字段：

```yaml
updates:
  maintenance_host: login02  # 替换为自己的维护节点；单机可以留空
  interval_days: 3
  auto_apply: false
  window_start: "03:00"
  window_end: "05:00"
  timezone: Asia/Shanghai
  policies:
    codex: {interval_days: 1, auto_apply: true}
  subscription: {enabled: true, interval_days: 3}
  models: {enabled: true, interval_days: 3}
```

`updates.subscription.enabled` 默认关闭。开启后，envpilot 在 Mihomo 的维护窗口内使用已保存的订阅引用刷新。替换成功可能重启代理，下载或校验失败时保留原订阅。组件策略中填 `null` 表示继承全局设置。

```bash
envpilot config validate
envpilot updates enable
envpilot doctor                      # 策略、真实登记、上次触发、各组件成功时间和窗口
envpilot updates check               # 立即检查
envpilot updates history             # 最近 30 天的更新
envpilot updates history --days 90 --component codex
```

手动更新可执行 `envpilot update COMPONENT`。禁用已登记的定时任务用 `envpilot updates disable`。[更新机制与历史](docs/UPDATES.zh-CN.md)

## 配置文件说明

查看旧配置缺什么可执行 `envpilot config migrate --preview`。输出同时列出默认值、当前生效值及来源；`envpilot config migrate --yes` 会先建快照，再补缺项。正常的 `self-update` 自动执行这一步。换服务器时，`envpilot preflight` 检查新机，`envpilot config export --portable` 导出可迁移 YAML；模型偏好可单独导出。[换服务器](docs/HOSTS.zh-CN.md)

主配置：`~/.config/envpilot/config.yaml`。优先级：命令参数 → 已声明的环境变量覆盖 → YAML → 默认值。

- [完整中文样例](examples/config.example.zh-CN.yaml)：全部可配置字段、参数与注释。
- [Complete English example](examples/config.example.en.yaml)。
- [配置与受保护文件说明](docs/CONFIG.zh-CN.md)：不同引用方式、文件内容与权限。

**订阅链接**写入 `~/.config/mihomo/subscription.url`，只写一行 URL；YAML 中使用 `mihomo.subscription.file` 引用。**密钥**通常写入 `~/.config/secrets/api.env`，例如 `OPENAI_API_KEY='你的密钥'`，通过 `secrets.file` 和 `codex.api_key.env: OPENAI_API_KEY` 引用。也可使用仅含一行密钥的文件并配置 `codex.api_key.file`，这时将 `env` 留空。Unix 文件应属于当前用户、权限 `600`；实际密钥/订阅链接不要写入 YAML、命令行参数或 Git。

让普通 Shell 优先使用受管 Git/Python（Linux/macOS）：

```yaml
shell:
  prefer_managed: [git, python]
```

若尚未安装受管版本，设置此项后执行 `envpilot install git` 和 `envpilot install python`。即使系统版本可用，也会在用户目录安装独立版本；不替换系统文件。定时更新不会主动安装缺失的组件。Windows 的 Git/Python 仍由原包管理器维护。

```bash
envpilot apply-shell
# 打开新终端，或在 Bash 中重新加载：
source ~/.bashrc
command -v git
command -v python3
```

未激活 Python 环境时，路径应指向安装前缀下的 `git/current/bin/git`、`python/current/bin/python3`。已激活 Conda/venv 时保留环境的 Python。同名用户 alias/函数不会被覆盖，可用 `type -a git python3` 检查。

修改后运行 `envpilot config validate`；安装与 Shell 设置通过 `plan → apply` 应用。定时更新每次读取 YAML。旧 `shell.local` 保留；Bash/zsh/PowerShell profile 只加入短加载块，不整体替换。

## 各类命令解析

| 目的 | 命令 |
| --- | --- |
| 版本与帮助 | `envpilot version` / `-v` / `-V`；`envpilot help` / `-h` / `-help` |
| 配置 | `envpilot init`；`envpilot config edit/validate/show` |
| 预览并应用 | `envpilot plan`；`envpilot apply` |
| 无交互应用 | Bash：`--yes --non-interactive`；PowerShell：`-Yes -NonInteractive` |
| 安装 / 更新组件 | `envpilot install COMPONENT`；`envpilot update COMPONENT` |
| 更新 envpilot 自身 | `envpilot self-update` |
| 检查 / 运行到期策略 | `envpilot updates check`；`envpilot updates run` |
| 定时任务 / 状态 / 历史 | `envpilot updates enable/disable/status/history` |
| 查看 / 补齐新增配置 | `envpilot config migrate --preview`、`envpilot config migrate --yes` |
| 检查主机 / 搬迁偏好 | `envpilot preflight`、`envpilot config export --portable` |
| 模型目录 | `envpilot codex models status`、`envpilot codex models refresh` |
| Tab 补全脚本 | `envpilot completion bash`（也支持 zsh、powershell） |
| Shell 接入 / 移除 | `envpilot apply-shell`；`envpilot shell remove` |
| 独立子进程环境 | `envpilot run -- COMMAND ...` |
| 诊断 / 快照 / 恢复 | `envpilot doctor`；`envpilot snapshot`；`envpilot restore` |
| Codex 服务 | `envpilot codex remote status/enable/verify/restart/stop` |
| 代理服务 / 订阅 | `envpilot mihomo start/stop/restart/status/ports/update-subscription` |
| 代理节点 | `envpilot mihomo nodes/select/test` |
| 中断安装 / 状态重置 | `envpilot resume`；`envpilot reset`（不卸载） |

表格中的 `/` 表示可选子命令，执行时选择一个。[命令说明](docs/COMMAND.zh-CN.md) 提供具体示例。

## 软件目录

| 软件 | 用途与文档 |
| --- | --- |
| [Mihomo](docs/MIHOMO.zh-CN.md) | 代理、订阅、节点选择与端口 |
| [Git / Python](docs/GIT-PYTHON.zh-CN.md) | 兼容的用户态工具，保留系统安装 |
| [Conda / Mamba](docs/CONDA-MAMBA.zh-CN.md) | 包与环境管理，保留已有环境 |
| [Codex](docs/CODEX.zh-CN.md) | CLI、完整节点运行目录与 app-server |
| [GitHub CLI / tmux](docs/GITHUB-TMUX.zh-CN.md) | GitHub 操作与持久终端 |

## 其它内容

- [Shell 接入](docs/SHELL-CONFIG.zh-CN.md)、[升级与恢复](docs/UPGRADE.zh-CN.md)、[更新与历史](docs/UPDATES.zh-CN.md)。
- [维护与分支](docs/OPERATIONS.zh-CN.md)：`main` 是已集成代码，标签是不可变发布点；机器人分支承载定期更新 PR，可在合入后重建；已合并的普通开发分支可删除。
- [架构](docs/ARCHITECTURE.md)、[扩展组件](docs/EXTENDING.zh-CN.md)、[运维指南](docs/ENVPILOT-SKILL.md)、[变更记录](CHANGELOG.md)。
- 维护者从本机向 Gitee 上传发行附件，GitHub Actions 在上传完成后核验两站的下载和升级入口。发布步骤见[维护者备忘](docs/OPERATIONS.zh-CN.md#发布和-gitee-附件额度)。

许可证：MIT。
