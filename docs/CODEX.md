# Codex

[简体中文](CODEX.zh-CN.md)

## Complete runtime packages (0.4.3)

Versions 0.4.0–0.4.2 flattened selected top-level package files into `bin/`, omitting the nested code-mode host, PATH helpers and resources. Version 0.3.0 copied the selected `bin/` directory and retained sibling executables, but did not guarantee resources alongside that directory. A successful main-binary probe or app-server handshake does not establish package completeness.

Version 0.4.3 reads `codex-package.json`, retains the entire package tree, permissions and internal links, and fingerprints all assets. It activates only a fully copied, verified generation. Resource-only updates and missing/corrupt cache files invalidate the cache; incomplete sources cannot replace the working generation. npm vendor packages retain their platform tree; arbitrary PATH directories are not copied wholesale.

```bash
envpilot codex remote enable
envpilot codex remote verify  # Read-only comparison of all package assets.
envpilot codex remote repair  # Rebuild and restart.
```

Each generation records `.runtime-manifest.json` and a full content fingerprint. User configuration, model-catalog JSON, authentication and sessions remain in persistent CODEX_HOME. File completeness and host compatibility are separate: the musl main binary may bundle helpers with newer glibc requirements (for example, zsh in 0.156.0). Do not replace system glibc to work around this.

## Model discovery and refresh

Leave `model_catalog_json` unset by default. Codex and the selected provider should own model discovery; downloaded caches and bundled metadata are fallbacks, not a reason to fabricate model capabilities to fill the picker.

The bundled catalog is compiled into the Codex executable; updating Codex refreshes it. Run `envpilot update codex`, then check `codex --version`. A previously running target service switches to the updated complete runtime when its tasks are idle. Deleting caches or restarting the old executable does not change its bundled catalog. For example, the official 0.156.1 update adds GPT-6 Sol/Luna without a local catalog override.

In Codex 0.156.0, API-key discovery is gated by `features.api_key_model_discovery` (disabled by default). Custom providers also need a Codex-native catalog endpoint configured as `model_providers.<id>.model_catalog_url`. A standard OpenAI-compatible `/v1/models` response containing IDs is not interchangeable with the rich Codex catalog. Verify provider routing, authentication, response format and cache state before claiming upstream refresh works.

## Optional: fixed custom model catalogs

Use this only when the user explicitly wants a local, static catalog. It replaces dynamic discovery and is not a solution for automatic upstream refresh. envpilot does not create or enable this override by default.

A JSON file in CODEX_HOME is not loaded automatically. Set the actual absolute path at the top level of `config.toml`, before any `[section]`:

```toml
model_catalog_json = "/actual/home/.codex/models.json"
```

