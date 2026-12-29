# 统一配置

[English](CONFIG.md) · [用户手册](USER-GUIDE.zh-CN.md) · [现场排障](FIELD-CHECKS.zh-CN.md) · [完整样例](../examples/config.example.zh-CN.yaml)

运行 `envpilot init --lang zh-CN` 创建主配置，再用 `envpilot config edit` 编辑。已有配置不会被覆盖。`config validate` 检查语法和取值；`config show` 输出有效配置和来源。来源未列出的字段使用默认值。

默认文件为 `~/.config/envpilot/config.yaml`；`ENVPILOT_CONFIG_DIR` 修改配置目录，`--config PATH` 选择本次使用的配置文件。

优先级：显式参数 → 声明的环境变量 → YAML → 默认值。若已保存但行为没有改变，先检查 `envpilot config show` 的来源、`type -a envpilot` 的实际入口（PowerShell：`Get-Command envpilot -All`）和 `envpilot doctor` 的调度登记。Bash 入口的 `~/.config/envpilot/command-root` 记录的是程序位置，与配置路径不同。

## 保存后何时生效

| 更改内容 | 下一步 |
| --- | --- |
| `updates` | 同一路径下保存后，下次调度唤醒读取。首次登记、修复任务或换配置路径时执行 `envpilot updates enable`。 |
| `install`、Git 构建或 Conda 选项 | `envpilot plan` 确认后执行 `envpilot apply`，也可单独 `envpilot install 组件`。 |
| `shell` | `envpilot apply-shell` 后开新终端。取消已有加载块用 `envpilot shell remove`。 |
| `mihomo.group_order`、订阅 | 排序在下次 `nodes` / `select` 生效；新订阅需 `envpilot mihomo update-subscription` 或等待已启用的定时刷新。 |
| 模型检查地址或密钥引用 | `envpilot codex models refresh` 后用 `envpilot codex models status --json` 核对。已有 Codex 配置仍由其 `config.toml` 决定。 |

## 安装、Shell 与服务

