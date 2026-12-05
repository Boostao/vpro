"""Download, zip extraction, spatial PMTiles, and sparse-git fetchers for VPro fixtures."""

from __future__ import annotations

import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import shutil
import stat
import subprocess
import sys
import tempfile
from typing import Any, Mapping, TextIO
import urllib.error
import urllib.parse
import urllib.request
import zipfile

from lib.fixtures_manifest import (
    FixtureEntry,
    FixtureError,
    FixtureManifest,
    _CHUNK_SIZE,
    _WINDOWS_DRIVE_RE,
    compute_sha256,
    resolve_fixture,
    resolve_vpro_data_dir,
    safe_resolve_under,
    validate_safe_rel_path,
)


BC_OPENMAPS_WFS_URL = "https://openmaps.gov.bc.ca/geo/pub/ows"
BECWEB_PORTAL_URL = "https://www.for.gov.bc.ca/hre/becweb/"

WFS_LAYER_TO_TILE_LAYER: dict[str, str] = {
    "pub:WHSE_FOREST_VEGETATION.BEC_BIOGEOCLIMATIC_POLY": "bgc",
    "pub:WHSE_TERRESTRIAL_ECOLOGY.ERC_ECOSECTIONS_SP": "ecosections",
    "pub:WHSE_ADMIN_BOUNDARIES.ADM_NR_DISTRICTS_SPG": "nr_districts",
}


def validate_zip_member_name(member_name: str) -> str:
    """Reject absolute paths, drive prefixes, backslashes, or '..' traversal segments."""
    if not member_name or "\x00" in member_name:
        raise FixtureError(f"unsafe zip member name: {member_name!r}")
    if member_name.startswith("/") or member_name.startswith("\\") or _WINDOWS_DRIVE_RE.match(member_name):
        raise FixtureError(f"zip-slip rejected: absolute zip member path {member_name!r}")
    normalized = member_name.replace("\\", "/")
    parts = normalized.split("/")
    if any(part in ("", ".", "..") for part in parts):
        raise FixtureError(f"zip-slip rejected: traversal segment in zip member {member_name!r}")
    return member_name


def extract_zip_member(
    zip_path: Path,
    member_name: str,
    dest_path: Path,
    *,
    cache_root: Path,
    expected_sha256: str = "",
) -> str:
    """Safely extract a single zip member, rejecting zip-slip/symlinks and verifying SHA-256."""
    validate_zip_member_name(member_name)
    base_resolved = cache_root.resolve()
    dest_resolved = dest_path.resolve()
    if not dest_resolved.is_relative_to(base_resolved):
        raise FixtureError(f"zip-slip rejected: destination {dest_path} escapes {cache_root}")

    with zipfile.ZipFile(zip_path, "r") as zf:
        try:
            info = zf.getinfo(member_name)
        except KeyError as exc:
            raise FixtureError(f"zip member {member_name!r} not found in {zip_path.name}") from exc

        validate_zip_member_name(info.filename)
        if info.is_dir():
            raise FixtureError(f"zip member {member_name!r} is a directory, expected file")
        mode = info.external_attr >> 16
        if stat.S_ISLNK(mode):
            raise FixtureError(f"zip-slip rejected: symlink member {member_name!r}")

        dest_resolved.parent.mkdir(parents=True, exist_ok=True)
        tmp_path: Path | None = None
        digest = hashlib.sha256()
        try:
            with zf.open(info, "r") as src:
                fd, tmp_name = tempfile.mkstemp(prefix=".extract.", suffix=".tmp", dir=str(dest_resolved.parent))
                tmp_path = Path(tmp_name)
                with os.fdopen(fd, "wb") as dst:
                    while True:
                        chunk = src.read(_CHUNK_SIZE)
                        if not chunk:
                            break
                        digest.update(chunk)
                        dst.write(chunk)
                    dst.flush()
                    os.fsync(dst.fileno())
            actual_sha = digest.hexdigest()
            if expected_sha256 and actual_sha.lower() != expected_sha256.lower():
                raise FixtureError(
                    f"SHA-256 mismatch for {member_name}: expected {expected_sha256.lower()}, got {actual_sha.lower()}"
                )
            os.replace(tmp_path, dest_resolved)
            return actual_sha
        except Exception:
            if tmp_path is not None:
                tmp_path.unlink(missing_ok=True)
            raise


