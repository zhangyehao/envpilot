# Conda 和 Mamba

## 安装命令

~~~bash
envpilot install conda
envpilot install conda --conda-distribution anaconda
envpilot update conda
envpilot install mamba
envpilot update mamba
~~~

默认选择官方 Miniconda，不使用 Miniforge。Linux 会根据架构、libc 和 glibc 版本选择仍可运行的官方安装器；CentOS 7 等 glibc 2.17 主机使用官方归档的 Miniconda 24.11.1，而不是要求 glibc 2.28 的最新版安装器。

Windows 原生入口支持安装 Conda 以及更新同一个 base 中已有的 Conda 和 Mamba。首次安装 Mamba 时，在已初始化的 Conda 终端中执行 `conda install -n base mamba`。

## 共享存储上的巡检

0.8.0 默认 `full`：到期时检查版本、插件和上游。同一轮检查中，Conda 和 Mamba 使用同一个未变的 base 时可共用一次 `conda info --json`。若版本查询快而插件导入慢，在主配置**已有的** `conda:` 段合并以下两项，保留原前缀、发行版和频道策略：

```yaml
conda:
  probe_mode: light
  full_probe_interval_days: 7
```

1. 运行 `envpilot config validate`，再运行 `envpilot updates check`。检查不安装软件，可能访问上游。首次没有有效记录时必须完整检查。
2. 用 `envpilot doctor` 查看选中的发行版、版本和插件状态。轻量检查仍运行 `--version` 和上游查询，不做求解；`last_full_check` 不应随轻量检查前移。
3. 上次完整检查失败、安装失败、前缀或相关包记录变化、检查结果过期，都会重新完整检查。7 天表示缓存有效期，并不额外创建定时任务。要立即重查插件，切回 `full` 后运行 `envpilot updates check`。已经登记了同一路径时不用重新登记。

轻量模式只减少常规巡检开销。自动安装不能凭旧的插件检查写入 base。实际执行前后仍检查插件，版本命令成功不能证明插件可用。若有两套发行版，请明确设置 `conda.prefix`，该目录缺少入口时应修复配置，不借用另一套命令。

## 先区分巡检和安装

```bash
envpilot updates status --json
envpilot updates history --component conda --scope current --json
envpilot updates history --component mamba --scope current --json
```

在 `results[]` 中找对应组件的 `conda_probe`。例如 `version_status=ok`、`last_full_status=failed`、`stage=plugins`、`reason=timeout` 表示已读到版本，随后插件检查超时，尚未执行求解。最近完成的安装事务在 `last_conda_transactions`；完整历史按本机、当前配置筛选，查看其中的 `diagnostics` 数组。

| 阶段和原因 | 下一步 |
| --- | --- |
| `version` / `peer_version` | 检查实际入口与完整版本；区分启动失败、退出非零和格式错误。 |
| `plugins` / `verify_plugins` | 核对 `root_prefix`、插件导入和求解器包记录。前者在写入前，后者在写入后。 |
| `upstream` | 上游版本检查失败，核对代理、网络和限流，不能推断包依赖冲突。 |
| `preview / http` | 首次求解遇到 HTTP 异常。先排查有效频道、网络与镜像权限，不要解除 pin。 |
| `preview / invalid_json` 或 `other` | 结果无法解析或异常无法分类，先在本地复查原始输出，勿公开私有频道和令牌。 |
| `recheck / plan_changed` | 确认后计划改变，未进入写入阶段，重新预演并核对。 |
| `apply`、`verify` | 已尝试写入，查看 base 修订和实际版本后再决定是否重试。 |

`exit_code` 是子进程的退出码，例如 HTTP 故障可能为 1，而 EnvPilot 返回 79。另有可用时的 `signal`、`duration_ms`、`timeout_ms` 和 `peak_rss_kib`。收到终止信号不等于已证明内存耗尽。`peer_policy=not_due` 表示另一管理器尚未到期，`check_only` 表示只检查；这解释了手动和自动预演为何可能不同。0.7.0 旧历史没有这些字段，升级后不倒推旧故障的具体原因。

## 如何判断更新是否成功

`envpilot updates check` 比较上游稳定版，`envpilot update conda` 和 `envpilot update mamba` 通过本机选中的 Conda 求解。上游发布了新版，并不表示所用频道已提供适合本机架构、Python 和依赖的包。

从 0.7.0 起，更新会要求目标版本**严格高于当前版本**。若当前 base 中已有另一个管理器，则同一次求解要求它不降级。旧 Mamba 和 `conda-libmamba-solver` 有时需要一起升级；手动操作时请检查完整的 base 变更列表。自动操作仅在另一个管理器也已纳入自动安装、到期且处于安装窗口时允许联动升级。成功联动会分别记录两项历史。

