# Git and Python

[简体中文](GIT-PYTHON.zh-CN.md)

Run `envpilot preflight git` and `envpilot preflight python` on the maintenance node using the scheduler's account. Git probes compile, link and execute small programs. Python checks the package platform and the installation filesystem's execution and symbolic link support. Both accept `--json`.

Linux Git 2.56 builds can use OpenSSL when the host lacks a working getrandom interface. The optional Rust code can be disabled so Cargo is unnecessary. To use site-specific development libraries or a compiler directory, merge these fields into the main configuration:

```yaml
git:
  dependency_prefix: ~/anaconda3
  toolchain_bin: ""   # Optional directory containing compiler/build tools
  build_jobs: 2       # Match the CPU allocation
```

Defaults suit hosts with standard tools and libraries. Manual and scheduled Git builds read the same settings. Store site settings in YAML so they survive scheduler re-registration.

Standalone Python downloads use the upstream SHA-256 associated with the exact release asset. Offline archives need a matching bundled manifest entry or a trusted adjacent `SHA256SUMS` or `<archive>.sha256`. The digest and staged interpreter are verified before activation.

```bash
envpilot install git
envpilot update git
envpilot install python
envpilot update python
envpilot run -- git --version
envpilot run -- python3 --version
```

Git requires version 2.30 or newer. A compatible system/module installation is reused; otherwise envpilot builds a user-space copy without replacing system Git. A compiler and build prerequisites are needed for source builds.

Python requires version 3.9 or newer. Existing system or Conda interpreters are preferred. Standalone assets are selected for OS, architecture and libc; incompatible latest releases are not installed on older glibc hosts.

On Linux/macOS each new standalone archive is extracted into a fresh version directory. A package's `bin/python3` may be a relative link to its versioned interpreter. EnvPilot verifies that both paths resolve inside the archive, runs the interpreter in isolated mode to check the exact version and import its standard library, then switches `python/current`. A failed validation leaves the previously active interpreter usable.

## Select tools and troubleshoot upgrades

To install managed tools and prefer them in everyday Bash/zsh sessions, set `prefer_managed: [git, python]` under the existing `shell` section before installing. List just one name if preferred. Run `envpilot apply-shell` and open a new terminal. Existing aliases and functions still take priority. Active Conda environments and virtual environments keep their Python. Noninteractive SSH also depends on whether the remote shell loads the profile. Check with `command -v git`, `git --version`, `command -v python3` and `python3 --version`. The bundled `envpilot-core` handles configuration without Python.

| Symptom | Next step |
|---|---|
| `self-update` reports `unknown option: -C`, but interactive `git --version` looks fine | An older scheduler may have found system Git. See [Upgrade and recovery](UPGRADE.md) for a one-time override. |
| No `sys/random.h` or errors involving Anaconda's `archive.h` | Upgrade to 0.7.0 and run `envpilot preflight git`. Check the compiler, dependency prefix and random source. Hosts lacking `getrandom` need usable OpenSSL. Git's own headers now take priority over dependency headers. Check custom `CPPFLAGS=-I...` for conflicts. |
| Git compiled but did not switch | Check `envpilot updates history --component git` and the build log. The candidate must pass version, HTTPS helper, commit, clone, `fsck` and archive round-trip checks. Failure preserves the old version. The helper test does not prove network access to GitHub. |
| Python reports `E_DOWNLOAD_TRANSFER`, `E_DOWNLOAD_CHECKSUM` or `E_UPDATE_HTTP_504` | Run `envpilot preflight network`. The downloader makes up to four attempts with clean temporary files. If errors persist, use offline mode below without bypassing verification. |
| Python reports a link or execution failure | Run `envpilot preflight python`. Relative interpreter symlinks inside the installation are supported; the filesystem still needs to allow creating and executing them. |

For an offline managed Python update, put the official `install_only` archive for your server and the same release's `SHA256SUMS` in one directory. This example assumes there is exactly one candidate archive in `~/Downloads/python`:

```bash
envpilot update python --mode offline --asset-path "$HOME"/Downloads/python/cpython-*-install_only.tar.gz
envpilot updates history --component python
```
