# Linux 定时更新故障与恢复记录（2026-12-26）

在一台使用共享主目录的 Linux x86_64 主机上，定时任务已登记，但 7 个已安装组件中只有 2 个处于当前版本。人工恢复后，7 个组件均通过版本检查，模型目录刷新成功。当天 18:17（UTC+8）实际触发的定时任务返回 `idle`。下一次出现新版本时，仍需验证定时任务能在安装窗口内独立完成升级。

本文记录现场配置和已安装软件的改动，供后续版本修复与回归测试使用。下文的源码位置以 `v0.6.0` 为准。

## 版本与调度

| 组件 | 恢复前 | 恢复后 |
| --- | --- | --- |
| EnvPilot | 0.4.7 | 0.6.0 |
| Git | 2.45.4 | 2.98.0 |
| 独立 Python | 3.15.2 | 3.15.3 |
| Conda | 24.11.3 | 26.11.1 |
| Mamba | 1.5.12 | 2.10.0 |
| Codex CLI | 0.180.0 | 0.180.0 |
| Mihomo | 1.19.36 | 1.19.36 |

主机使用 glibc 2.17，访问共享目录中的大量小文件较慢。cron 每小时第 17 分钟唤醒，每 3 天检查一次，按主机本地时间在 03:00–05:00 自动安装。迁移后沿用该计划，启用 `updates.notify` 发送本地失败和恢复通知。

## 定时任务误用系统 Git

cron 的精简 `PATH` 选中了系统 Git 1.8.3.1。自更新运行 `git -C` 时收到 `Unknown option: -C`，退出码为 129。交互式终端中使用的受管 Git 已支持该参数。

现场在 `~/.config/envpilot/updates/run.sh` 设置基础 `PATH` 之后、执行 EnvPilot 之前加入了下行。路径对应这台主机的安装前缀。

```sh
export PATH="$HOME/software/git/current/bin:$PATH"
```

校验发布文件的 SHA-256 后预置 0.6.0 核心程序，使用受管 Git 完成官方自更新的快进操作。配置已做快照并完成迁移，启动器从 `updates run` 迁至 `updates tick`。

**回归场景**　在精简环境下同时提供旧系统 Git 和安装在自定义 `install.prefix` 下的受管 Git。分别执行启动器迁移和再次 `updates enable`，确认两条路径都能选用支持 `-C` 的 Git。当前重新登记可能覆盖手工加入的 `PATH`。同时验证干净工作树检查、仅快进更新和配置保留。

相关代码见 `internal/config/update_schedule.go` 的 `launcherBody`、`scheduledPath`，`internal/config/maintenance_status.go` 的 `refreshScheduleLauncher` 和 `lib/config.sh` 的 `ep_self_update`。

## Git 构建误用了依赖目录的 archive.h

系统缺少 `sys/random.h`，系统 libcurl 为 7.29。0.6.0 的构建探测可选择 OpenSSL 随机数实现。现场将 `git.toolchain_bin` 指向 devtoolset-7 的 GCC 7.3.1，设置 `git.build_jobs` 为 2。

第一次将 `git.dependency_prefix` 指向完整 Anaconda 前缀时，编译包装器把 `-I$EP_GIT_DEP/include` 放在 Git 源码头文件之前。`builtin/archive.c` 因而读到了 libarchive 的 `archive.h`，出现 `archive_format_from_filename` 隐式声明及指针转换警告。现场中止了该次构建。

随后将依赖前缀改为专用目录，只链接 `curl/`、`openssl/`、`iconv.h`、`zlib.h`、`zconf.h` 和兼容的 `lib` 目录。核验 kernel.org 源码包后通过 EnvPilot 离线构建。版本、仓库操作、HTTPS `ls-remote` 和 `git archive --format=tar HEAD VERSION` 生成的归档均已验证。

**回归场景**　在依赖前缀中放入同名外部 `archive.h`，用真实编译器验证 `lib/git-build.sh` 的探测和正式编译使用一致的头文件搜索顺序。候选 Git 必须能通过 HTTPS 访问仓库，并能将一个受控文件归档和读回。

## Python 能发现新版本，但归档下载失败

版本查询成功，安装包下载收到 HTTP 504，直连超时。现场将 `updates.network` 设为 `proxy`，使用已有的 Mihomo。经可用网络取得官方 `python-build-standalone` 归档，用上游发布资产的 SHA-256 摘要校验，并将同名 `.sha256` 文件放在归档旁。通过 `envpilot update python --mode offline --asset-path <归档路径>` 安装后，验证了 `ssl`、`sqlite3` 和 `zlib` 的导入。

