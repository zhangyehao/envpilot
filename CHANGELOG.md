# Changelog

## 0.8.0 - 2026-12-29

### 中文

- Conda/Mamba 分别记录版本、插件、上游、首次预演、复验、应用和核验结果。用 `envpilot doctor` 和 `envpilot updates history --component conda` 区分超时、HTTP 异常、无效 JSON、依赖冲突和计划变化。
- 共享存储可选 `conda.probe_mode: light`。默认仍完整检查；轻量模式只复用有效结果，默认 7 天后复查，写入 base 前后仍核验插件。
- 修复安装失败时报告不完整、退出码丢失的问题。可迁移配置保留告警偏好。
- Linux 替换 Codex 服务时可沿用已核实的本机 Mihomo 代理。模型检查支持受保护的供应商令牌，核对目标地址，避免升级后重复请求。刷新 GeoIP 缓存。

### English

- Conda and Mamba report probe and transaction stages, timings and sanitized failure reasons. Use `envpilot doctor` and `envpilot updates history --component conda` to distinguish timeouts, HTTP errors, invalid JSON, conflicts and changed plans.
- Shared storage can opt into `conda.probe_mode: light`. Full checks remain the default. Light mode reuses verified results for up to seven days by default and checks plugins before and after changes.
- Failed installs keep complete reports and exit codes. Portable settings retain alert preferences.
- Linux Codex server replacements can reuse a verified local Mihomo proxy. Model checks support protected provider tokens with endpoint matching and avoid duplicate requests after upgrades. Updated GeoIP cache.

## 0.7.0 - 2026-12-26

### 中文

- 自动维护默认按组件连续失败 **3 个窗口**提醒一次，同一窗口的重试不重复计数，恢复后自动解除。`envpilot updates notices` 查看记录。既有 `updates.notify: false` 会保留，需要交互提醒请改为 `true`。
- Conda/Mamba 在同一 base 中预演并核验版本，保留固定依赖，区分未变化、兼容性阻塞和执行失败。允许共享文件系统慢启动，识别退出码为零的插件故障。
- Codex 在精简 PATH、旧版 ps 或丢失 PID 文件时核对实际监听者。模型刷新区分供应商授权、限流、内置目录与服务状态，保留上一次成功结果，避免每小时反复请求被拒绝的接口。
- Mihomo 使用原网络下载，核对发行摘要并试运行后再切换受管程序。失败时尝试恢复原二进制及运行状态。程序升级不再顺带更新订阅。
- 自更新优先使用受管 Git，兼容旧版系统 Git。修复 Git 构建使用 Conda 依赖时的头文件冲突；独立 Python、平台包下载可重试短传输和临时网络故障。更新离线缓存，新增中英文用户手册及四类服务器复核指南。

### English

- Maintenance alerts once after **three failed windows** per component. Retries in one window count once, recovery clears the alert, and `envpilot updates notices` shows the journal. Existing `updates.notify: false` is preserved; set it to `true` for interactive alerts.
- Conda and Mamba preview changes in the correct base, respect pins and verify actual versions. Slow startup, plugin failures, unchanged versions and blocked transactions have distinct outcomes.
- Codex verifies the listener with a minimal PATH, truncated process listings or missing PID files. Catalog refresh distinguishes authentication, rate limits and source-specific failures, retains good observations and avoids hourly retries.
- Mihomo downloads and verifies the new engine before cutting over. Failed changes attempt to restore the previous binary and running state. Engine upgrades preserve subscriptions.
- Self-update prefers managed Git and supports older Git clients. Git builds avoid Conda header collisions. Standalone Python and platform downloads retry transient failures. Includes updated offline assets, bilingual user guides and a server verification checklist.

## 0.6.0 - 2026-12-01

### 中文

- 夜间维护区分定时器唤醒、实际工作与尚未恢复的失败。配置无效时仍记录心跳。更新历史可跳过个别损坏记录，支持节点和配置范围筛选。维护网络可选择继承、直连或本地代理，并记录来源和重试时间。
- Codex 定时检查对照节点副本和正在运行的服务。外部升级后，获准安装的节点可在维护窗口内空闲时切换。供应商模型目录支持游标分页。新建 Codex 配置的上下文窗口为 512000，自动压缩阈值为 450000。
- Mihomo 订阅生效配置相同时记录为未变化，保留当前代理进程。
- `envpilot restore --preview` 可以在主 YAML 损坏时预览恢复。新安装的 `resume` 只重试原操作尚未完成的阶段。Shell 变更预览会核对当前加载块及生成配置。
- 发布前校验离线缓存并测试候选 Codex。发布后按摘要核对 GitHub 和 Gitee 附件，验证上一版的升级路径。Gitee 空间不足时，验证历史备份后仅保留最新发行版的上传附件。

### English

- Maintenance distinguishes timer wake-ups from completed work and outstanding failures, records invalid configuration, tolerates damaged history entries, and reports selected network routes and retry deadlines.
- Scheduled Codex checks detect drift in running node-local instances. Approved updates use the maintenance window and idle checks. Provider model catalogs support cursor pagination. New Codex configurations use a 512000-token context window and a 450000-token auto-compaction threshold.
- Refreshing an identical effective Mihomo subscription retains the current process and connections.
- Preview and restore snapshots even if the main YAML is invalid. Resume the unfinished stages of the original installation and inspect Shell integration changes before applying them.
- CI validates bundled offline assets and exercises the candidate Codex CLI. The release mirror verifies downloads and upgrades from the previous release. When Gitee lacks space, it verifies the recovery copies and keeps the latest release's uploaded files.

