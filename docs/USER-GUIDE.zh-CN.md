# EnvPilot 0.8.0 中文用户手册

[English](USER-GUIDE.md) · [完整配置与注释](../examples/config.example.zh-CN.yaml) · [服务器升级复核](FIELD-CHECKS.zh-CN.md) · [返回首页](../README.md)

第一次使用按 1–4 节走。已经在用，想改策略，直接看第 5、6 节。某个工具出问题，看第 7 节；升级和回退看第 8、9 节。按 `Ctrl+F` 搜索命令、错误码或现象（如 `401`、`blocked`、`旧进程`）。

## 1. 适合谁，解决什么问题

可以这样向同事介绍：**在没有管理员权限、经常换机器的环境里，用一个配置文件管理自己账号下的开发工具、代理和远程 Codex。先看计划，再按需安装，夜间按策略维护，出问题能查到哪台机器、哪个组件、哪次操作失败。**

| 场景 | 建议从哪里开始 | 边界 |
| --- | --- | --- |
| 新拿到实验室服务器账号，系统 Git 老，不能 sudo | 用平台包登记命令，运行 `preflight git`，只装需要的工具 | 受管 Git 仍需编译器和开发库；不能替管理员升级系统 glibc |
| 多个登录节点共享一个 HOME，本地 `/tmp` 各自独立 | 在一个允许维护的节点登记任务，设置 `maintenance_host`；其他节点核对自己的 Codex 进程 | 一个节点成功不代表其他节点已重启；计算节点是否可联网、可跑常驻进程取决于站点 |
| 从桌面通过 SSH 用 Codex，更新后仍连旧服务 | 核对持久程序、运行副本、监听进程、模型来源 | 不负责开通供应商权限，不将模型 ID 列表强制写入 Codex |
| 内网或网络波动，代理本身也要更新 | 先用 `preflight network`，准备离线平台包和已校验的组件包 | Gitee 来源只改变 EnvPilot 发行包渠道，不会镜像所有第三方上游 |
| 工作站已有 Conda 或 venv，担心误改科研项目 | 从仅检查开始，指定 `conda.prefix`，让项目继续使用原 Python | 不替代项目锁文件、容器或数据备份；不要把更新 base 当作更新项目环境 |
| 只想装一个工具，已由操作系统自动维护 | 先判断系统包是否够用，按需登记 EnvPilot | 不必为了自动更新再装一套同名工具 |

## 2. 从零开始：先完成一个最小闭环

### Linux、macOS、WSL

已有安装先看第 8 节。以下示例假设 `$HOME/envpilot` 尚不存在；可把 GitHub 地址换成 `https://gitee.com/zhangyehao0422/envpilot.git`。无 Git 或无法下载配置工具时，从[平台包安装步骤](UPGRADE.zh-CN.md)开始。

```bash
git clone https://github.com/zhangyehao/envpilot.git "$HOME/envpilot"
cd "$HOME/envpilot"
bash envpilot.sh setup-command
export PATH="$PATH:$HOME/.local/bin"
type -a envpilot
envpilot version
envpilot init --lang zh-CN --policy check
envpilot config edit
```

`setup-command` 登记入口，不接管现有 profile。自 0.3.0 起，确认 `apply-shell` 也会安装 `~/.local/bin/envpilot`。PATH 生效后，任意目录运行 `envpilot ...` 等价于 `bash /实际仓库路径/envpilot.sh ...`。若同名程序、函数或别名排在前面，先直接运行 `"$HOME/.local/bin/envpilot" version` 排查。**保留登记所指向的目录**，入口本身不是完整安装。

### Windows PowerShell

在源码或已解压、校验过的 Windows 平台包目录中运行。Windows 原生程序、WSL 中的 Linux 工具及 SSH 服务器是不同环境，要分别配置。

```powershell
.\envpilot.ps1 setup-command
$env:PATH += ';' + (Join-Path $HOME '.local/bin')
Get-Command envpilot -All
envpilot version
envpilot init -Lang zh-CN -Policy check
envpilot config edit
```

### 先安装一个组件

`init` 遇到已存在的配置不会覆盖。初始 `install.components: []` 是有意留空；把已有 `install` 下的 `components` 改成 `[github]`，其余字段保留。这里用 GitHub CLI 举例，不需要 GitHub 的机器可以换成所需组件。

```bash
envpilot config validate
envpilot preflight
envpilot plan
envpilot apply
envpilot run -- gh --version
envpilot doctor
```

确认计划中的组件、路径和 Shell 变更符合预期。能打印 `gh` 版本即说明子进程能找到工具，登录由 `gh auth login` 单独完成。如启用了 Shell 集成，打开新终端再验证。需要自动维护的用户还要登记定时任务，见第 6 节。