def _format_http_error_hint(url: str, fixture_key: str) -> str:
    key_hint = fixture_key or "<key>"
    lines = []
    if (
        "for.gov.bc.ca" in url.lower()
        or "becweb" in url.lower()
        or fixture_key in ("becdb_v13_zip", "bc_plant_taxa_zip")
    ):
        lines.append(
            f"BC BECWeb archive URLs occasionally move when standards are updated. "
            f"Check {BECWEB_PORTAL_URL} for the current download."
        )
    lines.append(
        f"You can download the file locally and register it via: "
        f"python3 scripts/setup-fixtures.py link {key_hint}=<local_path>"
    )
    return " ".join(lines)


def download_url(
    url: str,
    dest_path: Path,
    *,
    expected_sha256: str = "",
    fixture_key: str = "",
    timeout: int = 120,
) -> str:
    """Stream-download an HTTP/HTTPS URL atomically with optional SHA-256 verification."""
    parsed = urllib.parse.urlparse(url)
    if parsed.scheme not in ("http", "https"):
        raise FixtureError(f"unsupported download URL scheme {parsed.scheme!r} for {url!r}")

    dest_path.parent.mkdir(parents=True, exist_ok=True)
    req = urllib.request.Request(url, headers={"User-Agent": "vpro-setup-fixtures/1.0"})
    digest = hashlib.sha256()
    tmp_path: Path | None = None
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            fd, tmp_name = tempfile.mkstemp(prefix=".download.", suffix=".tmp", dir=str(dest_path.parent))
            tmp_path = Path(tmp_name)
            with os.fdopen(fd, "wb") as dst:
                while True:
                    chunk = resp.read(_CHUNK_SIZE)
                    if not chunk:
                        break
                    digest.update(chunk)
                    dst.write(chunk)
                dst.flush()
                os.fsync(dst.fileno())
        actual_sha = digest.hexdigest()
        if expected_sha256 and actual_sha.lower() != expected_sha256.lower():
            raise FixtureError(
                f"SHA-256 mismatch for {fixture_key or dest_path.name} ({url}): "
                f"expected {expected_sha256.lower()}, got {actual_sha.lower()}"
            )
        os.replace(tmp_path, dest_path)
        return actual_sha
    except urllib.error.HTTPError as exc:
        code, reason = exc.code, exc.reason
        exc.close()
        if tmp_path is not None:
            tmp_path.unlink(missing_ok=True)
        hint = _format_http_error_hint(url, fixture_key)
        raise FixtureError(f"HTTP {code} downloading {url}: {reason}. {hint}") from None
    except urllib.error.URLError as exc:
        if tmp_path is not None:
            tmp_path.unlink(missing_ok=True)
        hint = _format_http_error_hint(url, fixture_key)
        raise FixtureError(f"Failed downloading {url}: {exc.reason}. {hint}") from exc
    except Exception:
        if tmp_path is not None:
            tmp_path.unlink(missing_ok=True)
        raise


def _is_valid_cached_file(path: Path, expected_sha256: str) -> bool:
    if not path.is_file():
        return False
    if not expected_sha256:
        return True
    return compute_sha256(path).lower() == expected_sha256.lower()