## 0.5.1 - 2026-11-19

- Validate saved configuration after `config edit`, report effective policy changes, and re-read configuration before starting queued installations. Scheduler invocations pick up changes to maintenance paths without re-registration.
- Add `preflight git` and `preflight python`. Managed Git probes the maintenance toolchain, supports an optional dependency prefix, falls back to OpenSSL on older Linux hosts, and validates a staged generation before atomic activation.
- Verify standalone Python archives against release-specific SHA-256 checksums before extraction. Test executable and symlink support in the destination, and retain existing interpreters on validation failure.
- Bootstrap a pinned configuration helper directly from Gitee release downloads when using the mirror, verifying the checksum and version before activation.

## 0.5.0 - 2026-11-19

- Show live scheduler registration, actual timer invocations and each component’s check/install times in `doctor`. Choose check-only or overnight updates at init, override policy per component, and designate a shared-home maintenance host.
- Schedule protected Mihomo subscription refreshes and track them in update history. Compare Codex provider, bundled and serving model catalogs, with source-specific freshness and errors.
- Verify the serving Codex process and its handshake, defer automatic switching during active or unknown work, and restore the previous runtime when a candidate fails.
- Accept staged Python executables linked inside the package, allow slow Conda/Mamba startup, and preview package and configuration changes.
- Fill missing main YAML settings on upgrade, preview a migration, export portable preferences, inspect a new host and complete commands in Bash, zsh and PowerShell.

## 0.4.7 - 2026-10-26

- Add optional `mihomo.group_order` to show preferred groups first in node listings and selection menus, for example `["烟火云"]`. The default is `[]`; remaining groups sort by name and absent names are ignored.
- Apply group display preferences on the next command without changing node order within groups, saved selections, subscription configuration or routing. No service restart is required.
- Update bilingual configuration examples, command/upgrade guides and fixed-version platform-package instructions to 0.4.7 while retaining the 0.4.6 compatibility fix for older Bash.

## 0.4.6 - 2026-10-26

- Fix empty optional-argument forwarding under `set -u` on Bash 4.2, including 4.2.46. Mihomo `nodes`, `select` and `test` without a group name now reach their intended handlers instead of failing with `args[@]: unbound variable`.
- Preserve empty and quoted `envpilot run` arguments on older Bash, allowing the configuration tool to report a missing command normally.
- Add isolated argument-forwarding regressions and run them explicitly with the macOS system Bash 3.2 in CI; verify the fix against the previous release on a real Bash 4.2 host.
- Update bilingual upgrade instructions and fixed-version platform-package examples to 0.4.6. Existing subscription references, configuration and ports remain available when upgrading from 0.4.4 or 0.4.5.

## 0.4.5 - 2026-10-26

- Add Mihomo node listing, interactive/manual selection and reachability probes through `mihomo nodes/select/test`, without Python, jq or handwritten API requests.
- Persist selections per host outside the temporary runtime; restore valid group/node choices after restart and subscription replacement, and report removed or renamed choices without guessing a substitute.
- Add `mihomo restart` and subscription network routing (`auto`, `direct`, `proxy`). Try direct downloads before proxy fallback so a failed proxy does not prevent its subscription from being refreshed.
- Add bounded retries and separate DNS, connection, TLS, HTTP and configuration diagnostics while keeping protected URLs and credentials out of output.
- Verify API listener ownership before controller requests on shared hosts; honor upstream retry intervals and accept interleaved CLI options without exposing subscription arguments.
- Add local complete-YAML subscription import with `update-subscription --file PATH`. Stage and validate inputs before changing configuration or running services; preserve the saved subscription reference and existing recovery behavior.
- Document the complete subscription-to-node workflow in Chinese and English, including protected references, download routes, per-host selection state and servers without subscription access.

## 0.4.4 - 2026-09-29

- Add unified installed-component and envpilot update checks, a configurable 3-day interval, 03:00–05:00 installation window and IANA timezone support; register user scheduling explicitly.
- Add persistent manual/automatic update history (`updates history`, 30 days by default), safe retries, concurrent-update exclusion and stable error/status output.
- Add an upgrade bridge for 0.3.0, refresh self-update entrypoints with the new implementation, preserve custom configuration paths, and reject package downgrades.
- Resolve live stable versions for managed Git/Python/tmux and bypass stale cached installers on online updates. Retain external/system tools and package-manager compatibility decisions.
- Add opt-in managed Git/Python shell priority while preserving aliases/functions and active Python environments.
- Fix file/env reference defaults; provide complete bilingual YAML examples, secret-file instructions and reorganized bilingual README workflows.


## 0.4.3 - 2026-09-23

### Fixed

- Fixes the 0.4.0 regression that selected the standalone package root but copied only top-level files into `bin/`, omitting the code-mode host, PATH helpers and nested resources. Manifest-based packages now retain the complete tree and relative links; npm vendor trees retain sibling resources. Bare PATH directories still copy only Codex-specific files.
- Fingerprints all package files, paths, executable modes and links. Resource-only changes invalidate the runtime, missing/corrupt cached files rebuild a generation, and invalid source packages cannot replace the previous verified runtime.
- Adds `envpilot codex remote verify` for a read-only complete source/runtime comparison. Runtime staging records the copied layout and atomically activates only a verified generation.

### Validation and documentation

- Replaces the single-binary Codex CI fixture with the official complete 0.156.0 package and verifies nested assets and helper execution/linkage, alongside existing lifecycle tests.
- Documents persistent `model_catalog_json` configuration and hidden model entries; custom model catalogs remain under CODEX_HOME rather than being copied into disposable runtime files.

