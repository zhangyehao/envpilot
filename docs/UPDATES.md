# Updates and history

[简体中文](UPDATES.zh-CN.md) · [Complete configuration](../examples/config.example.en.yaml)

## Choose an operation

- `envpilot update COMPONENT` updates immediately using that component's installation/compatibility rules. `all` traverses every component and may install missing tools; scheduled updates do not.
- `envpilot self-update` updates envpilot, its helper, entrypoint and copied managers immediately.
- `envpilot updates run` executes the due policy. The default check interval is 3 days. Installation requires `auto_apply: true` and an open maintenance window. `updates check` forces a check without installing.

Choose checks or nightly installations at first `envpilot init`. Unattended setup accepts `envpilot init --policy check` or `envpilot init --policy nightly`. Save the configuration, then use `envpilot setup-command` and `envpilot updates enable` to register the system timer.

Active Codex work defers the switch. The scheduler retries in the installation window and verifies the listening server. Use `envpilot codex remote status` for the last observed upstream version and the local instance.

## Policy and installation window

```yaml
updates:
  notify: true
  alert_after_windows: 3
  enabled: true
  interval_days: 3
  auto_apply: true
  components: [mihomo, git, python, conda, mamba, codex, github, tmux]
  envpilot: true
  window_start: "03:00"
  window_end: "05:00"
  timezone: Local
  maintenance_host: "login02"
  policies:
    codex: {interval_days: 1, auto_apply: true, window_start: "03:00", window_end: "05:00"}
    conda: {auto_apply: false}
    mamba: {auto_apply: false}
  subscription: {enabled: true, interval_days: 3}
  models: {enabled: true, interval_days: 1}
```

Defaults are `auto_apply: false` and `timezone: Local`. Specify an IANA zone such as `Asia/Shanghai` when the intended zone differs from the server's. Start is inclusive; end is exclusive. Cross-midnight windows are supported. Each component must start inside the window; work already started may finish afterward. Manual updates ignore the window.

Under `policies`, an omitted or null field inherits the global value. Set an explicit `false` to check a component without automatic installation. All components and envpilot support overrides. The example checks Codex daily and allows nightly installation. Conda and Mamba only check. On shared homes, set `maintenance_host` to the short name or FQDN of the host responsible for shared installations and subscriptions. Other nodes can check releases and verify their own Codex instance. The empty default allows the current host to maintain its installation.

Opt in to `subscription.enabled` to run `envpilot mihomo update-subscription` at the specified interval during the Mihomo window. It uses the saved file or environment reference, validates the download and restores valid selections. Keep the URL in the protected reference, outside the policy. Subscription refresh can be enabled independently of automatic package installation. A manual `updates check` does not replace subscriptions. Model checks default to every three days for an installed Codex. Inspect individual catalog sources with `envpilot codex models status`.

After an automatic Codex upgrade or service switch, the scheduled models task handles one refresh, respecting existing backoff and rate limits. Disabling `updates.models.enabled` also skips implicit checks after manual upgrades. Explicit `envpilot codex models refresh` remains available. For [light Conda checks and diagnostic stages](CONDA-MAMBA.md), compare current probes with transaction history separately.

Intervals are 1–365 elapsed days, not day-of-month cron expressions. Failures defer retries by an hour; pending installations wait for an allowed window. A machine that was offline does not install at the wrong time on resuming. Time-zone data is included in the helper.

## Register scheduling

```bash
envpilot config validate
envpilot updates check
envpilot updates enable
envpilot updates status
envpilot updates disable
```

New registrations wake each minute to accommodate short maintenance windows. YAML and persisted state determine which components are due. Run `envpilot updates enable` to update an existing hourly registration.

| Platform | Backend |
| --- | --- |
| Linux | systemd user timer when available, otherwise the user's crontab |
| macOS | launchd agent for the logged-in user |
| Windows | Task Scheduler under the current logged-in user, without storing a password |

Cron must be running. A systemd user instance surviving logout depends on the host's linger policy. A custom cluster scheduler can invoke `envpilot updates tick` to record its actual trigger time separately from manual `updates run` or `updates check`.

`envpilot doctor` shows global and component policies, the live scheduler registration, last scheduled trigger and outcome, the next installation window, and the most recent successful check and installation per component. Register an absent job with `envpilot updates enable`. If a registered job has never fired or last fired over two hours ago, check the system scheduler and login node. Component failures retain their error codes alongside successful results from the same run. Use `envpilot doctor --json` for monitoring.

One update task is registered per user. Repeating `enable --config PATH` selects another config; editing its contents requires no re-registration. `updates.enabled: false` pauses execution; `updates disable` removes scheduling and preserves history. Re-register after moving the home or command entrypoint.

### When a saved policy takes effect

With global `updates.auto_apply: true`, set `updates.policies.git.auto_apply` to `false` and leave `git` in `updates.components` to keep checking Git and reserve installation for a manual `envpilot update git`. Saving and closing the editor opened by `envpilot config edit` validates the file and reports the changed effective fields and component policies. After editing the same file directly, use `envpilot config validate` for validation and `envpilot doctor` for the current policy and live scheduler registration.

