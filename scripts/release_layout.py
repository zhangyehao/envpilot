"""Published EnvPilot file names shared by packaging and mirror verification."""

TARGETS = [
    ("linux", "amd64"), ("linux", "arm64"), ("linux", "armv7"),
    ("darwin", "amd64"), ("darwin", "arm64"), ("windows", "amd64"), ("windows", "arm64"),
]


def asset_names(version):
    names = {f"envpilot-{version}.tar.gz", f"envpilot-{version}.zip", "SHA256SUMS"}
    for system, arch in TARGETS:
        windows = system == "windows"
        names.add(f"envpilot-{version}-{system}-{arch}" + (".zip" if windows else ".tar.gz"))
        names.add(f"envpilot-core-{version}-{system}-{arch}" + (".exe" if windows else ""))
    return names