## 0.4.2 - 2026-09-23

### Fixed

- Handles Desktop/SSH reconnects that launch a replacement app-server during restart. Retries socket ownership discovery and adopts only a verified matching runtime and protocol; stop no longer reports success while its socket is still active.
- Accepts `Codex Desktop/0.156.0` version identifiers with spaces in the product name, and verifies the server's Codex home. Socket-owner discovery avoids scanning every process on hosts with `ss`.
- Uses the registered configuration helper for shell secret loading instead of a fixed 0.4.0 path.

### Added

- Adds `envpilot version`, `-v`, `-V`, `-version`, `--version`, and consistent help aliases (`help`, `-h`, `-H`, `-help`, `--help`) to Bash and PowerShell. These commands work offline without a helper or valid YAML.
- Adds a real Codex integration test in which a Desktop instance wins the startup race, plus checks for unrelated homes, version parsing and basic CLI commands in PowerShell 5.1/7 and Bash.

## 0.4.1 - 2026-09-23

### Fixed

- Resolves Codex control socket symlinks when checking readiness, listener ownership and stop/restart. Codex 0.156.0's live node-local socket is no longer mistaken for a stale control socket.
- Preserves unidentified live socket owners and removes only stale public socket aliases. Tests cover absolute/relative symlinks, missing PID records, dangling links and real Codex 0.156.0 lifecycle operations.
- Uses the current envpilot version when installing the copied Codex configuration helper, and translates additional remote-runtime messages.

### Documentation

- Provides complete `git pull --ff-only`, first-clone, verified platform-package download/extraction, and command-registration steps in both upgrade guides.
- Explains the difference between a persistent control directory and Codex's node-local socket symlink, with recovery commands for 0.4.0 users.

## 0.4.0 - 2026-09-15

### Added

- Adds a shared Go configuration tool, strict versioned YAML, protected credential references, configuration previews and non-interactive application for Bash and PowerShell.
- Adds independent shell integration files, immutable managed-file snapshots, configuration-aware command execution and versioned self-update packages.
- Adds Chinese and English documentation and shared translations for installation, configuration and service messages.

### Changed

- Preserves existing profiles and adds a marked loading block. Fresh installations require explicit configuration for proxy, Conda, modules, history and compatibility aliases.
- Keeps modified legacy profiles available for review, imports recognized legacy settings, and refreshes installed management scripts during upgrades.
- Makes doctor diagnostic-only; snapshots no longer overwrite earlier recovery points. Legacy baseline restoration remains supported.
- Uses a repository-scoped GitHub App for maintenance PRs and read-only PR test permissions. Releases verify the target tag and run tests before packaging.

### Fixed

- Unifies Codex service discovery and stop/restart handling across envpilot and matching Desktop/SSH instances, including missing PID files. Verifies process identity and protocol readiness.
- Refreshes versioned node-local runtime files and restarts previously running Codex services after updates while preserving configuration, authentication and sessions.
- Retries transient upstream failures and stages manifest/cache updates before transactional replacement, preventing partial updates after HTTP errors.

### Migration / 升级说明

- Run `envpilot init` once to create YAML, then `envpilot plan` and `envpilot apply`. Existing YAML is never overwritten.
- 首次升级请创建并核对统一配置，再应用。修改过的旧 profile 会保留并标记待处理；`doctor` 不再覆盖恢复点。
- Snapshots restore managed files; external package-manager transactions and session data are outside their rollback scope.

## 0.3.0 - 2026-09-07

### Added

- Adds a user-space `envpilot` launcher via `setup-command` and confirmed `apply-shell`, preserving working directories, arguments and exit status.
- Keeps explicit command registration separate from the last-run repository hint; refuses to overwrite unrelated commands and includes launcher files in doctor baselines.
- Adds `codex remote restart` to stop a managed app-server and verify a new PID under the startup lock, without reusing or terminating an external app-server.

### Fixed

- Verifies managed app-server termination before removing its PID record or starting a replacement.

## 0.2.31 - 2026-09-04

### Fixed

- Runs the official Codex standalone installer with `CODEX_NON_INTERACTIVE=1`, preventing the post-install `Start Codex now?` prompt and login launch.
- Separates installed Codex artifacts from bounded version readiness, so slow shared-filesystem probes no longer produce a false "no executable found" result or trigger Node.js/npm installation.
- Normalizes probe expiration to a timeout state instead of exposing the probe's forced status 137 as an immediate Codex failure.
- Preserves the detected standalone or npm install method during updates and restores an enabled envpilot remote wrapper after standalone updates.
- Gives standalone precedence over a preserved npm copy without automatically uninstalling either installation.
- Bounds launcher and wrapper identification to script headers, avoiding native-binary scans and false wrapper matches through standalone symlinks.
- Reports missing or incompatible Node.js as optional when standalone Codex is selected, while retaining a dependency warning for npm-only installations.

### Changed

- Makes npm a legacy, explicit default-no fallback only after a first standalone installation genuinely fails. Standalone Codex does not require Node.js or a system glibc upgrade.

## 0.2.30 - 2026-09-03

### Fixed

- Selects free default Mihomo proxy and API ports independently by scanning upward from 42290 and 60290, preferring `nc` and preserving explicit or persisted choices.
- Persists a successfully used full-config subscription URL in protected `~/.config/mihomo/subscription.url`, with protected replacement backups and doctor-baseline recovery, allowing later URL-free updates and cron use without resetting selected local ports.
- Clarifies that envpilot rewrites only local `mixed-port` and `external-controller` fields, never remote subscription node ports.

