"""Source-tag verification, CI metadata preparation, and release/dev artifact packaging."""

import json
import os
from pathlib import Path
import plistlib
import re
import shutil
import subprocess
import tarfile
import tempfile
import zipfile

from lib.release_binary import (
    build_vpro64_bridge_zip,
    check_bundle,
    check_cpu,
    validate_deb,
    validate_portable,
    validate_r_sdk,
    validate_rpm,
)
from lib.release_constants import (
    ASSETS,
    DESKTOP_ASSETS,
    DEV_ASSETS,
    MANIFEST,
    METADATA,
    R_METADATA,
    R_SDK_ASSET,
    R_SDK_GROUP,
    VPRO64_BRIDGE_ASSET,
    VPRO64_BRIDGE_GROUP,
    active_release_set,
    exact_files,
    expected_architectures,
    release_scope,
    release_version,
    replace_once,
    require,
    run,
    sha256,
    unique_output,
)


def validate_source_tag(output, tag, commit):
    require(re.fullmatch(r"[0-9a-f]{40}", commit) is not None,
            "Expected the exact GitHub checkout commit")
    name = f"refs/tags/{tag}"
    refs = {}
    for line in output.splitlines():
        fields = line.split("\t")
        require(len(fields) == 2 and re.fullmatch(r"[0-9a-f]{40}", fields[0]) is not None,
                "Malformed remote tag response")
        digest, ref = fields
        require(ref in (name, name + "^{}") and ref not in refs,
                "Unexpected or duplicate remote tag reference")
        refs[ref] = digest
    if not refs:
        return "absent"
    require(name in refs, "Annotated tag has no direct reference")
    require(refs.get(name + "^{}", refs[name]) == commit,
            "Existing release tag points to different source than the built checkout")
    return "matching"


def check_source_tag(scope=None):
    resolved_scope = release_scope(scope)
    full, _ = release_version(resolved_scope)
    tag = f"r-v{full}" if resolved_scope == "r-only" else f"v{full}"
    require(os.environ["RELEASE_TAG"] == tag, "Release tag differs from validated version")
    result = subprocess.run(
        ["git", "ls-remote", "--tags", "origin", f"refs/tags/{tag}", f"refs/tags/{tag}^{{}}"],
        check=True, capture_output=True, text=True)
    print("Release source tag:", validate_source_tag(result.stdout, tag, os.environ["GITHUB_SHA"]))


def prepare_metadata(root, *, target="app", scope=None, run_fn=run):
    require(os.environ.get("GITHUB_ACTIONS") == "true" and
            os.environ.get("CI") == "true", "Metadata preparation is CI-only")
    require(root.resolve() == Path(os.environ["GITHUB_WORKSPACE"]).resolve(),
            "Metadata preparation must use the fresh Actions checkout")
    require(target in ("app", "r", "all"), f"Unsupported metadata target: {target!r}")
    full, numeric = release_version(scope)
    tracked = ()
    if target in ("app", "all"):
        tracked += METADATA
    if target in ("r", "all"):
        tracked += R_METADATA
    run_fn("git", "diff", "--exit-code", "HEAD", "--", *tracked, cwd=root)
    changes = {}
    if target in ("app", "all"):
        for relative, pattern, replacement in (
            ("app/build/config.yml", r'^  version: "[^"]*" .*$', f'  version: "{numeric}" # CI release version'),
            ("app/build/linux/nfpm/nfpm.yaml", r'^version: "[^"]*"$', f'version: "{full}"'),
            ("app/build/windows/nsis/wails_tools.nsh",
             r'^    !define INFO_PRODUCTVERSION "[^"]*"$',
             f'    !define INFO_PRODUCTVERSION "{numeric}"'),
        ):
            path = root / relative
            changes[path] = replace_once(path.read_text(encoding="utf-8"), pattern, replacement)
        path = root / "app/build/windows/info.json"
        info = json.loads(path.read_text(encoding="utf-8"))
        require("file_version" in info["fixed"] and "ProductVersion" in info["info"]["0409"],
                "Missing Windows version metadata")
        info["fixed"]["file_version"] = numeric
        info["fixed"]["product_version"] = numeric
        info["info"]["0409"]["ProductVersion"] = full
        info["info"]["0409"]["FileVersion"] = numeric
        changes[path] = json.dumps(info, ensure_ascii=False, indent=2) + "\n"
        path = root / "app/build/darwin/Info.plist"
        info = plistlib.loads(path.read_bytes(), fmt=plistlib.FMT_XML)
        for key in ("CFBundleVersion", "CFBundleShortVersionString"):
            require(key in info, f"Missing macOS metadata: {key}")
            info[key] = numeric
        changes[path] = plistlib.dumps(info, sort_keys=False).decode("utf-8")
    if target in ("r", "all"):
        desc_path = root / "r/DESCRIPTION"
        changes[desc_path] = replace_once(
            desc_path.read_text(encoding="utf-8"),
            r"^Version:\s*[^\r\n]+$",
            f"Version: {numeric}",
        )
    for path, content in changes.items():
        path.write_text(content, encoding="utf-8")


