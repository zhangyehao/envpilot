# 四种 Linux 环境：从现场补丁迁回 EnvPilot 0.8.0

[升级与恢复](UPGRADE.zh-CN.md) · [配置样例](../examples/config.example.zh-CN.yaml) · [更新与告警](UPDATES.zh-CN.md) · [Codex](CODEX.zh-CN.md) · [Git 与 Python](GIT-PYTHON.zh-CN.md)

适用于已有安装，尤其是共享家目录、登录节点、旧版系统 Git、多个 Conda 发行版、代理联网和本地修复并存的场景。下文是**复核步骤**，不代表这些机器已升级或已通过下一次真实夜间更新。先做第 1、2 节，再按症状选择一行，最后用第 3、4 节核对。

| 现象 | 先查什么 | 对应场景 |
| --- | --- | --- |
| 数据盘里是新版 Codex，桌面仍连旧版；停代理后无法下载新版 | 当前节点的控制 socket、启动脚本的 `BASH_ENV` 和代理路由 | [A：共享目录与节点服务](#case-a) |
| 软件都更新了，模型却一直 401；源码和命令版本对不上 | `command-root` 指向的本地修补包、默认供应商与密钥来源 | [B：模型认证与修补包](#case-b) |
| Conda、Mamba 各尝试多次，版本始终未变 | 实际 base 前缀、求解计划、固定版本及本地分支 | [C：科研环境的 base](#case-c) |
| EnvPilot 停在 0.4.7，Git 缺头文件、Python 下载 504、Conda 探测超时 | cron 选中的 Git，先救援 EnvPilot，再逐项检查 | [D：老系统与网络](#case-d) |

## 1. 在升级前保存原状

在实际登记任务的节点、原账号和原配置下操作。共享家目录只选一台负责升级，其他节点等持久安装切换完再验证各自的服务。避开安装窗口，确认没有正在执行的构建或包事务。若用外部调度器，先按站点规则暂停相应作业；`envpilot updates disable` 只能注销 EnvPilot 登记的任务，不会终止已经开始的操作。

以下命令按 Bash 编写。在同一个终端运行，示例中的 `cfg`、`prefix` 按当前实际配置修改。`command-root` 是 Bash 命令登记文件，即使把主 YAML 放到别处，也需检查这个文件。若存在多套安装，先核实 `type -a` 的第一项，并用完整路径调用要检查的入口。

```bash
umask 077
conf="${ENVPILOT_CONFIG_DIR:-$HOME/.config/envpilot}"
cfg="$conf/config.yaml"
prefix="$HOME/software"
entry="$HOME/.local/bin/envpilot"
reg="$HOME/.config/envpilot/command-root"
type -a envpilot
"$entry" version
IFS= read -r old_root < "$reg"
printf '实际入口目录：%s\n' "$old_root"
cat "$old_root/VERSION"
"$entry" config validate --config "$cfg"
"$entry" updates status --config "$cfg"
```

路径为空、配置校验不通过或入口与预期不同，先停止切换，按[升级与恢复](UPGRADE.zh-CN.md)修复。0.3.0 没有 `self-update`，直接看该页的桥接步骤。**0.4.7 不认识新版 YAML 字段**，先升级再添加 `alert_after_windows` 等设置。

```bash
evidence="$(mktemp -d "$HOME/envpilot-check.XXXXXXXX")"
printf '本机私有记录：%s\n' "$evidence"
date -u > "$evidence/before.utc"
cp -p "$reg" "$evidence/command-root.before"
cp -p "$cfg" "$evidence/config.before.yaml"
"$entry" snapshot --config "$cfg"
"$entry" updates history --days 30 --config "$cfg" > "$evidence/history.before.txt"
if [ -d "$conf/updates" ]; then
  cp -a "$conf/updates" "$evidence/updates.before"
fi
if [ -e "$old_root/.git" ]; then
  (cd "$old_root" && git status --short --branch && git log -1 --oneline)
fi
```

另记下刚创建的**快照目录**，后续操作会产生新快照。若状态目录较大，可只备份 `updates/run.sh`、`updates/schedulers/`、站点自行编写的 `*.sh` 和本次诊断需要的日志。外部调度脚本、用户单元、`BASH_ENV` 引用的其他文件及补丁仓库也要单独保留。快照不是源码、调度器或 Conda 数据库的完整备份。备份或快照失败时，先查磁盘配额和权限。

## 2. 按实际入口升级，只选一条路径

| `old_root` 中的内容 | 升级方式 | 不能省略的检查 |
| --- | --- | --- |
| `.git` 目录或文件，工作树干净，当前提交能快进到稳定标签 | `envpilot self-update --config "$cfg"`；旧 Git 先看 D | 从此仓库的 `origin` 取稳定标签；`install.release_source` 不改写 Git 远端。先确认这是预期的仓库与分支。 |
| 在本地分支提交过修复、工作树有未提交修改，或分叉情况不清楚 | 保留整个旧目录，另装校验过的正式平台包 | `git status` 为空也可能已有私有提交。不要强制重置、拿正式包覆盖旧目录或把临时分支当作正式标签。 |
| 普通未修改平台包 | `envpilot self-update --config "$cfg"` | 使用 `install.release_source`，校验摘要后切换目录。旧更新器完全退出后用新入口运行 `config validate` 以完成可能延后的迁移。 |
| 有本地修复的平台包、机器不能访问发行源，或想锁定 0.8.0 | 保留原目录；新包解压到空目录后按下方操作 | 没有 `.git` 不意味着没有补丁。平台包更新不会合并本地修改；先保存旧目录和外部脚本。 |

**手动换包时**，按[平台包下载与校验](UPGRADE.zh-CN.md#改用平台包升级linuxmacos)取得目标架构的 `envpilot-0.8.0-系统-架构.tar.gz` 和 `SHA256SUMS`。离线机器可在联网端下载，传入两份文件后在目标机重新校验。只完成该节的校验和解压，先不要执行全量 `apply`。以下路径对应文档中的解压目录。

```bash
new_root="$HOME/.local/share/envpilot/releases/envpilot-0.8.0"
(
  set -eu
  test "$(cat "$new_root/VERSION")" = 0.8.0
  test -x "$new_root/bin/envpilot-core"
  bash "$new_root/envpilot.sh" config migrate --preview --config "$cfg"
)
```

确认预览只补充预期字段，并已备份自定义的管理脚本，再切换。`apply-shell` 会提示是否接入 Shell；这里要确认接入才能继续。若只需命令、不接入 Shell，可将该行换成依次运行 `bash "$new_root/envpilot.sh" config migrate --yes --config "$cfg"` 和 `bash "$new_root/envpilot.sh" setup-command --config "$cfg"`。手动换包要额外刷新先前复制的管理器，正常 `self-update` 已有此步骤。

```bash
(
  set -eu
  bash "$new_root/envpilot.sh" apply-shell --config "$cfg"
  test "$(cat "$reg")" -ef "$new_root"
  "$new_root/bin/envpilot-core" refresh --root "$new_root" --config "$cfg"
)
```

以上每一步失败都应先查原因，保留旧目录。切换成功后执行：

```bash
"$entry" version
"$entry" config validate --config "$cfg"
"$entry" config migrate --preview --config "$cfg"
"$entry" doctor --config "$cfg"
```

若预览仍列出缺失字段，核实后执行 `envpilot config migrate --yes --config "$cfg"`。检查 `updates.maintenance_host`、`updates.timezone`、各组件 `auto_apply` 和实际入口。下文用 `envpilot` 简写，默认主配置以外的安装继续在每条命令后追加 `--config "$cfg"`。

<a id="case-a"></a>
## A：共享目录与节点服务

**现象**：持久 CLI 已更新，节点上的 app-server 仍在使用旧包。登录终端能找到 `ss`，cron 找不到；旧 `ps` 会截断长参数。现场曾额外创建 `~/.local/bin/ss` 链接、通过 `component-env.sh` 加载 `scheduled-updates.sh`，还对 Conda、Mamba 和 Mihomo 做过临时处理。

先查当前节点，再在没有交互式 Shell 设置的进程里复查。下例假设 `CODEX_HOME` 来自主配置；如果站点靠外部变量选目录，先还原同一个目录再比较。

```bash
envpilot codex remote status
envpilot codex remote verify
env -i HOME="$HOME" PATH=/usr/local/bin:/usr/bin:/bin \
  ENVPILOT_CONFIG_DIR="$conf" "$entry" codex remote verify --config "$cfg"
```

对照持久安装、节点运行包及控制 socket 握手版本。服务原本已停止时不用为测试启动它。确实有运行中的版本差异或运行包缺失时，在目标节点执行：

```bash
envpilot codex remote reconcile
envpilot codex remote verify
envpilot codex remote status
```

`reconcile` 返回 75 表示任务活跃或活动状态未知，等空闲后再确认。未知归属、握手失败或权限问题需先查目标节点和 `codex.home`。不要直接按名称杀进程、清除控制目录。验证成功后，检查 `readlink "$HOME/.local/bin/ss"`；只考虑停用当初为此创建且指向预期目标的链接，正常系统工具保留。

接着对照 C 检查 base。若使用 `updates.network: proxy`，先确认 `envpilot mihomo status`，再运行 `envpilot preflight network --json`。若代理是唯一出口，保留独立登录通道，在维护时间检查 `envpilot update mihomo` 前后版本、端口和连通性。`mihomo update-subscription` 更新订阅，不能替代二进制升级验证。最后按第 3 节分项停用临时逻辑。

<a id="case-b"></a>
## B：模型认证与修补包

**现象**：`~/envpilot` 的 `main` 与 `$HOME/.local/share/envpilot/releases/` 下有补丁的副本都写着 0.6.0。只拉取源码对已登记的发布包无效。模型同步多次收到 401，CLI 内置目录和远程列表却正常。

1. 以 `command-root` 为准。若指向带站点后缀的目录，保留它及对应补丁，按第 2 节切到已校验的正式包；不要在两个目录各运行一遍登记操作。
2. 查看实际 `$CODEX_HOME/config.toml` 的 `model_provider` 以及默认 `profile` 选用的供应商。不需要新建静态模型文件。若已配置正确的 `env_key`，保留它。
3. 对只设置了 `requires_openai_auth = true` 的自定义供应商，核实服务地址后，在 EnvPilot 主配置已有的 `codex` 段将 `base_url` 设为与供应商完全相同的 URL，或在相应供应商的 TOML 段显式指定 `env_key`。不要把密钥本身写入 URL、YAML 或命令参数。
4. cron 若没有相应变量，使用 `secrets.file` 中的对应赋值或 `codex.api_key` 的受保护引用。Unix 文件应归当前账号所有、权限 `600` 或 `400`。仅使用 ChatGPT 登录时不向自定义供应商发送会话凭据。

```bash
envpilot codex models refresh
envpilot codex models status --json
envpilot updates check --json
envpilot updates status
```

`refresh` 负责采集模型结果，`updates check` 负责把此次检查纳入维护状态。比较 `provider.status`、`bundled.status` 和 `remote.status`，确认 `provider.last_success` 已前进。`credential_unavailable` 先查变量，`provider_auth_endpoint_mismatch` 先查地址授权，`http_401` 查密钥有效性，`http_403` 查目录权限，`http_429` 等待 `retry_at`。`service_offline` 表示没有运行服务。失败时缓存会显示上次成功的结果，不要把旧列表当成恢复证据。详见[模型排查](CODEX.zh-CN.md)。

<a id="case-c"></a>
## C：科研环境的 base

**现象**：多次自动更新都显示旧版 `compatible`，实际版本不变。远端有人提交过修复，不等于本机正使用该分支。先核实实际入口，尤其不要把已有私有提交的分支强行快进到正式版。

0.8.0 可先看 `envpilot updates history --component conda --scope current --json` 中的 `diagnostics`，区分首次预演与复验。若版本已读出但 `conda info` 很慢，查看 `envpilot updates status --json` 中的 `conda_probe`；完整检查通过后再考虑 `conda.probe_mode: light`。见[共享盘巡检与错误示例](CONDA-MAMBA.zh-CN.md)。

在仍有科研任务依赖 base 时，可先将 `updates.policies.conda.auto_apply` 和 `updates.policies.mamba.auto_apply` 同时设为 `false`，保留 `updates.components` 中的两个名字。这样仍会检查，但不主动安装。双发行版并存时，将 `conda.prefix` 明确指向目标安装根目录，`conda.condarc_policy` 保持 `preserve`。以下例子按**已核实的**安装目录替换 `base`，不要根据当前项目的 `python` 路径猜测。

```bash
base="$HOME/software/miniconda3"
"$base/bin/conda" info --base
"$base/bin/conda" --version
"$base/bin/mamba" --version
"$base/bin/conda" info --json > "$evidence/conda-info.before.json" 2> "$evidence/conda-info.before.err"
"$base/bin/conda" list -n base --revisions > "$evidence/base.before.txt"
"$base/bin/conda" list -n base --explicit > "$evidence/base.before.explicit"
if [ -f "$HOME/.condarc" ]; then sha256sum "$HOME/.condarc" > "$evidence/condarc.sha256"; fi
```

若 `info --base` 不是预期位置，或 `info` 返回 0 但标准错误含插件加载异常，先处理发行版选择或插件兼容。未装 Mamba 时跳过相关命令。科研软件依赖 `pip`、专有库或外部驱动时，另外保存其锁文件及关键任务的基准结果；`--explicit` 只覆盖 Conda 包，且可能含私有频道地址。需要保护的项目环境可在前后分别核对其 `conda-meta/history` 摘要，在独立副本跑关键程序。

**仅在允许调整 base 的维护时段**，在交互终端逐个运行 `envpilot update conda`、`envpilot update mamba`。不要带 `--yes`，不要直接回车；只看预演时，在应用提示明确输入 `n`。先检查第一个工具的结果，再决定是否需要第二次事务。手动更新可同时更新另一管理工具；自动更新还受另一工具的到期时间、安装窗口和开关限制。查看目标及关联包、Python 主次版本、已有固定版本、移除和降级计划。不要照搬别台机器的精确版本号或临时 `CONDA_PINNED_PACKAGES`。

| 结果 | 后续处理 |
| --- | --- |
| `blocked`，`E_CONDA_CONSTRAINTS` / `E_CONDA_NO_CANDIDATE` | 查看用户固定版本、镜像同步与关联包约束。当前没有可接受的更高候选，不能推断已经是最高兼容版本。 |
| `blocked`，`E_CONDA_BASE_CHANGE` | 预演涉及受保护的 base 变化，先在隔离副本检查移除、降级或 Python 系列切换。 |
| `E_UPDATE_PROBE_TIMEOUT` / `E_CONDA_SOLVE_TIMEOUT` | 前者看共享存储冷启动，后者查频道网络和求解器。两者都不是“保持兼容版”。 |
| `E_CONDA_PLUGIN` / `E_CONDA_PLAN` / `E_CONDA_VERIFY` | 核对插件错误、计划是否前后变化、实际版本及求解器元数据。通过原发行版修复插件，不批量删除 `.dist-info` 或覆盖 `hooks.py`。 |

成功后重新执行两个 `--version` 与 `info --json`（输出文件换为 `after`），检查标准错误和 `envpilot updates history --component conda`、`envpilot updates history --component mamba`，用 `sha256sum -c "$evidence/condarc.sha256"` 核对已有配置。满足业务验收后再按需恢复自动安装。详见 [Conda 与 Mamba](CONDA-MAMBA.zh-CN.md)。

<a id="case-d"></a>
## D：老系统与网络

**现象**：交互终端使用受管 Git，旧定时任务却调用不支持 `git -C` 的系统 Git。报错 `Unknown option: -C`、退出码 129，发生在新版 EnvPilot 被拉取之前。单独修复 Git 的源码编译不会让旧更新器自动换掉自己。

**仍在 0.4.7，且第 2 节确认是可快进的干净 Git 安装**，才需要做一次救援。若已经升级到 0.6.0 或更高版本，先核对真实入口和历史，按当前安装方式升级，不要回装旧版。

```bash
env -i HOME="$HOME" PATH="$HOME/.local/bin:/usr/local/bin:/usr/bin:/bin" \
  /bin/bash -c 'command -v git; git --version'
"$prefix/git/current/bin/git" --version
"$prefix/git/current/bin/git" -C "$old_root" status --short --branch
```

确认受管 Git 上面的两条命令均成功，且 `origin` 和分支符合预期，再执行：

```bash
PATH="$prefix/git/current/bin:$PATH" "$entry" self-update --config "$cfg"
"$entry" version
"$entry" config validate --config "$cfg"
```

没有可用受管 Git，或者旧更新器无法下载新工具时，按第 2 节改用平台包。若使用 Git 安装，0.7.0 以 `install.prefix` 查找可读该仓库的受管 Git，并兼容缺少 `-C` 和版本排序参数的旧 Git。这个选择不要求把受管 Git 设成整个 Shell 的默认值。

**升级 EnvPilot 后**，先检查各项的前置条件：

```bash
envpilot preflight git
envpilot preflight python
envpilot preflight network --json
envpilot updates check --json
```

- **Git**：缺 `sys/random.h` 时检查 OpenSSL 探测结果；编译器、依赖目录和并行度分别用 `git.toolchain_bin`、`git.dependency_prefix` 和 `git.build_jobs`。若曾用专门的头文件目录绕开外部 `archive.h` 冲突，保留它直到新构建通过。可在维护时运行 `envpilot update git`。完成后用受管 Git 做一次只读 HTTPS 查询和归档读回测试，避免只看 `git --version`。
- **独立 Python**：能查询到版本不保证能下载大文件。HTTP 504 持续时，先核实 `updates.network` 选择的路由；需要代理时先查 Mihomo 是否已经运行。可用[离线安装步骤](GIT-PYTHON.zh-CN.md)准备相同发布的归档和 SHA-256。包内合法的 `bin/python3` 相对链接无需改成实体文件。更新后直接运行下方受管解释器，避免测到 Conda 或系统 Python。
- **Conda、Mamba**：双发行版及旧插件按 C 排查。0.7.0 给版本探测留出 120 秒；离线预演失败、探测超时和插件错误分开处理。若曾仅在这台机器临时修复插件，保留修复说明及回退副本，交由原包管理器核实，不能假定 EnvPilot 升级会重装插件。

```bash
"$prefix/python/current/bin/python3" -I -c 'import sys,ssl,sqlite3,zlib; print(sys.executable, sys.version)'
```

以下 Git 验证只在 `command-root` 仍指向 Git 仓库且允许联网时运行，查询不会改动工作树。

```bash
(
  set -eu
  IFS= read -r repo < "$reg"
  cd "$repo"
  managed_git="$prefix/git/current/bin/git"
  GIT_TERMINAL_PROMPT=0 "$managed_git" ls-remote --exit-code origin HEAD
  "$managed_git" archive --format=tar HEAD VERSION > "$evidence/version.tar"
  tar -xOf "$evidence/version.tar" VERSION
  "$managed_git" show HEAD:VERSION
)
```

## 3. 退役临时脚本，保留站点自己的配置

先查系统实际运行的入口，不能只看磁盘上的 `run.sh`。旧版可能是 `$conf/updates/run.sh`，新登记的脚本通常在 `$conf/updates/schedulers/节点标识/run.sh`。同一共享目录可能有多台机器的脚本。只在本机私下查看，不要公开原始脚本和其他 cron 项。

```bash
envpilot doctor --json
crontab -l | sed -n '/^# >>> envpilot updates >>>$/,/^# <<< envpilot updates <<<$/{p;}'
```

若 `scheduler.backend` 是 `systemd`，改看 `systemctl --user cat envpilot-updates.service envpilot-updates.timer`；自管调度器则核对作业定义。区分负责调度的入口、`BASH_ENV` 被加载的文件、它进一步引用的兼容脚本。自定义工具链、代理变量和其他任务可能共用这些文件。

1. 逐条盘点原设置，先把仍需要的工具路径、编译配置、代理路由及密钥引用迁到主配置。外部作业依赖、模块加载和其他软件的入口保留原处。每次只停用一个已被新版替代的片段，保留可随时恢复的原件。
2. 例如 A 中只停用 `component-env.sh` 里加载 `scheduled-updates.sh` 的那一行，前提是其中的每项替代逻辑都已通过检查；不要清空 `component-env.sh`。D 中临时的 Git `PATH` 和 Python 下载包装器分别复核。不要把旧脚本完整复制到新启动器以免绕过新版保护。
3. 同一路径修改 YAML 无需重复 `updates enable`。未登记、路径已变，或要将旧小时任务改为每分钟唤醒时，才运行 `envpilot updates enable --config "$cfg"`。它会生成标准入口；同路径旧脚本可能备份为 `run.sh.previous-*`，跨目录迁移也要保留原始脚本。重新登记前先解决仍依赖手工导出变量的站点需求。使用外部调度器时不要再登记第二份任务。
4. 观察一次真实唤醒、一次到期检查和一次实际跨版本更新。通过前仅停用、归档旧补丁，不删除旧版本、链接或站点脚本。若表现异常，先按第 4 节定位实际使用的脚本和配置，按原加载关系恢复必要片段。

## 4. 核验自动维护、告警和恢复

```bash
envpilot updates status --json > "$evidence/status.after.json"
envpilot updates history --days 30 --scope current --json > "$evidence/history.after.json"
envpilot updates notices --json > "$evidence/notices.after.json"
envpilot doctor
```

| 时机 | 应检查的证据 | 不能据此推断 |
| --- | --- | --- |
| 刚升级完 | `envpilot version`、登记目录的 `VERSION`、`config validate`、`maintenance_owner` 和 `scheduler.registration` | 工作区是新版不代表当前命令也是新版。 |
| 下一次系统唤醒后 | `scheduler.last_trigger` 前进，`last_outcome` 可以为 `idle`；旧 `registered_hourly` 最多等到下一小时的触发点 | `idle` 只说明本次无到期任务。手动 `updates check` 和 `updates run` 不能证明系统调度成功。 |
| 到期检查后 | `scheduler.last_work`、`last_work_outcome`、各组件 `last_attempt`、`last_success`、`next_check` 以及定时任务的联网记录 | 手动网络预检不能证明 cron 有相同的路由。 |
| 有新版本且进入允许窗口后 | 自动事件的前后版本、`last_applied`、运行中软件的实际版本。Codex 另验握手；Conda 另验另一管理器、插件和项目任务。 | `available`、`blocked`、`deferred`、`unchanged` 均不能当作跨版本安装成功。 |
| 发生真实故障及恢复时 | `error_code`、`failure_code`、`consecutive_failures`、`failed_windows`、`alert_active`、`last_recovery`，并对照 `updates notices` | 重试次数不是失败窗口数。不要在生产机故意破坏凭据或服务来凑次数。 |

默认 `updates.alert_after_windows: 3`。同一组件在同一维护日内多次失败只算一次，维护日按该组件时区和窗口起点划分。`updates check` 只检查，不安装，也不增加失败窗口。`updates.notify: true` 时，达到阈值后的未读告警会在支持提醒的交互入口显示一次；恢复后自动解除，可从 `updates notices` 回看。安装失败后仅发现新版本不算安装恢复。已停止的调度器无法自己报告新故障，定期查看 `last_trigger`。

比较时保留日期、软件版本、稳定错误码、触发和工作时间、组件状态和脱敏后的前后差异。**只分享必要摘录**：原始快照、`auth.json`、`api.env`、订阅、私有频道链接、Git 远端、用户名、节点名、完整路径和日志均留在本机。没有新版本可用时，把结论记为“已验证升级入口与调度，跨版本自动安装待下次发行验证”。

若需恢复，先暂停相关调度，使用升级前明确记录的快照目录执行 `envpilot restore /快照目录 --preview`，确认涉及的路径后再执行 `envpilot restore /快照目录`。检查 `command-root` 对应的旧目录是否仍在；若源码目录已原地快进，恢复文件不会倒退 Git 提交。克隆或另行解压匹配版本再登记，勿强制重置。单独恢复站点脚本和调度配置，重新验证命令版本与 YAML。Conda 包事务、项目环境和外部服务数据需使用相应备份恢复。