已安装的 `jsonpatch`、`jsonpointer`、求解器和遥测插件会带上版本下限，保留用户设置的 pin。预演中若出现包移除、版本降级或 Python 主次版本切换，EnvPilot 会停止并留待人工检查。确认后还会按选定版本和构建号重新预演；执行成功后核对两条命令的真实版本以及 Conda 插件状态。不会运行 `conda update --all`，也不对项目环境执行更新。

| 结果或错误码 | 含义与下一步 |
| --- | --- |
| `updated` | 已核对真实升级。可用 `envpilot updates history --days 30` 检查前后版本。 |
| `blocked`：`E_CONDA_NO_CANDIDATE`、`E_CONDA_CONSTRAINTS`、`E_CONDA_BASE_CHANGE` | 频道无合适候选、依赖或 pin 冲突、计划存在危险变更。不计入连续失败。检查频道、`conda-meta/pinned` 和预演列表；不代表已安装最高兼容版。 |
| `failed`：`E_CONDA_PLAN`、`E_CONDA_SOLVE_TIMEOUT` | 求解失败、预演结果改变或单次预演超过 5 分钟。检查网络和镜像，再用下方命令复现。 |
| `failed`：`E_CONDA_APPLY`、`E_CONDA_VERIFY` | 执行失败，或实际版本与预演不符。即使旧版仍可运行也不算成功。检查 base 事务记录，避免反复安装。 |
| `failed`：`E_CONDA_PLUGIN` | `conda info --json` 等命令报告插件加载异常，或求解器实际版本和 base 包记录不符。先检查 stderr、`solver.user_agent` 和 `conda list`，不要直接删除 `dist-info`、插件或环境。 |

在 **EnvPilot 选中的 base** 中执行以下诊断。示例假定当前 `conda 25.5.1`、`mamba 1.5.12`，请用本机版本替换；只有一个管理器时去掉另一个参数。`--dry-run` 只预演。分享诊断结果前请隐藏频道 URL 中的令牌等信息。

~~~bash
envpilot updates status
envpilot updates history --days 30
conda info --base
conda --version
mamba --version
conda info --json
conda list -n base --revisions
conda list -n base '^(conda|mamba|conda-libmamba-solver|libmambapy)$'
conda config --show pinned_packages
conda install -n base 'conda>25.5.1' 'mamba>=1.5.12' --dry-run
conda install -n base 'mamba>1.5.12' 'conda>=25.5.1' --dry-run
~~~

EnvPilot 的文件快照不能回退包管理器事务。需要恢复时，先根据历史选择 base 修订号，并用 `conda install -n base --revision 修订号 --dry-run` 核对影响。

## .condarc 管理

envpilot 的唯一受控模板是仓库内：

~~~text
templates/condarc
~~~

主配置中的 `conda.condarc_policy: preserve` 为默认值。已有 `~/.condarc` 时继续使用；缺少文件时使用仓库模板。需要让 envpilot 按模板管理频道时，改为 `template`。在线更新 Conda 前将列出拟增删或修改的配置键，以及求解器预计在 base 环境安装、更换或移除的软件包。确认并成功升级后才备份和替换需要修改的文件。

当前模板只保留：

~~~yaml
channels:
  - https://mirrors.tuna.tsinghua.edu.cn/anaconda/cloud/conda-forge
  - https://mirrors.tuna.tsinghua.edu.cn/anaconda/cloud/bioconda
default_channels: []
channel_priority: strict
auto_activate_base: false
~~~

Mamba 的首次安装和日常更新使用不同的频道策略：首次安装使用下方专用参数，已有版本更新遵循本机频道配置。

检查实际来源：

~~~bash
conda config --show-sources
conda config --show channels default_channels channel_priority auto_activate_base
~~~

定时检查给 Conda/Mamba 每条探测命令最多 120 秒，适应共享盘较慢的冷启动。探测与更新均清理已有 Python、动态库、频道和求解器环境覆盖。`E_UPDATE_PROBE_TIMEOUT` 表示超时，`E_UPDATE_PROBE_COMMAND` 表示命令执行失败，`E_UPDATE_PROBE_FORMAT` 表示成功运行但无法识别版本。

## Mamba 首次安装的 solver 和配置行为

Mamba 安装会把镜像和 solver 作为本次 Conda 事务的命令行参数传入，不依赖重写 `~/.condarc`：

- bootstrap 只使用清华 conda-forge 镜像；bioconda 不提供 Mamba，因此不参与这次索引和求解；
- 如果 Conda base 中检测到 `conda_libmamba_solver` 插件，使用 `--solver libmamba`；
- 如果插件不存在，使用 `--solver classic`，避免旧配置中的 `solver: libmamba` 在不支持时直接失败；
- 现有 `~/.condarc`、包括用户写入的 `solver: libmamba` 和其他设置，都会原样保留；
- `conda config --set solver libmamba` 可以由用户在确认插件可用后持久设置，envpilot 后续不会在安装 Mamba 时抹掉它。

