"""Shared constants, SemVer parsing, and core primitives for VPro release automation."""

import hashlib
import os
import re
import subprocess


REPOSITORY = os.environ.get("VPRO_REPOSITORY", "Boostao/vpro")
LEGACY_REPOSITORIES = frozenset({"Boostao/vpro_wails", "boostao/vpro_wails"})
ARCHES = ("amd64", "arm64")
R_SDK_GROUP = "r-sdk"
R_SDK_ASSET = "vpro-r-sdk.tar.gz"
VPRO64_BRIDGE_GROUP = "vpro64-bridge"
VPRO64_BRIDGE_ASSET = "vpro64-sqlite-bridge.zip"
VPRO64_BRIDGE_ENTRIES = (
    "Install-VPro64Bridge.ps1",
    "README.txt",
    "V7mdlImportSQLite.bas",
)
DESKTOP_GROUPS = ("windows-amd64", "windows-arm64", "macos-universal",
                  "linux-amd64", "linux-arm64")
GROUPS = (*DESKTOP_GROUPS, R_SDK_GROUP, VPRO64_BRIDGE_GROUP)
DESKTOP_ASSETS = {
    **{f"windows-{arch}": tuple(f"vpro-windows-{arch}{suffix}"
                                for suffix in (".exe", ".zip", "-installer.exe"))
       for arch in ARCHES},
    "macos-universal": ("vpro-macos-universal.dmg", "vpro-macos-universal.zip"),
    **{f"linux-{arch}": tuple(f"vpro-linux-{arch}{suffix}"
                              for suffix in (".deb", ".rpm", ".tar.gz"))
       for arch in ARCHES},
}
ASSETS = {
    **DESKTOP_ASSETS,
    R_SDK_GROUP: (R_SDK_ASSET,),
    VPRO64_BRIDGE_GROUP: (VPRO64_BRIDGE_ASSET,),
}
DESKTOP_REQUIRED = frozenset(name for names in DESKTOP_ASSETS.values() for name in names)
REQUIRED = DESKTOP_REQUIRED | {R_SDK_ASSET, VPRO64_BRIDGE_ASSET}
SCOPES = ("full", "r-only")
MANIFEST = "SHA256SUMS.txt"
RELEASE_MANIFEST = "release-manifest.json"
DEV_TAG_PREFIX = "dev-"
DEV_MAX_BUILDS = 5
DEV_BUILD_METADATA = "dev-build.json"
DEV_MANIFEST = "dev-manifest.json"
DEV_GROUPS = ("windows-amd64", "linux-amd64", VPRO64_BRIDGE_GROUP)
DEV_ASSETS = {
    "windows-amd64": ("vpro-windows-amd64-installer.exe",),
    "linux-amd64": ("vpro-linux-amd64.deb", "vpro-linux-amd64.rpm"),
    VPRO64_BRIDGE_GROUP: (VPRO64_BRIDGE_ASSET,),
}
DEV_OPTIONAL_ASSETS = ("vpro-macos-universal.dmg",)
DEV_CORE_REQUIRED = frozenset({
    "vpro-windows-amd64-installer.exe",
    "vpro-linux-amd64.deb",
    "vpro-linux-amd64.rpm",
})
DEV_REQUIRED = frozenset(name for names in DEV_ASSETS.values() for name in names)
DEV_ALLOWED_ASSETS = DEV_REQUIRED | frozenset(DEV_OPTIONAL_ASSETS) | {MANIFEST}
DEV_APP_TRIGGER_PREFIXES = ("app/", "docs-src/", "scripts/vpro64/")
DEV_APP_TRIGGER_FILES = frozenset({
    "scripts/release.py",
    "scripts/release-windows.ps1",
    ".github/workflows/dev-builds.yml",
})
DEFAULT_STANDARDS = {
    "becVersion": "BECdb v13 (2026-05-28)",
    "taxonomyVersion": "BCPlantTaxonomy v19 (2026-02-09)",
    "lmh25Edition": "LMH25 (2023)",
}
METADATA = ("app/build/config.yml", "app/build/windows/info.json",
            "app/build/windows/nsis/wails_tools.nsh", "app/build/darwin/Info.plist",
            "app/build/linux/nfpm/nfpm.yaml")
R_METADATA = ("r/DESCRIPTION",)
WINDOWS_TOOLCHAINS = {
    # DuckDB's supported amd64 prebuilt archives require GNU libstdc++/pthread.
    "amd64": {
        "name": "gcc-16.2.0-ucrt",
        "url": "https://github.com/brechtsanders/winlibs_mingw/releases/download/"
               "16.2.0posix-23.1.3-14.0.0-ucrt-r3/"
               "winlibs-x86_64-posix-seh-gcc-16.2.0-mingw-w64ucrt-14.0.0-r3.zip",
        "sha256": "3c69305081e4a647144339a936244fcf7d3d9e558319e1ad7be2cd2886d4b6a1",
        "directory": "mingw64",
        "cc": "gcc.exe",
        "cxx": "g++.exe",
    },
    "arm64": {
        "name": "llvm-mingw-20261104-ucrt-x86_64",
        "url": "https://github.com/mstorsjo/llvm-mingw/releases/download/20261104/"
               "llvm-mingw-20261104-ucrt-x86_64.zip",
        "sha256": "552191b5754c49a5a20723276a6fc56541ea1922c4c50b7b669022333fc1b40f",
        "directory": "llvm-mingw-20261104-ucrt-x86_64",
        "cc": "aarch64-w64-mingw32-clang.exe",
        "cxx": "aarch64-w64-mingw32-clang++.exe",
    },
}

