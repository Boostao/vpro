"""Fail-closed release packaging, CPU witnesses and CI-only version preparation."""

import argparse
import json
import os
from pathlib import Path
import subprocess
import sys

_SCRIPTS_DIR = str(Path(__file__).resolve().parent)
if _SCRIPTS_DIR not in sys.path:
    sys.path.insert(0, _SCRIPTS_DIR)

from lib.release_binary import (  # noqa: E402
    _rpm_header_strings,
    build_vpro64_bridge_zip,
    check_bundle,
    check_cpu,
    cpu,
    deb_members,
    is_windows_system_dll,
    pe_imports,
    rpm_version,
    tar_payload,
    validate_deb,
    validate_pe_imports,
    validate_portable,
    validate_r_sdk,
    validate_rpm,
    validate_vpro64_bridge,
)
from lib.release_constants import (  # noqa: E402
    ARCHES,
    ASSETS,
    DEFAULT_STANDARDS,
    DESKTOP_ASSETS,
    DESKTOP_GROUPS,
    DESKTOP_REQUIRED,
    DEV_ALLOWED_ASSETS,
    DEV_APP_TRIGGER_FILES,
    DEV_APP_TRIGGER_PREFIXES,
    DEV_ASSETS,
    DEV_BUILD_METADATA,
    DEV_CORE_REQUIRED,
    DEV_GROUPS,
    DEV_MANIFEST,
    DEV_MAX_BUILDS,
    DEV_OPTIONAL_ASSETS,
    DEV_REQUIRED,
    DEV_TAG_PREFIX,
    GROUPS,
    LEGACY_REPOSITORIES,
    MANIFEST,
    METADATA,
    R_METADATA,
    R_SDK_ASSET,
    R_SDK_GROUP,
    RELEASE_MANIFEST,
    REPOSITORY,
    REQUIRED,
    RPM_HEADER_MAGIC,
    SCOPES,
    VPRO64_BRIDGE_ASSET,
    VPRO64_BRIDGE_ENTRIES,
    VPRO64_BRIDGE_GROUP,
    WINDOWS_SYSTEM_DLLS,
    WINDOWS_TOOLCHAINS,
    active_release_set,
    exact_files,
    expected_architectures,
    infer_build_mode,
    release_scope,
    release_version,
    replace_once,
    require,
    run,
    sha256,
    unique_output,
    version,
    windows_toolchain,
)
from lib.release_dev import (  # noqa: E402
    _has_desktop_changes,
    _is_dev_release,
    _release_sort_key,
    _sanitize_commit_subject,
    dev_manifest,
    dev_plan,
    dev_remote,
    dev_verify,
    make_dev_identity,
    next_dev_numeric,
    prune_dev_releases as _prune_dev_releases,
    sync_dev_manifest as _sync_dev_manifest,
    validate_dev_build,
    validate_dev_manifest,
)
from lib.release_manifests import (  # noqa: E402
    normalize_legacy_manifest,
    parse_manifest,
    release_manifest,
    remote,
    standards_metadata,
    sync_release_manifest as _sync_release_manifest,
    validate_channel_entry,
    validate_download_url,
    validate_release_manifest,
    validate_whats_new,
    verify,
    wait_pages_artifact,
)
from lib.release_packaging import (  # noqa: E402
    check_source_tag,
    dev_package as _dev_package,
    manifest,
    package as _package,
    prepare_metadata as _prepare_metadata,
    validate_source_tag,
)

