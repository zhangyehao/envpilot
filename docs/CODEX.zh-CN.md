# Codex

## 完整运行包（0.4.3）

0.4.0–0.4.2 的复制逻辑错误地把包根目录的顶层文件筛选后放进 `bin/`，遗漏了 `bin/codex-code-mode-host`、`codex-path/` 和 `codex-resources/`。0.3.0 整体复制选中的 `bin/`，保留同层辅助程序，但也没有保证复制包根目录的兄弟资源。启动成功和协议握手通过不代表全部组件齐全。

0.4.3 根据 `codex-package.json` 识别完整包，保留目录结构、可执行权限和包内符号链接。包内全部文件（包括新增资源）参与指纹计算；只有完整复制、内容校验和版本探测成功后才切换运行目录。资源单独更新、缓存文件丢失或损坏都会触发新一代缓存；安装来源不完整时保留原运行版本。npm vendor 使用独立的平台目录；普通 PATH 目录仍不会被整体复制。

```bash
envpilot codex remote enable
envpilot codex remote verify    # 只读：比较来源与缓存的全部文件、路径、权限和链接
envpilot codex remote repair    # 强制重建并重启
```

每代缓存中的 `.runtime-manifest.json` 记录布局，`.source.signature` 记录完整内容指纹。自定义 `config.toml`、模型目录 JSON、认证和会话保留在持久 `CODEX_HOME`，不放进可清理的运行包。

主程序采用 musl 不意味着所有附带程序都没有 glibc 要求。例如官方 0.156.0 包中的 zsh 需要较新的 glibc。完整性校验说明文件复制正确；辅助程序能否执行还取决于主机兼容性。不要为此替换系统 glibc。

## 模型发现与刷新

0.5.0 起，可以在同一张报告中比较配置文件所选供应商、Codex 二进制内置目录和当前节点控制 socket 的实际模型列表。

0.6.0 起，供应商返回 `has_more` 和 `last_id` 时，envpilot 使用 `after` 请求下一页。返回 `next_cursor` 时使用 `cursor`。所有页面成功后才合并、去重并保存。某页失败、游标重复或缺少续页信息时，继续保留上次成功的目录。

定时检查也能识别其他安装器更新的 Codex。启用 Codex 自动安装后，服务会在配置的安装窗口内等到空闲再切换。共享 Home 的持久安装由维护节点更新。每个已登记节点可以校验自己的运行服务，并切换归属明确的本节点实例。用户已主动停止的服务保持停止。

```bash
envpilot codex models refresh
envpilot codex models status
envpilot codex models status --json
```

`refresh` 向所选供应商的 `base_url/models` 请求模型 ID，通过 `codex debug models --bundled` 读取内置目录，再向指定 `CODEX_HOME` 的 app-server 发起握手和分页 `model/list`（包含隐藏项）。`status` 读取本节点最近一次观测，可离线查看。失败会保留该来源上次成功的列表和时间，并显示新的错误状态。连续检查结果相同时 `refresh` 保持静默。上游 HTTP 状态、CLI 不支持内置查询、服务未启动分别显示；`hidden` 表示服务返回了该模型但通常不会在默认选择器展示。

供应商读取用户 `$CODEX_HOME/config.toml` 的 `model_provider`，若顶层 `profile` 指定的默认配置另选了供应商，则以该配置为准。供应商 ID 列表和 Codex 模型元数据由上游分别维护。刷新不会生成 `models-yanhuo.json` 或写入 `model_catalog_json`。使用 Desktop 启动参数、项目配置或临时 profile 时，实际服务结果以控制 socket 一栏为准。成功的供应商请求时间记录在 `provider.last_success`。定时频率由主配置的 `updates.models` 控制。

