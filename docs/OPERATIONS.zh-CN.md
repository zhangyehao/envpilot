# 生命周期与运维

[配置](CONFIG.zh-CN.md) · [升级和恢复](UPGRADE.zh-CN.md) · [Shell 接入](SHELL-CONFIG.zh-CN.md)

推荐流程：`init` 创建配置 → `config edit` 编辑 → `plan` 预览 → `apply` 应用。Mihomo 在其他网络组件之前安装；已有配置和用户选定端口会保留。

`doctor` 只诊断。变更前创建版本化快照，`snapshot` 可显式创建恢复点；`restore` 恢复快照或旧 baseline；`rollback` 恢复最近一次单文件备份。`resume` 继续中断安装，`reset` 只清除状态。

`self-update` 更新 envpilot 和受管脚本，`update COMPONENT` 更新所选组件。升级不要求先 reset。Git 工作区有修改或分叉时不会被强制覆盖。

维护者发布前更新 VERSION 和 CHANGELOG，完成 Bash、PowerShell、Go、ShellCheck 和工作流检查，再发布不可变标签。两端 main 和标签必须一致。GitHub App 只需要本仓库 Contents/Pull requests 读写权限；私钥放在 ENVPILOT_APP_PRIVATE_KEY，App ID 放在 ENVPILOT_APP_ID 变量。

测试按触发提交检出，避免排队期间分支被删除或移动。macOS 默认在 `macos-26-intel` 上执行并交叉构建 ARM64。遇到 GitHub 运行机器长时间无法分配，可将仓库变量 `ENVPILOT_MACOS_RUNNER` 设为可用的 macOS 标签，再重试失败的作业，保留三平台验收。

## 发布和 Gitee 附件额度

1. 更新 `VERSION` 及 `CHANGELOG.md` 中对应版本的中英文说明。CI 同时核验固定的旧 Codex 和当前提交 `manifests/codex.json` 指定的候选稳定版，下载对应官方 Linux 包，校验其独立 SHA-256，并测试真实服务的停止、重启与握手。缓存更新会在临时目录内核对两个 Mihomo 压缩包和两份 GeoIP 数据的上游摘要，再替换本地缓存。发布前在仓库根目录执行 `python scripts/update-mihomo-cache.py --strict` 可离线复核。
2. 推送正式标签后，GitHub Actions 构建并发布 GitHub 的源码包、平台包、配置工具和 `SHA256SUMS`。**Gitee 发行附件一律从维护者本机上传；GitHub Actions 对 Gitee 只做公开读取和验收。** Gitee 的「强制同步」用于 Git 代码和标签，发行页里另行上传的平台包需要单独传输。
3. 在本机为每次发布新建一个空目录，下载 GitHub 正式附件并校验。下例中的标签替换为正在发布的版本，在仓库根目录的 Bash、Git Bash 或 WSL 中执行。

```bash
tag="v$(cat VERSION)"
out="$(mktemp -d)"
gh release download "$tag" --repo zhangyehao/envpilot --dir "$out"
(cd "$out" && sha256sum -c SHA256SUMS)
git fetch origin main --tags
git push --atomic gitee refs/remotes/origin/main:refs/heads/main "refs/tags/$tag:refs/tags/$tag"
printf '待上传附件目录：%s\n' "$out"
```

4. 从本机打开 Gitee 发行版，创建或编辑相同标签，沿用 GitHub 的双语说明。选择已校验目录中的全部缺失附件，保存后确认公开下载列表。重试前先核对已有文件的名称、大小和 SHA-256，只补缺项。浏览器使用本机已登录的会话。若本机的凭据管理工具已把 Gitee 令牌注入环境变量 `GITEE_RELEASE_TOKEN`，也可以运行 `python scripts/mirror-release.py "$tag" --mode apply`，通过本机网络并发上传和续传。
5. **仅在空间不足时，清理所有旧版本的上传附件。** 先对照 GitHub 正式副本逐项核验旧附件的大小和 SHA-256，核验成功后释放空间。保留每个历史标签、发行说明、Gitee 自动源码归档以及 GitHub 的历史附件。可在本机运行 `python scripts/mirror-release.py "$tag" --mode plan` 预估空间，用 `--quota 字节数` 指定实际可用总额度。Gitee 仓库的其他附件也占用额度。
6. 本机上传完成后，触发只读验收。该工作流核对两站 `main`、标签、公开附件、SHA-256，并用上一版 Linux 平台包实际从两个来源执行自更新。若有缺件，在本机补传后再次核验。

```bash
gh workflow run mirror-release.yml --repo zhangyehao/envpilot --ref main -f tag="$tag"
```

## 分支用途与清理

- `main` 保存已集成代码；稳定发布使用不可变 `vX.Y.Z` 标签，不能移动或覆盖旧标签。
- `codex/update-manifests`、`codex/update-mihomo-cache` 是定时机器人维护 PR 的工作分支。审核清单或缓存变化且 CI 通过后合入；之后可以删除，下次有更新时机器人会重建。
- 普通功能/修复分支在内容全部进入 main、没有未合并提交和活动 PR 后可删除。删除分支指针不删除 main 和发布标签中的代码。
- 本次清理前的四个已完成分支：`codex/envpilot-0.4.0`、`fix/codex-socket-symlink`、`fix/codex-desktop-restart-and-cli`、`fix/complete-codex-package-runtime`；清理前用祖先关系确认全部已集成。

定时自动更新、维护窗口、历史与错误诊断见 [UPDATES.zh-CN.md](UPDATES.zh-CN.md)。共享 home 仅在指定维护节点登记定时任务。
