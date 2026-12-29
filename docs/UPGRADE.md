# Upgrade and recovery

[简体中文](UPGRADE.zh-CN.md)

## Getting an older updater to 0.8.0

For 0.7.0, preserve local patches and take an `envpilot snapshot` before upgrading. Once the old updater exits, run `envpilot config validate` and `envpilot config migrate --preview`. New `conda.probe_mode` and `conda.full_probe_interval_days` settings default to `full` and `7`. If keys are still missing, review the preview and run `envpilot config migrate --yes`. No need to register the same scheduler path again.

Run as the original account on the scheduler host. Keep passing the original `--config PATH` if you use a custom file. Source installs read stable tags from their checkout's `origin`. Packages use `install.release_source`. Start with the registered command in either case:

```bash
envpilot version
envpilot self-update
```

**0.4.7 or another older updater reports `unknown option: -C` or `--sort` under cron**: a login shell and cron may find different Git executables. The old updater needs these options before it can fetch the fix. Check the managed executable, then prepend its directory for this invocation only. Replace `$HOME/software` with your actual `install.prefix` if different.

```bash
"$HOME/software/git/current/bin/git" --version &&
  PATH="$HOME/software/git/current/bin:$PATH" "$HOME/.local/bin/envpilot" self-update
```

Without a working modern Git, follow “Update an existing source checkout” below to fast-forward manually, then run `bash envpilot.sh apply-shell`. If the repository is unreachable, download the package for the server's architecture and its checksum file on a connected host, transfer both and resume at the verification step below. `E_UPDATE_DIRTY`, `E_UPDATE_DIVERGED` and `E_UPDATE_RELEASE` indicate local edits, a checkout that cannot fast-forward, or a tag/`VERSION` problem respectively. Inspect `git status` and `git log -1`; avoid force-resetting or replacing tags.

**0.3.0 has no `self-update`**. Download the new bridge outside the existing Git checkout and pass its path as the argument. For Gitee, use `https://gitee.com/zhangyehao0422/envpilot/raw/v0.8.0/scripts/upgrade.sh` and set `ENVPILOT_RELEASE_SOURCE=gitee` for the upgrade. The bridge backs up files before fast-forwarding to the newest stable release on `origin`.

```bash
curl -fL --retry 3 https://raw.githubusercontent.com/zhangyehao/envpilot/v0.8.0/scripts/upgrade.sh \
  -o "$HOME/envpilot-upgrade.sh" &&
  bash "$HOME/envpilot-upgrade.sh" "$HOME/envpilot"
```

**Verify the result.** A manual pull or the 0.3.0 bridge does not backfill old history.

```bash
envpilot version
envpilot config validate
envpilot doctor
envpilot updates status
envpilot updates history --component envpilot
```

**Enable repeated failure alerts after 0.6.0**: platform upgrades let the old updater finish writing history before the new `envpilot config validate` on the same node fills in missing YAML fields. An explicit `updates.notify: false` is preserved. To receive one alert after a component fails in three consecutive maintenance windows, run `envpilot config edit` and edit the existing `updates` section:

```yaml
updates:
  notify: true
  alert_after_windows: 3
```

An existing scheduler reads the new configuration on its next run. Retries in a single window count once, and recovery silently clears the alert. This controls local interactive reminders without enabling automatic installation or sending external messages.

From 0.7.0, source updates first try `install.prefix/git/current/bin/git`, then Git on PATH. They no longer require `git -C`, Git version sorting, `.bashrc` changes or scheduler launcher patches. Check the registered configuration path, maintenance host and most recent trigger. Use `envpilot updates enable` only if you want scheduling and it is not already registered. If you added a `BASH_ENV` or PATH workaround, follow [Git and Python](GIT-PYTHON.md) to verify the replacement, then back up the launcher and remove only your temporary workaround.

## Recovery and resuming installations in 0.6.0

If the main YAML is invalid, use the original user account, configuration directory and custom `--config PATH`, if any.

```bash
envpilot restore --preview
envpilot restore
envpilot config validate
```

Pass an explicit snapshot directory to restore an earlier snapshot. Preview lists the paths to restore or remove. When the live YAML is invalid, recovery uses the saved configuration from the user's managed snapshots. External package-manager transactions are outside the file restore.