批量部署时先在一台机器试运行。确认所需的文件和网络均可用后才用 `envpilot apply --yes --non-interactive`（PowerShell：`envpilot apply -Yes -NonInteractive`）。不要把尚需网页登录、输入密钥或管理员干预的步骤放进无人值守任务。

## 3. 按目的找命令

| 我想做什么 | 命令 | 会发生什么 |
| --- | --- | --- |
| 查看版本、命令 | `envpilot version`、`envpilot -V`、`envpilot -h` | 快速查看入口；如果旧版本只打印帮助，另查安装目录的 `VERSION` |
| 找到实际配置 | `envpilot config show` | 显示生效配置及来源；检查环境变量有无覆盖 |
| 只检查文件 / 检查机器 | `envpilot config validate` / `envpilot preflight` | 前者查 YAML 与取值，后者查宿主机条件 |
| 看计划 / 执行 | `envpilot plan` / `envpilot apply` | 对照安装清单，按确认应用。移出清单不会卸载已有程序 |
| 只装一项 / 立即更新 | `envpilot install git` / `envpilot update git` | 手动命令不等待窗口。`update all` 可能安装缺失组件 |
| 查看定时状态 | `envpilot updates status`、`envpilot doctor` | 查看现有记录和调度登记，`doctor` 还做组件诊断 |
| 立即检查 / 运行到期维护 | `envpilot updates check` / `envpilot updates run` | 前者不安装、不换订阅；后者可能安装、刷新订阅或重启服务 |
| 升级 EnvPilot 本身 | `envpilot self-update` | 更新程序、配置工具和复制出去的管理器，不等于 `update all` |
| 查最近实际安装、告警 | `envpilot updates history` / `envpilot updates notices` | 前者默认 30 天，后者是本机告警与解除记录 |
| 只给一个命令使用受管工具 | `envpilot run -- git --version` | `--` 后交给子进程，不改变当前终端 |
| 中途断开或失败 | `envpilot resume` | 检查原安装计划，再尝试未完成阶段；不替代完整回滚 |
| 建立恢复点、预览恢复 | `envpilot snapshot`、`envpilot restore --preview` | 文件恢复范围以预览为准 |

命令参数以 `--help` 为准。完成 `apply-shell` 后重新打开终端，输入 `envpilot codex mo` 按 Tab 可查找候选。`--lang en` 可临时切换英文，机器脚本应读取支持 `--json` 的命令，不依赖提示语。

## 4. 主配置：改哪里、何时生效

Unix 默认路径如下。自定义安装先用 `envpilot config show` 核对来源。在不同目录使用同一个命令，不会按工作目录自动切换配置。选用其他 YAML 时，手动命令和调度登记均要带 `--config /实际路径/config.yaml`（PowerShell 用 `-Config`）。

| 路径 | 内容 | 怎么改 |
| --- | --- | --- |
| `~/.config/envpilot/config.yaml` | 主配置；`version: 1` 是格式版本 | `envpilot config edit`，已有配置不要再用 `init` 覆盖 |
| `~/.local/bin/envpilot`、`~/.config/envpilot/command-root` | Bash 入口及其指向的源码或发行目录 | 在目标目录运行 `bash envpilot.sh setup-command` |
| `~/software` | 默认受管安装根目录，Git/Python 有自己的版本目录 | 安装前设置 `install.prefix`；改路径不会搬运已有文件 |
| `~/.config/envpilot/shell/`、`shell.local` | 前者由程序生成，后者保存个人脚本 | 改 YAML 后生成；个人脚本先检查再决定是否载入 |
| `~/.config/envpilot/updates/` | 分主机调度脚本、状态、历史和安装日志 | 通过 `updates` 命令查看；不要手工改计数 |
| `~/.config/envpilot/snapshots/` | 含受管文件的恢复点，可能包含隐私 | `snapshot`、`restore --preview`；不要上传整个目录 |
| `~/.codex` | 持久配置、认证、会话和控制目录 | `codex.home` 应长期可用，不能指向临时运行缓存 |
| `~/.config/secrets/api.env` | 受保护的变量赋值 | 仅保存需要的密钥，不使用命令替换或脚本 |
| `~/.config/mihomo/subscription.url` | 仅一行完整订阅 URL | 不要加变量名、引号或 YAML 键名 |

优先级为：**本次显式参数 → 支持的环境变量覆盖 → YAML → 默认值**。例如 `--lang en` 临时覆盖 `language`；`ENVPILOT_UPDATE_NETWORK` 会影响维护联网。配置改了但行为没变，先查 `config show` 和当前入口，再比较登录环境与定时任务。所有键、范围和可选值见[完整样例](../examples/config.example.zh-CN.yaml)。示例片段要合并到原有层级，不要追加同名段；用空格缩进，时间建议加双引号。

### 密钥和订阅放在哪里

只准备你需要的文件。以下 Bash 例子不会截断现有内容。先确认路径属于当前账号。用编辑器写入真实值，避免把它们留在命令历史或进程参数里。