Restart the app-server after changes. Entries marked `visibility: "hide"` remain hidden by default; `model/list` with `includeHidden: true` includes them. A listed model still requires provider-side support. See the official [configuration reference](https://developers.openai.com/codex/config-reference/) and [app-server protocol](https://developers.openai.com/codex/app-server/).

```bash
envpilot install codex
envpilot update codex
envpilot codex remote enable
envpilot codex remote status
envpilot codex remote restart
envpilot codex remote stop
envpilot codex remote enable
```

Linux/macOS default to the official non-interactive standalone installer. Existing installation methods are preserved, standalone takes precedence when npm also exists, and a slow shared-filesystem version probe is not treated as a missing executable. Existing configuration and authentication remain user-owned.

Remote lifecycle operations identify the current user's instance on this node for the selected control socket, including Desktop/SSH instances. Missing PID files do not prevent discovery. Process identity is checked before signaling; unidentified owners and other Codex homes are preserved.

Version 0.4.1 resolves the control socket symlink used by Codex 0.156.0, including node-local targets under `/tmp/codex-daemon-UID/`. If 0.4.0 reports a running process as not ready, follow the [upgrade commands](UPGRADE.md), then run `envpilot codex remote enable`. A manual kill is unnecessary. Keep the control directory persistent; the socket file inside it may be a Codex-managed symlink. Upstream warnings about unrecognized configuration settings do not themselves indicate startup failure; envpilot preserves user configuration.

Restart verifies a new process, its runtime generation and a JSON-RPC handshake. Ready can reuse a healthy matching generation. Repair rebuilds the runtime. Updating Codex restarts a previously running service; stopped services remain stopped. Active requests may be interrupted, while persistent credentials, configuration and sessions are retained.

The 0.154.0 native daemon interface requires a fixed standalone installation path. envpilot checks both capabilities and layout; it directly starts a verified node-local runtime when native start cannot launch that target. Only reconstructible binaries and required helpers belong in the node-local cache. Persistent control state stays under CODEX_HOME.

Version 0.4.2 also handles Desktop/SSH reconnects that start a replacement during restart. It rediscovers the socket owner and verifies the user, Codex home, runtime files and protocol version before accepting a new PID. Product names with spaces, such as `Codex Desktop/0.156.0`, are supported. Unidentified owners and other homes remain protected. If a supervisor keeps reviving the service during stop, the command reports failure instead of claiming the service is stopped.

Use YAML secret references for OPENAI_API_KEY; do not paste credentials into scripts, logs or repository files. Native login remains available through `codex login`. See [configuration](CONFIG.md) and [recovery](UPGRADE.md).


## Model catalogs and idle upgrades

```bash
envpilot codex models refresh
envpilot codex models status
envpilot codex models status --json
envpilot codex remote status
envpilot codex remote verify
envpilot codex remote reconcile
```

Since 0.6.0 the provider catalog reader follows `has_more` with `last_id` using the `after` parameter, and `next_cursor` using `cursor`. It combines and deduplicates complete pages from the configured endpoint. A failed page, repeated cursor or unavailable continuation keeps the previous successful catalog.

Scheduled Codex checks also detect upgrades made by an external installer. When automatic installation is enabled, an idle running server switches to the persistent CLI during the configured window. On shared homes, only the maintenance host updates the persistent installation. Each participating node checks its own serving process and can switch it when its control socket belongs to that node. Deliberately stopped services stay stopped.

Refresh reads the default provider selected by `$CODEX_HOME/config.toml` and requests model IDs from its `base_url/models`. It also runs `codex debug models --bundled` and pages the selected app-server's `model/list` with hidden entries included. Each source records its own status and last successful observation. A failed check retains the last successful list. A repeat observation with the same results is silent. Status reads the saved observation for this host and Codex home. A provider may list an ID before the CLI offers matching metadata. The control socket column shows the actual service catalog when Desktop uses a different launch profile. Configure scheduled checks under `updates.models`. No model catalog override is created.

Since 0.8.0, after an automatic upgrade or a scheduled runtime switch, a single models task owns the refresh. Failed checks still respect their retry schedule. A manual `envpilot update codex` also attempts a refresh after an upgrade. Both paths honor `updates.models.enabled` and the provider's `retry_at`: disabling checks prevents implicit refreshes, and a rate limit suppresses requests to that provider. The explicit `envpilot codex models refresh` command retries immediately, so wait for the limit to expire before running it.

### Manual access works but scheduled model checks fail

Since 0.7.0, a provider selected by the default `profile` in `config.toml` takes precedence over the top-level `model_provider`. Run `envpilot codex models refresh`, then `envpilot codex models status --json` (`-Json` for the PowerShell entry point). Compare `checked_at` with each source's `status` and `last_success`. After a failure the IDs describe the last successful check. Repeated failures still return exit code 4 from `refresh`, even when silent.

| Provider status | Next step |
| --- | --- |
| `credential_unavailable` / `credential_unreadable` | Check the variable named by `env_key` under `[model_providers.ID]`. Cron may lack interactive shell variables. Use an assignment in `secrets.file` (default `~/.config/secrets/api.env`; on Unix, user-owned with mode `600` or `400`). Global `shell.load_secrets` is unnecessary. |
| `provider_auth_endpoint_mismatch` | A custom provider has `requires_openai_auth = true` but no `env_key`. Verify the destination. Set `env_key` explicitly or match EnvPilot's `codex.base_url` to the provider's exact `base_url`, including path and trailing slash. No default key is sent before this check passes. |
| `http_401` / `http_403` | For 401, check the selected API key. For 403, check account access to `/models`. Chat and catalog endpoints can have different permissions. |
| `http_429` | Wait for the provider's rate limit to reset. Check `retry_at` when available. |
| `chatgpt_session_only` / `provider_auth_unsupported` | ChatGPT-only sessions skip the default OpenAI API-key lookup. Catalog checks do not run external credential helpers or use gateway OAuth. Check the bundled catalog and `model/list` independently. |

If the selected provider already specifies `experimental_bearer_token` in `config.toml` without `env_key`, `auth` or `gateway_oauth`, EnvPilot uses that token for `/models` only when `codex.base_url` exactly matches the provider's `base_url`, including the path and trailing slash. On Unix, the file must belong to the current user and have mode `600` or `400`. A mismatched endpoint or unsafe permissions prevent the request. An explicit `env_key` never falls back to the token, even if the variable is missing.

An explicit `env_key` takes precedence. For `OPENAI_API_KEY`, `codex.api_key.file` selects a protected key-only file, or `codex.api_key.env` names a variable. Variable lookup checks the process environment, then `secrets.file`. Only the default variable can fall back to the dedicated API key in `$CODEX_HOME/auth.json`. EnvPilot never forwards ChatGPT session tokens, follows provider redirects or saves keys in the model cache. Providers without authentication settings receive anonymous requests.

### Preserve a local proxy during server replacement

On Linux, when `remote restart`, `repair`, `update` or `reconcile` replaces a running app-server, EnvPilot can reuse its HTTP and HTTPS proxy. This applies only to the configured Mihomo port on `127.0.0.1` with an empty or standard loopback bypass list. EnvPilot verifies the old process and the owner of the listening socket. Explicit proxy settings take priority, including an explicitly empty setting.

Version 0.8.0 accepts repeated or reordered entries in the standard `localhost,127.0.0.1,::1` list from older shells. Custom bypass rules and conflicting proxy addresses or ports prevent inheritance. Set the required proxy explicitly in those cases. Selecting direct maintenance downloads does not revoke a running server's verified local proxy.

A cold start has no old process to inspect. Provide the desired environment at startup after a reboot or a separate stop and start. Check the phone connection after a restart. A successful local socket handshake alone does not verify it.

### The persistent CLI is newer than the running service

On the connected node, run `envpilot codex remote status` and `envpilot codex remote verify`. When they show a mismatch, run `envpilot codex remote reconcile`, then verify again after the idle switch. Since 0.7.0, when cron cannot find `ss` or an older `ps` truncates the command line, Linux can check the actual arguments, owner, Codex home and listening socket through `/proc`. If process information is restricted and ownership remains uncertain, EnvPilot preserves the existing process.

Remote status displays the last checked upstream stable version, persistent CLI, local generation and control socket handshake version. Run `envpilot updates check` to populate the upstream observation. With a running instance, verify checks the complete runtime, serving executable identity and handshake. Before switching a running service after an update, envpilot prepares a verified generation and inspects each loaded thread's status. Active tasks and unknown activity defer the switch (exit 75). The scheduler retries in the configured installation window. Use reconcile to retry a pending switch. A failed switch attempts to restore and handshake the previous working generation and still reports an update failure. An explicit remote restart or repair requests an immediate restart. Codex reports a point-in-time activity snapshot and a new turn can race the switch.