从 0.8.0 起，自动升级 Codex 或自动切换节点服务后，由同一轮维护中的模型任务统一刷新，避免安装器再次请求。已失败的任务仍按失败重试时间执行。手动 `envpilot update codex` 成功升级后也会尝试刷新。两种情况都遵守 `updates.models.enabled` 和供应商的 `retry_at`：关闭后不隐式刷新，限流期间不重复请求该供应商。需要主动复核时可单独执行 `envpilot codex models refresh`；此命令会立即尝试，请等限流解除后再运行。

### 手动能用，定时模型检查却报错

从 0.7.0 起，检查会区分缺少密钥、接口拒绝、内置目录读取错误和服务握手错误。先运行 `envpilot codex models refresh`，再运行 `envpilot codex models status --json`。对照 `checked_at`、各来源的 `status` 和 `last_success`；检查失败时列出的旧模型只能说明上次成功看到了什么。重复失败即使没有新输出，`refresh` 仍返回退出码 4。PowerShell 入口使用 `-Json`。

| 供应商状态 | 处理方式 |
| --- | --- |
| `credential_unavailable` / `credential_unreadable` | 检查 `[model_providers.供应商ID]` 中 `env_key` 指向的变量名。cron 不一定读取交互 Shell 的变量。可将对应赋值放入 `secrets.file`（默认 `~/.config/secrets/api.env`，Unix 当前用户所有，权限 `600` 或 `400`），无需开启全局 `shell.load_secrets`。 |
| `provider_auth_endpoint_mismatch` | 自定义供应商只有 `requires_openai_auth = true`，未设 `env_key`。先核实目标地址；可显式指定 `env_key`，或让 EnvPilot 的 `codex.base_url` 与供应商 `base_url` 完全相同，包括路径和末尾的 `/`。未确认地址前不会发送默认密钥。 |
| `http_401` / `http_403` | 前者先检查选中的密钥是否有效，后者确认供应商是否允许该账户访问 `/models`。对话可用不代表目录接口可用。 |
| `http_429` | 供应商限流；若提供 `retry_at`，等到该时间后再试。 |
| `chatgpt_session_only` / `provider_auth_unsupported` | 仅 ChatGPT 登录时跳过默认 OpenAI 的 API 密钥检查。目录查询不会执行外部认证工具，也不会使用网关 OAuth。仍可查看内置目录和 `model/list`。 |

如果所选供应商已在 `config.toml` 中设置 `experimental_bearer_token`，且没有 `env_key`、`auth` 或 `gateway_oauth`，EnvPilot 仅在 `codex.base_url` 与供应商的 `base_url` 完全相同时用该令牌查询 `/models`（包括路径和末尾斜线）。Unix 下该文件须归当前用户所有，权限为 `600` 或 `400`。地址不匹配或文件权限不安全时不会发送请求。显式设置的 `env_key` 即使缺值也不会回退到该令牌。

显式 `env_key` 优先。使用 `OPENAI_API_KEY` 时，`codex.api_key.file` 可指定只存密钥的受保护文件，或用 `codex.api_key.env` 指定变量名。先读进程环境，再查 `secrets.file`。仅默认变量还可回退至 `$CODEX_HOME/auth.json` 的独立 API 密钥字段；不会转发 ChatGPT 会话令牌、跟随接口重定向或把凭据写入模型缓存。供应商既未指定认证也未要求 OpenAI 认证时，只发匿名请求。

### 供应商已有模型，选择器却没显示

默认不设置 `model_catalog_json`。模型发现应交给 Codex 和所选供应商；下载缓存或 Codex 内置目录是网络发现的回退，不应为了补齐下拉列表而手工伪造模型能力数据。

内置目录编译在 Codex 可执行文件中，不能单独在线刷新；升级 Codex 才会更新这份目录。执行 `envpilot update codex`，再用 `codex --version` 检查版本。目标服务此前运行时，envpilot 会先准备完整运行包，并在确认空闲后切换 app-server。删除缓存或仅重启旧版本不会改变其内置目录。例如 0.156.1 的官方更新新增了 GPT-6 Sol/Luna，无需设置本地目录覆盖。