def fetch_public_fixtures(
    manifest: FixtureManifest,
    cache_dir: Path,
    *,
    overrides: Mapping[str, str] | None = None,
    local_file_dir: Path | None = None,
    force: bool = False,
    dry_run: bool = False,
    out: TextIO = sys.stdout,
    timeout: int = 120,
) -> int:
    """Fetch all `tier: public` fixtures, deduplicating zip_member archive downloads."""
    override_map = overrides or {}
    zip_groups: dict[str, list[FixtureEntry]] = {}
    direct_http: list[FixtureEntry] = []

    for entry in manifest.fixtures.values():
        if entry.tier != "public":
            continue
        if not force and entry.key in override_map:
            resolved = resolve_fixture(entry, override_map, cache_dir, local_file_dir=local_file_dir)
            if resolved.exists and _is_valid_cached_file(resolved.path, entry.sha256):
                print(f"[override] {entry.key} -> {resolved.path}", file=out)
                continue
        if entry.source_type == "zip_member":
            if not entry.url or not entry.zip_member:
                raise FixtureError(f"fixture {entry.key!r}: zip_member source requires 'url' and 'zip_member'")
            zip_groups.setdefault(entry.url, []).append(entry)
        elif entry.source_type == "http":
            if not entry.url:
                raise FixtureError(f"fixture {entry.key!r}: http source requires 'url'")
            direct_http.append(entry)
        else:
            raise FixtureError(f"fixture {entry.key!r}: unsupported public source_type {entry.source_type!r}")

    fetched_count = 0

    for url, entries in zip_groups.items():
        needed: list[tuple[FixtureEntry, Path]] = []
        for entry in entries:
            dest = safe_resolve_under(cache_dir, entry.rel_path)
            if not force and _is_valid_cached_file(dest, entry.sha256):
                print(f"[cached] {entry.key} -> {dest}", file=out)
            else:
                needed.append((entry, dest))
        if not needed:
            continue
        if dry_run:
            keys = ", ".join(e.key for e, _ in needed)
            print(f"[dry-run] download {url} (1 archive) -> extract {len(needed)} fixtures: {keys}", file=out)
            continue

        downloads_dir = cache_dir / ".downloads"
        downloads_dir.mkdir(parents=True, exist_ok=True)
        tmp_zip = downloads_dir / f".archive-{hashlib.sha256(url.encode('utf-8')).hexdigest()[:12]}.zip"
        try:
            print(f"[download] {url} (for {len(needed)} zip_member fixtures)", file=out)
            download_url(url, tmp_zip, fixture_key=needed[0][0].key, timeout=timeout)
            for entry, dest in needed:
                extract_zip_member(
                    tmp_zip,
                    entry.zip_member,
                    dest,
                    cache_root=cache_dir,
                    expected_sha256=entry.sha256,
                )
                print(f"[ok] {entry.key} -> {dest}", file=out)
                fetched_count += 1
        finally:
            tmp_zip.unlink(missing_ok=True)

    for entry in direct_http:
        dest = safe_resolve_under(cache_dir, entry.rel_path)
        if not force and _is_valid_cached_file(dest, entry.sha256):
            print(f"[cached] {entry.key} -> {dest}", file=out)
            continue
        if dry_run:
            print(f"[dry-run] download {entry.url} -> {dest}", file=out)
            continue
        print(f"[download] {entry.key}: {entry.url}", file=out)
        download_url(
            entry.url,
            dest,
            expected_sha256=entry.sha256,
            fixture_key=entry.key,
            timeout=timeout,
        )
        print(f"[ok] {entry.key} -> {dest}", file=out)
        fetched_count += 1

    return fetched_count


def _fetch_wfs_geojson(
    layer_name: str,
    dest_geojson: Path,
    *,
    wfs_url: str = BC_OPENMAPS_WFS_URL,
    page_size: int = 2000,
    timeout: int = 180,
) -> int:
    """Paginate a BC OpenMaps WFS 2.0.0 layer into a single EPSG:4326 GeoJSON FeatureCollection."""
    all_features: list[dict[str, Any]] = []
    start_index = 0

    while True:
        params = urllib.parse.urlencode(
            {
                "service": "WFS",
                "version": "2.0.0",
                "request": "GetFeature",
                "typeNames": layer_name,
                "outputFormat": "application/json",
                "srsName": "EPSG:4326",
                "count": str(page_size),
                "startIndex": str(start_index),
            }
        )
        req_url = f"{wfs_url}?{params}"
        req = urllib.request.Request(req_url, headers={"User-Agent": "vpro-setup-fixtures/1.0"})
        try:
            with urllib.request.urlopen(req, timeout=timeout) as resp:
                payload = json.loads(resp.read().decode("utf-8"))
        except urllib.error.HTTPError as exc:
            code, reason = exc.code, exc.reason
            exc.close()
            raise FixtureError(
                f"WFS fetch failed for {layer_name} at startIndex={start_index}: HTTP {code} {reason}"
            ) from None
        except (urllib.error.URLError, json.JSONDecodeError) as exc:
            raise FixtureError(f"WFS fetch failed for {layer_name} at startIndex={start_index}: {exc}") from exc

        features = payload.get("features")
        if not isinstance(features, list):
            raise FixtureError(f"WFS response for {layer_name} did not contain a GeoJSON 'features' list")
        all_features.extend(features)
        returned = len(features)
        if returned < page_size:
            break
        start_index += returned

    dest_geojson.parent.mkdir(parents=True, exist_ok=True)
    collection = {"type": "FeatureCollection", "features": all_features}
    dest_geojson.write_text(json.dumps(collection), encoding="utf-8")
    return len(all_features)