因此，envpilot 会在支持时尽可能使用 libmamba，但不会为了安装 Mamba 覆盖用户的 Conda 配置。

## 旧 Miniconda 的处理

Miniconda 23.5.x 自带的旧 libmamba 在强制 conda-forge 事务中可能反复输出：

~~~text
Selected channel specific (or force-reinstall) job,
but package is not available from channel.
~~~

它也可能退出 139。单纯把 `~/.condarc` 改成 conda-forge/bioconda 并不能解决，因为 Miniconda 安装器已经用官方 base 包完成了 bootstrap。

当 `install mamba` 发现标准 Miniconda prefix 的 Conda 版本低于 24.11.1 时，会先显示升级计划并询问确认。确认后使用官方、架构和 glibc 兼容的 Miniconda 安装器执行原地更新：

- base 更新到可可靠使用新 libmamba 的版本；
- `envs/` 中已有环境不移动、不删除；
- `~/.condarc` 不被 Mamba 流程重写；
- 更新完成后只用清华 conda-forge 安装 Mamba。

实际执行的 Mamba 事务等价于：

~~~bash
conda install -n base -y \
  --override-channels \
  -c https://mirrors.tuna.tsinghua.edu.cn/anaconda/cloud/conda-forge \
  --solver libmamba \
  mamba
~~~

在 glibc 2.17 节点上的临时全新 Miniconda 24.11.1 验证中，该事务在一分钟内完成并安装 Mamba 2.8.1；具体时间仍取决于节点和网络。

## 为什么不在安装器里直接迁移频道

envpilot 会在 Miniconda 安装完成后立即写入受管 `~/.condarc`，并清除安装器在 Miniconda prefix 内留下的纯官方 `pkgs/main`/`pkgs/r` 频道种子；如果 prefix 配置还包含用户自定义项，则保留不动。因此后续用户环境默认使用清华 conda-forge/bioconda。Miniconda 安装器自己的 base 仍来自官方 bootstrap 包，安装器没有把嵌入 base 改成 conda-forge 的受支持参数。强行把整个 base 迁移到另一套底层库既慢又容易产生 ABI 混用，因此这里采用“更新到兼容 Miniconda + 单一 conda-forge Mamba 事务”，不手工拼装底层包。

当前实现会：

- 用 --override-channels 只指定清华 conda-forge，避免继承 defaults、bioconda 或登录环境的 channel 设置；
- 如果 base 中已有 conda-libmamba-solver，使用 libmamba；
- 否则显式使用 classic solver，并提示首次求解可能较慢。

日志中出现：

~~~text
Collecting package metadata ... done
Solving environment: ...
~~~

通常说明镜像已经完成 metadata 下载，慢点在依赖求解，而不是网络下载。可以先等待；如果长时间没有变化，按 Ctrl-C 中断，不会删除现有 Conda。

验证镜像连通性和包可见性：

~~~bash
conda search --override-channels \
  -c https://mirrors.tuna.tsinghua.edu.cn/anaconda/cloud/conda-forge mamba
~~~

## 双安装策略

如果 Anaconda 和 Miniconda 同时存在，建议在 `~/.config/envpilot/config.yaml` 中明确指定目标目录，防止交互终端与定时任务选择不同的 base。`conda.prefix` 指向安装根目录，不是项目的 `envs/名称`。只会更新选中 base 的 Mamba，不会借用另一套安装。示例：

~~~yaml
conda:
  distribution: miniconda
  prefix: /work/home/your-user/miniconda3
  condarc_policy: preserve
shell:
  conda: true
~~~

旧版交互式 profile 默认优先 Miniconda，同时发现标准 Anaconda 环境目录：

~~~text
$HOME/software/miniconda3/envs
$HOME/miniconda3/envs
$HOME/software/anaconda3/envs
$HOME/anaconda3/envs
$HOME/.conda/envs
~~~

因此可以：

~~~bash
command -v conda
conda info --base
conda env list
conda activate tools
~~~

如果只有 Anaconda，默认 install conda 仍会按需并存安装 Miniconda，不会因为检测到了任意 conda 就错误跳过。只有同发行版已存在时才会跳过。

## Shell 初始化和 base

~~~bash
envpilot apply-shell
source ~/.bashrc
~~~

新安装默认关闭 Shell 集成。设置 `shell.conda: true` 并执行上面的命令后，交互式终端会加载选定的 `conda.sh`。仓库模板的 `auto_activate_base: false` 允许使用 `conda activate`，不会自动进入 base。已有 `.condarc` 仍按自身设置生效。关闭时改为 `shell.conda: false`，重新执行 `envpilot apply-shell` 并新开终端。