Codex 0.156.0 的 API-key 模型发现受 `features.api_key_model_discovery` 开关控制（该版本默认关闭），自定义供应商还需要支持 Codex 原生模型目录并配置 `model_providers.<id>.model_catalog_url`。普通 OpenAI 兼容 `/v1/models` 通常只返回 ID，不能直接代替包含上下文长度、推理选项等信息的 Codex 原生目录。是否能从上游更新，需要核对所选供应商、认证方式、接口格式及缓存状态，不能仅以模型数量判断。

## 可选：固定的自定义模型目录

以下配置只用于用户明确选择本地固定目录的情况；它会切换到静态目录，不能作为自动上游刷新的解决方案。envpilot 默认不创建、不启用此引用。

把模型 JSON 文件放到 `~/.codex` 并不会自动启用它。在 `~/.codex/config.toml` 的**顶层、所有 `[section]` 之前**加入实际绝对路径：

```toml
model_catalog_json = "/实际用户目录/.codex/models.json"
```

修改后执行 `envpilot codex remote restart`。该配置在 app-server 启动时加载；目录中的 `visibility: "hide"` 条目默认仍隐藏，`model/list` 的 `includeHidden: true` 才会返回它们。文件内容是否包含某模型、服务是否加载该文件、客户端是否显示隐藏模型，是三个不同检查点。模型出现在目录中也不代表上游供应商一定允许调用。