def fetch_spatial_fixtures(
    manifest: FixtureManifest,
    cache_dir: Path,
    *,
    force: bool = False,
    dry_run: bool = False,
    wfs_url: str = BC_OPENMAPS_WFS_URL,
    out: TextIO = sys.stdout,
) -> int:
    """Build spatial PMTiles archives from BC OpenMaps WFS via tippecanoe (-Z3 -z10)."""
    spatial_entries = [e for e in manifest.fixtures.values() if e.tier == "spatial"]
    if not spatial_entries:
        return 0

    for entry in spatial_entries:
        if entry.kind == "dir":
            dir_path = safe_resolve_under(cache_dir, entry.rel_path)
            if dry_run:
                print(f"[dry-run] mkdir {dir_path}", file=out)
            else:
                dir_path.mkdir(parents=True, exist_ok=True)

    file_entries = [e for e in spatial_entries if e.kind == "file" and e.source_type == "wfs_tippecanoe"]
    needed: list[tuple[FixtureEntry, Path]] = []
    for entry in file_entries:
        dest = safe_resolve_under(cache_dir, entry.rel_path)
        if not force and dest.is_file():
            print(f"[cached] {entry.key} -> {dest}", file=out)
        else:
            needed.append((entry, dest))

    if not needed:
        return 0

    tippecanoe_bin = shutil.which("tippecanoe")
    if not dry_run and not tippecanoe_bin:
        raise FixtureError(
            "tippecanoe not found on PATH. Install tippecanoe (https://github.com/felt/tippecanoe) "
            "or link pre-built PMTiles via `python3 scripts/setup-fixtures.py link spatial_bgc_v13_pmtiles=<path>`."
        )

    built = 0
    for entry, dest in needed:
        layers = [
            layer.strip()
            for layer in (entry.wfs_layers or entry.wfs_layer).split(",")
            if layer.strip()
        ]
        if not layers:
            raise FixtureError(f"spatial fixture {entry.key!r} missing wfs_layer / wfs_layers")
        if dry_run:
            print(f"[dry-run] fetch WFS {', '.join(layers)} -> tippecanoe -Z3 -z10 -> {dest}", file=out)
            continue

        dest.parent.mkdir(parents=True, exist_ok=True)
        with tempfile.TemporaryDirectory(prefix="vpro-wfs-", dir=str(dest.parent)) as tmp_dir_str:
            tmp_dir = Path(tmp_dir_str)
            layer_args: list[str] = []
            for idx, wfs_layer in enumerate(layers):
                tile_layer = WFS_LAYER_TO_TILE_LAYER.get(wfs_layer, f"layer_{idx}")
                geojson_path = tmp_dir / f"{tile_layer}.geojson"
                print(f"[wfs] fetching {wfs_layer} -> {tile_layer}", file=out)
                count = _fetch_wfs_geojson(wfs_layer, geojson_path, wfs_url=wfs_url)
                print(f"[wfs] fetched {count} features for {tile_layer}", file=out)
                layer_args.extend(["-L", f"{tile_layer}:{geojson_path}"])

            tmp_pmtiles = tmp_dir / dest.name
            cmd = [
                str(tippecanoe_bin),
                "-o",
                str(tmp_pmtiles),
                "--force",
                "-Z3",
                "-z10",
                "--coalesce-densest-as-needed",
                "--extend-zooms-if-still-dropping",
                *layer_args,
            ]
            print(f"[tippecanoe] building {dest.name}", file=out)
            proc = subprocess.run(cmd, check=False, capture_output=True, text=True)
            if proc.returncode != 0:
                raise FixtureError(
                    f"tippecanoe failed for {entry.key} (exit {proc.returncode}): {proc.stderr.strip()}"
                )
            os.replace(tmp_pmtiles, dest)
            print(f"[ok] {entry.key} -> {dest}", file=out)
            built += 1

    return built


def _atomic_copy_file(src_path: Path, dest_path: Path) -> None:
    """Atomically copy src_path to dest_path via fsynced temp file (never leaking an fd)."""
    with src_path.open("rb") as src:
        fd, tmp_name = tempfile.mkstemp(prefix=".map.", suffix=".tmp", dir=str(dest_path.parent))
        tmp_path = Path(tmp_name)
        try:
            with os.fdopen(fd, "wb") as dst:
                shutil.copyfileobj(src, dst, length=_CHUNK_SIZE)
                dst.flush()
                os.fsync(dst.fileno())
            os.replace(tmp_path, dest_path)
        except Exception:
            tmp_path.unlink(missing_ok=True)
            raise


