# 升级与恢复

[English](UPGRADE.md)

## 升级到 0.8.0：先让旧版能更新自己

从 0.7.0 升级时先保存现场补丁及配置，执行 `envpilot snapshot`。更新退出后运行 `envpilot config validate`、`envpilot config migrate --preview`。新增 `conda.probe_mode` 和 `conda.full_probe_interval_days` 默认值为 `full` 和 `7`。需要补缺时核对预览后运行 `envpilot config migrate --yes`。无需重新登记同一路径的调度任务。

在登记了定时任务的节点上，用原账号执行。若有自定义配置，所有命令继续带原来的 `--config 路径`。Git 安装从原仓库的 `origin` 读取稳定标签；平台包按 `install.release_source` 下载。两种安装都从原命令开始：

```bash
envpilot version
envpilot self-update
```

**0.4.7 等旧版在定时任务中报 `unknown option: -C` 或 `--sort`**：交互终端和 cron 可能找到不同的 Git。旧更新器在拉取新代码之前就需要这些参数，因此要先救援一次。确认已有受管 Git 能运行，再仅为本次升级把它放到 PATH 最前面。自定义安装目录时，将 `$HOME/software` 换为实际的 `install.prefix`。

```bash
"$HOME/software/git/current/bin/git" --version &&
  PATH="$HOME/software/git/current/bin:$PATH" "$HOME/.local/bin/envpilot" self-update
```

没有可用的新版 Git 时，可按下方“更新已有源码仓库”手工快进，再执行 `bash envpilot.sh apply-shell`。没有可访问的仓库时，按“改用平台包升级”在联网机器上下载对应架构的包和校验文件，拷贝到服务器后从校验步骤继续。`E_UPDATE_DIRTY`、`E_UPDATE_DIVERGED`、`E_UPDATE_RELEASE` 分别表示有本地修改、不能快进、稳定标签或 `VERSION` 异常，先检查 `git status` 和 `git log -1`，不要强制重置或覆盖标签。

**0.3.0 没有 `self-update`**。在已有的 Git 安装目录外下载新版桥接脚本，执行时将原仓库路径传给它。使用 Gitee 时，改用 `https://gitee.com/zhangyehao0422/envpilot/raw/v0.8.0/scripts/upgrade.sh`，并给升级命令设置 `ENVPILOT_RELEASE_SOURCE=gitee`。脚本先备份，随后快进到 `origin` 提供的最新稳定标签。

```bash
curl -fL --retry 3 https://raw.githubusercontent.com/zhangyehao/envpilot/v0.8.0/scripts/upgrade.sh \
  -o "$HOME/envpilot-upgrade.sh" &&
  bash "$HOME/envpilot-upgrade.sh" "$HOME/envpilot"
```

**升级后核对**（手动拉取和 0.3.0 桥接不会补写旧版尚未记录的历史）：

```bash
envpilot version
envpilot config validate
envpilot doctor
envpilot updates status
envpilot updates history --component envpilot
```

**0.6.0 用户开启连续失败提醒**：平台包更新会让旧程序先写完升级历史，再由同一节点的新版 `envpilot config validate` 补齐 YAML。旧文件中的 `updates.notify: false` 会保留。若希望某个组件连续三个维护窗口失败时提醒一次，用 `envpilot config edit` 修改已有的 `updates` 段，不要重复添加整个段：

```yaml
updates:
  notify: true
  alert_after_windows: 3
```

已登记的定时任务下次运行会读取新配置；同一窗口的多次重试只计一次，恢复后静默解除。该设置控制本地交互提醒，不会自动开启软件安装或向外发送消息。

0.7.0 的源码自更新优先试用 `install.prefix/git/current/bin/git`，不可用时检查 PATH，避免依赖 `git -C` 和版本排序参数。无需为此改 `.bashrc` 或每次重写定时启动脚本。检查实际登记的配置路径、维护节点及上次触发时间；只有尚未登记且希望启用调度时，才执行 `envpilot updates enable`。曾手工添加 `BASH_ENV` 或 PATH 补丁的用户，先按 [Git 和 Python](GIT-PYTHON.zh-CN.md) 验证，再备份并移除自己的临时补丁。

## 0.6.0 的快照和续跑

如果主配置写坏了，从原来使用的账号和配置目录运行以下命令。使用自定义配置路径的安装要带上原来的 `--config 路径`。

```bash
envpilot restore --preview
envpilot restore
envpilot config validate
```

也可以在 `restore` 后指定某次快照的目录。预览仅列出将恢复或移除的路径。YAML 损坏时，从用户的 envpilot 快照目录读取已保存的配置和安装位置。文件恢复不回滚系统包管理器事务。

