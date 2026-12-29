# envpilot

[简体中文](README.md) · [GitHub](https://github.com/zhangyehao/envpilot) · [Gitee](https://gitee.com/zhangyehao0422/envpilot)

Maintain your own tools, proxy and remote Codex service on SSH hosts without admin rights, HPC clusters with shared home directories, or a personal workstation. One YAML lets you move preferences between hosts and schedule maintenance while preserving your shell profile. Administrators still handle system patches; project environments and lockfiles still govern project dependencies.

**[User guide: choosing, setting up and operating EnvPilot](docs/USER-GUIDE.md)** · [Field troubleshooting (Chinese)](docs/FIELD-CHECKS.zh-CN.md) · [Annotated configuration](examples/config.example.en.yaml)

## Quick start and updates

### First installation

```bash
git clone https://github.com/zhangyehao/envpilot.git "$HOME/envpilot"
cd "$HOME/envpilot"
bash envpilot.sh setup-command
export PATH="$PATH:$HOME/.local/bin"
type -a envpilot
envpilot version
envpilot init --lang en
envpilot config edit
envpilot config validate
envpilot plan
envpilot apply
```

Alternative clone URL: `https://gitee.com/zhangyehao0422/envpilot.git`. Source installs fetch and verify a matching helper; Go, Python and Node are not prerequisites. Offline users need a [platform package](https://github.com/zhangyehao/envpilot/releases/latest) and prepared component assets.

`bootstrap.sh` also supports partial clone and sparse-checkout to retrieve only matching bundled Mihomo assets.

Init preserves existing YAML and initially selects no components. Set `install.components`, for example `[mihomo, codex, git]`, then follow `plan → apply`. Tool login remains with each tool. Proxy, Conda, modules and old shortcuts are opt-in.

Since **0.3.0**, confirmed `apply-shell` installs `~/.local/bin/envpilot`; `setup-command` registers it independently. Once PATH includes that directory, `envpilot ...` works anywhere, equivalent to `bash /repository/path/envpilot.sh ...`. Register again after moving the checkout.

Windows PowerShell, inside a checkout or platform package:

```powershell
.\envpilot.ps1 setup-command
$env:PATH += ';' + (Join-Path $HOME '.local/bin')
Get-Command envpilot -All
envpilot version
envpilot init -Lang en
envpilot config edit
envpilot config validate
envpilot plan
envpilot apply
```

### Update an existing installation

**0.4.0 and later:** Use `self-update` to update EnvPilot, its configuration helper and the registered managers. Check which copy you are using first, especially if you have both a checkout and an extracted package:

```bash
type -a envpilot                     # Bash; use Get-Command envpilot -All in PowerShell
cat "$HOME/.config/envpilot/command-root"  # Directory registered by the Bash launcher
envpilot self-update
envpilot version
envpilot config validate
envpilot doctor
envpilot updates check               # Query versions without installing components
envpilot updates status
```

Git installations fetch stable tags from the registered checkout's `origin`. Pulling an unrelated copy in `~/envpilot` does not switch the launcher. Packages use `install.release_source`, verify SHA-256 and activate a new version directory. For an old Git without `-C` support, local edits or a divergent checkout, see [upgrade and recovery](docs/UPGRADE.md) for a compatible Git or a separate version directory. Avoid a forced reset.

**After upgrading to 0.8.0**, check `updates.notify`. Migration keeps an existing `false`; set it to `true` for repeated failure alerts. Open a fresh shell to use Tab completion, e.g. after `envpilot codex mo`. If the command still shows the previous version, check the registered directory, release source, network and scheduler in the [user guide](docs/USER-GUIDE.md).

For slow shared storage, set `probe_mode: light` in the existing `conda:` section. `envpilot doctor` shows versions separately from the last full check. For `E_CONDA_PLAN`, use `envpilot updates history --component conda --scope current` to locate the failed step. [Choosing a probe and troubleshooting](docs/CONDA-MAMBA.md)

Run `envpilot update codex` to update just Codex (or substitute `git`, `mihomo`, etc.). Use `envpilot codex remote status` to compare the last observed stable release, persistent install, node-local runtime and version from the control socket. `envpilot codex remote verify` verifies the current connection. `envpilot codex remote reconcile` attempts a switch, deferring it when activity is detected or uncertain. Run `envpilot codex models refresh` and `envpilot codex models status --json` to compare last successes for the provider, bundled and running service catalogs. [Model authorization and errors](docs/CODEX.md)

**0.3.0** has no self-update command. Use this one-time bridge, which checks local edits/divergence, backs up files and migrates to a stable tag without a forced reset:

```bash
curl -fL --retry 3 https://raw.githubusercontent.com/zhangyehao/envpilot/v0.8.0/scripts/upgrade.sh -o "$HOME/envpilot-upgrade.sh" &&
  bash "$HOME/envpilot-upgrade.sh" "$HOME/envpilot"
export PATH="$PATH:$HOME/.local/bin"
envpilot version
```

To follow `main` manually, first confirm the path is your intended clean `main` checkout. Register it only after a successful pull:

```bash
cd "$HOME/envpilot" && git pull --ff-only origin main &&
  bash envpilot.sh setup-command && envpilot apply-shell
```

If you already use the remote Codex service, run `envpilot codex remote enable` afterwards. See [upgrade and recovery](docs/UPGRADE.md) for Gitee, offline packages and recovery steps.

### Refresh a proxy subscription and choose a node

Since 0.4.5, no handwritten API requests are needed:

```bash
envpilot mihomo update-subscription  # Read the protected URL; try direct, then proxy routes.
envpilot mihomo start                # Needed when the service was stopped.
envpilot mihomo select               # Choose a group and node by number; save the choice.
envpilot mihomo status
```

Use `nodes` to list candidates, `test "GROUP"` to probe directly listed proxy nodes and `restart` to restart with valid choices restored. To probe nested groups or DIRECT/REJECT, specify `test "GROUP" "MEMBER"`. When the host cannot download a subscription, upload complete Clash YAML, run `chmod 600 ~/subscription.yaml`, then `envpilot mihomo update-subscription --file ~/subscription.yaml`. See the [Mihomo guide](docs/MIHOMO.md) for PowerShell options, download routes and recovery.

To show “烟火云” first in the group menu, run `envpilot config edit` and merge this field into the existing `mihomo` section:

```yaml
mihomo:
  group_order: ["烟火云"]
```

The next `nodes` and `select` commands use this order. Default `[]` sorts groups by name; configured groups come first, remaining groups stay sorted by name, and absent names are ignored. This affects group display order only, preserving node order within groups, current selections and routing. No service restart is needed.

### Scheduled checks and overnight installation

Each scheduler invocation reads the main configuration. To keep checking Git while holding automatic installation, set `auto_apply: false` under the existing `updates.policies.git`. Save and run `envpilot doctor` to see the effective policy and registration. Run `envpilot updates enable` when registering the timer or switching to a different configuration file.

On first run, `envpilot init` offers check-only maintenance or overnight installation. For scripts, run `envpilot init --policy check --non-interactive` or choose `nightly`. The default check interval is three days and the installation window is 03:00–05:00 local time. **Run `envpilot updates enable` once on the maintenance host to register the scheduler.**

To update EnvPilot automatically, check and upgrade Codex nightly, refresh the subscription every three days and keep Conda/Mamba check-only, merge these fields into your existing `updates` section:

```yaml
updates:
  enabled: true
  maintenance_host: ""  # On a shared home set this to the maintenance host, e.g. login02
  notify: true
  alert_after_windows: 3
  envpilot: true
  interval_days: 3
  auto_apply: false
  window_start: "03:00"
  window_end: "05:00"
  timezone: Asia/Shanghai
  policies:
    envpilot: {auto_apply: true}
    codex: {interval_days: 1, auto_apply: true}
    conda: {auto_apply: false}
    mamba: {auto_apply: false}
  subscription: {enabled: true, interval_days: 3}
  models: {enabled: true, interval_days: 3}
```

`updates.envpilot: true` includes EnvPilot in checks. Installation depends on its `auto_apply` policy; `null` inherits the global value. Scheduled subscription refresh is off by default. This example enables it and requires a protected reference. A changed subscription may restart the proxy. A failed download or validation preserves the current subscription. Model checks have a separate interval and respect longer rate limits.

```bash
envpilot config validate
envpilot updates enable
envpilot doctor                      # Policy, actual registration, last trigger, per-component results
envpilot updates notices             # Alerts and recoveries
envpilot updates history --days 30   # Installs and updates, not standalone checks
envpilot updates history --days 90 --component codex
```

**Repeated failures:** By default three failed maintenance windows for a component trigger one local alert on the next integrated interactive shell startup or interactive `doctor`, `updates status` or `plan`. Each maintenance day starts at the component's window start. Retries within a window count once. Manual `updates check`, compatibility blocks (`blocked`) and activity deferrals (`deferred`) do not add windows. Recovery clears the alert; routine successes are silent. A stopped scheduler cannot record failures. If the latest wake was idle, check the last actual maintenance result too. Use `envpilot updates disable` to unregister the scheduler. [Update policies and history](docs/UPDATES.md)

## Configuration

Use `envpilot config migrate --preview` to see missing fields, effective values and their sources. Run `envpilot config migrate --yes` to snapshot the file and fill the gaps. A normal self-update does this automatically. For a new host, `envpilot preflight` checks the environment and `envpilot config export --portable` exports preferences as YAML. Codex model preferences can be exported separately. [Moving to another host](docs/HOSTS.md)

Default: `~/.config/envpilot/config.yaml`. Precedence: arguments → declared environment overrides → YAML → defaults.

- [Complete English example](examples/config.example.en.yaml): every field, choices and explanations.
- [完整中文样例](examples/config.example.zh-CN.yaml).
- [Configuration and protected files](docs/CONFIG.md).

Put the **subscription URL** alone on one line in `~/.config/mihomo/subscription.url`, referenced by `mihomo.subscription.file`. Put **API keys** in `~/.config/secrets/api.env`, for example `OPENAI_API_KEY='your-key'`, referenced by `secrets.file` and `codex.api_key.env: OPENAI_API_KEY`. Alternatively use `codex.api_key.file` for a file containing only the key and leave `env` empty. Unix files must be owned by you and mode `600`. Keep credentials and subscription URLs out of YAML, command arguments and Git.

Prefer managed Git/Python in ordinary shells (Linux/macOS):

```yaml
shell:
  prefer_managed: [git, python]
```

Run `envpilot preflight git` and `envpilot preflight python` to check host capabilities. Clusters with development libraries in Anaconda can set `git.dependency_prefix: ~/anaconda3`. If the managed versions are missing, set the preference and run `envpilot install git` and `envpilot install python`. This installs separate user-space copies even when system tools are available, preserving system files. Scheduled updates never install missing components. On Windows, Git/Python remain maintained by their original package manager.

Run `envpilot apply-shell`, open a new shell and inspect `command -v git` / `command -v python3`. They should resolve under the managed `git/current/bin` and `python/current/bin` directories. Activated Conda/venv environments retain their Python; user aliases/functions are preserved. Use `type -a git python3` to inspect conflicts.

Validate edits with `envpilot config validate`. Apply installation/shell changes with `plan → apply`. Scheduled runs read YAML each time. `shell.local` is preserved; profiles receive only a short loader.

## Commands

| Purpose | Command |
| --- | --- |
| Version / help | `envpilot version` / `-v` / `-V`; `envpilot help` / `-h` / `-help` |
| Configuration | `envpilot init`; `envpilot config edit/validate/show` |
| Preview / apply | `envpilot plan`; `envpilot apply` |
| Unattended apply | Bash: `--yes --non-interactive`; PowerShell: `-Yes -NonInteractive` |
| Install / update a component | `envpilot install COMPONENT`; `envpilot update COMPONENT` |
| Update envpilot | `envpilot self-update` |
| Check / run due policy | `envpilot updates check`; `envpilot updates run` |
| Schedule / status / history / alerts | `envpilot updates enable/disable/status/history/notices` |
| Maintenance prerequisites / network | `envpilot preflight git/python/network` |
| Preview / fill new settings | `envpilot config migrate --preview`, `envpilot config migrate --yes` |
| Inspect a host / export preferences | `envpilot preflight`, `envpilot config export --portable` |
| Model catalogs | `envpilot codex models status`, `envpilot codex models refresh` |
| Tab completion | `envpilot completion bash` (also zsh or powershell) |
| Shell integration / removal | `envpilot apply-shell`; `envpilot shell remove` |
| Child environment | `envpilot run -- COMMAND ...` |
| Diagnose / snapshot / restore | `envpilot doctor`; `envpilot snapshot`; `envpilot restore --preview`; `envpilot restore` |
| Codex service | `envpilot codex remote status/enable/verify/reconcile/restart/stop` |
| Proxy service / subscription | `envpilot mihomo start/stop/restart/status/ports/update-subscription` |
| Proxy nodes | `envpilot mihomo nodes/select/test` |
| Resume / reset install state | `envpilot resume`; `envpilot reset` (does not uninstall) |

Slashes mean alternative subcommands; choose one when running. See [command guide](docs/COMMAND.md).

## Software directory

| Software | Documentation |
| --- | --- |
| [Mihomo](docs/MIHOMO.md) | Proxy, subscription, node selection and ports |
| [Git / Python](docs/GIT-PYTHON.md) | User-space tools; preserve system installations |
| [Conda / Mamba](docs/CONDA-MAMBA.md) | Environment and package management |
| [Codex](docs/CODEX.md) | CLI, complete node-local runtime and app-server |
| [GitHub CLI / tmux](docs/GITHUB-TMUX.md) | GitHub operations and persistent terminals |

## More

[Shell integration](docs/SHELL-CONFIG.md) · [Upgrade/recovery](docs/UPGRADE.md) · [Updates/history](docs/UPDATES.md) · [Architecture](docs/ARCHITECTURE.md) · [Extending](docs/EXTENDING.md) · [Operations](docs/ENVPILOT-SKILL.md) · [Changelog](CHANGELOG.md).

`main` contains integrated work. Release tags identify published versions. Automation branches carry recurring update PRs and may be recreated after merging. Maintainers upload release attachments to Gitee from their own machine. GitHub Actions verifies public downloads and upgrades from both sites after upload. See the [release memo](docs/ENVPILOT-SKILL.md#publishing-gitee-from-the-maintainers-machine).

License: MIT.