Manual `install`, `update` and `apply` operations record their ordered stages. After an interruption, `envpilot resume` continues the most recent unfinished operation for the same host and config file, using its original component list, prefix and network mode. For a pre-0.6.0 installation, repeat the original command, since older state files only recorded completed components. `envpilot reset` clears the current configuration's pending installations.

When upgrading a 0.5.1 platform package, the previous updater finishes writing the actual result to history first. The next command that loads the new configuration fills in the missing YAML fields. Run `envpilot config validate` to complete this step and `envpilot updates history --component envpilot` to check the version change.

If a **0.5.1 platform installation** using Gitee reports `403 Rate Limit Exceeded`, Gitee has rate-limited your network's anonymous release API requests. Follow “Upgrade using a platform package” below with the Gitee download URL to verify and install the new release, then register the command using your existing configuration. From 0.6.0, the updater can query the public release page when the API is rate-limited.

## Complete configuration in 0.5.0

`init` writes all editable fields and their documentation to the main YAML. A Git or platform-package self-update runs the new entrypoint, snapshots the existing file and fills missing fields. After pulling source manually, run `envpilot apply-shell` for the same migration. To preview and apply it separately:

```bash
envpilot config migrate --preview
envpilot config migrate --yes
envpilot config validate
```

The preview lists missing keys, effective values and sources. A per-component override that inherits a global value is written as `null`. Environment overrides remain transient. Existing comments, subscription references and ports are retained. Repeating migration leaves the file intact. PowerShell also accepts `-Preview` and `-Yes`.

## Update an existing 0.4.x installation

```bash
envpilot self-update
envpilot version
envpilot config validate
envpilot plan
```

Git checkouts must be clean and fast-forwardable to the stable release. Diverged branches and local edits are preserved. Platform-package upgrades verify SHA-256 and install into a new version directory. Update individual components separately with `envpilot update COMPONENT`.

### Use Mihomo after upgrading to 0.4.7