__all__ = [
    "ARCHES",
    "ASSETS",
    "DEFAULT_STANDARDS",
    "DESKTOP_ASSETS",
    "DESKTOP_GROUPS",
    "DESKTOP_REQUIRED",
    "DEV_ALLOWED_ASSETS",
    "DEV_APP_TRIGGER_FILES",
    "DEV_APP_TRIGGER_PREFIXES",
    "DEV_ASSETS",
    "DEV_BUILD_METADATA",
    "DEV_CORE_REQUIRED",
    "DEV_GROUPS",
    "DEV_MANIFEST",
    "DEV_MAX_BUILDS",
    "DEV_OPTIONAL_ASSETS",
    "DEV_REQUIRED",
    "DEV_TAG_PREFIX",
    "GROUPS",
    "LEGACY_REPOSITORIES",
    "MANIFEST",
    "METADATA",
    "RELEASE_MANIFEST",
    "REPOSITORY",
    "REQUIRED",
    "RPM_HEADER_MAGIC",
    "R_METADATA",
    "R_SDK_ASSET",
    "R_SDK_GROUP",
    "SCOPES",
    "VPRO64_BRIDGE_ASSET",
    "VPRO64_BRIDGE_ENTRIES",
    "VPRO64_BRIDGE_GROUP",
    "WINDOWS_SYSTEM_DLLS",
    "WINDOWS_TOOLCHAINS",
    "_has_desktop_changes",
    "_is_dev_release",
    "_release_sort_key",
    "_rpm_header_strings",
    "_sanitize_commit_subject",
    "active_release_set",
    "build_arg_parser",
    "build_vpro64_bridge_zip",
    "check_bundle",
    "check_cpu",
    "check_source_tag",
    "cpu",
    "deb_members",
    "dev_manifest",
    "dev_package",
    "dev_plan",
    "dev_remote",
    "dev_verify",
    "exact_files",
    "expected_architectures",
    "infer_build_mode",
    "is_windows_system_dll",
    "main",
    "make_dev_identity",
    "manifest",
    "next_dev_numeric",
    "normalize_legacy_manifest",
    "package",
    "parse_manifest",
    "pe_imports",
    "prepare_metadata",
    "prune_dev_releases",
    "release_manifest",
    "release_scope",
    "release_version",
    "remote",
    "replace_once",
    "require",
    "rpm_version",
    "run",
    "sha256",
    "standards_metadata",
    "subprocess",
    "sync_dev_manifest",
    "sync_release_manifest",
    "tar_payload",
    "unique_output",
    "validate_channel_entry",
    "validate_deb",
    "validate_dev_build",
    "validate_dev_manifest",
    "validate_download_url",
    "validate_pe_imports",
    "validate_portable",
    "validate_r_sdk",
    "validate_release_manifest",
    "validate_rpm",
    "validate_source_tag",
    "validate_vpro64_bridge",
    "validate_whats_new",
    "verify",
    "version",
    "wait_pages_artifact",
    "windows_toolchain",
]


def prepare_metadata(root, *, target="app", scope=None):
    return _prepare_metadata(root, target=target, scope=scope, run_fn=run)


def package(root, platform, *, scope=None):
    return _package(root, platform, scope=scope, run_fn=run)


def dev_package(root, platform):
    return _dev_package(root, platform, run_fn=run)


def sync_release_manifest(output, *, base_manifest=None, releases_json=None,
                          asset_loader=None, repository=REPOSITORY):
    return _sync_release_manifest(
        output,
        base_manifest=base_manifest,
        releases_json=releases_json,
        asset_loader=asset_loader,
        repository=repository,
        run_fn=run,
    )


def sync_dev_manifest(output, *, keep=DEV_MAX_BUILDS, releases_json=None,
                      asset_loader=None, repository=REPOSITORY):
    return _sync_dev_manifest(
        output,
        keep=keep,
        releases_json=releases_json,
        asset_loader=asset_loader,
        repository=repository,
        run_fn=run,
    )


def prune_dev_releases(*, keep=DEV_MAX_BUILDS, releases_json=None,
                       dry_run=False, deleter=None, repository=REPOSITORY):
    return _prune_dev_releases(
        keep=keep,
        releases_json=releases_json,
        dry_run=dry_run,
        deleter=deleter,
        repository=repository,
        run_fn=run,
    )


