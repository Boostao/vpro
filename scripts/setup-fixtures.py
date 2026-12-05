#!/usr/bin/env python3
"""Provision, link, and verify external VPro development & oracle fixtures.

Uses Python 3.11+ standard library only (zero third-party pip dependencies).
Manifest contract: repo-root `fixtures.manifest.yml` + optional gitignored `fixtures.local.yml`.
"""

from __future__ import annotations

import argparse
import os
from pathlib import Path
import sys
from typing import Mapping, TextIO

_SCRIPTS_DIR = str(Path(__file__).resolve().parent)
if _SCRIPTS_DIR not in sys.path:
    sys.path.insert(0, _SCRIPTS_DIR)

from lib.fixtures_fetch import (  # noqa: E402
    BC_OPENMAPS_WFS_URL,
    BECWEB_PORTAL_URL,
    WFS_LAYER_TO_TILE_LAYER,
    download_url,
    extract_zip_member,
    fetch_access_exports,
    fetch_public_fixtures,
    fetch_spatial_fixtures,
    install_maps_to_data_dir,
    validate_zip_member_name,
)
from lib.fixtures_manifest import (  # noqa: E402
    DEFAULT_CACHE_SUBDIR,
    ENV_DATA_DIR,
    ENV_FIXTURE_DIR,
    ENV_FIXTURES_FILE,
    ENV_FIXTURES_MANIFEST,
    FixtureEntry,
    FixtureError,
    FixtureManifest,
    ResolvedFixture,
    compute_sha256,
    load_local_overrides,
    load_manifest,
    parse_local_overrides_text,
    parse_manifest_text,
    resolve_cache_dir,
    resolve_cache_dir_str,
    resolve_fixture,
    resolve_local_file_path,
    resolve_manifest_path,
    resolve_vpro_data_dir,
    resolve_vpro_data_dir_str,
    safe_resolve_under,
    validate_safe_rel_path,
    write_local_overrides,
)

__all__ = [
    "BC_OPENMAPS_WFS_URL",
    "BECWEB_PORTAL_URL",
    "DEFAULT_CACHE_SUBDIR",
    "ENV_DATA_DIR",
    "ENV_FIXTURE_DIR",
    "ENV_FIXTURES_FILE",
    "ENV_FIXTURES_MANIFEST",
    "FixtureEntry",
    "FixtureError",
    "FixtureManifest",
    "ResolvedFixture",
    "WFS_LAYER_TO_TILE_LAYER",
    "build_arg_parser",
    "compute_sha256",
    "download_url",
    "evaluate_status",
    "extract_zip_member",
    "fetch_access_exports",
    "fetch_public_fixtures",
    "fetch_spatial_fixtures",
    "install_maps_to_data_dir",
    "link_fixtures",
    "load_local_overrides",
    "load_manifest",
    "main",
    "parse_local_overrides_text",
    "parse_manifest_text",
    "render_status_table",
    "resolve_cache_dir",
    "resolve_cache_dir_str",
    "resolve_fixture",
    "resolve_local_file_path",
    "resolve_manifest_path",
    "resolve_vpro_data_dir",
    "resolve_vpro_data_dir_str",
    "safe_resolve_under",
    "validate_safe_rel_path",
    "validate_zip_member_name",
    "verify_fixtures",
    "write_local_overrides",
]


def link_fixtures(
    manifest: FixtureManifest,
    local_file: Path,
    assignments: list[str],
    *,
    verify_hash: bool = True,
    out: TextIO = sys.stdout,
) -> dict[str, str]:
    """Validate KEY=PATH assignments and atomically update fixtures.local.yml."""
    if not assignments:
        raise FixtureError("at least one KEY=PATH argument is required")

    overrides = load_local_overrides(local_file)
    linked: dict[str, str] = {}

    for item in assignments:
        if "=" not in item:
            raise FixtureError(f"invalid link argument {item!r}: expected KEY=PATH")
        key, raw_path = item.split("=", 1)
        key = key.strip()
        raw_path = raw_path.strip()
        if key not in manifest.fixtures:
            raise FixtureError(f"unknown fixture key {key!r} (not declared in fixtures.manifest.yml)")
        if not raw_path:
            raise FixtureError(f"empty target path for fixture key {key!r}")

        entry = manifest.fixtures[key]
        target = Path(os.path.expanduser(raw_path)).resolve()
        if not target.exists():
            raise FixtureError(f"target path for {key!r} does not exist: {target}")
        if entry.kind == "dir" and not target.is_dir():
            raise FixtureError(f"fixture {key!r} expects a directory, got file: {target}")
        if entry.kind == "file" and not target.is_file():
            raise FixtureError(f"fixture {key!r} expects a file, got directory: {target}")

        if verify_hash and entry.kind == "file" and entry.sha256:
            actual_sha = compute_sha256(target)
            if actual_sha.lower() != entry.sha256.lower():
                raise FixtureError(
                    f"SHA-256 mismatch for {key!r} ({target}): "
                    f"expected {entry.sha256.lower()}, got {actual_sha.lower()}"
                )

        overrides[key] = str(target)
        linked[key] = str(target)

    write_local_overrides(local_file, overrides)
    for key, target_str in linked.items():
        print(f"[linked] {key} -> {target_str}", file=out)
    print(f"Updated {local_file}", file=out)
    return overrides