def package(root, platform, *, scope=None, run_fn=run):
    full, numeric = release_version(scope)
    if platform == "vpro64":
        group = VPRO64_BRIDGE_GROUP
        destination = root / "scripts/vpro64/dist-artifacts"
        destination.mkdir(parents=True)
        build_vpro64_bridge_zip(root, destination / VPRO64_BRIDGE_ASSET)
        exact_files(destination, ASSETS[group])
        validate_portable(destination, group, full)
        witness = {
            "schema": 1, "group": group, "version": full, "commit": os.environ["GITHUB_SHA"],
            "architectures": expected_architectures(group),
            "sha256": {VPRO64_BRIDGE_ASSET: sha256(destination / VPRO64_BRIDGE_ASSET)},
        }
        (destination / f"release-witness-{group}.json").write_text(
            json.dumps(witness, sort_keys=True) + "\n", encoding="utf-8")
        return
    if platform == "r":
        group = R_SDK_GROUP
        r_root = root / "r"
        destination = r_root / "dist-artifacts"
        destination.mkdir(parents=True)
        candidates = [
            p for search_dir in (r_root, root)
            if search_dir.is_dir()
            for p in search_dir.glob(f"vpro_{numeric}.tar.gz")
            if p.is_file() and not p.is_symlink()
        ]
        unique_candidates = list(dict.fromkeys(p.resolve() for p in candidates))
        require(len(unique_candidates) == 1,
                f"Expected exactly one built vpro_{numeric}.tar.gz, found {len(unique_candidates)}")
        validate_r_sdk(unique_candidates[0], full)
        shutil.copyfile(unique_candidates[0], destination / R_SDK_ASSET)
        exact_files(destination, ASSETS[group])
        validate_portable(destination, group, full)
        witness = {
            "schema": 1, "group": group, "version": full, "commit": os.environ["GITHUB_SHA"],
            "architectures": expected_architectures(group),
            "sha256": {R_SDK_ASSET: sha256(destination / R_SDK_ASSET)},
        }
        (destination / f"release-witness-{group}.json").write_text(
            json.dumps(witness, sort_keys=True) + "\n", encoding="utf-8")
        return

    arch = "universal" if platform == "macos" else os.environ["RELEASE_ARCH"]
    group = f"{platform}-{arch}"
    require(group in DESKTOP_ASSETS, f"Unsupported release target: {group}")
    app_root = root / "app"
    destination = app_root / "dist-artifacts"
    destination.mkdir(parents=True)  # Refuse stale outputs from a previous attempt.
    binary = app_root / "bin/VPro"
    if platform == "windows":
        binary = binary.with_suffix(".exe")
        check_cpu(binary, "pe", arch)
        installer = app_root / f"bin/VPro-{arch}-installer.exe"
        require(installer.is_file(), f"Missing exact NSIS output: {installer}")
        # NSIS has an x86 launcher even for ARM64; inspect the installed payload.
        with tempfile.TemporaryDirectory() as temporary:
            run_fn("7z", "x", "-y", str(installer), f"-o{temporary}")
            payloads = list(Path(temporary).rglob("VPro.exe"))
            require(len(payloads) == 1, "Missing/ambiguous NSIS application payload")
            check_cpu(payloads[0], "pe", arch)
            require(sha256(payloads[0]) == sha256(binary), "NSIS payload differs from built EXE")
        shutil.copyfile(binary, destination / ASSETS[group][0])
        with zipfile.ZipFile(destination / ASSETS[group][1], "w", zipfile.ZIP_DEFLATED) as archive:
            archive.write(binary, "VPro.exe")
        shutil.copyfile(installer, destination / ASSETS[group][2])
    elif platform == "linux":
        check_cpu(binary, "elf", arch)
        deb = unique_output(app_root, ".deb")
        validate_deb(deb, arch, full)
        rpm = unique_output(app_root, ".rpm")
        validate_rpm(rpm, arch, full)
        shutil.copyfile(deb, destination / ASSETS[group][0])
        shutil.copyfile(rpm, destination / ASSETS[group][1])
        with tarfile.open(destination / ASSETS[group][2], "w:gz") as archive:
            archive.add(binary, arcname="VPro")
    else:
        bundle = app_root / "bin/VPro.app"
        check_bundle(bundle, numeric)
        dmg = app_root / "bin/VPro.dmg"
        require(dmg.is_file(), "Missing exact DMG output")
        with tempfile.TemporaryDirectory() as temporary:
            mount = Path(temporary) / "mount"
            mount.mkdir()
            run_fn("hdiutil", "attach", "-readonly", "-nobrowse", "-mountpoint", str(mount), str(dmg))
            try:
                check_bundle(mount / "VPro.app", numeric)
                require(sha256(mount / "VPro.app/Contents/MacOS/VPro") ==
                        sha256(bundle / "Contents/MacOS/VPro"), "DMG payload differs")
            finally:
                run_fn("hdiutil", "detach", str(mount))
        shutil.copyfile(dmg, destination / ASSETS[group][0])
        run_fn("ditto", "-c", "-k", "--keepParent", str(bundle), str(destination / ASSETS[group][1]))
    exact_files(destination, ASSETS[group])
    validate_portable(destination, group, full)
    witness = {
        "schema": 1, "group": group, "version": full, "commit": os.environ["GITHUB_SHA"],
        "architectures": expected_architectures(group),
        "sha256": {name: sha256(destination / name) for name in ASSETS[group]},
    }
    (destination / f"release-witness-{group}.json").write_text(
        json.dumps(witness, sort_keys=True) + "\n", encoding="utf-8")


