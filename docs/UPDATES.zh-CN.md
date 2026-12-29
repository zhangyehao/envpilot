# 更新策略与历史

[English](UPDATES.md) · [完整配置样例](../examples/config.example.zh-CN.yaml)

## 三种操作

- `envpilot update COMPONENT`：立即更新一个组件，沿用该组件的安装方式和兼容性判断。`all` 会遍历全部组件，可能安装尚未安装的组件；定时更新不会这样做。
- `envpilot self-update`：立即更新 envpilot、配置工具、入口和已复制的管理器，不自动更新所有组件。
- `envpilot updates run`：执行到期的统一策略；默认每 3 天检查，只有开启 `auto_apply` 且处于安装窗口内才安装。`updates check` 强制检查，但永不安装。

首次执行 `envpilot init` 可选择仅检查或夜间安装。无人值守初始化用 `envpilot init --policy check` 或 `envpilot init --policy nightly`。保存主配置并执行 `envpilot setup-command`、`envpilot updates enable` 后，系统调度器开始唤醒 envpilot。

Codex 有活跃任务时延后切换，返回 `deferred`。下一次允许安装时重试切换，核验正在监听的 app-server。`envpilot codex remote status` 显示最近检查到的上游版本和本节点运行情况。

## 配置与夜间窗口

```yaml
updates:
  notify: true
  alert_after_windows: 3
  enabled: true
  interval_days: 3
  auto_apply: true
  components: [mihomo, git, python, conda, mamba, codex, github, tmux]
  envpilot: true
  window_start: "03:00"
  window_end: "05:00"
  timezone: Asia/Shanghai
  maintenance_host: "login02"
  policies:
    codex: {interval_days: 1, auto_apply: true, window_start: "03:00", window_end: "05:00"}
    conda: {auto_apply: false}
    mamba: {auto_apply: false}
  subscription: {enabled: true, interval_days: 3}
  models: {enabled: true, interval_days: 1}
```

配置默认 `auto_apply: false`、`timezone: Local`；北京时间需要明确写 `Asia/Shanghai`，避免服务器 UTC 时区造成偏移。时间包含开始、不包含结束，支持跨午夜窗口。每个组件开始安装前再次判断窗口；已经开始的安装允许完成，不在 05:00 强制杀进程。手动更新不受窗口限制。

`policies` 的四个字段均可独立覆盖；省略或填 `null` 继承全局，显式 `false` 仅检查。所有受支持组件及 envpilot 都可配置。上例让 Codex 每天检查并在窗口内安装，让 Conda、Mamba 只检查。共享 home 可将 `maintenance_host` 设为实际维护节点的短主机名或完整域名；其他节点仍可检查并核验自己的 Codex 实例。空字符串允许当前节点执行维护。

`subscription.enabled` 默认关闭。开启后，仅在维护节点的 Mihomo 窗口内调用 `envpilot mihomo update-subscription`，沿用现有下载、校验和已保存的节点选择。订阅引用写在 `mihomo.subscription.file` 或 `mihomo.subscription.env`，不要把 URL 写入策略。此开关可独立于软件自动安装启用。手动 `updates check` 只检查软件和模型，不替换订阅。`models.enabled` 默认开启，每三天对已安装的 Codex 刷新目录。用 `envpilot codex models status` 查看各来源。

从 0.8.0 起，Codex 自动升级或切换旧运行副本后，由本轮模型任务统一刷新一次，不绕过已有失败退避或限流；关闭 `updates.models.enabled` 也会停止手动升级后的隐式刷新。显式 `envpilot codex models refresh` 仍可单独执行。Conda/Mamba 的 [轻量检查和分阶段诊断](CONDA-MAMBA.zh-CN.md) 可区分插件检查与求解，将 `doctor` 的当前状态和历史中的安装结果分开看。

`interval_days` 为 1–365 天，按经过的小时计算，不使用每月日号取模。网络或安装失败后 1 小时重试；等待安装的版本在下一个允许窗口处理。机器离线/关机期间不会安装，恢复运行后继续检查窗口，不在白天补做夜间安装。时区数据随工具打包。

## 登记定时任务

```bash
envpilot config validate
envpilot updates check
envpilot updates enable
envpilot updates status
envpilot updates disable
```