Version 0.4.7 adds optional group display priority. Run `self-update` above and confirm 0.4.7 or later with `envpilot version`. Add `group_order: ["烟火云"]` to the existing `mihomo` section to show that group first on the next `nodes` and `select` invocation. Default `[]` preserves name ordering; remaining groups sort by name and absent names are ignored. Node selections and routing are unchanged. See [Mihomo](MIHOMO.md#put-frequently-used-groups-first) for the complete steps.

The 0.4.6 fix for older Bash remains included: in 0.4.5, running `envpilot mihomo nodes`, `select` or `test` without a group name on Bash 4.2, including 4.2.46, can fail with `args[@]: unbound variable`. This is a command-forwarding error and does not mean Mihomo has stopped; upgrading does not require reinstalling Mihomo or clearing the subscription.

`self-update` refreshes installed management scripts while preserving subscription references, configuration and ports. With Mihomo running:

```bash
envpilot mihomo nodes
envpilot mihomo select
```

The confirmed choice is saved for this host and restored after subsequent restarts and subscription updates. Choices already lost from an older temporary cache cannot be recovered; select them once again. Updating envpilot does not fetch a subscription or choose a node for you.

Subscription downloads now try direct access before proxy fallback. Use `--network direct` to isolate direct access, or `envpilot mihomo update-subscription --file PATH` to import complete Clash YAML when the host cannot download it; run `chmod 600 PATH` first on Unix. PowerShell options are `-Network` and `-SubscriptionFile`. Stopping Mihomo does not clear proxy variables in the calling shell. See [Mihomo](MIHOMO.md).

## Update an existing source checkout

For a checkout at `~/envpilot`, run the following command. Adjust the path when installed elsewhere:

```bash
cd "$HOME/envpilot" && git pull --ff-only origin main
```

Continue to registration below only after the pull succeeds. Do not clone into the existing directory or rename it for a routine upgrade. If local changes or a diverged branch prevent updating, inspect `git status` and save your changes; do not force-reset the checkout.

Only when no checkout exists, clone it first:

```bash
git clone https://github.com/zhangyehao/envpilot.git "$HOME/envpilot" && cd "$HOME/envpilot"
# Alternative repository URL:
# https://gitee.com/zhangyehao0422/envpilot.git
```

Run `bash envpilot.sh ...` inside the checkout, or use `bash "$HOME/envpilot/envpilot.sh" ...`. Cloning does not change the working directory.

## Upgrade using a platform package (Linux/macOS)

This downloads the fixed 0.8.0 release for your OS and architecture, verifies SHA-256, and extracts to a new directory. The package includes the configuration helper and leaves the old checkout available:

```bash
(
  set -eu
  version=0.8.0
  case "$(uname -s)" in Linux) os=linux ;; Darwin) os=darwin ;; *) echo 'Select a package for your OS'; exit 1 ;; esac
  case "$(uname -m)" in x86_64|amd64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;; armv7l) arch=armv7 ;; *) echo 'Unsupported architecture'; exit 1 ;; esac
  asset="envpilot-$version-$os-$arch.tar.gz"
  base="https://github.com/zhangyehao/envpilot/releases/download/v$version"
  # Only with a complete Gitee release: base="https://gitee.com/zhangyehao0422/envpilot/releases/download/v$version"
  mkdir -p "$HOME/Downloads/envpilot-$version"
  cd "$HOME/Downloads/envpilot-$version"
  curl -fL --retry 3 "$base/$asset" -o "$asset"
  curl -fL --retry 3 "$base/SHA256SUMS" -o SHA256SUMS
  awk -v name="$asset" '$2 == name {print}' SHA256SUMS > selected.sha256
  test -s selected.sha256
  if command -v sha256sum >/dev/null; then sha256sum -c selected.sha256; else shasum -a 256 -c selected.sha256; fi
  mkdir -p "$HOME/.local/share/envpilot/releases"
  test ! -e "$HOME/.local/share/envpilot/releases/envpilot-$version"
  tar -xzf "$asset" -C "$HOME/.local/share/envpilot/releases"
)
```

After all commands succeed, enter the extracted directory. If it already exists, inspect its contents instead of overwriting it:

```bash
cd "$HOME/.local/share/envpilot/releases/envpilot-0.8.0"
```

## Register the command and apply configuration

Run these commands inside the updated checkout or extracted platform package:

```bash
bash envpilot.sh setup-command
export PATH="$PATH:$HOME/.local/bin"
if [ ! -f "${ENVPILOT_CONFIG_DIR:-$HOME/.config/envpilot}/config.yaml" ]; then
  envpilot init --lang en
fi
envpilot config validate
envpilot config show
envpilot plan
envpilot apply
```

If using a custom `--config` path, continue passing that path and skip init. Recognized literal legacy switches, ports and modules are imported without executing shell code. Existing `shell.local`, protected credentials and `auth.json` are preserved.

For the 0.4.0 issue where Codex 0.156.0 runs but reports its socket as not ready, refresh copied scripts and check the service from a separate terminal. No manual kill is required:

```bash
envpilot codex remote enable
envpilot codex remote status
# To explicitly recreate the service:
envpilot codex remote restart
```

Version 0.4.1 resolves Codex's socket symlink when checking listeners and process ownership. Keep the `app-server-control` directory on persistent storage; the socket file inside it may be a Codex-managed symlink.

## Migration and recovery

Exact historical profile templates migrate automatically. Modified legacy profiles remain unchanged and produce `migration-pending.txt`. Review the backup, preserve custom content in your own profile, then run `apply-shell`. Complex functions are not guessed or discarded.

Changes create a new managed-file snapshot. Existing snapshots remain immutable, and `doctor` no longer replaces recovery baselines.

```bash
envpilot doctor
envpilot snapshot
envpilot restore
envpilot restore /actual/config/directory/snapshots/TIMESTAMP
```

Snapshots cover managed configuration and scripts, not every external package-manager transaction, third-party database, or Codex session. Restore falls back to the legacy baseline when no new snapshot exists. `rollback` retains its single-file-backup purpose.

Updating Codex restarts a previously running service using the new runtime; stopped services remain stopped. After restoring files, run `envpilot codex remote restart` when a service restart is needed.