```bash
(
  set -eu
  umask 077
  mkdir -p "$HOME/.config/secrets" "$HOME/.config/mihomo"
  touch "$HOME/.config/secrets/api.env" "$HOME/.config/mihomo/subscription.url"
  chmod 600 "$HOME/.config/secrets/api.env" "$HOME/.config/mihomo/subscription.url"
)
vi "$HOME/.config/secrets/api.env"
vi "$HOME/.config/mihomo/subscription.url"
```

例如在 `api.env` 写一行 `OPENAI_API_KEY='这里换成实际密钥'`。若供应商指定了 `env_key = "MY_PROVIDER_KEY"`，就写对应变量 `MY_PROVIDER_KEY='这里换成实际密钥'`。订阅文件只放 URL。Unix 文件应属于当前账号，权限 `600` 或只读 `400`；Windows 用文件安全属性限制访问。主 YAML 只留引用：

```yaml
secrets:
  file: ~/.config/secrets/api.env
codex:
  api_key: {env: OPENAI_API_KEY, file: ""}
mihomo:
  subscription: {file: ~/.config/mihomo/subscription.url, env: ""}
```

`file` 与 `env` 二选一。若已有只含密钥一行的 `codex.key`，将 `codex.api_key.env` 设为 `""`，把路径填入 `file`。若由作业系统提供订阅变量，清空订阅的 `file` 并将 `env` 写成变量名。只在登录终端 `export` 的变量通常不会自动进入 cron。普通设置如 `EDITOR` 可放在 `env`，敏感值不要写进去。已有 `auth.json` 不需要复制到 YAML。

### 保存后还要做什么

| 修改 | 下一步 |
| --- | --- |
| 更新频率、窗口、告警、组件策略 | 同一文件保存后，已登记的任务下次唤醒会重读。`config edit` 退出时会校验；直接编辑后运行 `envpilot config validate`。 |
| 首次希望自动维护、变更主配置路径、修复登记 | 核对 `envpilot doctor`，在指定节点执行一次 `envpilot updates enable`。 |
| `install.components`、组件安装参数 | 先 `envpilot plan`，再按需 `envpilot apply` 或 `install 组件`。 |
| Shell、环境变量或命令优先级 | `envpilot apply-shell` 后开新终端；旧窗口仍保留原来的环境。 |
| 订阅引用、节点菜单顺序 | 换订阅后执行 `envpilot mihomo update-subscription`；只改排序下次打开菜单即生效。 |
| 供应商、密钥和 Codex 参数 | 先核对实际 `config.toml`，再 `envpilot codex models refresh`。已运行的服务需要读入新环境时，选空闲时间重启。 |
| 更新后发现新字段没出现 | 用新版入口执行 `config validate`，再用 `config migrate --preview` 查看缺项；确需补齐用 `config migrate --yes`。 |

## 5. Shell 接入、PATH 和已有的 bashrc

`envpilot apply-shell` 会安装入口和独立脚本，在相应 profile 中放入 `# >>> envpilot >>>` 至 `# <<< envpilot <<<` 标记的短加载块。重复应用只维护这一块。新终端加载已生成的设置，不在启动时下载软件或解析整份 YAML。非交互调用不打印维护提醒。

**已经使用过旧模板**：完全匹配的旧模板可迁移；含自定义内容的旧 profile 需要对照 `~/.config/envpilot/migration-pending.txt` 和快照人工复核。检查原有 alias、函数、代理变量及 Conda 初始化是否已由其他文件处理。不要把整个旧 `.bashrc` 又放到 `shell.local`，以免重复执行甚至递归加载。

| `shell` 下的字段 | 作用和选择建议 |
| --- | --- |
| `enabled` | `apply` 时是否接入。若已接入，要移除使用 `envpilot shell remove`。 |
| `paths`、`prefer_managed` | 前者追加额外目录；后者指定让受管 `git`、`python` 优先。两者不会删除同名函数或别名。 |
| `conda`、`modules` | 在交互终端初始化 Conda 或加载站点模块。初始化不等于激活 base。 |
| `auto_start_proxy` | 尝试启动已配置的 Mihomo。机器已有其他服务或不允许运行代理时保持关闭。 |
| `auto_enable_proxy` | 监听就绪后设置代理变量。单独启动进程不等于所有命令已使用代理。 |
| `load_secrets` | 将受保护变量加载到整个 Shell；只有特定工具需要时建议关闭。 |
| `history_sync` | Bash 提示符前追加历史，降低多个终端相互覆盖的机会。 |
| `legacy_aliases` | 无同名命令时才提供旧快捷名称，如 `proxy_on`。 |
| `legacy_local` | 交互时载入已有的 `~/.config/envpilot/shell.local`，不会自动搬入旧 profile 的任意内容。 |