**回归场景**　检查 `internal/config/maintenance_network.go` 与 `components/python.sh` 在大小写代理变量下的行为，覆盖版本查询、重定向和归档下载。模拟 504、下载截断和摘要不匹配，验证重试边界、离线摘要校验及失败时原解释器仍可用。本次安装验证覆盖了离线路径，在线自动安装仍需测试。

## Conda 和 Mamba 的依赖与插件兼容性

主机同时装有 Miniconda 和 Anaconda。现场明确设置 `conda.prefix` 指向 Miniconda。原 Conda 冷启动约 82 秒，超过旧版 10 秒和新版 60 秒的探测时限。Mamba 1.5.12 要求 `conda <25`，原 `conda-libmamba-solver` 24.9.0 要求 `libmambapy <2`，单独升级会受旧依赖约束。

使用临时独立的 micromamba 2.10.0，针对选定的 base 前缀和 conda-forge 进行一次联合求解。以下为当次预演的规格，供复现使用。

```text
python=3.12
conda=26.11.1
mamba=2.10.0
conda-libmamba-solver>=26.7
libmambapy=2.10.0
```

预下载并校验 66 个包后再次离线预演。实际事务与预演一致，LINK 66、UNLINK 25。base Python 维持 3.12.9，三个项目环境各自的 `conda-meta/history` 和用户 `.condarc` 的哈希均与操作前一致。恢复后 Conda 和 Mamba 的版本探测分别约为 3 秒和 8 秒。

`--version` 通过后仍发现两个问题。

- `conda info` 退出码为 0，但标准错误报告 `conda-anaconda-telemetry` 0.1.1 无法导入 `CondaRequestHeader`。备份已安装插件的 `hooks.py` 后，保留从 `conda.plugins` 导入 `hookimpl`，将 `CondaRequestHeader` 和 `CondaSetting` 改从 `conda.plugins.types` 导入。重装插件可能覆盖这处临时修补。
- 旧 `.dist-info` 导致求解器仍被识别为 24.9.0。逐项核对旧包备份、新包文件归属和内容后，将 55 个已确认的旧残留移至私有回退目录。随后 `conda info --json` 的标准错误为空，求解器识别为 26.12.0。`conda update -n base --solver libmamba conda --dry-run --json` 成功且无待变更。

**回归场景**　覆盖双发行版、共享存储冷启动、旧依赖联动升级及插件加载失败且退出码为 0 的情况。对选定前缀预演并核实实际版本、插件加载和求解结果。正式实现应优先选择兼容的插件版本，并在文件归属不明确时保留现场文件。

相关代码见 `components/conda.sh`、`components/mamba.sh` 和 `internal/config/update_components.go`。

## 模型目录认证失败影响整批检查

7 个软件版本都已显示 `current` 时，`updates check` 仍返回 `E_UPDATE_REFRESH`。自定义提供商配置了 `requires_openai_auth = true`，但缺少 `env_key`。模型目录请求以匿名方式发出，收到 HTTP 401。

现场核实已配置的 HTTPS 提供商和对应凭据后，仅在该提供商配置中补充 `env_key = "OPENAI_API_KEY"`，由现有认证机制解析变量。复测时 `provider`、`bundled` 和 `remote` 三个模型来源均返回 `ok`。

**回归场景**　在 `internal/config/codex_models.go` 的 `readProvider` 和 `providerModels` 路径覆盖凭据缺失、显式指定凭据、401 和跨域重定向。凭据仅用于明确授权的提供商。维护报告应分别展示 CLI 版本状态和目录刷新错误。

## 现场验收

| 检查 | 观察结果 |
| --- | --- |
| `envpilot config validate` | 通过 |
| `envpilot preflight network --json` | GitHub 和 npm 均返回 HTTP 200 |
| `envpilot updates check --json` | 退出码 0，7 个 `current`，`gh` 和 `tmux` 为 `not_installed`，模型检查为 `checked` |
| `envpilot doctor --json` | cron 为 `registered_hourly` |
| 实际 cron 唤醒 | `idle`，符合当时的调度条件 |

后续端到端验收应让定时任务在存在可用更新时经历检查、进入安装窗口、安装、复查和下一次空闲唤醒，并验证一次失败及恢复通知。