| 配置 | 含义与默认值 |
| --- | --- |
| `version` | 配置格式版本，当前为 `1`。 |
| `language` | `auto`、`en` 或 `zh-CN`。 |
| `install.components` | 要安装的组件列表，默认空。 |
| `install.mode` | `online` 或 `offline`。 |
| `install.prefix` | 用户态安装位置，默认 `~/software`。 |
| `install.release_source` | envpilot 发布来源，`github` 或 `gitee`。 |
| `git.dependency_prefix` | Git 构建所需的 libcurl、OpenSSL、iconv 前缀，如 `~/anaconda3`，留空自动探测。 |
| `git.toolchain_bin` | 编译器和 make 所在目录；留空使用 PATH。夜间和手动构建共用。 |
| `git.build_jobs` | `0` 采用默认编译并行数；共享节点可指定正整数。 |
| `shell.enabled` | 是否安装 Shell 接入，默认 true。 |
| `shell.conda` | 是否初始化 Conda，默认 false，不自动进入 base。 |
| `shell.modules` | 交互式 Shell 要加载的 module 列表。 |
| `shell.auto_start_proxy` | 自动准备已配置的 Mihomo，默认 false。 |
| `shell.auto_enable_proxy` | 端口监听后导出代理变量，默认 false。 |
| `shell.load_secrets` | 将受保护文件加载到 Shell，默认 false。 |
| `shell.history_sync` | Bash 历史同步，默认 false。 |
| `shell.legacy_aliases` | 提供没有同名命令时的旧快捷别名，默认 false。 |
| `shell.legacy_local` | 交互时加载原 `shell.local`，迁移时按原状态保留。 |
| `shell.paths` | 追加的路径列表，不覆盖现有命令优先级。 |
| `shell.prefer_managed` | 默认 `[]`。Linux/macOS 可选 `git`、`python`，使已安装的受管工具优先。 |
| `mihomo.proxy_port/api_port` | 默认 42290/60290，须不同且在 1–65535 范围内。 |
| `mihomo.socks` | 是否导出 SOCKS 代理，默认 false。 |
| `mihomo.group_order` | 策略组显示顺序，字符串列表（名称不得空白或重复），默认 `[]`。例如 `["烟火云"]` 将该组优先显示；其余组按名称排序，不存在的组名忽略。 |
| `mihomo.subscription.file/env` | 订阅文件或环境变量引用，二选一。 |
| `mihomo.subscription_network` | 订阅下载路径：`auto`（默认，先直连、失败后尝试代理）、`direct` 或 `proxy`；命令行 `--network` 可覆盖。 |
| `conda.distribution` | `miniconda` 或 `anaconda`。 |
| `conda.prefix` | 可选的现有 Conda 位置。 |
| `conda.probe_mode` | `full`（默认）每次完整检查；`light` 仅在同一 base 未变且有有效成功记录时复用插件检查。 |
| `conda.full_probe_interval_days` | 1–365 天，默认 7。轻量模式下，过期后首次到期巡检执行完整检查。 |
| `conda.condarc_policy` | `preserve` 默认保留现有 `.condarc`，`template` 预览差异后采用模板。[兼容性判断](CONDA-MAMBA.zh-CN.md) |
| `codex.remote` | 是否应用 Codex 节点本地运行设置，默认 false。 |
| `codex.home` | 默认 `~/.codex`。 |
| `codex.runtime` | 可选节点本地缓存位置。 |
| `codex.ready_timeout` | 就绪等待秒数，默认 60，范围 1–600。 |
| `codex.model_context_window` | 新建 `config.toml` 的上下文窗口，默认 512000 个 token。 |
| `codex.model_auto_compact_token_limit` | 新建配置的自动压缩阈值，默认 450000；须为正且小于上下文窗口。 |
| `codex.base_url` | 新建 Codex 配置时的供应商地址；也用于核对模型检查的默认密钥接收地址。现有 `config.toml` 保留。 |
| `codex.api_key.file/env` | API key 的文件或环境变量引用。 |
| `secrets.file` | 赋值格式的受保护环境文件，默认 `~/.config/secrets/api.env`。 |
| `env` | 常规环境变量映射；密钥类字段须改用受保护引用。 |

配置采用严格 YAML：未知字段、重复字段、多个文档和无效端口会报错。配置不会作为 Shell 脚本执行。Shell 配置在 `apply` 时生成，修改 YAML 后需再次应用并重新加载 profile。

Linux/macOS 的密钥文件必须属于当前用户且权限为 600 或 400。API key 和订阅内容不会出现在配置预览中；不要把凭据嵌入普通 URL 或 `env` 字段。Windows 使用文件 ACL 控制访问。

```bash
envpilot plan
envpilot apply --yes --non-interactive
envpilot run -- python3 --version
```

非交互模式不会等待输入。未选择的备用安装方式不会自动启用。第三方安装器的原始输出保留原文。

## 升级旧配置

`init` 创建包含全部字段与说明的 YAML。`self-update` 会在写入前保存快照，再补齐缺项。从旧平台包升级，等旧程序写完升级历史后，在同一节点运行新版 `envpilot config validate` 完成补齐。手动拉取源码后执行 `envpilot apply-shell` 也会补齐。要单独预览和应用：

```bash
envpilot config migrate --preview
envpilot config migrate --yes
envpilot config validate
```

预览列出要补的键、当前生效值和来源。继承全局的组件策略写入 `null`，临时的环境变量值不会写入 YAML。已有注释、选择的订阅来源和端口保留。重复迁移无需写入。PowerShell 可使用 `-Preview` 和 `-Yes`。

## 完整样例、更新与命令优先级

[完整中文样例](../examples/config.example.zh-CN.yaml) 与 [英文样例](../examples/config.example.en.yaml) 包含全部字段及参数说明；请合并所需字段，不要覆盖已有用户配置。