从本版起，手动 `install`、`update` 或 `apply` 会记录请求的阶段。遇到断电或失败时，`envpilot resume` 用同一节点、同一配置路径的最近一份未完成记录，继续原来的组件、安装目录和在线或离线模式。旧版只有“已完成”标记，无法推断原请求范围；这类旧安装请重复原命令。`envpilot reset` 清除当前配置的续跑记录。

从 0.5.1 平台包自更新后，旧程序先把实际升级结果写入历史。首次用新版读取配置时会自动补齐 YAML 字段。可运行 `envpilot config validate` 完成补齐，再用 `envpilot updates history --component envpilot` 核对升级前后版本。

如果 **0.5.1 平台包**使用 Gitee 更新源时收到 `403 Rate Limit Exceeded`，旧客户端查询版本所用的匿名 API 已对当前出口限流。可按下方“改用平台包升级”选择 Gitee 下载地址，直接校验并安装新版，再用原配置登记入口。自 0.6.0 起，在该 API 受限时会尝试从公开发行页查询版本。

## 0.5.0 的完整主配置

`init` 将所有可配置字段和说明写入主 YAML。`self-update`（Git 或平台包）调用新版入口时会给已有文件补缺，并在写入前保存快照。手动拉取源码后执行 `envpilot apply-shell` 也会补齐。要单独预览和应用：

```bash
envpilot config migrate --preview
envpilot config migrate --yes
envpilot config validate
```

预览列出要补的键、当前生效值和来源。继承全局的组件策略写入 `null`，临时的环境变量值不会写入 YAML。已有注释、选择的订阅来源和端口保留。重复迁移无需写入。PowerShell 可使用 `-Preview` 和 `-Yes`。

## 已安装 0.4.x：直接更新

```bash
envpilot self-update
envpilot version
envpilot config validate
envpilot plan
```

Git 安装要求工作区干净且可快进到稳定版；分叉或未提交修改会保留，不强制覆盖。平台包安装验证 SHA-256 后使用新的版本目录。更新 envpilot 不会自动更新所有组件；组件更新使用 `envpilot update COMPONENT`。

### 升级到 0.4.7 后使用 Mihomo

