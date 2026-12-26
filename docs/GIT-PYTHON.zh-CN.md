# Git 和 Python

[English](GIT-PYTHON.md)

## 版本策略

envpilot 不会因为命令存在就盲目覆盖系统软件：

- Git 最低版本为 2.30；系统 Git 达标时直接复用。
- Python 最低版本为 3.9；优先复用系统 Python 3.9+ 或已有 Conda Python。
- 不满足最低版本时，在用户目录安装兼容版本，保留系统文件和系统解释器。
- Linux/macOS 根据 OS、架构、libc 和 glibc 选择 stable 资产，不为追求最新版破坏老系统兼容性。

## 命令

先在负责夜间任务的节点和账号执行 `envpilot preflight git` 和 `envpilot preflight python`。前者实际编译、链接并运行小程序；后者检查包支持的平台以及安装文件系统的执行与符号链接能力。两者都支持 `--json`。

在 Linux 的 Git 2.56 构建中，缺少可用的 `getrandom` 时可使用 OpenSSL。可选的 Rust 功能无需安装 Cargo。为旧集群指定开发库、编译器或并行数时，在主配置中合并：

```yaml
git:
  dependency_prefix: ~/anaconda3
  toolchain_bin: ""   # 需要时填编译器和 make 所在目录
  build_jobs: 2       # 按节点分配的 CPU 调整
```

普通主机可保留默认值。手动和定时构建 Git 都会读取这些设置。无需在生成的定时启动脚本里追加参数。

独立 Python 下载时使用与具体版本、平台和归档名称匹配的上游 SHA-256。离线包需要清单中的校验值，或在归档旁放可信来源的 `SHA256SUMS` 或 `<归档名>.sha256`。下载、摘要和新解释器通过验证后才切换现有入口。

~~~bash
envpilot doctor
envpilot install git
envpilot update git
envpilot install python
envpilot update python
~~~

Git 的用户态安装位置：

~~~text
$HOME/software/git/current/bin/git
~~~

Python standalone 的用户态安装位置：

~~~text
$HOME/software/python/current/bin/python3
~~~

Linux/macOS 更新时先在独立版本目录解压。归档内的 `bin/python3` 可以是指向版本化解释器的符号链接。envpilot 核实入口和目标均在包内，再用隔离模式运行解释器，核对精确版本并导入标准库。验证通过后才切换 `python/current`。验证失败时仍可使用旧解释器。

旧 glibc 主机如果已有 Conda Python 3.9+，envpilot 优先使用 Conda，不再创建第二个解释器。缺少编译器、开发库或可用资产时，安装会停止并给出原因，不会记录虚假的完成状态。

## 选择日常命令和排查升级故障

安装受管版本和把它放在 PATH 最前面是两个选择。若希望同时安装并在日常 Bash/zsh 中优先使用它们，先在已有配置的 `shell` 段设置 `prefer_managed: [git, python]`，执行所需的 `install` 命令后运行 `envpilot apply-shell`，再开一个终端核对。只想使用其中一个就只列它的名字。已有同名别名或函数仍优先；已激活的 Conda 环境或 venv 仍使用自己的 Python。非交互 SSH 还要看远端是否读取包含加载块的 profile。

| 现象 | 下一步 |
|---|---|
| `self-update` 报 `unknown option: -C`，但自己运行 `git --version` 正常 | 旧版定时任务可能找到了系统 Git。按[升级与恢复](UPGRADE.zh-CN.md)临时指定受管 Git 完成首次升级。 |
| Git 编译提示缺少 `sys/random.h` 或报错指向 Anaconda 的 `archive.h` | 升到 0.7.0，运行 `envpilot preflight git`。查看编译器、依赖前缀和随机数来源。缺少 `getrandom` 时需要可用的 OpenSSL；Git 自带的头文件优先于指定依赖目录的同名文件。若手动设置过 `CPPFLAGS=-I...`，检查是否仍有冲突。 |
| Git 编译完但未切换 | 检查 `envpilot updates history --component git` 和构建日志。切换前还要验证版本、HTTPS 辅助程序、本地提交和克隆、`fsck` 和归档读回；验证失败保留旧版本。HTTPS 辅助程序通过不代表网络能访问 GitHub。 |
| Python 报 `E_DOWNLOAD_TRANSFER`、`E_DOWNLOAD_CHECKSUM` 或 `E_UPDATE_HTTP_504` | 运行 `envpilot preflight network`。下载器最多尝试四次，每次使用新临时文件；反复失败时不要跳过校验。可转为下方的离线命令。 |
| Python 报符号链接或执行权限错误 | 运行 `envpilot preflight python`。包内指向同一安装目录的合法相对链接受支持；安装文件系统本身仍需允许创建和执行这些链接。 |

离线更新受管 Python 时，把与服务器架构对应的官方 `install_only` 包和同次发布的 `SHA256SUMS` 放在同一目录。下面假定 `~/Downloads/python` 里只有一个候选归档：

```bash
envpilot update python --mode offline --asset-path "$HOME"/Downloads/python/cpython-*-install_only.tar.gz
envpilot updates history --component python
```

## 验证

~~~bash
command -v git
git --version
command -v python3
python3 --version
~~~

安装报告和 doctor 输出会记录实际选择的路径、版本、架构和 libc 判断。