def evaluate_status(
    manifest: FixtureManifest,
    overrides: Mapping[str, str],
    cache_dir: Path,
    *,
    local_file_dir: Path | None = None,
    verify_hash: bool = False,
) -> list[tuple[ResolvedFixture, str]]:
    """Resolve every manifest entry and optionally verify SHA-256 hashes."""
    rows: list[tuple[ResolvedFixture, str]] = []
    for entry in manifest.fixtures.values():
        resolved = resolve_fixture(entry, overrides, cache_dir, local_file_dir=local_file_dir)
        sha_state = "-"
        if resolved.exists and entry.kind == "file" and entry.sha256:
            if verify_hash:
                actual = compute_sha256(resolved.path)
                sha_state = "ok" if actual.lower() == entry.sha256.lower() else "MISMATCH"
            else:
                sha_state = "unchecked"
        rows.append((resolved, sha_state))
    return rows


def render_status_table(rows: list[tuple[ResolvedFixture, str]], *, out: TextIO = sys.stdout) -> None:
    headers = ("KEY", "TIER", "SOURCE", "SHA256", "PATH")
    table_rows = [
        (res.key, res.tier, res.source, sha_state, str(res.path))
        for res, sha_state in rows
    ]
    widths = [
        max(len(headers[i]), *(len(r[i]) for r in table_rows)) if table_rows else len(headers[i])
        for i in range(len(headers))
    ]
    fmt = f"{{:<{widths[0]}}}  {{:<{widths[1]}}}  {{:<{widths[2]}}}  {{:<{widths[3]}}}  {{}}"
    print(fmt.format(*headers), file=out)
    print(fmt.format(*("-" * w for w in widths)), file=out)
    for row in table_rows:
        print(fmt.format(*row), file=out)


def verify_fixtures(
    rows: list[tuple[ResolvedFixture, str]],
    *,
    required_tiers: set[str],
) -> list[str]:
    """Return a list of verification error messages (empty means valid)."""
    errors: list[str] = []
    for res, sha_state in rows:
        if sha_state == "MISMATCH":
            errors.append(f"{res.key} ({res.tier}): SHA-256 mismatch at {res.path}")
        if not res.exists:
            if res.overridden:
                errors.append(f"{res.key} ({res.tier}): overridden path missing or wrong type at {res.path}")
            elif res.tier in required_tiers:
                errors.append(f"{res.key} ({res.tier}): required fixture missing at {res.path}")
    return errors