**想让 `which git` 指向受管目录**：在 Linux/macOS 的 `shell` 段设 `prefer_managed: [git, python]`，按需安装，然后接入。若只是试用，直接用 `envpilot run -- git --version`，并检查实际解析路径。

```bash
envpilot preflight git
envpilot preflight python
envpilot install git
envpilot install python
envpilot apply-shell
```

在新终端执行 `type -a git python python3` 和 `python3 -c 'import sys; print(sys.executable)'`。`type -a` 还能看到函数和别名。已激活的 Conda 或 venv 仍优先；退出项目环境后再查。Windows 原生 Git/Python 由原包管理器维护。

Bash/zsh 已接入后，可依次运行 `envpilot mihomo start`、`envpilot_proxy_on`，结束时用 `envpilot_proxy_off`。关闭变量不会停止代理；停止服务用 `envpilot mihomo stop`。普通子进程无法改父 Shell 的变量。移除集成用 `envpilot shell remove` 并新开终端，已安装的软件和运行中的服务仍在。详见 [Shell 接入](SHELL-CONFIG.zh-CN.md)。

## 6. 自动维护：从只检查到夜间安装

**`install.components` 决定要装什么，`updates.components` 决定维护哪些已经安装的工具。** `updates.envpilot` 控制是否检查管理器本身。首次初始化可以选择 `--policy check` 或 `--policy nightly`。已有配置直接编辑。下面是服务器的起步方案：按北京时间 03:00–05:00 允许 EnvPilot 和 Codex 自动安装，其他工具只检查；先评估 Git 编译条件和科研环境风险，再逐项打开。

```yaml
updates:
  enabled: true
  network: inherit
  notify: true
  alert_after_windows: 3
  interval_days: 3
  auto_apply: false
  components: [mihomo, git, python, conda, mamba, codex, github, tmux]
  envpilot: true
  window_start: "03:00"
  window_end: "05:00"
  timezone: Asia/Shanghai
  maintenance_host: ""
  policies:
    envpilot: {auto_apply: true}
    codex: {interval_days: 1, auto_apply: true}
    git: {auto_apply: false}
    conda: {auto_apply: false}
    mamba: {auto_apply: false}
  models: {enabled: true, interval_days: 1}
  subscription: {enabled: false, interval_days: 3}
```

- **继承关系**：每个组件可覆盖 `interval_days`、`auto_apply`、`window_start`、`window_end`。省略或 `null` 继承全局值。若希望所有工具自动更新、唯独 Git 不编译，就把全局设为 `true`，只保留 `git.auto_apply: false` 这一项覆盖。把 Git 移出列表则连检查也停用。
- **时间**：间隔从上次尝试算起，检查可在白天进行。窗口含 03:00、不含 05:00，允许跨午夜。已开始的安装可在 05:00 后完成。手动 `update`、`self-update` 不受窗口限制。Codex 有任务或无法确认空闲时会推迟自动切换。
- **联网**：`inherit` 继承启动环境，`direct` 直连，`proxy` 走已运行的本机 Mihomo。仅在登录终端配置代理时，夜间通常没有相同环境。`install.mode: offline` 不做在线维护；离线包安装完成且恢复网络后，再切回 `online`。
- **共享 HOME**：将 `maintenance_host` 改为实际负责写入的主机名，优先用完整域名。空值允许本节点维护。其他节点可独立核验本地 Codex 服务，不要在每台机器都无条件升级共享安装。
- **模型和订阅**：两项各有周期。开启 `subscription.enabled` 后，在 Mihomo 的窗口内可替换订阅，即使全局软件自动安装关闭也会执行。先手动验证订阅与节点，再考虑开启。

### 登记一次，分三步确认

```bash
envpilot config validate
envpilot preflight network
envpilot updates check
envpilot doctor
```

1. **登记**：解决检查报错后，若尚未登记，在目标节点执行 `envpilot updates enable`。Linux 使用可用的 systemd 用户定时器或 crontab，macOS 使用 launchd，Windows 使用已登录用户的任务计划。站点自管作业可定时调用 `envpilot updates tick`，避免重复登记。
2. **唤醒**：稍后运行 `envpilot updates status --json`。`scheduler.registration` 为 `registered`，且 `last_trigger` 持续前进才说明调度器在运行。新版每分钟查看是否到期，旧 `registered_hourly` 按小时唤醒。`idle` 表示这次没有到期任务。手动检查无法证明定时器正常。
3. **实际维护**：核对 `last_work`、各组件的 `last_attempt`、`last_success`、`last_applied` 和 `next_check`。有新版本才有机会验证跨版本更新。`available` 表示发现新版，`deferred` 表示延后，`blocked` 表示受到约束，`unchanged` 表示版本或内容未变；都不代表安装了新版本。

`updates.enabled: false` 暂停策略，保留登记；`envpilot updates disable` 注销本机任务。两者都不会终止已开始的构建。新策略在下次唤醒读取，执行中也会在开始后续变更前复核。已有定时启动器里若加过 `BASH_ENV`、`PATH` 等临时补丁，请先备份，按[现场复核](FIELD-CHECKS.zh-CN.md)逐条验证后再退役。

