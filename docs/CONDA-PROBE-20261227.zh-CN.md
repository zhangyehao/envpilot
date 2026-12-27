# EnvPilot 0.7.0 在共享存储上检查 Miniconda 时的间歇性超时

2026-12-27，Linux x86_64 登录节点，基于 `v0.7.0`（`23f13e5`）。时间为北京时间。本文记录现场测量及下一版建议。

## 已定位的失败阶段

两次手动检查都成功读取 Conda 26.11.1，随后运行 `conda info --json` 检查插件时失败。第二次触及该命令独立的 120 秒时限。第一次的底层退出原因仍未知。两次都在查询 Conda 上游版本及求解安装计划之前返回。

| 时间 | 本次观察 |
| --- | --- |
| 12 月 26 日 20:19:56 | `installed=26.11.1`，`failed / E_UPDATE_PROBE_COMMAND` |
| 12 月 26 日 20:28:44 | `installed=26.11.1`，`failed / E_UPDATE_PROBE_TIMEOUT` |
| 12 月 27 日 06:17:30 | cron 恢复，`26.11.1 → 26.11.1`，`current`，`last_recovery` 和 `last_success` 同步前进 |

两次手动检查的 `failed_windows` 都为 0。同期 Mamba 2.10.0 检查通过。两个组件的 `last_applied` 均为空，跨版本自动安装待验证。

[维护逻辑](../internal/config/maintenance.go#L345-L361) 在处理错误之前把本次返回的版本赋给 `Installed`。[版本探测](../internal/config/update_components.go#L121-L155) 在 `--version` 成功后才调用 [checkCondaPlugins](../internal/config/conda_transaction.go#L71-L116)，并在插件检查出错时返回已读到的版本。因此可以用上述记录区分两条命令。两者复用错误码，`E_UPDATE_PROBE_COMMAND` 缺少子进程退出细节。

## 上次修复与当前安装

主机并存两套发行版，`conda.distribution` 已选 `miniconda`，`conda.prefix` 显式指定 Miniconda。实际 CLI 的 `root_prefix` 与指定目录一致。`conda` 指这个前缀中的包管理器，[Mamba 也从同一个 base 查找](../internal/config/update_components.go#L68-L108)。`miniconda` 是发行版选项，维护列表使用 `conda` 和 `mamba`。

前次已联合更新 Conda 24.11.3 → 26.11.1、Mamba 1.5.12 → 2.10.0 和相应求解器，修正旧插件的导入位置及旧包元数据。复核时 `conda-anaconda-telemetry` 的临时导入修补与升级前保存的修补版一致。完整探测的标准错误为空，`conda-libmamba-solver` 26.12.0 和 `libmambapy` 2.10.0 与包记录相符。插件重新安装后需要复核这处修补。

## 开销测量与证据边界

在维护节点按调度脚本的精简 PATH、指定前缀及原有用户配置串行执行，关闭 Python 字节码写入，使用 GNU time 测量。下表为成功样本，峰值 RSS 是工具报告的单次最大常驻集，未叠加并发子进程。测量仅查询本地信息。

| 命令 | 墙钟时间 | 用户态加内核态 CPU 时间 | 峰值 RSS |
| --- | ---: | ---: | ---: |
| `conda --version` | 1.15 秒 | 0.14 秒 | 12,300 KiB |
| `conda info --json` | 25.49 秒 | 2.82 秒 | 70,212 KiB |
| `mamba --version` | 0.34 秒 | 0.08 秒 | 10,300 KiB |

另一次用 `cProfile` 包裹同一前缀的 `conda.cli.main`，参数为 `info --json`，总耗时 28.83 秒。模块导入 `_find_and_load` 累计 21.17 秒，缓冲二进制读取自身耗时 13.58 秒，CUDA 版本检测累计 4.59 秒。列举 23 个环境和读取其详情分别约 0.11 秒、0.09 秒。累计值有嵌套。该样本的主要开销在加载模块，环境枚举占比很小。

共享存储的读取延迟和冷启动值得优先复查。上述测量未复现历史超时。故障时缺少进程峰值、退出信号和相应资源控制记录，现有证据不足以判定 OOM 或某个具体模块导致了当晚失败。

另做了一个只读对照。直接从 Python 读取尚未按 CLI 初始化的 Conda 上下文时得到默认 `rattler`，加载原配置后才得到与 CLI 相符的 `libmamba` 和上述两项版本。后者仍用时 20.69 秒。直接改用内部 Python 接口有误判风险，也仍然需要导入插件。

## 下一版建议与回归验收

1. **提供可选的低开销巡检。** 常规检查只调用指定前缀的 `--version` 并查询上游，独立显示版本状态、最近完整插件校验时间及结果。首次使用、前缀或相关包变化、定期深检及安装前后运行完整校验。版本查询成功不能清除未恢复的插件故障。缺少有效校验时禁止自动安装。保留现有完整检查作为默认行为。
2. **明确展示发行版与管理器。** 双发行版测试中，固定 Miniconda 后只检查该前缀的 Conda 与 Mamba。若指定入口缺失，报告缺失，避免回退到另一套安装。界面可显示“Conda（Miniconda）”。
3. **补齐脱敏诊断。** 分别记录版本读取、插件检查、上游查询、预演和应用阶段，附耗时、时限、退出码或信号及可用的峰值 RSS。区分主动超时终止与外部终止。只有可关联的资源控制或系统事件才能支持 OOM 归因。按枚举和数字记录，排除原始输出、环境变量、频道、路径及凭据。
4. **用模拟命令覆盖异常。** 分别模拟版本成功后 `info` 超时、非零退出、损坏的 JSON、退出 0 但插件导入报错、求解器元数据不一致。验证错误阶段、子进程清理、其他组件继续执行、恢复时更新 `last_success`，以及只查询时 `last_applied` 不变。验证轻量检查未执行 `info` 或求解，安装前完整检查失败能阻止事务。

现行配置中，若站点限制自动求解，可依照[现场复核指南 C](FIELD-CHECKS.zh-CN.md#case-c) 同时关闭 Conda 与 Mamba 的 `auto_apply`。该设置仍会调用 `conda info --json`。若要完全停查两个管理器，可从 `updates.components` 同时移除两项，代价是失去这两项的定时版本检查。现场本次保留了原策略。