新版调度每分钟检查是否到期，只有到期组件才执行探测、下载或安装，以支持短于一小时的维护窗口。已有小时任务可执行 `envpilot updates enable` 刷新登记。平台使用以下调度器。

| 平台 | 调度器 |
| --- | --- |
| Linux | 可用时使用 systemd 用户 timer，否则使用当前用户 crontab |
| macOS | 当前登录用户的 launchd agent |
| Windows | 当前用户的任务计划程序，不保存密码，需要用户处于登录状态 |

Linux 的 cron 服务必须在运行；systemd 用户实例是否在退出登录后继续，取决于系统的 linger 设置。使用自己的集群调度器时，定时调用 `envpilot updates tick`，可记录实际触发时间。普通手动检查或 `updates run` 不计为系统触发。

`envpilot doctor` 将默认策略、各组件覆盖、实际调度登记、上次触发与结果、最近成功检查、安装时间和下个窗口放在同一份报告。出现“未登记”时运行 `updates enable`。“已登记”但从未触发或超过两小时未触发时，检查系统定时服务和登录节点。单个组件失败可见稳定错误码；其他组件的成功状态独立保存。机器可读结果见 `envpilot doctor --json`。

同一用户使用一个 envpilot 更新任务；再次 `enable --config PATH` 切换到指定配置。修改配置内容后无需重建定时任务。`updates.enabled: false` 暂停执行，`updates disable` 注销任务；历史保留。迁移主目录或命令入口后重新登记。

### 保存主配置后何时生效

已有全局 `updates.auto_apply: true` 时，可将 `updates.policies.git.auto_apply` 设为 `false`，并保留 `updates.components` 中的 `git`。Git 继续按配置检查，只在手动运行 `envpilot update git` 时安装。用 `envpilot config edit` 编辑时，保存并退出编辑器会立即校验文件，列出改变的生效字段和组件策略。直接用 vim 等编辑同一文件时，可运行 `envpilot config validate` 校验，运行 `envpilot doctor` 查看当前策略和真实调度登记。

普通维护任务每分钟唤醒，旧的每小时任务按原频次唤醒。它们在下次唤醒时读取保存的 YAML。0.5.1 在每项到期检查和开始自动安装或订阅刷新前也会重新核对配置。期间修改了生效设置，当前已启动的构建可完成，后续工作留给下一次唤醒。错误 YAML 会阻止新的维护操作，修正后可继续运行。只需在首次登记、切换配置文件路径或修复调度器时执行 `updates enable`。

维护所需的额外工具目录通过当前主配置的 `shell.paths` 提供，Git 的工具链和依赖位置可写入 `git` 配置段。重新登记时，内容发生变化的原启动脚本会备份至调度器目录的 `run.sh.previous-*` 或 `run.ps1.previous-*`。可据此对照旧版手工加入的设置。

## 组件范围与兼容性

定时任务只处理 `updates.components` 中已经安装的组件。受管 Git/Python、Mihomo、GitHub CLI、tmux，以及已有 Conda/Mamba 和 Codex 使用各自的升级路径。外部或系统安装显示 `external`，交给原包管理器维护；不会偷偷取得管理员权限或替换系统目录。

Git/tmux 在线查询稳定版；受管 Python 选择匹配平台的稳定资源。Conda/Mamba 的上游标签只作参考，能否更新取决于该 base 的频道、依赖和固定版本。`unchanged`（含旧 `compatible`）只表示未变，不证明已达到最高兼容版本。`blocked` 表示求解或保护规则阻止了这次变更，需查看原因；不反复按故障重试。见 [Conda 与 Mamba](CONDA-MAMBA.zh-CN.md)。开发版/预发布版不自动降级；新组件由 `install` 或 `apply` 显式安装。

所有 envpilot 安装/更新共用进程锁；并发运行会返回 `E_UPDATE_BUSY`，崩溃后锁自动释放。Git 自更新遇到本地修改或分叉停止；旧源码/配置保留。发布包更新校验 SHA-256。共享 home 时在 updates.maintenance_host 指定负责写入持久安装的节点，并在其上登记任务。需要自动核验本地 Codex 的其他节点可分别登记；登记脚本和运行记录按节点保存。

## 最近 30 天更新历史