### 什么时候提醒，如何查最近 30 天

同一节点、同一配置、同一组件连续失败三个维护窗口，默认只提醒一次。例如 03:10 和 04:10 重试都失败，计一窗；之后两个维护日再次失败，第三窗触发。按窗口开始时间划分维护日，不按累计失败次数算。空唤醒、手动 `updates check` 不会增加失败窗口；`updates run` 实际执行到期维护时会计入。间隔三天的任务，三次失败不一定发生在连续三个自然日。

`notify: true` 时，未读且仍有效的告警会在载入新版交互 Shell 或交互运行 `doctor`、`updates status`、`plan` 时显示一次。恢复后自动解除，不每天重复提醒，不发外部消息。**旧配置明确写了 `notify: false` 时会继续保持关闭**。配置损坏会单独记录，无需等三窗。若整个调度器没运行，就不可能产生新事件，需要查上次唤醒时间。

```bash
envpilot updates notices
envpilot updates status --json
envpilot updates history
envpilot updates history --component envpilot --days 90
envpilot updates history --scope current --host current --json
```

`notices` 保留最近 64 条告警与解除事件，查询不会消费未读提醒。`failed_windows` 是连续失败窗口数，`consecutive_failures` 是尝试数。安装失败后只查到“有新版”不会清除告警。大多数失败一小时后再试；模型检查遵循自己的间隔，限流时遵守更晚的 `retry_at`。

`history` 默认查最近 30 天手动和自动执行的安装、更新与订阅变更记录，不会把每次只读检查都列进去。共享目录用 `--scope current` 限定当前节点和配置。PowerShell 示例：`envpilot updates history -Days 30 -HistoryComponent codex -Json`。详见[更新策略与历史](UPDATES.zh-CN.md)。

## 7. 每个组件怎么用、怎么验收

### 7.1 Git 和独立 Python

系统包由原包管理器维护，`external` 不是故障。如果系统版本够用，无需为了自动化另装一份。要独立维护，按第 5 节显式选择，在目标节点、允许编译的时段操作。下例使用默认安装目录。

```bash
envpilot preflight git
envpilot update git
"$HOME/software/git/current/bin/git" --version
envpilot preflight python
envpilot update python
"$HOME/software/python/current/bin/python3" -I -c 'import sys, ssl, sqlite3, zlib; print(sys.executable, sys.version)'
```

Git 从源码编译。`git.toolchain_bin` 可指向编译器和 make 所在目录，`git.dependency_prefix` 指向提供库和头文件的前缀，`git.build_jobs` 限制并发数。不要直接抄别台机器的 Conda 路径。缺少 `sys/random.h` 时查看 OpenSSL 探测结果；混入其他软件的 `archive.h` 时检查自定义编译变量。更新后还应在测试仓库做一次本地提交、`git fsck`、归档读回及必要的 HTTPS 访问。

独立 Python 使用与系统和架构匹配的预编译包，校验 SHA-256 和包内链接，试运行后切换。合法的 `bin/python3` 相对链接应留在包内。下载不完整或摘要不符时保留原可用版本；不必每次登记定时器都增加解压补丁。具体步骤见 [Git 与 Python](GIT-PYTHON.zh-CN.md)。

### 7.2 Conda、Mamba 和项目环境

先区分项目中的 Python 和管理它的 base。多个发行版并存时，`conda.prefix` 填目标安装根目录，`conda.condarc_policy: preserve` 保留自己的频道。以下示例需在选定的 Conda 终端运行，未装 Mamba 时跳过相关命令。

```bash
conda info --base
conda --version
mamba --version
conda list -n base --revisions
conda config --show pinned_packages
envpilot updates check
```

确认没有科研任务依赖正在修改的 base 后，交互运行 `envpilot update conda`，先看预演，只想检查时明确输入 `n`。再次核对两个版本，再决定是否运行 `envpilot update mamba`。手动事务可能同时升级两者；自动联动须另一项也到期、允许安装且在窗口内。保留 pin，不为追逐最新标签自动移除包、降级或切换 Python 主次版本。求解器只能选择当前频道实际提供的版本。

共享盘上 `conda --version` 正常、`conda info --json` 偶发超时，可将已有 `conda` 段的 `probe_mode` 改成 `light`。先排查首次完整检查的错误；轻量模式不会跳过失败的插件检查。用 `envpilot updates status --json` 看 `conda_probe`，用 `envpilot updates history --component conda --scope current --json` 看最近一次事务的 `diagnostics`。两者不是同一次操作。