def install_maps_to_data_dir(
    manifest: FixtureManifest,
    overrides: Mapping[str, str],
    cache_dir: Path,
    *,
    local_file_dir: Path | None = None,
    data_dir: Path | None = None,
    symlink: bool = False,
    force: bool = False,
    dry_run: bool = False,
    out: TextIO = sys.stdout,
) -> list[Path]:
    """Install built or linked PMTiles archives into `<vpro_data_dir>/maps/`."""
    target_data_dir = resolve_vpro_data_dir() if data_dir is None else data_dir
    maps_dir = target_data_dir / "maps"
    installed: list[Path] = []
    missing: list[str] = []

    for entry in manifest.fixtures.values():
        if entry.tier != "spatial" or entry.kind != "file" or not entry.rel_path.endswith(".pmtiles"):
            continue
        resolved = resolve_fixture(entry, overrides, cache_dir, local_file_dir=local_file_dir)
        if not resolved.exists:
            missing.append(entry.key)
            continue
        dest = maps_dir / resolved.path.name
        if dry_run:
            verb = "symlink" if symlink else "copy"
            print(f"[dry-run] {verb} {resolved.path} -> {dest}", file=out)
            installed.append(dest)
            continue

        maps_dir.mkdir(parents=True, exist_ok=True)
        if dest.exists() or dest.is_symlink():
            if not force:
                try:
                    if dest.resolve() == resolved.path.resolve():
                        print(f"[installed] {dest} (already up to date)", file=out)
                        installed.append(dest)
                        continue
                except OSError:
                    pass
            if symlink:
                dest.unlink(missing_ok=True)

        if symlink:
            os.symlink(resolved.path, dest)
            print(f"[installed] symlink {dest} -> {resolved.path}", file=out)
        else:
            _atomic_copy_file(resolved.path, dest)
            print(f"[installed] copied {resolved.path} -> {dest}", file=out)
        installed.append(dest)

    if missing and not installed:
        print(
            f"[warn] no spatial PMTiles found to install into {maps_dir} "
            f"(missing: {', '.join(missing)}). Run with --with-spatial or link existing PMTiles first.",
            file=out,
        )
    elif missing:
        print(f"[warn] skipped missing spatial PMTiles: {', '.join(missing)}", file=out)

    return installed


def fetch_access_exports(
    manifest: FixtureManifest,
    cache_dir: Path,
    *,
    force: bool = False,
    dry_run: bool = False,
    out: TextIO = sys.stdout,
) -> int:
    """Shallow sparse-clone `tier: access_exports` entries (e.g. VPro64_forAI)."""
    entries = [e for e in manifest.fixtures.values() if e.tier == "access_exports" and e.source_type == "git_sparse"]
    if not entries:
        return 0

    fetched = 0
    for entry in entries:
        dest = safe_resolve_under(cache_dir, entry.rel_path)
        if not force and dest.is_dir():
            print(f"[cached] {entry.key} -> {dest}", file=out)
            continue
        if not entry.url or not entry.sparse_path:
            raise FixtureError(f"fixture {entry.key!r}: git_sparse requires 'url' and 'sparse_path'")
        validate_safe_rel_path(entry.sparse_path)

        rel_posix = PurePosixPath(entry.rel_path)
        sparse_posix = PurePosixPath(entry.sparse_path)
        if rel_posix.parts[-len(sparse_posix.parts) :] != sparse_posix.parts:
            raise FixtureError(
                f"fixture {entry.key!r}: rel_path {entry.rel_path!r} must end with sparse_path {entry.sparse_path!r}"
            )
        repo_rel_parts = rel_posix.parts[: -len(sparse_posix.parts)]
        repo_dir = cache_dir.resolve() / Path(*repo_rel_parts) if repo_rel_parts else dest

        if dry_run:
            print(
                f"[dry-run] git clone --depth=1 --filter=blob:none --sparse {entry.url} {repo_dir} "
                f"&& git sparse-checkout set {entry.sparse_path}",
                file=out,
            )
            continue

        git_bin = shutil.which("git")
        if not git_bin:
            raise FixtureError("git not found on PATH; cannot fetch --with-access-exports")

        repo_dir.parent.mkdir(parents=True, exist_ok=True)
        if repo_dir.exists():
            shutil.rmtree(repo_dir)

        clone_cmd = [
            git_bin,
            "clone",
            "--depth=1",
            "--filter=blob:none",
            "--sparse",
            entry.url,
            str(repo_dir),
        ]
        proc = subprocess.run(clone_cmd, check=False, capture_output=True, text=True)
        if proc.returncode != 0:
            raise FixtureError(f"git clone failed for {entry.key}: {proc.stderr.strip()}")

        sparse_cmd = [git_bin, "-C", str(repo_dir), "sparse-checkout", "set", entry.sparse_path]
        proc = subprocess.run(sparse_cmd, check=False, capture_output=True, text=True)
        if proc.returncode != 0:
            raise FixtureError(f"git sparse-checkout failed for {entry.key}: {proc.stderr.strip()}")

        if not dest.is_dir():
            raise FixtureError(f"sparse checkout succeeded but expected directory missing: {dest}")
        print(f"[ok] {entry.key} -> {dest}", file=out)
        fetched += 1

    return fetched
