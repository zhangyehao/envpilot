# Conda and Mamba

[简体中文](CONDA-MAMBA.zh-CN.md)

```bash
envpilot install conda
envpilot install conda --conda-distribution anaconda
envpilot update conda
envpilot install mamba
envpilot update mamba
```

Miniconda is the default. Set `conda.distribution` in YAML to select Anaconda. Linux installers are selected for the detected architecture and glibc; old hosts use compatible official archives. Existing environments are preserved during supported in-place base upgrades.

With two distributions, select the installation root explicitly in `~/.config/envpilot/config.yaml`, not an individual environment. Mamba must belong to the same base. PowerShell supports upgrading existing copies of both tools; to bootstrap Mamba on Windows use `conda install -n base mamba` in an initialized Conda shell.

```yaml
conda:
  distribution: miniconda
  prefix: /work/home/your-user/miniconda3
  condarc_policy: preserve
shell:
  conda: true
```

Set `conda.condarc_policy: preserve` (default) to keep an existing `~/.condarc`. A new installation with no file uses the repository template with TUNA conda-forge and bioconda. To apply the template over a custom file, choose `template`. An online Conda update shows proposed changed configuration keys and the solver's base package additions, replacements and removals before confirmation. Existing configuration is backed up when replaced. Mamba uses a dedicated conda-forge bootstrap transaction on Unix, then follows the configured channels for subsequent upgrades.

## Slow shared storage and incident diagnosis

The default `full` mode checks versions and plugins on every due check. Both managers can share one plugin probe in the same run for an unchanged base. For slow imports merge these fields into the existing section without replacing the prefix, distribution or channel policy:

```yaml
conda:
  probe_mode: light
  full_probe_interval_days: 7
```

Run `envpilot config validate` and `envpilot updates check`. The first check is full. Light checks still read versions and query upstream without solving or advancing the last full check. Expiration, a changed base or package record, a failed full probe or a failed install forces a fresh check. The interval is a cache lifetime, not a second schedule. Set `full` and repeat the check to force a new observation. Actual writes still require fresh plugin checks before and after the transaction.

```bash
envpilot updates status --json
envpilot updates history --component conda --scope current --json
envpilot updates history --component mamba --scope current --json
```

Inspect `results[].conda_probe` separately from `last_conda_transactions` and the history's `diagnostics`. A successful version reading followed by `plugins / timeout` is not a solver failure. A failed `upstream` query does not establish a base conflict. For `preview / http`, check the configured channels and connectivity. For `invalid_json` or `other`, inspect output privately. A `recheck / plan_changed` blocks the write. After `apply`, `verify` or `verify_plugins` failures check actual revisions before retrying.

`exit_code` records the child status (e.g. 1 even when EnvPilot returns 79). Check `signal`, `duration_ms`, `timeout_ms` and `peak_rss_kib` when available. A signal does not prove an out-of-memory kill. A peer marked `not_due` or `check_only` cannot be freely upgraded by scheduled maintenance. No new details are inferred for historical events recorded on 0.7.0.

## Verifying upgrades

`envpilot updates check` compares upstream releases. A release may not yet be available for your platform, channels, Python or package pins. As of 0.7.0, `envpilot update conda` and `envpilot update mamba` ask the chosen base solver for a version strictly above the installed target, allowing a companion upgrade when needed. Check the full list before approving. Automatic companion upgrades require that both tools are due, enabled for installation and inside their maintenance windows. A joint upgrade gets two history entries.

EnvPilot keeps user pins, sets version floors on installed solver packages, `jsonpatch`, `jsonpointer` and the telemetry plugin, and blocks package removals, downgrades or Python major/minor changes. It repeats the dry run with the exact chosen version and build before writing. It verifies both executables and the solver after applying. It does not run `conda update --all` or target project environments.

| Result | What to check |
| --- | --- |
| `updated` | Both version and transaction checks passed. See `envpilot updates history --days 30`. |
| `blocked`: `E_CONDA_NO_CANDIDATE`, `E_CONDA_CONSTRAINTS`, `E_CONDA_BASE_CHANGE` | Check channel availability, version pins and risky changes in the preview. This is not a claim that the installed package is the newest compatible version, and does not count as a failed window. |
| `failed`: `E_CONDA_PLAN`, `E_CONDA_SOLVE_TIMEOUT` | Invalid or changed preview, unavailable index, or a dry run exceeding five minutes. Inspect network and channel settings. |
| `failed`: `E_CONDA_APPLY`, `E_CONDA_VERIFY` | Conda failed, or the installed versions differ from the approved upgrade. Inspect base revisions even if the old executable still runs. |
| `failed`: `E_CONDA_PLUGIN` | Inspect `conda info --json` stderr for entry point failures. Compare `solver.user_agent` against the installed Conda records. Do not delete plugin or `dist-info` directories blindly. |

Each version or plugin probe gets up to 120 seconds on shared storage. The probe and update both clear inherited Python, loader, channel and solver overrides. `E_UPDATE_PROBE_TIMEOUT` means the process exceeded its deadline. `E_UPDATE_PROBE_COMMAND` means the process failed. `E_UPDATE_PROBE_FORMAT` means a successful process returned an unrecognized version.

Shell initialization is controlled by `shell.conda` and optional `conda.prefix`. It is not enabled by default for fresh users. When migrating an existing installation, previous switches and `shell.local` are retained. Do not copy obsolete initialization blocks into the new managed loader.

Run these checks against the selected base. Substitute your installed versions for `25.5.1` and `1.5.12` and omit an absent companion. Hide private channel URLs and tokens before sharing output.

```bash
envpilot updates status
envpilot updates history --days 30
conda info --base
conda --version
mamba --version
conda info --json
conda list -n base --revisions
conda list -n base '^(conda|mamba|conda-libmamba-solver|libmambapy)$'
conda config --show pinned_packages
conda install -n base 'conda>25.5.1' 'mamba>=1.5.12' --dry-run
conda install -n base 'mamba>1.5.12' 'conda>=25.5.1' --dry-run
conda env list
conda config --show-sources
conda config --show channels default_channels channel_priority auto_activate_base
```

EnvPilot file snapshots cannot undo package transactions. Review the base revision history and preview recovery with `conda install -n base --revision NUMBER --dry-run` before considering a rollback.