**判断是否真的成功**：看两个 `--version`、`conda info --json` 的标准错误和两项历史。旧版仍可启动不代表更新成功。共享盘每次版本探测可等待 120 秒，单次求解预演最多 5 分钟。插件导入失败即使返回码为 0 也要排查。不要直接删除插件元数据或改写第三方包源码。需要复现约束或回退事务时，见 [Conda 与 Mamba](CONDA-MAMBA.zh-CN.md)。

### 7.3 Mihomo：程序、订阅和节点是三件事

准备好第 4 节的订阅引用后，首次使用 `envpilot install mihomo`。已安装用户按需选择：

```bash
envpilot mihomo status
envpilot mihomo start
envpilot mihomo nodes
envpilot mihomo select
envpilot mihomo test "策略组全名" "节点全名"
```

1. **更新程序**：`envpilot update mihomo`。使用当前网络取得新包，验证摘要、版本和已有配置，再切换受管程序。原来停止的保持停止。失败时查服务是否恢复、端口、控制 API 及外网是否可达。控制 API 正常不说明某个远端节点可用。
2. **刷新订阅**：`envpilot mihomo update-subscription`。只对这次下载指定 `--network direct` 或 `--network proxy`；`auto` 先直连再尝试代理。服务器无法下载时，将完整 Clash YAML 安全传入，限制文件权限后用 `envpilot mihomo update-subscription --file /实际路径/订阅.yaml`。不要把订阅网址作为命令参数。
3. **换节点**：`select` 先选组再选节点，显示星号的是当前项。`mihomo.group_order: ["烟火云"]` 只让这个组在菜单中排前，不强制路由。选择按主机保存；新连接使用新选择。策略组可能嵌套，具体应用走哪个出口还取决于规则。详见 [Mihomo](MIHOMO.zh-CN.md)。

### 7.4 Codex：分别看程序、服务和模型

`envpilot install codex` 安装 CLI，登录由 Codex 自己处理。在实际连接的 Linux、macOS 或 WSL 节点操作。首次需要远程服务时运行 `envpilot codex remote enable`，普通本地命令用户无需强制启动服务。

```bash
codex --version
envpilot codex remote status
envpilot codex remote verify
envpilot codex models status
```

| 想解决的问题 | 命令或操作 |
| --- | --- |
| 升级 CLI | `envpilot update codex`。原本运行的服务会准备新运行包，等可安全切换时核验；已停止的不为升级而启动。 |
| 持久安装已更新，当前节点仍运行旧服务 | 空闲时 `envpilot codex remote reconcile`，再 `verify`。退出码 75 表示有活动任务或无法确认空闲。 |
| 确定可中断当前任务，需要立即重读配置 | `envpilot codex remote restart`。先保存工作；重启后查新进程和握手版本。 |
| 暂停服务、之后恢复 | `envpilot codex remote stop`，需要时再 `envpilot codex remote enable`；连不上时先看 `status`。 |
| 目录不完整、缓存损坏 | `verify` 对照来源与节点缓存。先修持久来源；允许重建并重启时才用 `envpilot codex remote repair`。 |

同一账号的其他服务可能属于不同 `CODEX_HOME`，不要按名称批量结束进程。`/tmp` 下是节点运行副本，控制目录可能用链接指向该节点的 socket。以实际监听者、启动身份和协议握手为准。不要删除 `~/.codex` 来清缓存。

**模型没出现时**，运行 `envpilot codex models refresh` 后用 `envpilot codex models status --json` 看三行：

| 来源 | 说明 |
| --- | --- |
| `provider` | 当前配置选中的供应商公布的模型 ID。检查 `status`、`last_success`，失败时可能保留旧列表。 |
| `bundled` | 当前 Codex 程序编译时内置的目录。要改变这份目录需更新 CLI。 |
| `remote` | 当前节点的实际服务通过 `model/list` 列出的模型。`hidden` 项可能不会显示在客户端菜单中。 |

供应商有新 ID，不保证客户端已有对应能力描述或账号已获调用权限。刷新不会创建 `models-yanhuo.json` 或添加 `model_catalog_json`。若以前设置过静态覆盖，先备份并确认用途。`codex.model_context_window` 和 `codex.model_auto_compact_token_limit` 用于首次生成配置，不会自动改写现有 `config.toml` 或扩大已经建立的会话。

**只有模型接口返回 401**：核对 `config.toml` 的默认 `profile`、`model_provider` 和供应商的 `env_key`。明确指定变量名优先。若自定义供应商仅有 `requires_openai_auth = true` 且没有 `env_key`，须核实目标后让主 YAML 的 `codex.base_url` 与供应商地址完全一致，包括路径和末尾斜线，才允许使用默认 API 密钥。不要向自定义供应商复制 ChatGPT 会话。处理后重新刷新，再用 `envpilot updates check` 更新维护记录。详见 [Codex](CODEX.zh-CN.md)。

### 7.5 GitHub CLI 与 tmux