def build_arg_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="setup-fixtures.py",
        description="Provision, link, and verify external VPro development/oracle fixtures.",
    )
    subparsers = parser.add_subparsers(dest="command", required=True)

    def add_common_args(sub: argparse.ArgumentParser) -> None:
        sub.add_argument("--manifest", help="Path to fixtures.manifest.yml (default: auto-discover)")
        sub.add_argument("--local-file", help="Path to fixtures.local.yml (default: <manifestDir>/fixtures.local.yml)")
        sub.add_argument("--cache-dir", help="Override fixture cache directory (default: $VPRO_FIXTURE_DIR or OS cache)")

    p_fetch = subparsers.add_parser("fetch", help="Download public fixtures (and optional spatial/access tiers)")
    add_common_args(p_fetch)
    p_fetch.add_argument("--with-spatial", action="store_true", help="Fetch BC OpenMaps WFS and build PMTiles via tippecanoe")
    p_fetch.add_argument("--install-maps", action="store_true", help="Install built/linked PMTiles into <vpro_data_dir>/maps/")
    p_fetch.add_argument("--symlink-maps", action="store_true", help="Symlink instead of copying when used with --install-maps")
    p_fetch.add_argument("--with-access-exports", action="store_true", help="Shallow sparse-clone VPro64_forAI exports")
    p_fetch.add_argument("--force", action="store_true", help="Re-download/rebuild even if cached files are valid")
    p_fetch.add_argument("--dry-run", action="store_true", help="Print actions without downloading or writing files")

    p_link = subparsers.add_parser("link", help="Link local files/directories into fixtures.local.yml")
    p_link.add_argument("--manifest", help="Path to fixtures.manifest.yml (default: auto-discover)")
    p_link.add_argument("--local-file", help="Path to fixtures.local.yml (default: <manifestDir>/fixtures.local.yml)")
    p_link.add_argument("assignments", nargs="+", metavar="KEY=PATH", help="Fixture override(s) in KEY=PATH format")

    p_status = subparsers.add_parser("status", help="Show resolved path and cache/override status for all fixtures")
    add_common_args(p_status)
    p_status.add_argument("--verify-hash", action="store_true", help="Compute and verify SHA-256 digests")

    p_verify = subparsers.add_parser("verify", help="Verify required fixture tiers exist and match SHA-256")
    add_common_args(p_verify)
    p_verify.add_argument(
        "--verify-hash",
        action=argparse.BooleanOptionalAction,
        default=True,
        help="Verify SHA-256 digests (default: enabled; pass --no-verify-hash for existence-only)",
    )
    p_verify.add_argument("--tier", action="append", dest="tiers", help="Required tier(s) to verify (repeatable; default: public)")
    p_verify.add_argument("--with-spatial", action="store_true", help="Also require tier: spatial")
    p_verify.add_argument("--with-access-exports", action="store_true", help="Also require tier: access_exports")
    p_verify.add_argument("--with-private", action="store_true", help="Also require tier: private")

    return parser


def main(argv: list[str] | None = None, *, out: TextIO = sys.stdout, err: TextIO = sys.stderr) -> int:
    parser = build_arg_parser()
    args = parser.parse_args(argv)
    try:
        manifest_path = resolve_manifest_path(getattr(args, "manifest", None))
        manifest = load_manifest(manifest_path)
        local_file = resolve_local_file_path(manifest_path, getattr(args, "local_file", None))

        if args.command == "link":
            link_fixtures(manifest, local_file, args.assignments, verify_hash=True, out=out)
            return 0

        cache_dir = resolve_cache_dir(
            getattr(args, "cache_dir", None),
            default_subdir=manifest.default_cache_subdir,
        )
        overrides = load_local_overrides(local_file)

        if args.command == "fetch":
            fetch_public_fixtures(
                manifest,
                cache_dir,
                overrides=overrides,
                local_file_dir=local_file.parent,
                force=args.force,
                dry_run=args.dry_run,
                out=out,
            )
            if args.with_spatial:
                fetch_spatial_fixtures(manifest, cache_dir, force=args.force, dry_run=args.dry_run, out=out)
            if args.with_access_exports:
                fetch_access_exports(manifest, cache_dir, force=args.force, dry_run=args.dry_run, out=out)
            if args.install_maps:
                install_maps_to_data_dir(
                    manifest,
                    overrides,
                    cache_dir,
                    local_file_dir=local_file.parent,
                    symlink=args.symlink_maps,
                    force=args.force,
                    dry_run=args.dry_run,
                    out=out,
                )
            return 0

        if args.command == "status":
            rows = evaluate_status(
                manifest,
                overrides,
                cache_dir,
                local_file_dir=local_file.parent,
                verify_hash=args.verify_hash,
            )
            render_status_table(rows, out=out)
            return 0

        if args.command == "verify":
            required_tiers = set(args.tiers) if args.tiers else {"public"}
            if args.with_spatial:
                required_tiers.add("spatial")
            if args.with_access_exports:
                required_tiers.add("access_exports")
            if args.with_private:
                required_tiers.add("private")
            rows = evaluate_status(
                manifest,
                overrides,
                cache_dir,
                local_file_dir=local_file.parent,
                verify_hash=args.verify_hash,
            )
            render_status_table(rows, out=out)
            errors = verify_fixtures(rows, required_tiers=required_tiers)
            if errors:
                print("\nFixture verification failed:", file=err)
                for msg in errors:
                    print(f"  - {msg}", file=err)
                return 1
            print(f"\nVerified required fixture tier(s): {', '.join(sorted(required_tiers))}", file=out)
            return 0

        parser.error(f"unknown command: {args.command}")
        return 2
    except FixtureError as exc:
        print(f"error: {exc}", file=err)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
