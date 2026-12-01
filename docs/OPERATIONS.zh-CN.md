# 生命周期与运维

[配置](CONFIG.zh-CN.md) · [升级和恢复](UPGRADE.zh-CN.md) · [Shell 接入](SHELL-CONFIG.zh-CN.md)

推荐流程：`init` 创建配置 → `config edit` 编辑 → `plan` 预览 → `apply` 应用。Mihomo 在其他网络组件之前安装；已有配置和用户选定端口会保留。

`doctor` 只诊断。变更前创建版本化快照，`snapshot` 可显式创建恢复点；`restore` 恢复快照或旧 baseline；`rollback` 恢复最近一次单文件备份。`resume` 继续中断安装，`reset` 只清除状态。

`self-update` 更新 envpilot 和受管脚本，`update COMPONENT` 更新所选组件。升级不要求先 reset。Git 工作区有修改或分叉时不会被强制覆盖。

维护者发布前更新 VERSION 和 CHANGELOG，完成 Bash、PowerShell、Go、ShellCheck 和工作流检查，再发布不可变标签。两端 main 和标签必须一致。GitHub App 只需要本仓库 Contents/Pull requests 读写权限；私钥放在 ENVPILOT_APP_PRIVATE_KEY，App ID 放在 ENVPILOT_APP_ID 变量。

## 发布和 Gitee 附件额度

1. 更新 `VERSION` 及 `CHANGELOG.md` 中对应版本的中英文说明。CI 同时核验固定的旧 Codex 和当前提交 `manifests/codex.json` 指定的候选稳定版，下载对应官方 Linux 包，校验其独立 SHA-256，并测试真实服务的停止、重启与握手。缓存更新会在临时目录内核对两个 Mihomo 压缩包和两份 GeoIP 数据的上游摘要，再替换本地缓存。发布前在仓库根目录执行 `python scripts/update-mihomo-cache.py --strict` 可离线复核。
2. 首次启用 Gitee 自动发布时，在 GitHub 仓库 Settings → Secrets and variables → Actions 中设置 `GITEE_RELEASE_TOKEN`。使用对目标 Gitee 仓库有推送和发行版附件管理权限的账号，并仅授予所需仓库访问权限。若由专用维护账号推送，可在仓库变量 `GITEE_RELEASE_USER` 中填其登录名。凭据仅放在仓库 Secret 中。
3. 推送 `vX.Y.Z` 后，`release-assets` 从该标签的 changelog 提取说明，在 GitHub 发布源码包、平台包、配置工具及 `SHA256SUMS`。已有完整 GitHub 发行版会跳过再次上传。随后 `mirror-release` 同步 Gitee 的分支及不可变标签，上传缺少的附件并回读两站公开下载，逐项校验大小和 SHA-256。最后使用独立 HOME 安装上一版 Linux amd64 平台包，分别从两个来源运行实际 `envpilot self-update`。
4. Gitee 空间够时保留旧附件。空间不足时只保留当前最新正式版的上传附件。清理前会逐件下载两站对应的旧附件并核对 GitHub 公布的摘要。只删除旧发行版上传的附件，保留标签、发行说明、自动生成的源码归档及 GitHub 附件。目标发行说明中的隐藏标记让中断后的重跑能继续同一轮清理。

Gitee API 提供发行附件的名称与字节数。容量预估采用该仓库全部发行附件的合计，默认上限为 1 GiB；有更低的实际额度或其他仓库附件占用时，在仓库变量 `GITEE_ATTACHMENT_LIMIT_BYTES` 填写可供发行附件使用的总字节数。上传时若 Gitee 明确返回仓库附件总容量不足，同样会进入清理流程。Actions → **mirror-release** 可选择 `plan` 预估额度、`apply` 续传最新发布、`verify` 只校验公开附件及实际升级。缺少凭据、网络失败或镜像未完整时，该任务会报错并可单独重跑。

慢速跨境上传按附件大小计算发送时限。一次上传中断时，工作流先重新读取 Gitee 附件清单。已收到的同名文件会校验大小与 SHA-256，缺失时最多再传两次。清单读取失败、已有文件不匹配或重试用尽时，可在 `mirror-release` 选择 `apply` 续传。

默认同时上传 3 个附件。直接调用镜像脚本时，`--upload-workers 1` 到 `6` 可调整并发数。遇到额度不足，协调程序暂停派发、等在途上传结束，再核对已到达的附件并执行清理。所有包上传完成后才发送 `SHA256SUMS`。

## 分支用途与清理

- `main` 保存已集成代码；稳定发布使用不可变 `vX.Y.Z` 标签，不能移动或覆盖旧标签。
- `codex/update-manifests`、`codex/update-mihomo-cache` 是定时机器人维护 PR 的工作分支。审核清单或缓存变化且 CI 通过后合入；之后可以删除，下次有更新时机器人会重建。
- 普通功能/修复分支在内容全部进入 main、没有未合并提交和活动 PR 后可删除。删除分支指针不删除 main 和发布标签中的代码。
- 本次清理前的四个已完成分支：`codex/envpilot-0.4.0`、`fix/codex-socket-symlink`、`fix/codex-desktop-restart-and-cli`、`fix/complete-codex-package-runtime`；清理前用祖先关系确认全部已集成。

定时自动更新、维护窗口、历史与错误诊断见 [UPDATES.zh-CN.md](UPDATES.zh-CN.md)。共享 home 仅在指定维护节点登记定时任务。