组件名 `github` 对应命令 `gh`。`envpilot install github` 后运行 `gh --version`、`gh auth status`，需要登录时用 `gh auth login`；更新用 `envpilot update github`。Unix 终端复用器用 `envpilot install tmux`、`tmux -V`、`envpilot update tmux`。已有会话可能继续使用旧服务，先保护长任务。详见 [GitHub CLI 与 tmux](GITHUB-TMUX.zh-CN.md)。

## 8. 升级 EnvPilot、迁移旧补丁和换机

### 先确认自己正在运行哪一份

在原账号和维护节点查看。自定义配置继续传入原路径。下列 Bash 命令用于已登记的安装：

```bash
type -a envpilot
envpilot version
IFS= read -r ep_root < "$HOME/.config/envpilot/command-root"
printf '当前登记目录：%s\n' "$ep_root"
cat "$ep_root/VERSION"
if [ -e "$ep_root/.git" ]; then
  (cd "$ep_root" && git status --short --branch && git log -1 --oneline)
fi
```

如果路径不对，先找回实际安装目录。**在另一份源码中 `git pull` 不会升级已登记的平台包**。`git status` 干净也可能有本地独立提交。先备份自定义脚本、配置、补丁和调度器定义；旧版平台包的版本号可能和正式版完全一致。

| 当前安装 | 怎么升级 |
| --- | --- |
| 0.4.x 及更新版，正常平台包或可快进的干净 Git 安装 | 执行下方标准流程。前者根据 `install.release_source` 校验下载，后者使用自己仓库 `origin` 的稳定标签。 |
| 0.3.0 | 旧入口没有 `self-update`。使用[桥接脚本](UPGRADE.zh-CN.md)传入旧仓库路径，或在新目录登记校验好的平台包。 |
| 0.4.7 在 cron 报 `Unknown option: -C` 或 `--sort` | 旧更新器拉取新版前就会失败。先确认受管 Git 可用，再按下方救援命令执行一次。 |
| 私有提交、临时修补过的平台包或手动补丁 | 保存旧目录，解压正式包到空目录后预览迁移，登记入口并刷新管理脚本。按[四类服务器复核](FIELD-CHECKS.zh-CN.md)操作，不要强制重置。 |
| 不能访问 GitHub | 选可访问的 Gitee 完整附件，或让联网机器下载目标架构的平台包和 `SHA256SUMS`，传入后重新验算。自动生成的源码压缩包不含配置工具。 |

**标准流程**：

```bash
envpilot snapshot
envpilot self-update
envpilot version
envpilot config validate
envpilot config migrate --preview
envpilot updates history --component envpilot
envpilot doctor
```

若预览仍有缺项，确认后运行 `envpilot config migrate --yes`。从旧平台包升级时，旧程序需要先写完历史，新入口再补配置。已有 `notify: false` 不会被强制改为 `true`。自更新会刷新已复制的管理脚本，不会自动替你撤掉外部作业、站点脚本和个人设置。

**仅限旧 Git 救援**：下面使用默认前缀，修改了 `install.prefix` 时相应替换。新版自更新会自行优先尝试受管 Git。

```bash
"$HOME/software/git/current/bin/git" --version &&
  PATH="$HOME/software/git/current/bin:$PATH" "$HOME/.local/bin/envpilot" self-update
```

**手工更新源码**：仅当已确认 `ep_root` 是预期仓库、工作区干净且当前 `main` 跟踪正确的远端 `main` 时使用。`main` 可能含尚未发布的更改；希望只跟随正式稳定版时优先用 `self-update`。手工快进后须从该目录重新应用入口，并核对复制出去的服务脚本，完整步骤见[升级说明](UPGRADE.zh-CN.md)。

```bash
(
  set -eu
  cd "$ep_root"
  test "$(git symbolic-ref --short HEAD)" = main
  test -z "$(git status --porcelain)"
  git pull --ff-only origin main
  bash envpilot.sh apply-shell
)
```

### 换到新服务器

```bash
envpilot config export --portable > envpilot-preferences.yaml
envpilot config export --codex-preferences > codex-preferences.toml
```

检查导出内容再传输。新机选择对应架构的平台包，准备本机密钥引用，合并偏好，重新选择安装路径、Conda 前缀、维护主机、端口和联网方式。执行 `envpilot preflight`、`envpilot config validate`、`envpilot plan`，确认后安装并按需登记。不要复制 `/tmp` 运行包、控制 socket 或另一台机器的调度状态。见[换机指南](HOSTS.zh-CN.md)。

## 9. 出错后按症状排查和恢复

先记下**实际节点、时间、命令、返回码和前后版本**。失败后紧接着用 Bash 的 `echo "$?"` 或 PowerShell 的 `$LASTEXITCODE` 查看。`E_UPDATE_FAILED` 是本次维护的汇总结果，先看 `envpilot updates status` 中具体哪一项失败。