### Changed

- Documents full-config refresh scheduling separately from Mihomo `proxy-providers.interval`; envpilot does not silently modify the user's crontab.

## 0.2.29 - 2026-09-02

### Fixed

- Exported the Linux concurrent app-server fixture's isolated runtime variables before invoking the remote manager, so the staged binary and competing process use the same directory on GitHub Actions.
- Added an explicit staged-binary assertion to prevent future fixture path mismatches from being reported as app-server behavior failures.

## 0.2.28 - 2026-09-02

### Fixed

- Made the Linux concurrent app-server regression test accept both valid startup timings: detecting an already-ready socket immediately or waiting for and reusing the existing same-user server.

## 0.2.27 - 2026-09-02

### Fixed

- Extracted the real `codex-cli VERSION` line from mixed stdout/stderr so cleanup warnings can no longer replace the Codex version reported by `doctor` or install status.
- Serialized Codex app-server startup with a persistent control-directory lock and reused an existing same-user Desktop/SSH app-server instead of racing it for `app-server-control.sock`.
- Added Linux `/proc/net/unix` listener detection, stricter app-server PID matching, post-conflict socket rechecks, and current-attempt-only log inspection.
- Made `codex remote enable` report its partial wrapper/runtime state when app-server readiness fails instead of claiming the remote runtime is ready.

### Changed

- Added focused process, Unix-socket, status, and log diagnostics when Codex remote startup fails without automatically killing a non-envpilot app-server.
- Reports Linux `bubblewrap` availability in `doctor` and distinguishes the official bundled-helper fallback warning from a control-socket conflict.

## 0.2.26 - 2026-09-02

### Fixed

- Preserved every ordered `PATH`, `PYTHONPATH`, library-path, and related search-path assignment during `apply-shell`, including safe single-line assignments without an `export` prefix, instead of dropping later assignments as duplicate scalar variables.
- Migrated safe single-line aliases without executing the previous profile, while keeping an existing alias definition and continuing to reject command substitutions, control operators, redirections, functions, loops, and conditionals.

### Changed

- Added a required-review warning before `apply-shell` returns, with the previous-profile and `shell.local` paths, suggested inspection command, examples of interactive settings that may be restored manually, and explicit guidance not to copy secrets or envpilot-managed Conda/proxy/Mihomo blocks.
- Documented that silent, non-interactive, and no-real-TTY shells do not fully source `shell.local`; custom paths, aliases, functions, modules, prompts, and tool initialization stored there remain interactive-only.

## 0.2.25 - 2026-09-02

### Fixed

- Completed the ShellCheck 0.9.0 compatibility cleanup by expressing the literal command-substitution marker with an escaped double-quoted value, preserving the same migration rejection rule without SC2016.

## 0.2.24 - 2026-09-02

### Fixed

- Rewrote the safe profile-migration backslash matchers and reduced the Linux ShellCheck diagnostics to the remaining command-substitution literal handled in 0.2.25.

## 0.2.23 - 2026-09-02

### Fixed

- Made `apply-shell` incrementally merge safe exports, PATH values, and simple module settings even when `shell.local` already exists, while preserving existing values and remaining idempotent.
- Migrated missing API-key, token, secret, password, and auth exports into the protected multi-application `api.env` without printing values or executing the previous profile.
- When the active profile is already envpilot-managed, migration now reads the newest unmanaged backup instead of parsing the managed template.

### Changed

- Enabled Conda integration, module loading, managed Mihomo startup, ready-proxy export, protected environment loading, and history synchronization by default in Bash and zsh, with `shell.local` opt-outs.
- Kept the new defaults quiet when module configuration, Mihomo scripts, or a valid Mihomo config are absent, and documented all shell controls in the quick start.

## 0.2.22 - 2026-09-01

### Fixed

- Reordered Mihomo TCP port detection to prefer `ss`, `nc`, and bounded `/dev/tcp` probes before falling back to `lsof`.
- Limited `lsof` TCP and Codex Unix-socket listener probes to two seconds through `timeout`, `gtimeout`, or Perl alarm, preventing `doctor`, shell startup, and runtime management commands from hanging on slow shared filesystems.
- Removed the slower `netstat` fallback from the managed Unix port detection path and added regression coverage for a hanging `lsof` process.

## 0.2.21 - 2026-08-22

### Fixed

- Made Mamba bootstrap use only the TUNA conda-forge channel; bioconda is no longer indexed for a package it does not provide.
- Detects Miniconda bases older than Conda 24.11.1 and offers an in-place upgrade with the official platform-compatible Miniconda installer before Mamba installation.
- Verifies an existing Mamba executable before treating the component as installed, so a broken base is repaired instead of silently skipped.
- Removes Miniconda's installer-seeded `pkgs/main`/`pkgs/r` prefix channel file after installation while preserving any prefix config with user-defined settings.

### Changed

- Preserves existing Miniconda environment directories and `~/.condarc` during the compatibility upgrade and Mamba transaction.
- Documented the tested fast path: glibc 2.17-compatible Miniconda 24.11.1 plus the libmamba solver installed Mamba 2.8.1 from the TUNA conda-forge mirror without full classic solving.

## 0.2.20 - 2026-08-21

### Fixed

- Preserved the existing `~/.condarc` during Mamba install/update instead of rewriting it with the Conda template.
- Selected `--solver libmamba` whenever the Conda base provides `conda_libmamba_solver`, with an explicit `--solver classic` fallback for older bases.
- Applied the same compatible solver selection to envpilot-managed Conda base updates and added regression coverage for solver detection and configuration preservation.

