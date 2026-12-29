# EnvPilot 0.8.0 user guide

[简体中文](USER-GUIDE.zh-CN.md) · [Project home](../README.en.md) · [All settings, with comments](../examples/config.example.en.yaml) · [Command reference](COMMAND.md)

EnvPilot installs and maintains selected tools under your own account. A typical setup is a laptop or SSH account where you want a newer Git, a separate Python, a consistent Codex server, or scheduled updates that leave project environments alone. You can start with a single tool and enable scheduling later.

**Already installed?** Run `envpilot version`, then `envpilot doctor`. If the command is older than expected, go to [Upgrading EnvPilot](#upgrading-envpilot). If a nightly job failed, start with [Reading an alert](#reading-an-alert). If a change broke your setup, see [Recovery](#recovery).

## Where it fits

| Situation | Suggested setup | What stays under your control |
| --- | --- | --- |
| SSH account without administrator access | Install tools under `~/software`. Test with `envpilot run` before changing command priority. | The operating system, its package database and system Git/Python. |
| Research cluster with a shared home | Pick one maintenance host. Keep Conda and Mamba on check-only policies until you review a base upgrade. | Project locks, package pins, jobs, site modules and the cluster's login-node rules. |
| Codex Desktop connecting to a remote machine | Keep `CODEX_HOME` persistent. Enable the local runtime on the remote node; verify the process that owns its socket. | Provider choice, account credentials, sessions and when an immediate restart is acceptable. |
| Slow or restricted network | Use a verified platform package, prepare component assets, and choose direct or proxy access for maintenance. | Network access, proxy subscriptions and permission to run a proxy on that machine. |
| Personal workstation or new server | Export portable preferences and run a preflight on the destination. | Machine-specific paths, scheduler, credentials, ports and architecture. |

Use your existing system administrator or fleet manager for operating-system patches, all-user deployments and centrally enforced policies. Use project lockfiles, environments or containers for reproducible research. EnvPilot's file snapshots cannot recreate a database or roll back every package transaction.

## First installation

### Linux, macOS or WSL

Run these commands **as the account that will use the tools**. If `~/envpilot` already exists, inspect it instead of cloning over it. A source installation downloads and checks a matching `envpilot-core`. It does not require a local Go, Python or Node toolchain for setup. Individual components may need a compiler or their own installer.

```bash
git clone https://github.com/zhangyehao/envpilot.git "$HOME/envpilot"
cd "$HOME/envpilot"
bash envpilot.sh setup-command
export PATH="$PATH:$HOME/.local/bin"
type -a envpilot
envpilot version
envpilot init --lang en --policy check
envpilot config edit
```

The alternative clone URL is `https://gitee.com/zhangyehao0422/envpilot.git`. For a host without Git or access to release downloads, follow the [platform package instructions](UPGRADE.md). Choose the **target machine's** OS and architecture. Download the matching package and `SHA256SUMS`, verify the archive, extract into a new persistent directory, then run `bash envpilot.sh setup-command` there. The package includes the configuration helper; an offline install still needs the relevant component archives and checksums. A source archive alone does not supply these.

Since 0.3.0, confirming `apply-shell` also installs `~/.local/bin/envpilot`. `setup-command` registers just the command. Once `~/.local/bin` is on `PATH`, `envpilot ...` from any directory runs the registered `envpilot.sh` with the same arguments. Keep the registered directory. If you move it, repeat registration there. Appending a directory to `PATH` preserves commands that already have priority; `type -a envpilot` reveals conflicts.

### Windows PowerShell

From the checkout or the extracted Windows package:

```powershell
.\envpilot.ps1 setup-command
$env:PATH += ';' + (Join-Path $HOME '.local/bin')
Get-Command envpilot -All
envpilot version
envpilot init -Lang en -Policy check
envpilot config edit
```

The examples below use Bash option names. In PowerShell use `-Config`, `-Lang`, `-Json`, `-Yes`, `-NonInteractive` and `-Preview`. Use `-Days 30 -HistoryComponent codex` for history and `-SubscriptionFile` for subscription import. Use a Linux/WSL session for the Unix Codex service and tmux. Windows Git and Python remain with their original package managers.

### Choose the first component

`init` creates a commented main file and preserves an existing one. A fresh file starts with an empty installation list. For example, to install the GitHub CLI, edit the existing `components` entry under `install`:

```yaml
install:
  components: [github]
```

Merge examples into the relevant sections. Do not append a second `install`, `shell` or `updates` block. Save, then run:

```bash
envpilot config validate
envpilot preflight
envpilot plan
envpilot apply
envpilot run -- gh --version
```

Read the plan before confirming. If the plan includes services or other packages you do not want, change the settings first. Authenticate through the original tool, for example `gh auth login`. An unattended setup uses `envpilot apply --yes --non-interactive` after required inputs are ready. It cannot complete a third-party login for you.

`apply` follows the installation list and enabled integrations. Removing a name from the list does not uninstall a tool. The [configuration example](../examples/config.example.en.yaml) explains every field.

## Choosing a command

| I want to… | Command | What changes |
| --- | --- | --- |
| See the version or help | `envpilot -V`, `envpilot -h` | Works without a valid YAML or a helper download. |
| Inspect effective settings | `envpilot config show` | Shows the settings and where overrides came from. |
| Preview the installation | `envpilot plan` | Shows proposed actions; a Conda solver preview comes later, during its update. |
| Install one tool now | `envpilot install python` | Uses the configured prefix and component-specific install rules. |
| Update one tool now | `envpilot update codex` | Runs immediately, outside the scheduler's time restrictions. |
| Update the manager itself | `envpilot self-update` | Updates EnvPilot, its helper and installed management scripts. |
| Check upstream releases | `envpilot updates check` | Checks versions and enabled model catalogs. Never installs, switches a service or replaces a subscription. |
| Process due maintenance | `envpilot updates run` | May install or refresh when due and allowed by policy. |
| Inspect without starting an update | `envpilot updates status` | Reads saved results and checks the scheduler registration. |
| See actual changes | `envpilot updates history` | Lists recorded manual and automatic operations from the last 30 days. Checks alone do not appear here. |
| Diagnose a host | `envpilot doctor` | Reports policy, scheduler health and component details without replacing recovery points. |
| Run once with configured tools and variables | `envpilot run -- git --version` | Changes the child process environment only. |
| Save a recovery point | `envpilot snapshot` | Saves managed files in a new private snapshot. |

Valid component names: `mihomo`, `git`, `python`, `conda`, `mamba`, `codex`, `github`, `tmux`. The component `github` installs the command `gh`. Specify a component for targeted work. `update all` can visit tools you have not installed; scheduled maintenance skips missing tools.

You can also use `version`, `-v` or `--version`, and `help`, `-help` or `--help`. After shell integration, open a new terminal and press Tab after `envpilot codex mo` to complete `models`. A proposed spelling correction does not run the suggested command.

## Configuration and paths

| Default path on Unix | Purpose |
| --- | --- |
| `~/.config/envpilot/config.yaml` | Main settings; `version: 1` is the file format, not the application version. |
| `~/.local/bin/envpilot` and `~/.config/envpilot/command-root` | Bash launcher and the directory it actually runs. |
| `~/.local/share/envpilot/releases/` | Installed platform versions. A Git installation runs from its registered checkout instead. |
| `~/software/` | Default tool prefix. Managed executables include `git/current/bin/git` and `python/current/bin/python3`. |
| `~/.config/envpilot/shell/` | Generated shell settings and scripts. Edit your YAML, not generated files. |
| `~/.config/envpilot/updates/` | Scheduler launchers, per-host status, history and private installation logs. |
| `~/.config/envpilot/snapshots/` | File recovery points; these may include credentials. |
| `~/.codex/` | Persistent Codex configuration, authentication, sessions and control directory. |
| `~/.config/secrets/api.env` | Protected variable assignments. |
| `~/.config/mihomo/subscription.url` | The subscription URL, alone on one line. |

Precedence is **explicit arguments → declared environment overrides → YAML → defaults**. `--config PATH` selects a file for one invocation. `ENVPILOT_CONFIG_DIR` changes the configuration directory; the Bash launcher still uses its fixed `command-root` above. Use the same account, directory and file for registration, updates, diagnosis and recovery. To inspect another configuration:

```bash
envpilot config validate --config "$HOME/site/envpilot.yaml"
envpilot config show --config "$HOME/site/envpilot.yaml"
```

### What to run after saving

| I changed… | Next step |
| --- | --- |
| Check interval, update window, notification threshold, network or component policy | `envpilot config validate`, then `envpilot doctor`. A registered task reads the same file on the next wake. |
| Path of the configuration used for scheduling | `envpilot updates enable --config /absolute/path/config.yaml` on the intended node. |
| Installed tools, prefix or service integration | `envpilot plan`, then `envpilot apply` if the plan is correct. Moving a prefix does not automatically move old data. |
| Shell settings or tool priority | `envpilot apply-shell`, then open a new terminal. |
| Mihomo display order | Run `envpilot mihomo nodes` or `envpilot mihomo select` again. |
| Subscription reference | Run `envpilot mihomo update-subscription` when ready, or wait for an enabled scheduled refresh. |
| Provider credentials or URL | Recheck using `envpilot codex models refresh` and `envpilot codex models status`. A running service may also need a restart to load its own changed settings. |

`config edit` validates the file when the editor exits. Editing it directly works too. The scheduler rechecks effective settings before new automatic work; it does not stop an already-running build.

### Store credentials separately

Create only the files you need. For example, on Unix:

```bash
umask 077
mkdir -p "$HOME/.config/secrets" "$HOME/.config/mihomo"
vi "$HOME/.config/secrets/api.env"
chmod 600 "$HOME/.config/secrets/api.env"
vi "$HOME/.config/mihomo/subscription.url"
chmod 600 "$HOME/.config/mihomo/subscription.url"
```

The **contents of `api.env`** can include `OPENAI_API_KEY='replace-in-editor'`. Use assignments, not commands. The **contents of `subscription.url`** are the complete private URL with no `NAME=` prefix. On Unix the files must belong to your user and use mode `600` or `400`. On Windows restrict file access to your account. Keep real values out of command history, YAML, Git and support tickets.

```yaml
secrets:
  file: ~/.config/secrets/api.env
codex:
  api_key: {env: OPENAI_API_KEY, file: ""}
mihomo:
  subscription: {file: ~/.config/mihomo/subscription.url, env: ""}
```

For a file containing **only** an API key, set `codex.api_key.file` to its path and clear `env`. For a subscription environment variable, set `mihomo.subscription.env` to its name and clear `file`. A scheduler usually lacks variables exported in an interactive terminal. File references work without globally exporting secrets. See [configuration](CONFIG.md).

## Shell integration

`envpilot apply-shell` installs a short marked loader in the selected profile. Your existing commands outside the block remain in place. It also generates scripts for the next session; opening a terminal does not download components or parse the full YAML. New users start with command integration. The following settings are optional:

| Field under `shell` | Enable it when you want… |
| --- | --- |
| `auto_start_proxy` | EnvPilot to prepare the configured Mihomo service. |
| `auto_enable_proxy` | Proxy variables exported when the local proxy is ready. This is separate from starting the service. |
| `load_secrets` | The protected assignments available throughout the shell. Leave off if only a specific tool needs credentials. |
| `conda` and `modules` | Conda shell initialization without automatic base activation, or a list of site modules for interactive shells. |
| `history_sync` | Interactive Bash history appended between sessions. |
| `legacy_aliases` | Unclaimed legacy shortcut names. Existing aliases, functions and commands keep their names. |
| `legacy_local` | A preserved user-owned `~/.config/envpilot/shell.local` loaded interactively. Review it before enabling. |
| `paths` | Additional command directories appended to `PATH`. |
| `prefer_managed` | Managed Git or Python ahead of ordinary system commands. Activated Conda and virtual environments keep their own Python. |

`envpilot shell remove` removes the managed loading block. It does not terminate a running service or undo variables in the current shell; open a fresh terminal. If a modified historical profile could not be migrated automatically, inspect `migration-pending.txt` in the configuration directory, preserve your own functions and consult [shell integration](SHELL-CONFIG.md).

## Automatic maintenance

### Start with checks, then choose automatic installs

`init --policy check` starts with automatic installation off. `init --policy nightly` selects automatic installation for a new file. Neither replaces an existing configuration. To change an existing setup, edit the settings in place. For example, the following policy checks installed tools every three days, checks Codex daily, allows only Codex and EnvPilot to install automatically, and leaves subscription updates off.

```yaml
updates:
  enabled: true
  interval_days: 3
  auto_apply: false
  components: [mihomo, git, python, conda, mamba, codex, github, tmux]
  envpilot: true
  window_start: "03:00"
  window_end: "05:00"
  timezone: Local
  maintenance_host: ""
  network: inherit
  notify: true
  alert_after_windows: 3
  policies:
    codex: {interval_days: 1, auto_apply: true}
    envpilot: {auto_apply: true}
    conda: {auto_apply: false}
    mamba: {auto_apply: false}
  models: {enabled: true, interval_days: 3}
  subscription: {enabled: false, interval_days: 3}
```

Choose the actual timezone, for example `Asia/Shanghai` on a server set to UTC. Set `maintenance_host` to one host name if multiple machines share a home directory. A blank value allows the current host to maintain the installation. Other participating nodes can check their own running Codex services. For a single host, leave the field blank.

`install.components` decides what `apply` installs. `updates.components` decides which **installed** tools to check. `updates.envpilot` adds the manager itself. Per-component values of `null` inherit the global settings. If you use global `auto_apply: true` but do not want nightly Git builds, keep `git` listed and set `updates.policies.git.auto_apply: false`.

```bash
envpilot config validate
envpilot preflight network
envpilot updates check
envpilot updates enable
envpilot doctor
```

Review any errors before enabling the schedule. Run `updates enable` once on the intended host. On Linux EnvPilot uses a user systemd timer if available, otherwise cron. macOS uses a launchd agent; Windows uses a scheduled task for the logged-in user. If you already have a cluster scheduler, use `envpilot updates tick` from that job instead of registering a second schedule.

The current scheduler wakes every minute to see what is due; an older hourly launcher may still be registered. Waking does not mean downloading every minute. The interval is elapsed time in days, not a day-of-month rule. New installations start at or after the window start and **before** its end. A build already running can finish after the end. A sleeping or disconnected host does not gain permission to install outside that window.

`updates.subscription.enabled` is an independent opt-in: when true it can replace a validated subscription in the Mihomo window even if software installation is off. `updates.models.enabled` controls catalog checks. Model failures wait for their own interval or a later upstream retry time. Most other failures retry after an hour unless a server or the policy requires waiting. See [update policy](UPDATES.md).

To pause scheduling without unregistering it, set `updates.enabled: false`. To remove EnvPilot's registration on this machine, run `envpilot updates disable`. Neither operation stops jobs already in progress or erases history. Keep external schedulers consistent with your choice.

### Reading an alert

EnvPilot tracks failures separately for each component, host and configuration. The default threshold is **three failed maintenance windows**. With a 03:00 window start, repeated failures at 03:10 and 04:10 count as one failed window. A window crossing midnight also counts once. A later successful observation clears the streak; for a failed install, merely discovering the same available release is not a repair.

`updates.notify: true` enables a one-time local reminder in the next supported interactive shell or an interactive `doctor`, `updates status` or `plan` invocation. Normal maintenance stays quiet. Recovery clears the active alert silently, and `updates notices` lets you look back. These are local notices, not email, chat messages or webhooks. An explicitly disabled notification setting survives an upgrade.

```bash
envpilot updates notices
envpilot updates status --json
envpilot updates history --days 30 --scope current
envpilot updates history --days 90 --component codex
envpilot doctor
```

| Field or result | How to read it |
| --- | --- |
| `scheduler.registration`, `last_trigger`, `last_outcome` | Was the job installed and did it actually wake? `idle` means no work was due. A stale or missing trigger requires a scheduler check. |
| `last_work`, `last_work_outcome` | The last scheduled attempt that had work to do. A later idle wake does not prove that work succeeded. |
| `last_attempt`, `last_success`, `last_applied` | Distinguish trying, completing a check and actually applying an update. Check the component row, even if the whole run failed. |
| `consecutive_failures`, `failed_windows`, `alert_active` | Attempt count, distinct failed windows and active alert state. A manual `updates check` does not add failed windows. Old attempt counts are not converted into invented windows. |
| `failure_code`, `error_code`, `retry_at`, `next_check` | Identify the failure, current result and next eligible retry. Do not loop on a rate limit. |
| `last_recovery` | Time of the successful observation that cleared the streak. |
| `blocked`, `deferred`, `unchanged` | A guarded transaction, a pending switch or no actual change. These do not represent a version upgrade. |
| `external`, `not_installed`, `other_host` | Use the original package manager, install the missing tool explicitly, or check the designated maintenance host. |

If the scheduler itself stops, it cannot record new failures. Check `scheduler.last_trigger` after the next expected wake. Manual `updates run` and `updates check` are useful for testing, but neither proves the system scheduler executed.

## Updating individual tools

### Git and standalone Python

On Linux and macOS, EnvPilot can reuse a suitable existing Git or Python. To explicitly install and prefer managed copies, put `prefer_managed: [git, python]` in the existing `shell` section. Run each preflight before committing machine time to a build:

```bash
envpilot preflight git
envpilot preflight python
envpilot install git
envpilot install python
envpilot apply-shell
```

Open a new terminal and run `type -a git python3` and `command -v git`. A managed Git normally resolves under `~/software/git/current/bin`. Check the standalone interpreter directly with `"$HOME/software/python/current/bin/python3" -I -c 'import ssl,sqlite3,zlib,sys; print(sys.executable)'`. Substitute your prefix if needed.

For later upgrades use `envpilot update git` or `envpilot update python`. Git needs working development tools on that machine; use `git.toolchain_bin`, `git.dependency_prefix` and `git.build_jobs` rather than editing generated cron scripts. Python verifies the release digest, permits relative interpreter links inside the installation, and tests the staged interpreter before switching. See [Git and Python](GIT-PYTHON.md) for offline archives and build diagnostics.

### Conda and Mamba

When `conda --version` works but `conda info --json` is slow, consider `conda.probe_mode: light`. Resolve any initial full-check failure first. Inspect `conda_probe` in `envpilot updates status --json` and transaction `diagnostics` in `envpilot updates history --component conda --scope current --json` separately.

Select the **installation root** with `conda.prefix` when multiple distributions exist. Set `conda.condarc_policy: preserve` to keep an existing `.condarc`. Before updating a shared or important base, check `conda info --base`, `conda list -n base --revisions`, `conda --version` and, if present, `mamba --version`. Record the relevant project locks and a known working base revision separately.

Use **one** interactive command at a time: `envpilot update conda` or `envpilot update mamba`. Review the solver's base transaction. To inspect without accepting it, explicitly answer `n` when asked to apply changes; do not use `--yes`. A successful update can include the companion manager. Recheck both versions before scheduling a second update. Automatic companion updates require both policies to allow installation, both to be due and both windows to be open.

A solver that exits successfully without selecting a newer target does not prove that you have the highest compatible version. `blocked` can indicate pins, unavailable candidates, removals, downgrades or changes to the Python series. Keep those guards until you have tested a separate copy of the environment. Actual solve, plugin and verification failures are reported independently. See [Conda and Mamba](CONDA-MAMBA.md).

### Codex and its running service

Use `envpilot install codex` for the initial installation. Use the tool's own login flow where applicable. `codex.model_context_window` and `codex.model_auto_compact_token_limit` initialize a new configuration; they do not rewrite an existing `config.toml` or grant capabilities to the model.

For a Unix host with a slow or shared home, `envpilot codex remote enable` sets up a node-local copy of the runtime and makes the target service ready. Keep the persistent `.codex` directory and its control directory intact. For a routine update on a host using the service:

```bash
envpilot codex remote status
envpilot update codex
envpilot codex remote status
envpilot codex remote verify
```

Compare the last checked upstream version, the persistent CLI, the selected local runtime and the control socket handshake. Run `envpilot updates check` to refresh the upstream observation. A stopped service stays stopped during a routine upgrade; use `remote ready` to bring it up when wanted. A running service switches when idle. If active or unknown tasks delay the switch (exit 75), wait and run `envpilot codex remote reconcile`, then verify again. An explicit `envpilot codex remote restart` can interrupt connected tasks. Use it only when that is acceptable, for example after changing the service's own configuration.

For a missing model:

```bash
envpilot codex models refresh
envpilot codex models status --json
```

Compare **provider** IDs with the **bundled** metadata and the **remote** service's `model/list`. A provider can publish an ID before the CLI has metadata for it. A hidden entry need not appear in the picker. A failed source retains its last successful list; check `last_success` before treating it as current. Updating the CLI refreshes its compiled catalog. The catalog check does not manufacture model metadata or add a local override. See [Codex authentication and service diagnostics](CODEX.md).

### Mihomo

Install with `envpilot install mihomo` after preparing the subscription reference. Then:

```bash
envpilot mihomo update-subscription
envpilot mihomo start
envpilot mihomo nodes
envpilot mihomo select
envpilot mihomo status
```

Pick a manual group and a node by number. Use `envpilot mihomo test "GROUP" "NODE"` to test an exact member without selecting it. `mihomo.group_order` changes menu order only. Valid choices are retained per host. A changed subscription can restart a running proxy. `envpilot update mihomo` updates the program itself.

Three separate network settings matter: `updates.network` controls maintenance traffic, `mihomo.subscription_network` controls subscription downloads, and shell proxy variables affect programs launched from that shell. A stopped proxy does not clear its parent shell's variables. With shell integration use `envpilot_proxy_on` and `envpilot_proxy_off` in Bash/zsh. If the host cannot download a subscription, transfer complete Clash YAML, protect it with `chmod 600`, then use `envpilot mihomo update-subscription --file "$HOME/subscription.yaml"`. See [Mihomo](MIHOMO.md).

### GitHub CLI and tmux

Use `envpilot update github` for the GitHub CLI and `envpilot update tmux` for the terminal multiplexer. Check with `gh --version` and `tmux -V`. Authentication belongs to `gh`; do not paste a GitHub token into the main configuration. See [GitHub CLI and tmux](GITHUB-TMUX.md).

## Upgrading EnvPilot

Run the following from the original account, using the same configuration as the scheduled job. Save any local fixes, including changes outside the repository, before upgrading.

```bash
envpilot version
envpilot snapshot
envpilot self-update
envpilot version
envpilot config validate
envpilot config migrate --preview
envpilot updates history --component envpilot
envpilot doctor
```

- **Git checkout:** `self-update` follows stable tags on its own `origin` and requires a clean checkout that can fast-forward. It avoids overwriting local changes. For a local patch branch, preserve the checkout and install the official package in a new directory.
- **Platform package:** the updater downloads from `install.release_source`, checks SHA-256 and switches to a version directory. Local source edits in an old package are not merged. After the previous updater finishes, `config validate` can complete deferred migration.
- **Older updater stuck on Git `-C` or `--sort`:** a historical cron launcher may select a different Git than your shell. If you have an existing working managed Git, try the one-time command below. Version 0.7.0 discovers the managed executable under `install.prefix` and does not require those Git options.
- **0.3.0, missing entrypoint, restricted downloads or modified source:** follow the [bridge and package upgrade instructions](UPGRADE.md). Do not run `git reset --hard` to bypass an update refusal. The [Linux field guide in Chinese](FIELD-CHECKS.zh-CN.md) covers retiring site patches and checking actual scheduled upgrades.

```bash
"$HOME/software/git/current/bin/git" --version &&
  PATH="$HOME/software/git/current/bin:$PATH" "$HOME/.local/bin/envpilot" self-update
```

If the migration preview still shows missing fields, run `envpilot config migrate --yes` to snapshot and add defaults. Existing values, including `updates.notify: false`, remain in force. If you previously customized the launcher with `BASH_ENV` or a special `PATH`, back it up. Move supported settings into YAML, test the equivalent setup and remove only the temporary workaround. Re-registering can replace a launcher. Keep independent site scripts and the old installation until a real scheduled update has succeeded.

## Troubleshooting by symptom

| Symptom | Next action |
| --- | --- |
| Command missing or wrong version | Check `type -a envpilot` and `cat "$HOME/.config/envpilot/command-root"` on Unix. Register the intended checkout/package with `bash envpilot.sh setup-command` there. A Git pull elsewhere will not change the registered package. |
| `E_UPDATE_DIRTY`, `E_UPDATE_DIVERGED`, `E_UPDATE_RELEASE` | Inspect `git status`, `git log -1` and stable tag provenance in the registered checkout. Preserve edits and local tags. Use a separate verified package if necessary. |
| Checks succeed but nothing installs | Check `updates.enabled`, `auto_apply`, per-component overrides, timezone, maintenance host, `next_check` and actual scheduler registration. `updates check` never installs. |
| `last_trigger` missing or stale | Check `systemctl --user status envpilot-updates.timer` or the EnvPilot block in `crontab -l`. Check the actual maintenance node and account. Repair missing registration with `updates enable`. |
| HTTP 504, downloads fail only overnight | Compare `envpilot preflight network` with the scheduled network report. With `updates.network: proxy`, ensure the local proxy is already up. A release lookup can succeed while downloading a large asset fails. |
| `sys/random.h` missing or a dependency's `archive.h` is used | Run `envpilot preflight git`. Check the compiler and OpenSSL headers; inspect site-specific compiler flags and dependency prefixes. |
| Python link, permission or checksum error | Run `envpilot preflight python`; verify target OS, architecture, filesystem and the matching upstream digest. Do not bypass the check. |
| Conda probe timeout or `E_CONDA_PLUGIN` | Check the selected base. Inspect `conda info --json` and stderr even on exit 0. A slow startup, a broken plugin and a blocked solve have different remedies. Do not delete package metadata by guesswork. |
| Codex package updated but the service still reports an older version | On the connected node compare `remote status`, then `remote verify`. Reconcile when idle. Check home, socket and ownership if discovery fails. Avoid killing unrelated Codex processes. |
| Only model discovery returns 401 | Review the selected provider's `env_key` and its protected value. With `requires_openai_auth = true` and no `env_key`, custom provider `base_url` must match EnvPilot's `codex.base_url` exactly for the default key. ChatGPT session tokens are not forwarded. |
| A check still reports failure after a manual fix | Check the component and `retry_at`. After the limit expires, run `envpilot updates check` and inspect that row. Model refresh alone updates its catalog cache; the maintenance report needs a new observation. |
| `E_UPDATE_BUSY` | Another install or update holds the lock. Let it finish; avoid launching parallel repair jobs. |
| `E_UPDATE_CONFIG_INVALID` | Use `envpilot config validate` to locate the bad setting. If needed, preview a known valid snapshot. `updates status --json` may show saved results while returning a nonzero exit code. |

For support, share the version, OS/architecture, component, error code, timestamps, desired behavior and redacted before/after versions. Remove usernames, hostnames, private URLs, tokens and paths. Do not attach whole snapshots, subscription files, private installation logs or `auth.json`.

## Recovery

| Situation | Procedure |
| --- | --- |
| An installation or manual update was interrupted | On the same node and configuration, run `envpilot resume` to continue saved stages. For an operation started before 0.6.0, repeat the original command. |
| You want to abandon the pending operation | `envpilot reset` clears the saved continuation record. It does not uninstall tools. |
| The shell integration is unwanted | Run `envpilot shell remove` and open a fresh terminal. Preserve user customizations. |
| A configuration change broke the installation | Pause relevant scheduling. Preview a known good snapshot using the original account, directory and configuration path. Restore only after reviewing what will be replaced or removed. |
| A base package transaction broke a workload | Review Conda revisions and the project's own backup or lockfile. File restoration alone cannot reverse these changes. |

For the latest managed snapshot, first run:

```bash
envpilot restore --preview
```

If the preview is correct, run `envpilot restore`, then `envpilot config validate` and `envpilot doctor`. To select an earlier snapshot, pass its directory to **both** commands: `envpilot restore /path/to/snapshot --preview`, then `envpilot restore /path/to/snapshot`. A damaged current YAML can be recovered this way. Verify that the registered installation directory still exists. File snapshots do not rewind a Git checkout, rebuild deleted release directories or restore external package transactions. Review registration before resuming the schedule.

## Moving to a new machine

```bash
envpilot config export --portable > envpilot-preferences.yaml
envpilot config export --codex-preferences > codex-preferences.toml
```

Review the exports before transferring them. Merge preferences into the destination's existing settings if present. Choose local paths, architecture, ports, maintenance host and protected references on the new machine. Run `envpilot preflight`, `envpilot config validate`, `envpilot plan` and then the relevant setup commands. Register scheduling only where intended. See [moving hosts](HOSTS.md).
