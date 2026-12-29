# Configuration

[简体中文](CONFIG.zh-CN.md) · [User guide](USER-GUIDE.md) · [Field troubleshooting (Chinese)](FIELD-CHECKS.zh-CN.md) · [Annotated example](../examples/config.example.en.yaml)

Run `envpilot init --lang en`, then `envpilot config edit`. Init never overwrites an existing file. `config validate` checks syntax and values; `config show` reports effective settings and their sources. Fields without a source entry use defaults.

The default file is `~/.config/envpilot/config.yaml`. `ENVPILOT_CONFIG_DIR` changes the configuration directory; `--config PATH` selects a file for the current invocation.

Precedence is explicit arguments, declared environment overrides, YAML, then defaults. If a saved edit appears ineffective, inspect the sources in `envpilot config show`, the command resolved by `type -a envpilot` (PowerShell: `Get-Command envpilot -All`) and scheduler registration in `envpilot doctor`. The Bash launcher's `~/.config/envpilot/command-root` records the program directory, separate from the YAML path.

## When edits take effect

| Edited settings | Next step |
| --- | --- |
| `updates` | The next scheduler wake reads edits to the same file. Run `envpilot updates enable` to register, repair or change the configuration path. |
| `install`, Git build or Conda options | Review `envpilot plan` before `envpilot apply`, or use `envpilot install COMPONENT`. |
| `shell` | Run `envpilot apply-shell` and open a new terminal. Use `envpilot shell remove` to remove existing loaders. |
| `mihomo.group_order`, subscription | The next `nodes` / `select` uses the new order. Run `envpilot mihomo update-subscription` or wait for an enabled scheduled refresh. |
| Model check endpoint or credential reference | Run `envpilot codex models refresh`, then `envpilot codex models status --json`. Existing Codex settings still come from its `config.toml`. |

## Installation, shell and services

| Setting | Meaning/default |
| --- | --- |
| `version` | Configuration format, currently `1`. |
| `language` | `auto`, `en`, or `zh-CN`. |
| `install.components` | Components to install; initially empty. |
| `install.mode` | `online` or `offline`. |
| `install.prefix` | User-space location, initially `~/software`. |
| `install.release_source` | `github` or `gitee`. |
| `git.dependency_prefix` | Prefix for libcurl, OpenSSL and iconv when building Git, e.g. `~/anaconda3`; empty for detection. |
| `git.toolchain_bin` | Directory containing the compiler and make. Empty uses PATH. Applies to manual and scheduled builds. |
| `git.build_jobs` | `0` uses default parallelism. A positive integer limits parallel builds on shared hosts. |
| `shell.enabled` | Install shell integration; true. |
| `shell.conda` | Initialize Conda without activating base; false. |
| `shell.modules` | Modules to load in interactive shells. |
| `shell.auto_start_proxy` | Prepare a configured Mihomo runtime; false. |
| `shell.auto_enable_proxy` | Export proxy variables after readiness; false. |
| `shell.load_secrets` | Load protected variables in the shell; false. |
| `shell.history_sync` | Bash history synchronization; false. |
| `shell.legacy_aliases` | Add unclaimed compatibility names; false. |
| `shell.legacy_local` | Load the previous interactive `shell.local`; preserved during migration. |
| `shell.paths` | Additional paths, appended to preserve existing command priority. |
| `shell.prefer_managed` | Default `[]`. On Linux/macOS, choose `git` and/or `python` to prefer managed copies when present. |
| `mihomo.proxy_port/api_port` | 42290/60290; distinct integers between 1 and 65535. |
| `mihomo.socks` | Export a SOCKS proxy; false. |
| `mihomo.group_order` | Group display priority as a list of nonblank, unique names; default `[]`. For example, `["烟火云"]` puts that group first. Remaining groups sort by name; absent names are ignored. |
| `mihomo.subscription.file/env` | Subscription file or environment reference, not both. |
| `mihomo.subscription_network` | Subscription download route: `auto` (default; direct, then proxy on failure), `direct` or `proxy`; override with `--network`. |
| `conda.distribution` | `miniconda` or `anaconda`. |
| `conda.prefix` | Optional existing Conda location. |
| `conda.probe_mode` | `full` (default) verifies plugins on each check. `light` reuses a recent successful result for an unchanged base. |
| `conda.full_probe_interval_days` | 1–365 days, default 7. In light mode, verify plugins again on the next check after expiry. |
| `conda.condarc_policy` | `preserve` keeps the existing `.condarc` by default. `template` applies the template after a diff preview. [Compatibility checks](CONDA-MAMBA.md) |
| `codex.remote` | Apply node-local Codex integration; false. |
| `codex.home` | `~/.codex`. |
| `codex.runtime` | Optional node-local cache location. |
| `codex.ready_timeout` | Readiness timeout, 60 seconds; range 1–600. |
| `codex.model_context_window` | Context window for a new `config.toml`, default 512000 tokens. |
| `codex.model_auto_compact_token_limit` | Auto-compaction threshold for a new configuration, default 450000; positive and below the context window. |
| `codex.base_url` | Provider URL for a new Codex config. Also confirms the intended recipient of the default API key during model checks. Existing `config.toml` is preserved. |
| `codex.api_key.file/env` | API-key file or environment reference. |
| `secrets.file` | Assignment-only protected environment file, initially `~/.config/secrets/api.env`. |
| `env` | Ordinary environment variables; sensitive names must use protected references. |