| 症状或错误码 | 先查 | 再处理 |
| --- | --- | --- |
| 命令找不到、显示旧版本、只打印帮助 | `type -a envpilot` 或 `Get-Command envpilot -All`；看 `command-root` | 从正确目录 `setup-command`，补 PATH，新开终端；旧版看 `VERSION` |
| `E_UPDATE_DIRTY`、`E_UPDATE_DIVERGED`、`E_UPDATE_RELEASE` | 登记目录中的 `git status`、最近提交、远端和标签 | 保存本地修改；不能安全快进时用新目录安装正式包，不强制重置 |
| `E_UPDATE_CONFIG_INVALID`、YAML 解析错误 | `envpilot config validate`，核对重复键、缩进、字段版本 | 修正或预览恢复。配置损坏时 `updates status --json` 仍可给出部分记录并返回非零 |
| 一直没更新、`last_trigger` 为空或很旧 | `envpilot doctor`；Linux 查用户 timer 或 `crontab -l` 中的受管块 | 对照登记节点、主配置路径、用户会话和系统定时服务；修好后再登记 |
| 有 `available` 但无更新历史 | 全局和组件 `auto_apply`、`maintenance_host`、时区、下次窗口 | 区分 `updates check` 和 `updates run`；等待进入允许安装的窗口 |
| `E_UPDATE_BUSY`、`in_progress` | 是否仍有构建、更新或共享目录中的事务 | 等待完成，确认没有写入后再考虑续跑，不并行强制更新 |
| `E_UPDATE_OFFLINE`、仅夜间 504 | `install.mode`、`preflight network --json`、定时联网记录 | 核对登录环境和调度器的路由；大文件仍失败则切换可用网络或离线包 |
| 代理端口已监听但访问失败 | `mihomo status`、`nodes` 和具体节点的 `test` | 区分外部程序占用、订阅无效和出口问题，先恢复原来的网络通道 |
| Git 编译失败、Python 摘要不符 | 分别运行组件 `preflight`，看架构、编译器、依赖、磁盘配额 | 按 7.1 调整本机参数；取回匹配的完整文件，不关闭摘要检查 |
| `E_UPDATE_PROBE_TIMEOUT`、`E_CONDA_SOLVE_TIMEOUT` | 前者是工具冷启动，后者是求解超时 | 核实实际 base、共享存储、频道和网络；一次慢启动不表示程序未安装 |
| `E_CONDA_PLUGIN`、`E_CONDA_PLAN`、`E_CONDA_VERIFY` | `conda info --json` 的 stderr、预演差异、实际版本 | 使用原发行版检查插件与包记录，先排除环境损坏，再尝试升级 |
| `E_CONDA_CONSTRAINTS`、`E_CONDA_NO_CANDIDATE`、`E_CONDA_BASE_CHANGE` | 频道、pin、移除、降级或 Python 系列变化 | 先在独立副本验证兼容性；`blocked` 不等于失败，也不代表已装到最新版 |
| `E_CODEX_DRIFT`、桌面仍连旧进程 | 在实际连接节点 `codex remote status`、`verify` | 核对用户、home、socket 与握手版本，空闲后 `reconcile` |
| `credential_unavailable`、`provider_auth_endpoint_mismatch`、401/403 | `codex models status --json`，对照 7.4 | 分别检查密钥来源、地址授权、有效性和目录权限；429 等待限流解除 |
| 手动修好了，仍有旧告警 | 对照 `last_attempt`、`last_success`、`retry_at` | 下次成功检查会解除相应告警；更新失败后仅查到新版不算修复 |

### 续跑、恢复和求助

1. **安装中断**：在同一节点和配置下用 `envpilot resume` 继续未完成阶段；放弃续跑用 `envpilot reset`，不会卸载工具。0.6.0 前的旧记录无法还原完整请求，需重新执行原命令。
2. **恢复文件**：暂停相关定时作业，先 `envpilot restore --preview` 看最近快照。选择某一次恢复点时，预览和实际恢复都指定同一目录。核对将替换或移除的文件后才执行恢复。
3. **核对服务和依赖**：确认登记目录仍在，执行 `envpilot version`、`envpilot config validate`、`envpilot doctor`，复查受影响的服务。文件快照不能回退 Git 提交、找回已删除的安装包、撤销外部包管理事务或恢复项目数据。Conda 需要另查 base 修订与项目备份。确认可用后才恢复调度。

```bash
envpilot restore /实际快照目录 --preview
# 确认预览后再执行下一条
envpilot restore /实际快照目录
```

求助时提供系统与架构、EnvPilot 版本、受影响组件、触发时间、错误码、预期行为和脱敏后的实际结果。`~/.config/envpilot/updates/install.log` 可用于本机定位。不要直接发送原始日志、用户路径、内网域名、订阅 URL、私有频道、快照、`auth.json` 或密钥。更多选项见[命令参考](COMMAND.zh-CN.md)与[配置说明](CONFIG.zh-CN.md)。