配置依据：[Codex 配置参考](https://developers.openai.com/codex/config-reference/)；列表接口依据：[app-server 文档](https://developers.openai.com/codex/app-server/)。

## 服务管理（0.4.0）

```bash
envpilot codex remote enable
envpilot codex remote status
envpilot codex remote restart
envpilot codex remote stop
envpilot codex remote enable
```

所有命令识别同一用户、当前节点和目标控制 socket 的实例，包括 Desktop/SSH 创建的服务。停止不再依赖 PID 文件必须存在；每次发信号前核对进程身份。其他 CODEX_HOME 和无法确认归属的进程保持不变。

若持久安装已升级，控制 socket 的握手版本却没变，在实际连接的节点依次运行 `envpilot codex remote status`、`envpilot codex remote verify`。确认版本不一致后执行 `envpilot codex remote reconcile`，空闲切换完成后再次 `verify`。0.7.0 起，Linux 即使定时任务找不到 `ss` 或旧版 `ps` 截断命令行，也能从 `/proc` 检查实际参数、用户、配置目录和监听 socket。若节点限制读取这些信息且无法核实归属，保留原进程，不要按进程名批量结束服务。

`restart` 必须确认新进程、实际运行文件和协议握手；`ready` 可复用健康且版本匹配的实例；`repair` 强制重建运行文件。`stop` 后再次 `enable` 会使用当前版本启动。更新前服务运行时，`update codex` 会刷新运行文件，并在确认空闲后重启。已停止的服务在下次启用时使用新版本。

0.5.0 的 `remote status` 同时列出上次定时/手动检查到的上游稳定版、持久安装版本、节点运行副本以及控制 socket 握手返回的服务版本。尚未检查上游时显示 `unknown`，可执行 `envpilot updates check`。运行中的 `remote verify` 同时核对完整运行包、PID 对应的运行文件和握手版本。这是此 `CODEX_HOME` 对应的 Desktop/SSH 服务端点。

更新运行中的服务时，envpilot 先验证候选运行包，再分页读取已加载线程及执行状态。任务活跃、协议太旧或无法查明时，返回 75 并保留待切换版本。维护调度器会在允许的窗口重试。可手动运行 `envpilot codex remote reconcile` 重试已延后的切换。原先运行的健康版本切换失败时会尝试恢复并重新握手，更新命令仍报告失败。显式 `remote restart` 或 `repair` 可立即重启。Codex 当前的查询接口只报告检查时的活动，检查之后新提交的任务仍可能与切换同时发生。

Linux 上执行 `remote restart`、`repair`、`update` 或 `reconcile` 并替换运行中的 app-server 时，EnvPilot 会尝试沿用原进程的 HTTP 和 HTTPS 代理。仅支持配置中指定的本机 Mihomo 端口、`127.0.0.1` 地址以及空白或标准回环绕行列表。EnvPilot 会核对旧进程和监听端口的归属，优先采用显式设置的代理变量，包括显式指定的空值。

0.8.0 支持旧版 Shell 生成的不同顺序或重复的 `localhost,127.0.0.1,::1`。若原进程使用其他绕行规则、代理地址或端口冲突，EnvPilot 不迁移这些设置；请在启动环境中明确提供所需代理。维护下载的直连策略不会主动撤销正在运行的服务已验证的本机代理。

整机重启或先停止再启动时没有旧进程可供读取，需要在启动环境中设置代理。重启后请另行核对手机的远控连接。仅凭本机控制套接字握手成功，无法确认手机能连接。

请在独立终端操作。重启可能中断当前请求，持久配置、认证和 sessions 保留。控制目录不迁往临时存储；可重建的运行文件位于按用户、节点和 CODEX_HOME 区分的版本化缓存中。

0.4.1 修复了 Codex 0.156.0 的 socket 识别：`app-server-control.sock` 可以是指向 `/tmp/codex-daemon-UID/...` 的符号链接，监听检查与进程归属检查均使用其实际目标。0.4.0 用户如遇到“进程存在但 socket 未就绪”，按[升级命令](UPGRADE.zh-CN.md)更新后执行 `envpilot codex remote enable`，无需先手动杀进程。旧日志中的 `unrecognized configuration settings` 是 Codex 对过时配置项的警告，不代表服务未启动；envpilot 不会自动删除用户配置。

0.154.0 的原生命令为 `codex app-server daemon start/stop/restart/version`。原生启动依赖固定的 standalone 路径，因此 envpilot 会同时检查能力与安装布局；不能由原生命令启动目标缓存时，使用已校验的本地文件直接启动。

0.4.2 进一步处理 Desktop/SSH 自动重连：如果旧服务退出后，Desktop 抢先拉起新服务，envpilot 会重新识别 socket 归属，并核对用户、CODEX_HOME、运行文件和协议版本，确认新 PID 后才报告重启成功。支持 `Codex Desktop/0.156.0` 等名称带空格的版本标识；未知归属或其他配置目录的进程保持不变。若停止过程中服务被持续重新拉起，`stop` 会返回失败并提示服务尚未完全停止。

## 安装和更新

~~~bash
envpilot install codex
envpilot update codex
~~~

官方 standalone 是 Linux/macOS 的默认安装方式。它不依赖 Node.js/npm，envpilot 通过官方的 `CODEX_NON_INTERACTIVE=1` 模式调用安装器，因此不会出现 `Start Codex now?`，不会在安装流程中启动 Codex 登录界面，也不会提示卸载另一种安装。

普通 `install codex` 会复用已有安装，保留已有配置和认证。`codex --version` 仍用于验证真实运行状态，但不再是判断安装产物是否存在的唯一依据：共享文件系统上超过 5 秒会被归类为“已安装、探测超时”，不会触发 Node.js/npm 回退。需要重新解析稳定版本时使用 `update codex`。

更新会保持原安装方法：已有 standalone 使用官方 standalone 更新器；只有 npm 安装时继续使用 npm。两者同时存在时，envpilot 优先 standalone、保留 npm 副本并提示 PATH 顺序，不会自动在两种方式之间卸载和重装。

缺少 Codex 时，在线模式先使用官方独立安装器。只有首次官方安装明确失败、且用户再次确认后，才尝试需要 Node.js 的旧 npm 路径；默认不回退。离线模式不会偷偷访问 npm。

## API key 和配置

Codex 配置使用：

~~~toml
env_key = "OPENAI_API_KEY"
~~~

正确的 shell 变量是 OPENAI_API_KEY，不是 env_key。密钥查找顺序：

1. 当前 shell 的 OPENAI_API_KEY；
2. 权限为 600/400 且属于当前用户的 ~/.config/secrets/api.env；
3. 交互提示用户输入。

已有 ~/.codex/auth.json 时，envpilot 保留原文件，不删除、不覆盖、不强制重新输入。只有新用户尚无该文件时，才会从当前环境或 api.env 导入并在确认后创建。

相关文件：

~~~text
~/.codex/config.toml
~/.codex/auth.json
~/.config/secrets/api.env
~~~

api.env 可包含其他软件所需的环境变量。显式开启 shell.load_secrets 后，Shell 会在权限检查通过后静默导出其中的赋值；Codex wrapper 也会独立加载它。不要把真实文件提交到 Git。

## 老 glibc 和 Node.js

HPC 常见 glibc 2.17 主机不能运行官方 Node.js 22/24 Linux x64 预编译包，但官方 standalone Codex 是 musl 构建，不需要为它安装 Node.js 或升级 glibc。只有保留已有 npm 安装或用户明确选择 npm fallback 时，envpilot 才会为 Linux amd64 老 glibc 选择 Node.js 22 x64-glibc-217 用户态构建，默认路径：

~~~text
$HOME/software/node22
~~~

不要替换系统 glibc，也不要把无法执行的官方 Node.js 24 强行放到 PATH 前面。安装失败时保留 GLIBC_* not found 等原始诊断。

`codex --version` 返回 137 若发生在 envpilot 的等待上限之后，会统一归类为探测超时；立即返回的 137 仍作为真实运行失败报告。

## 共享文件系统上的 Remote Runtime

如果共享文件系统上的 codex --version 很慢，启用节点本地 runtime：

~~~bash
envpilot codex remote status
envpilot codex remote enable
envpilot codex remote ready
envpilot codex remote repair
envpilot codex remote stop
envpilot codex remote disable
~~~

日常切换节点后执行：

~~~bash
envpilot codex remote ready
~~~

持久目录保持在 ~/.codex，包括 config、auth、sessions 和 app-server control；只把可重建的二进制及必要 helper 放入按用户、节点和 CODEX_HOME 区分的 /tmp 版本目录。不要把 ~/.codex/app-server-control 软链接到 /tmp。

wrapper 和 remote manager 会在启动 CLI/app-server 前加载受保护的 api.env。当前进程显式设置的同名变量优先于文件内容。可用 ENVPILOT_CODEX_LOAD_SECRETS=0 关闭 Codex 进程级注入。

`remote enable/ready` 使用持久启动锁，只复用健康且版本匹配的目标服务。stop/restart 可以管理已核实的 Desktop/SSH 实例，不再只依赖 envpilot PID 文件；未知归属时保留现场并给出诊断。不同节点共享 CODEX_HOME 时，不能擅自清理另一节点的控制记录。

失败时按提示提供以下只读信息即可诊断：

~~~bash
envpilot codex remote status
ps -o pid,ppid,stat,etime,args -u "$USER" | grep -E '[c]odex|[a]pp-server'
socket="${CODEX_HOME:-$HOME/.codex}/app-server-control/app-server-control.sock"
ls -l "$socket"
target="$(readlink -f "$socket")"
grep -F -- "$target" /proc/net/unix 2>/dev/null || ss -xlpn | grep -F -- "$target"
tail -100 "$HOME/.codex/app-server-control/app-server.log"
~~~

Linux 上 Codex 官方推荐安装 `bubblewrap`。如果 PATH 中没有 `bwrap`，Codex 会提示并尝试内置 helper；这条警告本身不等于 socket 冲突。HPC 无管理员权限时不要自行替换系统组件，可把缺少 `bwrap` 和 user namespace 限制交给集群管理员确认。
