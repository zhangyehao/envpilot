# 0.7.0 复盘：Conda 自动更新在首次预演失败

2026-12-27，Asia/Shanghai。以下是一次 Linux 环境的脱敏记录和后续建议，针对 `v0.7.0`（`23f13e5`）。

**结论：第一次 `--dry-run` 没有返回 EnvPilot 能接受的成功计划。** 任务没有进入确认后的复验或实际安装。现有记录无法区分 Conda 非零退出、输出无法解析和未识别的异常。不能据此认定为镜像故障、依赖冲突或两次计划不一致。

## 现场证据

| 时间 | 观察 | 含义 |
| --- | --- | --- |
| 04:17:32–04:17:50 | 自动历史为 `failed / E_CONDA_PLAN`，Conda `25.7.0 → 25.7.0` | cron 已发起更新；约 18 秒后失败，未触及五分钟预演超时。 |
| 同次执行 | 已打印检查 base 依赖的提示，未打印拟变更清单标题；安装报告中的事件为 `base preview failed (code 79)` | 已构造约束，首次求解未通过。79 是 EnvPilot 的退出码，不是 Conda 子进程的原始退出码。 |
| 06:17:17 | 状态为 `available`，上游 `26.11.1`；`failure_code=E_CONDA_PLAN`，`failed_windows=1` | 已过 03:00–05:00 窗口，只确认存在新版。`last_success` 仍为 12-24 03:51:40，`last_applied` 为空，没有第二次安装事件。 |

失败后 `.condarc` 和 15 份环境历史摘要与升级前一致。预演期间有索引缓存写入，这不能证明所有请求成功。既有检查未发现显式 pin 或插件加载错误，不能代替当次子进程诊断。

## 为什么不能从错误码确定底层原因

1. [Bash 入口](../components/conda.sh) 的 `ep_update_conda` 分别记录 `base preview failed` 和 `base upgrade failed`。[首次预演](../internal/config/conda_transaction.go) 在 `condaSolve` 成功后才调用 [`plan.print`](../internal/config/conda_preview.go) 输出标题，之后才检查候选和构建号。结合现场标记，可以把故障定位到首次 `condaSolve`。
2. `condaSolve` 单独处理超时、识别到的插件错误和少数 `exception_name`。其他非零退出、JSON 解码失败或没有成功标记的结果可能共用 `E_CONDA_PLAN`。子进程的退出状态、解析结果和异常类别没有随事件保存。**本次是 `failed`，没有证据将它改判为 `blocked`。**
3. 自动和手动预演的约束不同。按 `canUpdatePeer`、`condaBaseSpecs` 和现场元数据推导，本轮要求 `conda>25.7.0`；Mamba 尚未到期，要求 `mamba==2.2.0`，手动则允许 `mamba>=2.2.0`。同时有 `python>=3.12.2,<3.13`、`conda-libmamba-solver>=25.4.0`、`libmambapy>=2.2.0`、`jsonpatch>=1.33` 和 `jsonpointer>=2.1`。这些是复核条件，不是已证明的冲突。上游版本也不是本轮硬指定的目标版本。

另有一个独立的报告缺陷：[run_install](../envpilot.sh) 在组件返回非零时受 `set -e` 影响，跳过 [ep_report_finish](../lib/common.sh)。[退出钩子](../lib/config.sh) 收尾更新历史，但没有收尾安装报告。因此本次历史可读，`install-report.json` 却缺少数组和对象结尾及 `finished_at`。在内存副本补上 `]}` 后可读出失败事件。报告不完整发生在求解失败之后，不是求解失败的原因。

## 隔离复现与验收建议

以正式包的 [模拟测试](../tests/test-conda-update.sh) 为基础，在临时目录使用假 Conda/Mamba 扩展场景。以下结果均未调用真实求解器或执行包事务：

| 模拟输入 | 0.7.0 结果 | 下次应能区分 |
| --- | --- | --- |
| 首轮 `CondaHTTPError`，退出 1 | 79，`E_CONDA_PLAN`，没有清单 | 首轮、HTTP 异常、退出 1 |
| 首轮输出非 JSON，退出 0 | 同上 | 首轮、解码失败、退出 0 |
| 首轮返回未知异常，退出 1 | 同上 | 首轮、其他异常、退出 1 |
| 首轮 `LibMambaUnsatisfiableError`，自动模式 | 77，`E_CONDA_CONSTRAINTS` | 保持 `blocked`，不增加失败窗口 |
| 复验时目标构建号变化，关联工具不变 | 79，`E_CONDA_PLAN`，已打印清单 | 复验、计划变化，不执行安装 |

## 下一版建议（尚未实现）

- **优先补足诊断。** 保留现有错误码与退出码，在历史中增加阶段、原因类别、子进程退出码和耗时。区分进程启动失败、非零退出、JSON 无效、未识别异常、计划漂移。只写固定枚举和数值，未知异常归为 `other`，不保存原始输出、命令行、地址或异常正文。
- **保证失败报告完整。** 在正常结束和异常退出时统一收尾，保留原始退出码和历史钩子，避免重复写入。回归测试应能直接解析失败报告，核对 `finished_at`、单条失败事件和历史状态，并断言模拟的私有值未泄露。
- **让自动条件可复核。** 记录关联工具是否允许升级及原因，例如“未到期”。在隔离副本对照相同元数据和约束，只改变关联工具的到期条件；在明确证据出现前，不放宽依赖、降级、移除或 Python 版本保护。验证后续 `available` 不会清除未恢复的安装失败，也不会推进 `last_applied`。