新增 `shell.prefer_managed: [git, python]` 可让已安装的受管 Git/Python 在普通 Shell 中优先。默认 `[]` 保留原优先级。执行 `envpilot apply-shell` 并打开新 Shell，使用 `command -v git`、`command -v python3` 检查。用户函数/alias 保留；已激活的 Conda/venv Python 不被覆盖。

### 定时更新字段

下表字段都位于已有的 `updates:` 下。**升级保留旧的 `notify: false`**。要收到连续失败提醒，请改为 `true`。

| 键 | 默认值和作用 |
| --- | --- |
| `enabled` | `true`。设为 `false` 暂停运行，保留登记和历史。 |
| `network` | `inherit` 继承调度器环境，`direct` 直连，`proxy` 使用本机 Mihomo；订阅有独立网络设置。 |
| `components` | `[mihomo, git, python, conda, mamba, codex, github, tmux]`。维护已安装组件，外部安装由原包管理器维护。 |
| `envpilot` | `true`，将自身纳入维护。还需允许自动安装才能定时切换版本。 |
| `interval_days` | `3`，可填 1–365。成功后按此间隔检查；多数失败至少等一小时再试，限流时顺延。 |
| `auto_apply` | `false` 仅检查。设为 `true` 允许在窗口内安装。 |
| `window_start`、`window_end` | `"03:00"` 至 `"05:00"`，含开始、不含结束，支持跨午夜。手动更新不受限制。 |
| `timezone` | `Local` 本机时区；北京时间用 `Asia/Shanghai`。 |
| `maintenance_host` | `""` 允许本机维护。共享 home 填负责写入的主机短名或完整主机名。 |
| `policies.<组件名>` | 组件或 `envpilot` 各自覆盖 `interval_days`、`auto_apply`、`window_start`、`window_end`；各字段默认 `null` 继承全局。 |
| `subscription.enabled`、`subscription.interval_days` | 默认 `false`、`3` 天。显式开启后在 Mihomo 窗口刷新订阅，独立于软件自动安装。 |
| `models.enabled`、`models.interval_days` | 默认 `true`、`3` 天。已安装 Codex 时刷新模型目录；失败也按此间隔或更晚的限流时间重试。 |
| `notify`、`alert_after_windows` | 新配置默认 `true`、`3` 个窗口（1–365）。在下次启动已接入的交互 Shell 或交互运行 `doctor`、`updates status`、`plan` 时提醒一次。 |

每台主机、配置和组件分别计数，按窗口开始时间划分维护日。同一窗口重试只计一次，空唤醒、手动检查、兼容性保护和任务延后不加次数。安装失败后仅发现新版本不算修复。恢复自动解除，`envpilot updates notices` 查看本地告警与恢复，`envpilot updates status --json` 可查 `failed_windows`、`alert_active` 和 `last_recovery`。详情见[更新与历史](UPDATES.zh-CN.md)。

### 可覆盖配置的环境变量

- 安装：`ENVPILOT_LANG`、`ENVPILOT_MODE`、`ENVPILOT_PREFIX`、`ENVPILOT_RELEASE_SOURCE`、`ENVPILOT_UPDATE_NETWORK`。
- Git / Conda：`ENVPILOT_GIT_DEPENDENCY_PREFIX`、`ENVPILOT_GIT_TOOLCHAIN_BIN`、`ENVPILOT_GIT_BUILD_JOBS`、`ENVPILOT_CONDA_DISTRIBUTION`、`ENVPILOT_CONDA_CONDARC_POLICY`。
- Codex：`CODEX_HOME`、`ENVPILOT_CODEX_RUNTIME_DIR`、`ENVPILOT_CODEX_REMOTE_READY_TIMEOUT`、`ENVPILOT_CODEX_BASE_URL`、`ENVPILOT_CODEX_SECRETS_FILE`（对应 `secrets.file`）。
- Mihomo：`MIHOMO_PROXY_PORT`、`MIHOMO_API_PORT`、`ENVPILOT_SUBSCRIPTION_NETWORK`。