0.4.7 增加可选的策略组显示顺序。执行上方 `self-update` 并用 `envpilot version` 确认版本至少为 0.4.7；在已有 `mihomo` 配置段中加入 `group_order: ["烟火云"]`，下次 `nodes` 和 `select` 即将该组优先显示。默认 `[]` 保留按名称排序，其余组仍按名称排序，暂不存在的名称忽略。此设置不改变节点选择或路由，具体步骤见 [Mihomo](MIHOMO.zh-CN.md#把常用策略组放到前面)。

0.4.6 的旧 Bash 修复继续保留：0.4.5 在 Bash 4.2（如 4.2.46）下，不带组名运行 `envpilot mihomo nodes`、`select` 或 `test` 可能报 `args[@]: unbound variable`。这是命令转发错误，不能据此判断 Mihomo 服务已停止；升级无需重新安装 Mihomo 或清除订阅。

`self-update` 会刷新已安装的管理脚本，保留订阅引用、配置和端口。Mihomo 已在运行时：

```bash
envpilot mihomo nodes
envpilot mihomo select
```

这会把你确认的选择保存到当前节点的持久记录，供后续重启及订阅更新恢复。旧版临时缓存里已经丢失的选择无法还原；重新选择一次即可。升级 envpilot 不会替你下载订阅或决定使用哪个节点。

订阅下载默认先直连、失败后尝试代理，可用 `--network direct` 单独验证直连；整个服务器无法下载时使用 `envpilot mihomo update-subscription --file PATH` 导入完整 Clash YAML，Unix 上先执行 `chmod 600 PATH`。PowerShell 对应选项为 `-Network` 和 `-SubscriptionFile`。停止 Mihomo 不会清除当前 Shell 的代理变量。完整步骤见 [Mihomo](MIHOMO.zh-CN.md)。

## 更新已有源码仓库

如果仓库已在 `~/envpilot`，执行以下命令。安装在其他位置时，修改第一行路径：

```bash
cd "$HOME/envpilot" && git pull --ff-only origin main
```

只有拉取成功后才继续下方“登记入口并应用配置”。不要再次向已有的 `envpilot` 目录执行 `git clone`，也不需要为普通升级重命名旧仓库。出现本地修改或分叉错误时，先用 `git status` 查看并保存自己的修改，不要使用强制重置。

若还没有仓库，才使用下面的首次克隆命令：

```bash
git clone https://github.com/zhangyehao/envpilot.git "$HOME/envpilot" && cd "$HOME/envpilot"
# 使用 Gitee 时，将上面的仓库地址换成：
# https://gitee.com/zhangyehao0422/envpilot.git
```

`bash envpilot.sh ...` 必须在仓库目录内执行；也可使用 `bash "$HOME/envpilot/envpilot.sh" ...`。克隆完成后仍停留在原目录，不会自动进入仓库。

## 改用平台包升级（Linux/macOS）

平台包附带匹配的配置工具。下面命令自动选择系统与架构，下载固定的 0.8.0 版本、校验 SHA-256，并解压到新的目录。它们不会覆盖旧源码目录：

```bash
(
  set -eu
  version=0.8.0
  case "$(uname -s)" in Linux) os=linux ;; Darwin) os=darwin ;; *) echo '请使用匹配系统的平台包'; exit 1 ;; esac
  case "$(uname -m)" in x86_64|amd64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;; armv7l) arch=armv7 ;; *) echo '不支持此架构'; exit 1 ;; esac
  asset="envpilot-$version-$os-$arch.tar.gz"
  base="https://github.com/zhangyehao/envpilot/releases/download/v$version"
  # 仅当 Gitee 对应版本附件已齐全时改用：base="https://gitee.com/zhangyehao0422/envpilot/releases/download/v$version"
  mkdir -p "$HOME/Downloads/envpilot-$version"
  cd "$HOME/Downloads/envpilot-$version"
  curl -fL --retry 3 "$base/$asset" -o "$asset"
  curl -fL --retry 3 "$base/SHA256SUMS" -o SHA256SUMS
  awk -v name="$asset" '$2 == name {print}' SHA256SUMS > selected.sha256
  test -s selected.sha256
  if command -v sha256sum >/dev/null; then sha256sum -c selected.sha256; else shasum -a 256 -c selected.sha256; fi
  mkdir -p "$HOME/.local/share/envpilot/releases"
  test ! -e "$HOME/.local/share/envpilot/releases/envpilot-$version"
  tar -xzf "$asset" -C "$HOME/.local/share/envpilot/releases"
)
```

上一步全部成功后进入解压目录；目标目录已存在时，请先检查原有内容，不要强行覆盖：

```bash
cd "$HOME/.local/share/envpilot/releases/envpilot-0.8.0"
```

## 登记入口并应用配置

在已更新的仓库或已解压的平台包目录中执行：

```bash
bash envpilot.sh setup-command
export PATH="$PATH:$HOME/.local/bin"
# 已有 YAML 时不再初始化：
if [ ! -f "${ENVPILOT_CONFIG_DIR:-$HOME/.config/envpilot}/config.yaml" ]; then
  envpilot init --lang zh-CN
fi
envpilot config validate
envpilot config show
envpilot plan
envpilot apply
```

如果使用自定义 `--config` 路径，继续传入原路径并跳过 `init`。旧的 Shell 开关、端口、模块列表及 `shell.local` 会尽量按确定的字面值导入；迁移不执行旧脚本。密钥和 `auth.json` 保留。

从 0.4.0 升级并遇到 Codex 0.156.0 “进程存在但 socket 未就绪”的用户，在独立终端执行以下命令以刷新已复制的管理脚本并确认状态，无需先手动 `kill`：

```bash
envpilot codex remote enable
envpilot codex remote status
# 需要明确重建服务时：
envpilot codex remote restart
```

0.4.1 会识别 Codex 创建的 socket 符号链接和真实监听进程。`app-server-control` 目录仍应保留在持久存储中；其中的 socket 文件可以是 Codex 管理的符号链接。

## 迁移与恢复

旧 profile 与历史模板精确匹配时自动迁移到短加载块。若 profile 中有自定义修改，文件保持原样，配置目录出现 `migration-pending.txt`；先对照备份把所需自定义内容放入用户自有 profile，再执行 `apply-shell`。程序不会猜测或删掉复杂函数。

变更前会创建新的受管文件快照，旧快照不覆盖。`doctor` 不再创建或替换恢复基线。

```bash
envpilot doctor
envpilot snapshot
envpilot restore
# 指定某个快照：
envpilot restore /实际配置目录/snapshots/时间戳
```

快照覆盖受管配置和脚本，不承诺回退包管理器的所有外部操作、第三方数据库或 Codex 会话。没有新快照时，`restore` 仍可使用旧 `baseline/baseline.tsv`。`rollback` 继续用于最近一次单文件备份。

更新 Codex 时，原服务运行则切换新版本并重启；原服务停止则不自动启动。手动恢复文件后，根据需要运行 `envpilot codex remote restart`。