WINDOWS_SYSTEM_DLLS = frozenset({
    "advapi32.dll", "bcrypt.dll", "bcryptprimitives.dll", "cfgmgr32.dll",
    "comctl32.dll", "comdlg32.dll", "crypt32.dll", "d2d1.dll", "d3d11.dll",
    "dbghelp.dll", "dnsapi.dll", "dwmapi.dll", "dwrite.dll", "dxgi.dll",
    "gdi32.dll", "gdiplus.dll", "imm32.dll", "iphlpapi.dll", "kernel32.dll",
    "kernelbase.dll", "msimg32.dll", "msvcrt.dll", "ncrypt.dll", "netapi32.dll",
    "ntdll.dll", "ole32.dll", "oleaut32.dll", "opengl32.dll", "powrprof.dll",
    "profapi.dll", "psapi.dll", "rpcrt4.dll", "rstrtmgr.dll", "secur32.dll",
    "setupapi.dll", "shcore.dll", "shell32.dll", "shlwapi.dll", "ucrtbase.dll",
    "user32.dll", "userenv.dll", "uxtheme.dll", "version.dll", "winhttp.dll",
    "wininet.dll", "winmm.dll", "winspool.drv", "ws2_32.dll", "wsock32.dll",
    "wtsapi32.dll",
})

RPM_HEADER_MAGIC = b"\x8e\xad\xe8\x01\x00\x00\x00\x00"


def require(condition, message):
    if not condition:
        raise ValueError(message)


def run(*args, cwd=None):
    subprocess.run(args, cwd=cwd, check=True)


def sha256(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def windows_toolchain(arch):
    require(arch in WINDOWS_TOOLCHAINS, f"Unsupported Windows cgo target: {arch}")
    return dict(WINDOWS_TOOLCHAINS[arch])


def version(raw):
    require(isinstance(raw, str) and len(raw) <= 128, "Invalid release version")
    match = re.fullmatch(
        r"v?((0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*))"
        r"(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?"
        r"(?:\+([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?", raw, re.ASCII)
    require(match is not None, "Expected SemVer, optionally prefixed with v")
    require(all(int(part) <= 65535 for part in match.groups()[1:4]),
            "Version components exceed the NSIS 16-bit limit")
    if match[5]:
        require(all(not part.isdigit() or part == "0" or not part.startswith("0")
                    for part in match[5].split(".")),
                "Numeric prerelease identifiers must not have leading zeroes")
    return raw.removeprefix("v"), match[1]


def release_scope(scope=None):
    resolved = (scope or os.environ.get("RELEASE_SCOPE") or "full").strip()
    require(resolved in SCOPES, f"Unsupported release scope: {resolved!r}")
    return resolved


def release_version(scope=None):
    raw = os.environ["RELEASE_VERSION"]
    resolved_scope = release_scope(scope)
    if resolved_scope == "r-only" and isinstance(raw, str) and raw.startswith("r-"):
        raw = raw.removeprefix("r-")
    return version(raw)


def infer_build_mode(full_version, *, prerelease=False):
    normalized, _ = version(full_version)
    core = normalized.split("+", 1)[0]
    if prerelease or "-" in core:
        return "alpha"
    return "release"


def replace_once(text, pattern, replacement):
    result, count = re.subn(pattern, lambda _: replacement, text, flags=re.MULTILINE)
    require(count == 1, f"Expected one metadata field matching {pattern!r}, got {count}")
    return result


def exact_files(directory, expected):
    require(directory.is_dir(), f"Missing artifact directory: {directory}")
    entries = list(directory.iterdir())
    require(all(path.is_file() and not path.is_symlink() and path.stat().st_size > 0
                for path in entries), "Artifacts must be nonempty regular files")
    actual = {path.name for path in entries}
    require(actual == set(expected),
            f"Artifact set mismatch: missing={sorted(set(expected) - actual)}, "
            f"unexpected={sorted(actual - set(expected))}")


def unique_output(app_root, suffix):
    paths = list((app_root / "bin").glob(f"*{suffix}"))
    require(len(paths) == 1 and paths[0].is_file() and not paths[0].is_symlink(),
            f"Expected exactly one app/bin/*{suffix}, found {len(paths)}")
    return paths[0]


def expected_architectures(group):
    if group == R_SDK_GROUP:
        return ["source"]
    if group == VPRO64_BRIDGE_GROUP:
        return ["windows"]
    if group == "macos-universal":
        return list(ARCHES)
    return [group.split("-")[1]]


def active_release_set(scope=None):
    resolved_scope = release_scope(scope)
    if resolved_scope == "r-only":
        return (R_SDK_GROUP,), frozenset({R_SDK_ASSET})
    return GROUPS, REQUIRED