### 实际密钥与订阅写在哪里

```bash
install -d -m 700 "$HOME/.config/secrets" "$HOME/.config/mihomo"
(umask 077; touch "$HOME/.config/secrets/api.env" "$HOME/.config/mihomo/subscription.url")
chmod 600 "$HOME/.config/secrets/api.env" "$HOME/.config/mihomo/subscription.url"
${EDITOR:-vi} "$HOME/.config/secrets/api.env"
${EDITOR:-vi} "$HOME/.config/mihomo/subscription.url"
```

`api.env` 内写 `OPENAI_API_KEY='你的真实密钥'`；`subscription.url` 内只写一行真实订阅 URL。配置保留 `secrets.file` 和 `mihomo.subscription.file` 的路径，`codex.api_key.env` 填 `OPENAI_API_KEY`。不需要 `shell.load_secrets: true` 才能给 Codex 使用受保护文件。

模型检查以 `$CODEX_HOME/config.toml` 中默认配置选用的供应商为准，优先使用显式 `env_key`。若自定义供应商只声明 `requires_openai_auth = true`，必须确认 `codex.base_url` 与其 `base_url` 完全一致（含路径、末尾 `/`）才允许发送默认密钥，否则显示 `provider_auth_endpoint_mismatch`。未要求认证时匿名检查。仅默认变量可回退到受保护 `auth.json` 的 API 密钥字段；不会转发 ChatGPT 会话或执行外部凭据工具。各来源的 `last_success` 分开记录，失败时可能仍显示缓存。[模型目录与授权排查](CODEX.zh-CN.md)

另一种密钥方案：`codex.api_key.file: ~/.config/secrets/codex.key`，文件仅一行密钥；同时设置 `codex.api_key.env: ""`。订阅也可配置 `mihomo.subscription.env: MIHOMO_SUBSCRIPTION_URL`，同时清空 `file`。定时任务不继承交互终端临时导出的变量，建议使用文件引用。`secrets` 仅支持赋值文件 `file`；不执行命令。Windows 同样使用这些路径和引用，通过用户 ACL 保护文件。

`mihomo.subscription_network` 只控制订阅下载，不改变整个 Shell 或所有软件的联网方式；环境覆盖为 `ENVPILOT_SUBSCRIPTION_NETWORK`，命令覆盖为 `--network`（PowerShell：`-Network`）。停止 Mihomo 不会清除当前 Shell 的旧代理变量；`--network direct` 会忽略这些变量。离线导入使用 `envpilot mihomo update-subscription --file PATH`（PowerShell：`-SubscriptionFile PATH`），无需配置新 URL。导入文件在 Unix 下须属于当前用户且权限为 600/400，先执行 `chmod 600 PATH`。

节点选择用 `envpilot mihomo select`，实际选择按服务器保存在配置目录的 `mihomo-selections/` 下。新配置中已删除或改名的节点会提示重新选择。

### 常用策略组优先显示

从 0.4.7 起，可以将下面字段合并到主配置已有的 `mihomo` 段，让“烟火云”排在 `nodes` 的组列表和 `select` 的策略组菜单前面：

```yaml
mihomo:
  group_order: ["烟火云"]
```

`group_order` 是按优先顺序排列的完整组名列表，默认 `[]`。每个名称必须非空、不能重复，大小写和空格须与实际组名一致。实际存在且可显示的组先按列表顺序排列，其余组按名称排序；订阅里暂不存在的名称会被忽略，之后出现时才采用这个顺序。`select` 仍只提供可手动选择的组。保存 YAML 后下次命令生效，无需 `apply` 或重启 Mihomo。

它只调整组的显示顺序，不改变组内节点顺序、已保存的节点选择、订阅配置或代理路由。详见 [Mihomo](MIHOMO.zh-CN.md)。