The standard job wakes every minute. Legacy hourly jobs keep their existing cadence. Each wake reads the saved YAML. Starting with 0.5.1, maintenance also rechecks it at each due check and before automatic installations or subscription replacement. An edit that changes effective settings lets a running build finish and leaves queued work for the next wake. Invalid YAML blocks new maintenance operations until corrected. Register with `updates enable` on first setup, when selecting a different config file, or when repairing scheduler registration.

Maintenance gets additional executable directories from the current `shell.paths` and can use the toolchain and dependency locations configured under `git`. When re-registration replaces a different launcher, its previous contents are saved alongside it as `run.sh.previous-*` or `run.ps1.previous-*` for reviewing site-specific customizations.

## Components and compatibility

Only already-installed components listed in `updates.components` are maintained. Managed Git/Python, Mihomo, GitHub CLI and tmux, plus existing Conda/Mamba and Codex, retain their installation methods. External/system installations are marked `external` and remain with their original package manager.

Git/tmux resolve upstream stable releases; managed Python selects a platform-matching stable asset. Conda/Mamba must satisfy the channels, dependencies and pins of their own base. `unchanged` (formerly `compatible`) does not imply the highest compatible version. `blocked` identifies a solver or safety constraint requiring review; see [Conda and Mamba](CONDA-MAMBA.md). Development/prerelease builds are not automatically downgraded. Install new tools explicitly.

Install/update commands share a kernel lock. Concurrent writers receive `E_UPDATE_BUSY`; crashes release the lock. Git self-update rejects edits/divergence. Package upgrades verify SHA-256. On shared homes, set updates.maintenance_host and register scheduling on that host for shared installation updates. Other nodes can register their own schedules for local Codex verification. Launchers and check state are scoped to each node.

## Last 30 days of updates

```bash
envpilot updates history
envpilot updates history --days 90
envpilot updates history --days 30 --component git
envpilot updates history --component codex --json
envpilot updates history --component subscription
envpilot updates status --json
```

PowerShell: `-Days 90 -HistoryComponent codex -Json`. History includes manual and automatic installation/update time, component, previous/resulting version and outcome. Failures remain visible; unchanged versions are `unchanged`. Interrupted attempts remain `in_progress`. Unknown versions display `?`.

Each operation has a separate record under `~/.config/envpilot/updates/history/`; 30 days is the query default, not retention. Recording begins with 0.4.4 and cannot reconstruct unrecorded older operations. Checks alone are not installation history. Updates made outside envpilot are not recorded.

`updates status` reports results and the next due time. Automatic installer logs are protected at `updates/install.log`, rotated before a subsequent install once larger than 2 MiB. Structured status/history contain versions and stable error codes, never credentials, subscription URLs or raw errors.

### Scheduled network and failure diagnostics

Set `updates.network` to `inherit` (default, use the launching process's environment), `direct` (direct connections for update checks and children), or `proxy` (the local Mihomo HTTP proxy configured by `mihomo.proxy_port`). `ENVPILOT_UPDATE_NETWORK` overrides this field. Maintenance network checks do not start the proxy. Subscription downloads continue to use `mihomo.subscription_network`.

```bash
envpilot preflight network --json
envpilot doctor
envpilot updates status --json
envpilot updates history --scope current --host current
envpilot updates notices
```

The preflight checks GitHub API, npm and the selected Gitee release endpoints from the invoking process using the configured route. With `inherit`, a login shell can have different proxy settings from the scheduler. In `doctor`, look for “Scheduled network” to inspect observations actually made by the scheduler, their routes, time and results. Unused sources have no observations. Rate-limit retry times persist across wakes and forced checks. The Gitee source can resolve a published stable tag through the public latest-release redirect and fetch named attachments when the API is unavailable. SHA-256 verification still applies.

## When alerts fire

`updates.alert_after_windows` defaults to `3` (1–365). Count separately by node, configuration and component. Each maintenance day begins at the component's local window start, even across midnight. Scheduled work and `updates run` count once per failed window, regardless of retries. Idle wakes and forced `updates check` failures do not count. Three failed attempts spaced three days apart are three windows, not three consecutive calendar days. Model retries respect their own interval and any later rate limit.

With `notify: true`, the next interactive shell startup, `doctor`, `updates status` or `plan` displays an active alert once. Recovery clears it silently. Finding an available version after an installation failure is not a recovery. **Existing `notify: false` is preserved**; change it to `true` to opt in. `updates notices` reads the last 64 local events without acknowledging them. No email is sent. Inspect `failed_windows`, `alert_active`, `failure_code` and `last_recovery` in `updates status --json`. Pre-upgrade attempt counts are not converted into windows.

An idle wake does not replace the last work result. Invalid YAML records `E_UPDATE_CONFIG_INVALID` separately without waiting for three windows. `updates status --json` prints persisted diagnostics and exits unsuccessfully. If the scheduler never wakes, inspect registration and the last trigger with `doctor`.

History defaults to all records. `--scope current` filters the current node/config, while `--host HOSTNAME` selects a particular node across configurations. PowerShell accepts `-HistoryScope current -HistoryHost current`. New records include the hostname and config path. Older records matching the current scope can be associated with this host. A malformed record is reported by filename on stderr and healthy records remain available.