## 0.2.19 - 2026-08-21

### Fixed

- Made the Conda opt-out regression assertion portable to macOS BSD grep.
- Suppressed only the ShellCheck cross-file false positive for mirror constants consumed by the Mamba component.

## 0.2.18 - 2026-08-21

### Changed

- Made first-time Mamba bootstrap use the managed TUNA conda-forge and bioconda mirrors with `--override-channels`, while selecting libmamba only when the existing Conda base already provides its solver plugin.
- Isolated inherited Conda channel and solver environment variables during envpilot-managed Conda commands, and added `.condarc` consistency reporting to `doctor`.
- Reorganized the README into a command-oriented component guide and added detailed Chinese documentation for each supported component, operations, and shell configuration.
- Added the reusable `envpilot-hpc-ops` Codex skill source and documented the local/server synchronization boundary.

## 0.2.17 - 2026-08-21

### Fixed

- Made the managed Bash/zsh profile prefer Miniconda when Anaconda and Miniconda are installed together, even when Anaconda's Conda function is inherited from the login environment.
- Added automatic discovery of standard Anaconda and user Conda environment directories through `CONDA_ENVS_PATH`.
- Added an explicit `BASHRC_CONDA_PRIMARY_PREFIX` override for non-standard Miniconda locations and regression coverage for the dual-install case.
- Prevented an unrelated existing Anaconda installation from suppressing a requested Miniconda installation; Conda discovery and mamba setup now use the managed Miniconda first.

## 0.2.16 - 2026-08-21

### Changed

- Enabled envpilot's Conda shell integration by default only for interactive shells with a real TTY.
- Set `auto_activate_base: false` in the managed Conda configuration so Miniconda remains available without entering `base` automatically.
- Added `BASHRC_INIT_CONDA=0` as the opt-out in `shell.local`; non-interactive SSH, Codex, scp, and rsync shells still skip `conda.sh` initialization.

## 0.2.15 - 2026-08-17

### Fixed

- Made `apply-shell` idempotent for users who already have an envpilot-managed `.bashrc` or `.zshrc`.
- Preserved existing `shell.local` and `api.env` instead of rebuilding them from the generated profile on every apply.
- Added recovery for the previous migration bug: stale template lines are backed up and removed only when they exactly match the prior managed profile, preserving user-defined environment settings.
- Added regression coverage for repeated `apply-shell`, existing user variables, stale `module load` fragments, and protected environment-file preservation.

## 0.2.14 - 2026-08-17

### Fixed

- Loaded every assignment from protected `~/.config/secrets/api.env` before the Bash/zsh non-interactive TTY guard, so silent SSH children can inherit API keys and other service variables.
- Kept non-interactive `shell.local` handling restricted to validated settings instead of executing arbitrary commands, modules, or output-producing profile fragments.
- Added owner and mode 600/400 checks before automatic Bash, zsh, `with_secrets`, and Codex remote environment loading.
- Made the Codex node-local wrapper inject the complete protected environment even when Codex Desktop starts it through `/bin/sh -c` without reading `.bashrc`.
- Preserved an explicitly inherited `OPENAI_API_KEY` when the Codex wrapper also loads the protected environment file.
- Parsed the real `codex-cli` version line when an unrelated stderr warning appears before `codex --version` output.
- Added regression coverage for all-variable export, unsafe-file rejection, current-key precedence, and the non-interactive `shell.local` boundary.

## 0.2.13 - 2026-08-17

### Added

- Added a self-contained Codex Remote Runtime manager for HPC and shared filesystems.
- Added `bash envpilot.sh codex remote status|enable|stage|ready|warm|stop|repair|disable` and the `codex_remote` / `codex_ready` shell helpers.
- Added node-local staging of the complete Codex `bin/` runtime with metadata-based refresh and an atomic `current/` replacement.
- Added an envpilot-managed `~/.local/bin/codex` wrapper that restores the runtime after `/tmp` cleanup without moving `~/.codex` state.
- Added app-server warmup, bounded readiness waits, managed PID tracking, stale-socket repair, and persistent-control-directory protection.

### Fixed

- Bounded `codex --version` probes so doctor cannot hang indefinitely on a slow distributed filesystem.
- Added a portable timeout fallback for macOS and minimal Unix hosts without `timeout` or Perl.
- Cleaned ShellCheck diagnostics in the new remote runtime manager so the release test workflow passes.
- Added regression coverage for Codex runtime staging and clean wrapper execution output.
- Added explicit PowerShell guidance that Codex remote runtime management is currently Unix-only.

## 0.2.12 - 2026-08-14

### Fixed

- Preserved an existing Codex `auth.json` during ordinary install/configure runs instead of re-importing or replacing authentication state.
- Created a new `auth.json` from an existing `OPENAI_API_KEY` or protected `api.env` only when the file is absent, prompting for a new key only as the final fallback.
- Documented the interactive and non-interactive loading boundaries between `shell.local`, `api.env`, and the managed shell profile.
- Added regression fixtures for existing-auth preservation and first-install environment-key import.

## 0.2.11 - 2026-08-14

### Fixed

- Reused an already executable Codex CLI during ordinary `install codex` instead of reinstalling Codex or forcing a Node.js/npm setup.
- Preferred the official standalone Codex installer and kept npm as an explicit fallback path.
- Added automatic Node.js 22 `x64-glibc-217` selection for Linux amd64 hosts with glibc 2.17-2.27.
- Prevented incompatible official nvm Node.js binaries from being selected on legacy glibc systems.
- Preserved real Node.js loader diagnostics such as `GLIBC_2.28 not found`.
- Added regression fixtures for Codex reuse, legacy glibc resolution, and failed Node.js probes.