def build_arg_parser():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    ver_cmd = commands.add_parser("version")
    ver_cmd.add_argument("--scope", choices=SCOPES)
    whats_new_cmd = commands.add_parser("whats-new")
    whats_new_cmd.add_argument("--scope", choices=SCOPES)
    whats_new_cmd.add_argument("--root", type=Path)
    src_cmd = commands.add_parser("source-tag")
    src_cmd.add_argument("--scope", choices=SCOPES)
    meta_cmd = commands.add_parser("metadata")
    meta_cmd.add_argument("--target", choices=("app", "r", "all"), default="app")
    meta_cmd.add_argument("--scope", choices=SCOPES)
    toolchain = commands.add_parser("toolchain")
    toolchain.add_argument("--arch", choices=ARCHES, required=True)
    packaging = commands.add_parser("package")
    packaging.add_argument("platform", choices=("windows", "macos", "linux", "r", "vpro64"))
    packaging.add_argument("--scope", choices=SCOPES)
    architecture = commands.add_parser("cpu")
    architecture.add_argument("path", type=Path)
    architecture.add_argument("--format", choices=("pe", "elf", "macho"), required=True)
    architecture.add_argument("--arch", choices=(*ARCHES, "universal"), required=True)
    portal_manifest = commands.add_parser("release-manifest")
    portal_manifest.add_argument("path", type=Path)
    portal_manifest.add_argument("--output", type=Path, required=True)
    portal_manifest.add_argument("--channel", choices=("stable", "preview"))
    portal_manifest.add_argument("--published-at")
    portal_manifest.add_argument("--base-manifest", type=Path)
    portal_manifest.add_argument("--default-channel", choices=("stable", "preview"))
    sync_manifest = commands.add_parser("sync-release-manifest")
    sync_manifest.add_argument("--output", type=Path, required=True)
    sync_manifest.add_argument("--base-manifest", type=Path)
    sync_manifest.add_argument("--releases-json", type=Path)
    dev_plan_cmd = commands.add_parser("dev-plan")
    dev_plan_cmd.add_argument("--root", type=Path)
    dev_plan_cmd.add_argument("--force", action="store_true")
    dev_plan_cmd.add_argument("--skip-ci-check", action="store_true")
    dev_plan_cmd.add_argument("--ci-runs-json", type=Path)
    dev_plan_cmd.add_argument("--releases-json", type=Path)
    dev_pkg_cmd = commands.add_parser("dev-package")
    dev_pkg_cmd.add_argument("platform", choices=("windows", "linux", "vpro64"))
    dev_manifest_cmd = commands.add_parser("dev-manifest")
    dev_manifest_cmd.add_argument("path", type=Path)
    dev_manifest_cmd.add_argument("--tag")
    dev_manifest_cmd.add_argument("--commit-subject")
    dev_manifest_cmd.add_argument("--published-at")
    dev_remote_cmd = commands.add_parser("dev-remote")
    dev_remote_cmd.add_argument("path", type=Path)
    dev_verify_cmd = commands.add_parser("dev-verify")
    dev_verify_cmd.add_argument("path", type=Path)
    dev_verify_cmd.add_argument("--manifest", type=Path, required=True)
    dev_verify_cmd.add_argument("--dev-build", type=Path, required=True)
    sync_dev_cmd = commands.add_parser("sync-dev-manifest")
    sync_dev_cmd.add_argument("--output", type=Path, required=True)
    sync_dev_cmd.add_argument("--keep", type=int, default=DEV_MAX_BUILDS)
    sync_dev_cmd.add_argument("--releases-json", type=Path)
    prune_dev_cmd = commands.add_parser("prune-dev")
    prune_dev_cmd.add_argument("--keep", type=int, default=DEV_MAX_BUILDS)
    prune_dev_cmd.add_argument("--releases-json", type=Path)
    prune_dev_cmd.add_argument("--dry-run", action="store_true")
    wait_pages_cmd = commands.add_parser("wait-pages-artifact")
    wait_pages_cmd.add_argument("--artifact-id", required=True)
    wait_pages_cmd.add_argument("--artifact-name", default="github-pages")
    wait_pages_cmd.add_argument("--run-id")
    wait_pages_cmd.add_argument("--attempts", type=int, default=20)
    wait_pages_cmd.add_argument("--interval", type=float, default=2.0)
    wait_pages_cmd.add_argument("--settle", type=float, default=3.0)
    for command in ("manifest", "remote", "verify"):
        subparser = commands.add_parser(command)
        subparser.add_argument("path", type=Path)
        subparser.add_argument("--scope", choices=SCOPES)
        if command == "remote":
            subparser.add_argument("--require-release-manifest", action="store_true")
        if command == "verify":
            subparser.add_argument("--manifest", type=Path, required=True)
            subparser.add_argument("--release-manifest", type=Path)
    return parser