```bash
envpilot updates history
envpilot updates history --days 90
envpilot updates history --days 30 --component git
envpilot updates history --component codex --json
envpilot updates history --component subscription
envpilot updates status --json
```

PowerShell 使用 `-Days 90 -HistoryComponent codex -Json`。记录手动/自动的安装与更新时间、组件、更新前后版本和结果。失败保留，版本未变化显示 `unchanged`；进程被强制结束而无法收尾时保留 `in_progress`，不伪造成功。未能探测的版本显示 `?`。

历史存放于 `~/.config/envpilot/updates/history/`，每次操作独立记录，不覆盖此前历史；30 天是默认查询范围，不是删除期限。此功能从 0.4.4 起记录，无法还原以前没有保存的操作。单纯检查不算安装历史。其他包管理器或用户手动在 envpilot 外更新的软件不会自动出现在记录中。

`updates status` 显示上次结果和下一次到期时间。自动安装日志在 `updates/install.log`，超过 2 MiB 后在下次安装前保留上一份；文件权限受保护。结构化状态/历史只记录版本和稳定错误码，不包含密钥、订阅或原始错误内容。

### 夜间联网与失败诊断

`updates.network` 可设为 `inherit`（默认，使用调用进程的网络环境）、`direct`（更新探测和子进程直连）或 `proxy`（使用 `mihomo.proxy_port` 配置的本机 HTTP 代理）。`ENVPILOT_UPDATE_NETWORK` 可覆盖这个字段。定时维护不会为联网探测启动代理。订阅下载仍使用专用的 `mihomo.subscription_network`。

```bash
envpilot preflight network --json
envpilot doctor
envpilot updates status --json
envpilot updates history --scope current --host current
envpilot updates notices
```

`preflight network` 在当前进程用所选路由探测 GitHub API、npm 和已选择的 Gitee 发布来源。用 `inherit` 时，登录终端与调度器的代理环境可能不同。查看 `doctor` 的“定时任务联网”可核对真正由调度器完成的上游查询、路由、时间和结果。尚未访问的来源没有记录。已知的限流恢复时间写入受影响组件的状态，自动唤醒及强制检查均等待该时间。同一 Gitee 版本的 API 受限时，EnvPilot 可以从公开的最新发行标签跳转和具名附件获取版本包，仍验证 SHA-256。

## 告警如何计算

`updates.alert_after_windows` 默认 `3`（1–365）。每个节点、配置和组件独立计数。以该组件时区的窗口开始时间为一天的分界，跨午夜仍算一个窗口；只计算实际执行维护且失败的窗口。`updates run` 与定时任务执行同一策略。窗口内重试十次只计一窗，空唤醒不计，`updates check` 失败也不增加窗口。若每三天才尝试一次，三个失败窗口不一定是连续三个自然日。模型刷新失败按 `updates.models.interval_days` 重试，更长的限流时间优先。

第三个失败窗口触发一次。`notify: true` 时，在下一次载入新版交互 Shell 或交互执行 `doctor`、`updates status`、`plan` 时显示一次。恢复后自动解除，不再弹出旧故障。安装失败后只查到“有新版本”不算恢复。`updates notices` 可查看最近 64 条本地事件（含恢复），不消耗提醒；不发邮件。**旧配置的 `notify: false` 会保留**，如需交互提醒请改为 `true`。状态仍可用 `updates status --json` 读取 `failed_windows`、`alert_active`、`failure_code`、`last_recovery`。`consecutive_failures` 是尝试数，升级前的重试次数不折算成窗口。

“上次定时触发”可能显示空闲，另看“最近实际维护”。损坏的配置会阻断全部任务，单独记录 `E_UPDATE_CONFIG_INVALID`，不等待三个窗口。此时 `updates status --json` 仍输出已保存的诊断并返回非零值。调度器本身没有运行时不会产生新的失败事件；请检查 `doctor` 中的登记与最近触发时间。

历史默认显示全部事件。`--scope current` 筛选当前节点和配置，`--host 当前主机名` 可查看某台节点的所有配置。PowerShell 对应 `-HistoryScope current -HistoryHost current`。新记录包含可读主机和配置路径；旧事件能匹配当前配置的会参与筛选。损坏的历史项只向标准错误报告文件名，其他有效事件仍可读取。