Unknown or duplicate YAML fields, multiple documents and invalid ports are rejected. YAML is never executed as shell code. Apply changes and reload the profile after editing shell settings; shells read generated configuration rather than invoking a YAML parser during startup.

On Unix, protected files must belong to the current user and use mode 600 or 400. Windows uses filesystem ACLs. Keep credentials out of ordinary URLs and `env` entries. Configuration previews show references rather than their contents.

```bash
envpilot plan
envpilot apply --yes --non-interactive
envpilot run -- python3 --version
```

Non-interactive mode never waits for input. Optional fallback installation methods are not automatically accepted. Third-party installer output remains in its original language.

## Upgrade an existing configuration

`init` writes all editable fields and their documentation to the main YAML. Self-update snapshots the file before filling gaps. When upgrading an older package, let the old program finish recording the upgrade, then run the new `envpilot config validate` on the same host to finish migration. After pulling source manually, run `envpilot apply-shell` for the same migration. To preview and apply it separately:

```bash
envpilot config migrate --preview
envpilot config migrate --yes
envpilot config validate
```

The preview lists missing keys, effective values and sources. A per-component override that inherits a global value is written as `null`. Environment overrides remain transient. Existing comments, subscription references and ports are retained. Repeating migration leaves the file intact. PowerShell also accepts `-Preview` and `-Yes`.

## Complete examples, updates and command priority

[English example](../examples/config.example.en.yaml) and [中文样例](../examples/config.example.zh-CN.yaml) cover every setting and choice. Merge selected fields rather than overwriting existing user settings.

Set `shell.prefer_managed: [git, python]` to prefer installed managed tools in ordinary shells. Default `[]` preserves existing priority. Run `envpilot apply-shell`, open a new shell, then inspect `command -v git` / `command -v python3`. User functions/aliases and activated Conda/venv Python remain intact.

### Scheduled update fields

All keys below belong under the existing `updates:` section. **Migration preserves an existing `notify: false`**. Set it to `true` for repeated failure alerts.

| Key | Default and effect |
| --- | --- |
| `enabled` | `true`. Set `false` to pause maintenance while keeping registration and history. |
| `network` | `inherit` uses the scheduler environment, `direct` goes directly, `proxy` uses local Mihomo. Subscriptions have separate routing. |
| `components` | `[mihomo, git, python, conda, mamba, codex, github, tmux]`. Maintain installed components. External installations remain with their original package manager. |
| `envpilot` | `true` includes EnvPilot itself. Automatic installation also needs an effective `auto_apply: true`. |
| `interval_days` | `3`, range 1–365. Interval after success. Most failures wait at least an hour before retrying; rate limits can delay retries. |
| `auto_apply` | `false` checks only. Set `true` to allow installation in the window. |
| `window_start`, `window_end` | `"03:00"` inclusive to `"05:00"` exclusive. May cross midnight. Manual updates run immediately. |
| `timezone` | `Local` uses the host zone. Use `Asia/Shanghai` for Beijing time. |
| `maintenance_host` | `""` permits local maintenance. On a shared home use the short or fully qualified name of the host responsible for writes. |
| `policies.<component>` | Each component and `envpilot` may override `interval_days`, `auto_apply`, `window_start`, `window_end`. Each defaults to `null` to inherit. |
| `subscription.enabled`, `subscription.interval_days` | `false`, `3` days. Opt in to refresh in the Mihomo window independently of software installation. |
| `models.enabled`, `models.interval_days` | `true`, `3` days. Refresh catalogs for installed Codex. Failures use this interval too, subject to longer rate limits. |
| `notify`, `alert_after_windows` | New configurations: `true`, `3` windows (1–365). Show once on the next integrated interactive shell startup or interactive `doctor`, `updates status` or `plan`. |

Counts are independent per host, configuration and component. The window start marks each maintenance day. Retries count once per window. Idle wakes, manual checks, compatibility blocks and activity deferrals do not add windows. Finding a newer version alone does not clear an installation failure. Recovery clears an alert automatically. Use `envpilot updates notices` for local alerts and recoveries, or `envpilot updates status --json` for `failed_windows`, `alert_active` and `last_recovery`. See [updates and history](UPDATES.md).