## 0.2.10 - 2026-08-14

### Fixed

- Made API-key shell quoting portable across Linux, macOS, and Bash environments.
- Fixed ShellCheck validation for Codex key-source markers.

## 0.2.9 - 2026-08-14

### Fixed

- Created a protected `~/.config/secrets/api.env` scaffold during `apply-shell` and Codex setup instead of creating only an example file.
- Persisted detected or interactively entered `OPENAI_API_KEY` after explicit confirmation, preserving other variables and enforcing mode 600.
- Added doctor and baseline/restore coverage for the real secrets file without exposing secret values in logs or tests.

## 0.2.8 - 2026-08-14

### Fixed

- Prevented Mihomo installation from hanging while executing `mihomo -v` directly from shared home storage by probing a temporary node-local copy under `/tmp` with a bounded GNU timeout or macOS Perl watchdog.
- Reused the stable version parsed from the selected Mihomo asset after installation instead of executing the persistent binary a second time before runtime restoration.
- Suppressed expected `curl: (7)` messages while the local Mihomo API is still warming up; real startup timeouts continue to print process and log diagnostics.

## 0.2.7 - 2026-08-13

### Fixed

- Isolated both macOS non-interactive shell fixtures from \`BASH_ENV\`, startup files, and inherited environment variables by using \`bash --noprofile --norc\` with an explicit temporary fixture environment.
- Replaced the early awk-based \`shell.local\` reader with a pure-shell, allowlisted parser so Bash and Zsh apply managed overrides consistently on macOS and Linux.
- Kept proxy startup behavior unchanged while making \`shell.local\` parsing and hosted-runner tests portable across macOS and Linux.

## 0.2.6 - 2026-08-13

### Fixed

- Made the macOS non-interactive proxy fixture pass all test inputs as positional arguments inside the child Bash process, avoiding hosted-runner environment propagation differences.
- Kept the fixture's host-variable cleanup explicit so the test continues to verify `shell.local` precedence without changing production behavior.

## 0.2.5 - 2026-08-13

### Fixed

- Made the macOS non-interactive shell fixture independent of runner `HOME` behavior by passing its temporary `shell.local` path explicitly.
- Made the release-version test derive its expected version from `VERSION` and verify that the same version is documented in `CHANGELOG.md`, preventing future release-only CI failures.

## 0.2.4 - 2026-08-13

### Fixed

- Isolated the non-interactive Mihomo proxy fixture from CI runner environment variables so macOS, Linux, and other hosted runners cannot override the fixture's `shell.local` settings.
- Kept the production shell behavior unchanged: explicitly supplied user environment variables still take precedence over `shell.local`.

## 0.2.3 - 2026-08-13

### Fixed

- Prepared the envpilot-managed Mihomo proxy before the non-interactive shell guard so SSH commands, Codex app-server startup, and other non-TTY processes can inherit a usable proxy.
- Exported HTTP/HTTPS variables only after the configured proxy port passes a real listener check; startup failures remain quiet and do not leave unusable proxy variables behind.
- Preserved existing `no_proxy/NO_PROXY` entries and kept SOCKS opt-in through `BASHRC_PROXY_ENABLE_SOCKS=1`.
- Added a node-local temporary directory path for non-interactive Codex-related startup state while keeping the persistent `~/.codex` state and session database in the user's home directory.
- Added a sibling start lock so concurrent SSH windows reuse one envpilot Mihomo process per user and node instead of racing to replace the runtime directory.
- Ensured `shell.local` changes can replace values exported by an earlier envpilot profile generation without requiring a new shell or a manual `reset`.
- Made install-time proxy preparation trust an already-listening port before optional process/API inspection, improving compatibility with minimal server toolchains.

### Changed

- `install all` now prepares Mihomo before network-dependent Git, Python, Conda, Mamba, Codex, GitHub CLI, and tmux steps.
- Documented non-interactive SSH/Codex inheritance, `bash -lc`/`BASH_ENV` requirements for launchers that do not read `.bashrc`, and the distinction between the shared Mihomo process and per-shell proxy variables.
- Added regression fixtures for non-interactive proxy startup, bounded startup failure, and managed shell setting migration.

## 0.2.2 - 2026-08-06

### Fixed

- Made JSON report escaping portable across GNU/BSD sed environments, removing macOS CI warnings and failures.
- Hardened Git/Python version fixtures so system `python` aliases cannot bypass Python 3.8 rejection.
- Restored executable permissions for the fake `ss` command used by Linux/macOS proxy-listener tests.
- Resolved ShellCheck warnings in the Codex secret-loading component.

## 0.2.1 - 2026-08-06

### Added

- Added first-class Git and Python components to Unix and PowerShell entrypoints.
- Added stable compatibility floors: Git 2.30+ and Python 3.9+.
- Added user-space Git/Python PATH setup before the non-interactive shell TTY guard.
- Added Codex API-key source detection and confirmed auth.json generation with backup and mode 600.
- Added Git/Python manifests and automatic manifest updater routes.
- Revalidated cached, offline, and explicit Git/Python assets against the 2.30/3.9 floors and fixed replacement of older user-space current directories.
- Extended doctor baseline/restore coverage to Git, Python, and Codex auth state.

### Changed

- Existing system Git and Python are reused when compatible and never overwritten.
- Older system tools remain available while newer user-space tools are preferred from git/current and python/current.
- Codex now explains that env_key is a configuration key name; the shell variable is OPENAI_API_KEY.

### Fixed

- Corrected the shell startup guard to Bash syntax with fi; no real TTY now keeps only the minimal environment.
- Removed the silent Codex post-confirmation path that previously left users unsure whether installation continued.
# Changelog

## 0.1.16 - 2026-08-03

### Added

- Added `update` / `upgrade` commands and an install upgrade flag across Unix and PowerShell entrypoints, bypassing completed state while re-evaluating compatible stable versions.
- Added persistent repository location discovery through `~/.config/envpilot/repo-root`, with shell fallback when the clone is not under `$HOME/envpilot`.

### Changed

- Proxy helpers now verify the configured Mihomo port before exporting variables, default to HTTP/HTTPS only, make SOCKS opt-in, append to existing `no_proxy`, and preserve `no_proxy` on shutdown.
- Envpilot-managed Mihomo updates now preserve the existing subscription config, avoid requesting it again, and restore the runtime only when it was running before the update.
- Conda, Mamba, Codex, GitHub CLI, and tmux now have explicit update behavior; tmux compares against the stable manifest target and builds a user-space command when the system version is older.
- Windows update behavior now mirrors the Unix entrypoint for Conda, Mihomo, Codex, and GitHub CLI.

### Fixed

- Replaced GNU-only `sort -V` version comparison with a portable awk comparator so macOS can validate component update targets.
- Added regression coverage for proxy safety, optional SOCKS, preserved `no_proxy`, managed Mihomo updates, repository location discovery, and update command contracts.

## 0.1.15 - 2026-08-03

### Fixed

- Marked the Mihomo takeover report path as an intentional cross-file variable so ShellCheck and GitHub Actions validate the release successfully.

## 0.1.14 - 2026-08-03

### Changed

- Mihomo installation now takes over existing user-owned Mihomo processes after confirmation, waits for graceful shutdown, checks both target ports, and clears inherited proxy variables before downloads.
- Added current-version comparison so an already-current envpilot Mihomo binary is reused while scripts, geodata, and configuration management are refreshed.
- Shell migration now preserves safe exported environment variables such as PATH, GOPATH, and Singularity settings while excluding proxy, Mihomo, secret, and API-key variables.

### Added

- Added ~/.config/envpilot/mihomo-takeover-report.json with process, version, port, proxy-environment, binary-action, and configuration-disable details.
- Added regression coverage for Mihomo takeover reports and safe shell.local migration.
## 0.1.13 - 2026-08-01

### Changed

- Codex installation now reports the nvm source, Node.js target, npm executable, npm global prefix, download stage, and installed Codex version.
- README now documents the standalone Codex installation flow and its Node.js 22+ prerequisite handling.

### Fixed

- Fixed Codex setup exiting silently immediately after confirmation when `~/.nvm/nvm.sh` did not exist under the entrypoint's `set -e` mode.
- Added explicit failures for nvm, Node.js LTS, npm, and missing post-install `codex` command states.

## 0.1.12 - 2026-08-01

### Fixed

- Isolated the Mamba regression fixture from GitHub-hosted runner `conda` shell functions, so Linux CI always exercises the intended fake post-transaction failure instead of invoking the runner's real Conda installation.

## 0.1.11 - 2026-08-01

### Added

- Added the MIT License from the synchronized Gitee repository.
- Added documented GitHub/Gitee mirror URLs and maintainer scripts that publish `main` and release tags to both remotes without force-pushing.

### Changed

- Conda configuration now keeps only the TUNA conda-forge and bioconda mirrors, disables inherited `defaults`, and removes the official installer's default-only prefix config when it is safe to do so.
- Mamba installation now uses the managed mirror configuration without appending the upstream `-c conda-forge` channel.
- Conda/Mamba commands isolate `LD_LIBRARY_PATH`, `PYTHONHOME`, and `PYTHONPATH` to avoid HPC module contamination.

### Fixed

- Mamba installation now verifies the resulting executable when Conda reports a post-transaction cleanup error, preventing a completed installation from being recorded as failed.
- Doctor and install can find Mamba inside the managed Conda prefix even before shell initialization adds it to `PATH`.

## 0.1.10 - 2026-07-31

### Fixed

- Replaced the architecture-aware bootstrap regression test's clone of the full cache-bearing repository with a tiny local Git fixture, preventing Linux termination and macOS stalls in GitHub Actions.
- Updated the fake Mihomo process used by Unix CI to exit cleanly on `SIGTERM`, avoiding unnecessary stop timeouts and leaked test processes.
- Reissued the patch release after the `v0.1.9` Linux and macOS shell-test jobs failed or stalled in the test fixture rather than product code.

## 0.1.9 - 2026-07-31

### Added

- Added node-local Mihomo runtime management: persistent binary/config/geodata remain under the user home, while the active binary, config, cache, PID, and log run from `/tmp/${USER}_mihomo_${HOSTNAME}` on Unix-like hosts.
- Added `mihomo ports PROXY_PORT API_PORT` and `mihomo update-subscription [URL]` across Bash, Zsh, PowerShell, and repository entrypoints.
- Added `bootstrap.sh` and `bootstrap.ps1` for OS/architecture-aware partial clone and sparse checkout, avoiding unrelated tracked Mihomo caches when supported by Git 2.25 or newer.
- Added dedicated Mihomo start, stop, status, common, and subscription-update scripts with API and proxy health checks.

### Changed

- Standardized Mihomo configuration on `MIHOMO_PROXY_PORT` and `MIHOMO_API_PORT`, defaulting to `42290` and `60290`, with validation, occupancy reporting, persistence, and local-only binding.
- Mihomo installation now reports the selected source, persistent paths, node-local runtime path, both ports, and port availability before confirmation.
- Shell templates no longer auto-start Mihomo or auto-enable proxy variables by default.
- CI ShellCheck coverage now includes the architecture-aware bootstrap and every Mihomo management script.

### Fixed

- Restored the Bash `envpilot_restore` helper and extended baseline restore to stop Mihomo and remove the current node runtime directory.
- Fixed PowerShell dual-port persistence, the compatibility `mihomo port` command, and one-command subscription updates; added regression coverage for generated `profile.local.ps1`.
- Preserved unrelated shell/profile local settings while updating Mihomo ports and rejected unsafe runtime-directory identities.
## 0.1.8 - 2026-07-31

### Added

- Added `mihomo port PORT` for one-command Mihomo port switching from both repository entrypoints and loaded shell/profile helpers.
- The port switch updates `config.yaml`, persists the port in envpilot local shell/profile config, refreshes the installed start script, stops the envpilot-managed process, restarts Mihomo, and reports the current-shell refresh command.

### Changed

- Mihomo start, stop, status, doctor, and install summaries now use the configured proxy port instead of hard-coding `7890`.
## 0.1.7 - 2026-07-30

### Fixed

- Suppressed ShellCheck SC2034 for the cross-file `EP_BASELINE_FILE` variable used by the baseline restore module.
- Reissued the patch release after the `v0.1.6` Linux ShellCheck job failed on the tag run.
## 0.1.6 - 2026-07-30

### Changed

- `doctor` now captures a restore baseline under `~/.config/envpilot/baseline/`.
- Added `restore` to return envpilot-managed files, directories, and tool state to the latest doctor baseline.
- Added `mihomo stop` / `mihomo status` shell helpers and `envpilot.sh mihomo start|stop|status`.

### Fixed

- Baseline restore now avoids manual teardown of Mihomo, shell edits, and user-space install paths when an install fails.
- PowerShell and Bash entrypoints now expose the same restore semantics.

## 0.1.5 - 2026-07-30

### Changed

- `update-mihomo-cache` now refreshes the curated Mihomo Linux/Windows amd64 binaries plus `country.mmdb` and `geoip.metadb` from MetaCubeX `meta-rules-dat`.
- `install mihomo` now hydrates `~/.config/mihomo/country.mmdb` and `~/.config/mihomo/geoip.metadb` from `downloads/` first, falling back to upstream only when needed.

### Fixed

- Prevented Mihomo startup from depending on runtime GitHub downloads for GeoIP data on restricted servers.

## 0.1.4 - 2026-07-28

### Fixed

- Fixed mihomo/proxy status detection when `ss` reports the listener as `:::7890` instead of `127.0.0.1:7890`.
- Made shell startup avoid repeated mihomo starts when the proxy port is already listening.
- Updated `doctor` to detect any listener on port 7890 instead of only exact IPv4 loopback output.

## 0.1.3 - 2026-07-28
### Changed

- `install all` now installs mihomo first so proxy setup can happen before other network-heavy components.
- Online/offline downloads now print source URL or selected offline asset, destination path, and transfer progress before long-running work.
- Conda selection no longer switches to a third-party distribution; default remains Miniconda, with the newest archived installer selected automatically for older Linux glibc and Anaconda available by explicit option.

### Fixed

- Improved mihomo install summary, subscription URL validation, local-only proxy defaults, and start-script errors when `config.yaml` is missing.

## 0.1.2 - 2026-07-28

### Changed

- Default clone instructions now use HTTPS so users without GitHub SSH keys can get the repository immediately.
- Linux Conda selection is now glibc-aware: glibc >= 2.28 uses the latest official Miniconda/Anaconda installers, older Linux glibc uses the newest archived official installer that still works, and the detected glibc version is recorded in install reports.
- Updated asset collection and shell templates so offline cache and config lookup cover Miniforge paths as well.

### Fixed

- Prevented Linux glibc 2.17 installs from failing on Miniconda's current minimum by falling back to a compatible installer.
- Fixed manifest metadata and validation coverage for the new compatibility-aware Conda flow.

## 0.1.1 - 2026-07-27

### Changed

- Implemented network-backed manifest updates that record upstream stable metadata in `manifests/*.json`.
- Changed `release-assets.yml` to publish envpilot-owned source archives and checksums only.
- Clarified that third-party offline installers belong in local `downloads/` or a separate offline-cache distribution path, not normal envpilot version releases.

### Fixed

- Added tests for manifest updater validation and release workflow semantics.
- Guarded local asset collection scripts against uploading third-party installers to `zhangyehao/envpilot` `v0.x.y` releases.

## 0.1.0 - 2026-07-27

Initial private preview release.

### Added

- Cross-platform entrypoints: `envpilot.sh` for Unix-like shells and `envpilot.ps1` for PowerShell.
- User-space component modules for Conda, Mamba, mihomo, Codex, GitHub CLI, and tmux.
- Safe shell templates for Bash, Zsh, and PowerShell with backup, rollback, and local override support.
- Manifest-driven asset selection rules for stable upstream releases and offline installation.
- GitHub Actions for Linux, macOS, and Windows validation.
- Maintainer documentation for adding components, updating manifests, and handling offline assets.

### Notes

- Binary installers, secrets, mihomo subscriptions, generated configs, and logs are intentionally excluded from Git.
- GitHub Packages is not used in this release; offline assets should be attached to GitHub Releases when needed.