def main():
    args = build_arg_parser().parse_args()
    if args.command == "version":
        resolved_scope = release_scope(args.scope)
        full, numeric = release_version(resolved_scope)
        env_prerelease = os.environ.get("RELEASE_PRERELEASE", "").strip().lower() == "true"
        mode = infer_build_mode(full, prerelease=env_prerelease)
        tag = f"r-v{full}" if resolved_scope == "r-only" else f"v{full}"
        with Path(os.environ["GITHUB_OUTPUT"]).open("a", encoding="utf-8") as output:
            output.write(f"version={full}\ntag={tag}\nbuild_mode={mode}\n")
            if args.scope is not None or "RELEASE_SCOPE" in os.environ:
                output.write(f"numeric={numeric}\nscope={resolved_scope}\n")
    elif args.command == "whats-new":
        validate_whats_new(args.root or Path.cwd(), scope=args.scope)
    elif args.command == "toolchain":
        print(json.dumps(windows_toolchain(args.arch), sort_keys=True))
    elif args.command == "source-tag":
        check_source_tag(args.scope)
    elif args.command == "metadata":
        prepare_metadata(Path.cwd(), target=args.target, scope=args.scope)
    elif args.command == "package":
        package(Path.cwd(), args.platform, scope=args.scope)
    elif args.command == "cpu":
        check_cpu(args.path, args.format, args.arch)
    elif args.command == "manifest":
        manifest(args.path, scope=args.scope)
    elif args.command == "release-manifest":
        release_manifest(
            args.path,
            args.output,
            channel=args.channel,
            published_at=args.published_at,
            base_manifest=args.base_manifest,
            default_channel=args.default_channel,
        )
    elif args.command == "sync-release-manifest":
        sync_release_manifest(
            args.output,
            base_manifest=args.base_manifest,
            releases_json=args.releases_json,
        )
    elif args.command == "dev-plan":
        plan = dev_plan(
            args.root or Path.cwd(),
            force=args.force,
            skip_ci_check=args.skip_ci_check,
            ci_runs_json=args.ci_runs_json,
            releases_json=args.releases_json,
        )
        print(plan["reason"])
        if "GITHUB_OUTPUT" in os.environ:
            with Path(os.environ["GITHUB_OUTPUT"]).open("a", encoding="utf-8") as output:
                output.write(f"should_build={'true' if plan['should_build'] else 'false'}\n")
                output.write(f"reason={_sanitize_commit_subject(plan['reason'])}\n")
                if plan["should_build"]:
                    for key in ("version", "numeric", "tag", "build_mode", "commit", "short_commit", "commit_subject"):
                        output.write(f"{key}={plan[key]}\n")
    elif args.command == "dev-package":
        dev_package(Path.cwd(), args.platform)
    elif args.command == "dev-manifest":
        dev_manifest(
            args.path,
            tag=args.tag,
            commit_subject=args.commit_subject,
            published_at=args.published_at,
        )
    elif args.command == "dev-remote":
        dev_remote(args.path)
    elif args.command == "dev-verify":
        dev_verify(args.path, args.manifest, args.dev_build)
    elif args.command == "sync-dev-manifest":
        sync_dev_manifest(
            args.output,
            keep=args.keep,
            releases_json=args.releases_json,
        )
    elif args.command == "prune-dev":
        summary = prune_dev_releases(
            keep=args.keep,
            releases_json=args.releases_json,
            dry_run=args.dry_run,
        )
        print(f"Kept {len(summary['kept'])} dev release(s); deleted {len(summary['deleted'])}.")
    elif args.command == "wait-pages-artifact":
        found = wait_pages_artifact(
            artifact_id=args.artifact_id,
            artifact_name=args.artifact_name,
            run_id=args.run_id,
            attempts=args.attempts,
            interval_seconds=args.interval,
            settle_seconds=args.settle,
        )
        print(f"Pages artifact {found['name']} (id={found['id']}) is visible.")
    elif args.command == "remote":
        remote(args.path, require_release_manifest=args.require_release_manifest, scope=args.scope)
    else:
        verify(args.path, args.manifest, release_manifest_path=args.release_manifest, scope=args.scope)


if __name__ == "__main__":
    main()