### Environment overrides

- Installation: `ENVPILOT_LANG`, `ENVPILOT_MODE`, `ENVPILOT_PREFIX`, `ENVPILOT_RELEASE_SOURCE`, `ENVPILOT_UPDATE_NETWORK`.
- Git / Conda: `ENVPILOT_GIT_DEPENDENCY_PREFIX`, `ENVPILOT_GIT_TOOLCHAIN_BIN`, `ENVPILOT_GIT_BUILD_JOBS`, `ENVPILOT_CONDA_DISTRIBUTION`, `ENVPILOT_CONDA_CONDARC_POLICY`.
- Codex: `CODEX_HOME`, `ENVPILOT_CODEX_RUNTIME_DIR`, `ENVPILOT_CODEX_REMOTE_READY_TIMEOUT`, `ENVPILOT_CODEX_BASE_URL`, `ENVPILOT_CODEX_SECRETS_FILE` (sets `secrets.file`).
- Mihomo: `MIHOMO_PROXY_PORT`, `MIHOMO_API_PORT`, `ENVPILOT_SUBSCRIPTION_NETWORK`.

### Where credentials and subscriptions go

```bash
install -d -m 700 "$HOME/.config/secrets" "$HOME/.config/mihomo"
(umask 077; touch "$HOME/.config/secrets/api.env" "$HOME/.config/mihomo/subscription.url")
chmod 600 "$HOME/.config/secrets/api.env" "$HOME/.config/mihomo/subscription.url"
${EDITOR:-vi} "$HOME/.config/secrets/api.env"
${EDITOR:-vi} "$HOME/.config/mihomo/subscription.url"
```

Put `OPENAI_API_KEY='your-real-key'` inside `api.env`; put just the actual subscription URL on one line inside `subscription.url`. Keep only references in YAML: `secrets.file`, `mihomo.subscription.file`, and `codex.api_key.env: OPENAI_API_KEY`. Codex does not require globally enabling `shell.load_secrets`.

Model checks use the provider selected by the default profile in `$CODEX_HOME/config.toml`. Explicit `env_key` takes priority. If a custom provider only sets `requires_openai_auth = true`, confirm its `base_url` by matching `codex.base_url` exactly, including path and trailing slash. A mismatch reports `provider_auth_endpoint_mismatch` and withholds the default key. Providers without authentication settings are queried anonymously. Only the default variable can fall back to a dedicated API key in protected `auth.json`; checks do not forward ChatGPT sessions or run credential helpers. Each source has its own `last_success`; a failed check can still display cached entries. [Catalog and credential troubleshooting](CODEX.md)

Alternatively set `codex.api_key.file: ~/.config/secrets/codex.key`, containing just the key, and clear `codex.api_key.env`. For a subscription environment reference, set `mihomo.subscription.env: MIHOMO_SUBSCRIPTION_URL` and clear `file`. Scheduled tasks do not inherit variables temporarily exported by an interactive terminal; protected file references are recommended. `secrets` supports only an assignment file, never executable shell content. On Windows, protect the same referenced files using user ACLs.

`mihomo.subscription_network` controls subscription downloads only, not networking for the whole shell or every tool. Override it with `ENVPILOT_SUBSCRIPTION_NETWORK` or `--network` (PowerShell: `-Network`). Stopping Mihomo leaves existing proxy variables in the calling shell; `--network direct` ignores them. Use `envpilot mihomo update-subscription --file PATH` (PowerShell: `-SubscriptionFile PATH`) for offline import without configuring another URL. On Unix, the input must belong to the current user with mode 600/400; first run `chmod 600 PATH`.

Use `envpilot mihomo select` to choose a node. Actual selections are saved per host under the configuration directory's `mihomo-selections/`. Removed or renamed choices prompt you to select again.

### Show frequently used groups first

Since 0.4.7, merge this field into the existing `mihomo` section to show “烟火云” first in the `nodes` group list and `select` group menu:

```yaml
mihomo:
  group_order: ["烟火云"]
```

`group_order` is an ordered list of complete group names, defaulting to `[]`. Names must be nonblank and unique, matching the group's case and spacing exactly. Existing eligible groups appear in the configured order, followed by remaining groups sorted by name. Names absent from the subscription are ignored until they appear. `select` continues to offer only manually selectable groups. Changes take effect on the next command after saving YAML, without `apply` or a Mihomo restart.

Only group display order changes. Node order within groups, saved node selections, subscription configuration and proxy routing remain intact. See [Mihomo](MIHOMO.md).