def manifest(directory, *, scope=None):
    full, _ = release_version(scope)
    active_groups, active_required = active_release_set(scope)
    witnesses = {f"release-witness-{group}.json" for group in active_groups}
    exact_files(directory, active_required | witnesses)
    for group in active_groups:
        witness = json.loads((directory / f"release-witness-{group}.json").read_text(encoding="utf-8"))
        expected = {
            "schema": 1, "group": group, "version": full, "commit": os.environ["GITHUB_SHA"],
            "architectures": expected_architectures(group),
            "sha256": {name: sha256(directory / name) for name in ASSETS[group]},
        }
        require(witness == expected, f"Invalid provenance/CPU witness: {group}")
        validate_portable(directory, group, full)
    content = "".join(f"{sha256(directory / name)}  {name}\n" for name in sorted(active_required))
    (directory / MANIFEST).write_text(content, encoding="ascii", newline="\n")
    Path("release-assets.txt").write_text(
        "".join(f"{directory / name}\n" for name in sorted(active_required | {MANIFEST})),
        encoding="utf-8", newline="\n")


def dev_package(root, platform, *, run_fn=run):
    full, _ = release_version("full")
    if platform == "vpro64":
        group = VPRO64_BRIDGE_GROUP
        destination = root / "scripts/vpro64/dist-artifacts"
        destination.mkdir(parents=True)
        build_vpro64_bridge_zip(root, destination / VPRO64_BRIDGE_ASSET)
        exact_files(destination, DEV_ASSETS[group])
        witness = {
            "schema": 1,
            "mode": "dev",
            "group": group,
            "version": full,
            "commit": os.environ["GITHUB_SHA"],
            "architectures": expected_architectures(group),
            "sha256": {VPRO64_BRIDGE_ASSET: sha256(destination / VPRO64_BRIDGE_ASSET)},
        }
        (destination / f"release-witness-{group}.json").write_text(
            json.dumps(witness, sort_keys=True) + "\n", encoding="utf-8")
        return
    arch = os.environ["RELEASE_ARCH"]
    group = f"{platform}-{arch}"
    require(group in DEV_ASSETS, f"Unsupported dev release target: {group}")
    app_root = root / "app"
    destination = app_root / "dist-artifacts"
    destination.mkdir(parents=True)
    binary = app_root / "bin/VPro"
    if platform == "windows":
        binary = binary.with_suffix(".exe")
        check_cpu(binary, "pe", arch)
        installer = app_root / f"bin/VPro-{arch}-installer.exe"
        require(installer.is_file(), f"Missing exact NSIS output: {installer}")
        with tempfile.TemporaryDirectory() as temporary:
            run_fn("7z", "x", "-y", str(installer), f"-o{temporary}")
            payloads = list(Path(temporary).rglob("VPro.exe"))
            require(len(payloads) == 1, "Missing/ambiguous NSIS application payload")
            check_cpu(payloads[0], "pe", arch)
            require(sha256(payloads[0]) == sha256(binary), "NSIS payload differs from built EXE")
        shutil.copyfile(installer, destination / DEV_ASSETS[group][0])
    elif platform == "linux":
        check_cpu(binary, "elf", arch)
        deb = unique_output(app_root, ".deb")
        validate_deb(deb, arch, full)
        rpm = unique_output(app_root, ".rpm")
        validate_rpm(rpm, arch, full)
        shutil.copyfile(deb, destination / DEV_ASSETS[group][0])
        shutil.copyfile(rpm, destination / DEV_ASSETS[group][1])
    else:
        raise ValueError(f"Unsupported dev platform: {platform}")
    exact_files(destination, DEV_ASSETS[group])
    witness = {
        "schema": 1,
        "mode": "dev",
        "group": group,
        "version": full,
        "commit": os.environ["GITHUB_SHA"],
        "architectures": expected_architectures(group),
        "sha256": {name: sha256(destination / name) for name in DEV_ASSETS[group]},
    }
    (destination / f"release-witness-{group}.json").write_text(
        json.dumps(witness, sort_keys=True) + "\n", encoding="utf-8")
