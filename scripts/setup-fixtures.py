#!/usr/bin/env python3
"""Provision, link, and verify external VPro development & oracle fixtures.

Uses Python 3.11+ standard library only (zero third-party pip dependencies).
Manifest contract: repo-root `fixtures.manifest.yml` + optional gitignored `fixtures.local.yml`.
"""

from __future__ import annotations

import argparse
from dataclasses import dataclass, field
import hashlib
import json
import ntpath
import os
from pathlib import Path, PurePosixPath
import posixpath
import re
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


ENV_FIXTURE_DIR = "VPRO_FIXTURE_DIR"
ENV_FIXTURES_MANIFEST = "VPRO_FIXTURES_MANIFEST"
ENV_FIXTURES_FILE = "VPRO_FIXTURES_FILE"
ENV_DATA_DIR = "VPRO_DATA_DIR"

DEFAULT_CACHE_SUBDIR = "vpro-fixtures"
BC_OPENMAPS_WFS_URL = "https://openmaps.gov.bc.ca/geo/pub/ows"
BECWEB_PORTAL_URL = "https://www.for.gov.bc.ca/hre/becweb/"

WFS_LAYER_TO_TILE_LAYER: dict[str, str] = {
    "pub:WHSE_FOREST_VEGETATION.BEC_BIOGEOCLIMATIC_POLY": "bgc",
    "pub:WHSE_TERRESTRIAL_ECOLOGY.ERC_ECOSECTIONS_SP": "ecosections",
    "pub:WHSE_ADMIN_BOUNDARIES.ADM_NR_DISTRICTS_SPG": "nr_districts",
}

_WINDOWS_DRIVE_RE = re.compile(r"^[A-Za-z]:")
_CHUNK_SIZE = 64 * 1024


class FixtureError(RuntimeError):
    """Raised when fixture manifest parsing, fetching, linking, or verification fails."""


@dataclass(frozen=True)
class FixtureEntry:
    key: str
    tier: str
    kind: str
    rel_path: str
    source_type: str
    url: str = ""
    zip_member: str = ""
    sha256: str = ""
    wfs_layer: str = ""
    wfs_layers: str = ""
    sparse_path: str = ""


@dataclass(frozen=True)
class FixtureManifest:
    schema_version: int
    default_cache_subdir: str
    fixtures: dict[str, FixtureEntry] = field(default_factory=dict)


@dataclass(frozen=True)
class ResolvedFixture:
    key: str
    path: Path
    tier: str
    kind: str
    source: str  # "override" | "cache" | "missing"
    exists: bool
    overridden: bool
    entry: FixtureEntry


def _strip_yaml_comment_and_unquote(raw: str, *, line_no: int) -> str:
    s = raw.strip()
    if not s:
        return ""
    if s[0] == '"':
        escaped = False
        end_idx = -1
        for i in range(1, len(s)):
            ch = s[i]
            if escaped:
                escaped = False
                continue
            if ch == "\\":
                escaped = True
                continue
            if ch == '"':
                end_idx = i
                break
        if end_idx < 0:
            raise FixtureError(f"line {line_no}: unterminated double-quoted YAML string")
        trailing = s[end_idx + 1 :].strip()
        if trailing and not trailing.startswith("#"):
            raise FixtureError(f"line {line_no}: unexpected trailing content after quoted value")
        try:
            decoded = json.loads(s[: end_idx + 1])
        except json.JSONDecodeError as exc:
            raise FixtureError(f"line {line_no}: invalid double-quoted YAML string: {exc}") from exc
        return str(decoded)
    if s[0] == "'":
        i = 1
        chars: list[str] = []
        closed = False
        while i < len(s):
            if s[i] == "'":
                if i + 1 < len(s) and s[i + 1] == "'":
                    chars.append("'")
                    i += 2
                    continue
                closed = True
                trailing = s[i + 1 :].strip()
                if trailing and not trailing.startswith("#"):
                    raise FixtureError(f"line {line_no}: unexpected trailing content after quoted value")
                break
            chars.append(s[i])
            i += 1
        if not closed:
            raise FixtureError(f"line {line_no}: unterminated single-quoted YAML string")
        return "".join(chars)
    # Plain scalar: strip inline comment preceded by whitespace.
    if s.startswith("#"):
        return ""
    for i, ch in enumerate(s):
        if ch == "#" and i > 0 and s[i - 1].isspace():
            return s[:i].rstrip()
    return s


def _split_yaml_kv(content: str, *, line_no: int) -> tuple[str, str]:
    colon_idx = content.find(":")
    if colon_idx <= 0:
        raise FixtureError(f"line {line_no}: expected 'key: value' mapping entry, got {content!r}")
    key = content[:colon_idx].strip()
    if not key or any(ch.isspace() for ch in key):
        raise FixtureError(f"line {line_no}: invalid YAML key {key!r}")
    rest = content[colon_idx + 1 :]
    if rest and not rest[0].isspace():
        raise FixtureError(f"line {line_no}: missing space after ':' in {content!r}")
    value = _strip_yaml_comment_and_unquote(rest, line_no=line_no)
    return key, value


def validate_safe_rel_path(rel_path: str) -> PurePosixPath:
    """Validate that a manifest relative path stays strictly inside the cache root."""
    if not rel_path or "\x00" in rel_path:
        raise FixtureError(f"invalid relative path {rel_path!r}")
    if "\\" in rel_path or rel_path.startswith("/") or _WINDOWS_DRIVE_RE.match(rel_path):
        raise FixtureError(f"unsafe relative path {rel_path!r}: must use relative POSIX segments")
    parts = rel_path.split("/")
    if any(part in ("", ".", "..") for part in parts):
        raise FixtureError(f"unsafe relative path {rel_path!r}: forbidden path segment")
    return PurePosixPath(*parts)


def safe_resolve_under(base_dir: Path, rel_path: str) -> Path:
    """Join rel_path under base_dir and verify the resolved path cannot escape base_dir."""
    rel = validate_safe_rel_path(rel_path)
    base_resolved = base_dir.resolve()
    candidate = (base_resolved / Path(*rel.parts)).resolve()
    if candidate != base_resolved and not candidate.is_relative_to(base_resolved):
        raise FixtureError(f"path traversal detected: {rel_path!r} escapes {base_dir}")
    return candidate


def parse_manifest_text(text: str, *, source_name: str = "fixtures.manifest.yml") -> FixtureManifest:
    """Parse fixtures.manifest.yml using Python stdlib only."""
    schema_version: int | None = None
    default_cache_subdir = DEFAULT_CACHE_SUBDIR
    in_fixtures = False
    current_key: str | None = None
    raw_entries: dict[str, dict[str, str]] = {}

    for line_no, raw_line in enumerate(text.splitlines(), start=1):
        if "\t" in raw_line[: len(raw_line) - len(raw_line.lstrip(" \t"))]:
            raise FixtureError(f"{source_name}:{line_no}: tabs are not allowed for YAML indentation")
        stripped = raw_line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        indent = len(raw_line) - len(raw_line.lstrip(" "))
        if indent == 0:
            current_key = None
            key, value = _split_yaml_kv(stripped, line_no=line_no)
            if key == "fixtures":
                if value:
                    raise FixtureError(f"{source_name}:{line_no}: 'fixtures' must be a mapping")
                in_fixtures = True
            elif key == "schema_version":
                in_fixtures = False
                try:
                    schema_version = int(value)
                except ValueError as exc:
                    raise FixtureError(f"{source_name}:{line_no}: invalid schema_version {value!r}") from exc
            elif key == "default_cache_subdir":
                in_fixtures = False
                if not value:
                    raise FixtureError(f"{source_name}:{line_no}: default_cache_subdir cannot be empty")
                default_cache_subdir = value
            else:
                in_fixtures = False
        elif indent == 2:
            if not in_fixtures:
                raise FixtureError(f"{source_name}:{line_no}: unexpected 2-space indent outside 'fixtures'")
            key, value = _split_yaml_kv(stripped, line_no=line_no)
            if value:
                raise FixtureError(f"{source_name}:{line_no}: fixture {key!r} must map to field attributes")
            if key in raw_entries:
                raise FixtureError(f"{source_name}:{line_no}: duplicate fixture key {key!r}")
            raw_entries[key] = {}
            current_key = key
        elif indent == 4:
            if not in_fixtures or current_key is None:
                raise FixtureError(f"{source_name}:{line_no}: unexpected 4-space indent outside a fixture entry")
            field_name, field_value = _split_yaml_kv(stripped, line_no=line_no)
            raw_entries[current_key][field_name] = field_value
        else:
            raise FixtureError(f"{source_name}:{line_no}: unsupported indentation level {indent}")

    if schema_version != 1:
        raise FixtureError(f"{source_name}: unsupported or missing schema_version {schema_version!r} (expected 1)")

    fixtures: dict[str, FixtureEntry] = {}
    for key, fields in raw_entries.items():
        tier = fields.get("tier", "")
        kind = fields.get("kind", "")
        rel_path = fields.get("rel_path", "")
        source_type = fields.get("source_type", "")
        if not tier:
            raise FixtureError(f"{source_name}: fixture {key!r} missing required field 'tier'")
        if kind not in ("file", "dir"):
            raise FixtureError(f"{source_name}: fixture {key!r} has invalid kind {kind!r} (expected 'file' or 'dir')")
        validate_safe_rel_path(rel_path)
        if not source_type:
            raise FixtureError(f"{source_name}: fixture {key!r} missing required field 'source_type'")
        fixtures[key] = FixtureEntry(
            key=key,
            tier=tier,
            kind=kind,
            rel_path=rel_path,
            source_type=source_type,
            url=fields.get("url", ""),
            zip_member=fields.get("zip_member", ""),
            sha256=fields.get("sha256", "").lower(),
            wfs_layer=fields.get("wfs_layer", ""),
            wfs_layers=fields.get("wfs_layers", ""),
            sparse_path=fields.get("sparse_path", ""),
        )

    return FixtureManifest(
        schema_version=schema_version,
        default_cache_subdir=default_cache_subdir,
        fixtures=fixtures,
    )


def load_manifest(path: Path) -> FixtureManifest:
    if not path.is_file():
        raise FixtureError(f"fixture manifest not found: {path}")
    return parse_manifest_text(path.read_text(encoding="utf-8"), source_name=str(path))


def parse_local_overrides_text(text: str, *, source_name: str = "fixtures.local.yml") -> dict[str, str]:
    """Parse flat `key: "/abs/path"` YAML overrides."""
    overrides: dict[str, str] = {}
    for line_no, raw_line in enumerate(text.splitlines(), start=1):
        stripped = raw_line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        if raw_line[0].isspace():
            raise FixtureError(f"{source_name}:{line_no}: fixtures.local.yml must be a flat 'key: path' map")
        key, value = _split_yaml_kv(stripped, line_no=line_no)
        if value:
            overrides[key] = value
    return overrides


def load_local_overrides(path: Path) -> dict[str, str]:
    if not path.exists():
        return {}
    if not path.is_file():
        raise FixtureError(f"local fixture overrides path is not a file: {path}")
    return parse_local_overrides_text(path.read_text(encoding="utf-8"), source_name=str(path))


def write_local_overrides(path: Path, overrides: Mapping[str, str]) -> None:
    """Atomically write flat YAML overrides (`key: "/abs/path"`)."""
    path.parent.mkdir(parents=True, exist_ok=True)
    lines = [
        "# Local machine overrides for VPro external fixtures (gitignored).",
        "# Managed by `python3 scripts/setup-fixtures.py link KEY=PATH`.",
    ]
    for key in sorted(overrides):
        value = overrides[key]
        lines.append(f"{key}: {json.dumps(value)}")
    content = "\n".join(lines) + "\n"

    fd, tmp_name = tempfile.mkstemp(prefix=".fixtures.local.", suffix=".tmp", dir=str(path.parent))
    tmp_path = Path(tmp_name)
    try:
        with os.fdopen(fd, "w", encoding="utf-8", newline="\n") as fh:
            fh.write(content)
            fh.flush()
            os.fsync(fh.fileno())
        os.replace(tmp_path, path)
    except Exception:
        tmp_path.unlink(missing_ok=True)
        raise


def _home_dir(env: Mapping[str, str], platform: str) -> str:
    if platform.startswith("win"):
        home = env.get("USERPROFILE") or env.get("HOME") or ""
        if home:
            return home
    else:
        home = env.get("HOME") or ""
        if home:
            return home
    return str(Path.home())


def _expand_override_path(raw: str, *, env: Mapping[str, str], platform: str) -> str:
    is_win = platform.startswith("win")
    path_mod = ntpath if is_win else posixpath
    if raw == "~":
        home = _home_dir(env, platform)
        return path_mod.normpath(home)
    if raw.startswith("~/") or (is_win and raw.startswith("~\\")):
        home = _home_dir(env, platform)
        rest = raw[2:]
        return path_mod.normpath(path_mod.join(home, rest)) if rest else path_mod.normpath(home)
    if platform == sys.platform:
        return os.path.abspath(raw)
    return path_mod.normpath(raw)


def resolve_cache_dir_str(
    cache_dir: str | Path | None = None,
    *,
    default_subdir: str = DEFAULT_CACHE_SUBDIR,
    env: Mapping[str, str] | None = None,
    platform: str | None = None,
) -> str:
    """Resolve the fixture cache directory across Linux, macOS, and Windows."""
    env_map = os.environ if env is None else env
    plat = sys.platform if platform is None else platform
    is_win = plat.startswith("win")
    path_mod = ntpath if is_win else posixpath

    if cache_dir is not None and str(cache_dir).strip():
        return _expand_override_path(str(cache_dir).strip(), env=env_map, platform=plat)

    override = env_map.get(ENV_FIXTURE_DIR, "").strip()
    if override:
        return _expand_override_path(override, env=env_map, platform=plat)

    subdir = default_subdir.strip() or DEFAULT_CACHE_SUBDIR
    if is_win:
        local_app_data = env_map.get("LOCALAPPDATA", "").strip()
        if local_app_data:
            return path_mod.normpath(path_mod.join(local_app_data, subdir))
        home = _home_dir(env_map, plat)
        return path_mod.normpath(path_mod.join(home, "AppData", "Local", subdir))

    if plat == "darwin":
        home = _home_dir(env_map, plat)
        return path_mod.normpath(path_mod.join(home, "Library", "Caches", subdir))

    xdg_cache = env_map.get("XDG_CACHE_HOME", "").strip()
    if xdg_cache and posixpath.isabs(xdg_cache):
        return path_mod.normpath(path_mod.join(xdg_cache, subdir))
    home = _home_dir(env_map, plat)
    return path_mod.normpath(path_mod.join(home, ".cache", subdir))


def resolve_cache_dir(
    cache_dir: str | Path | None = None,
    *,
    default_subdir: str = DEFAULT_CACHE_SUBDIR,
    env: Mapping[str, str] | None = None,
    platform: str | None = None,
) -> Path:
    return Path(
        resolve_cache_dir_str(
            cache_dir,
            default_subdir=default_subdir,
            env=env,
            platform=platform,
        )
    )


def resolve_vpro_data_dir_str(
    *,
    env: Mapping[str, str] | None = None,
    platform: str | None = None,
) -> str:
    """Resolve VPro user data dir identically to Go sqlutil.UserDataDir() and R vpro_data_dir()."""
    env_map = os.environ if env is None else env
    plat = sys.platform if platform is None else platform
    is_win = plat.startswith("win")
    path_mod = ntpath if is_win else posixpath

    override = env_map.get(ENV_DATA_DIR, "").strip()
    if override:
        return _expand_override_path(override, env=env_map, platform=plat)

    if is_win:
        local_app_data = env_map.get("LOCALAPPDATA", "").strip()
        if local_app_data:
            return path_mod.normpath(path_mod.join(local_app_data, "vpro"))
        home = _home_dir(env_map, plat)
        return path_mod.normpath(path_mod.join(home, "AppData", "Local", "vpro"))

    if plat == "darwin":
        home = _home_dir(env_map, plat)
        return path_mod.normpath(path_mod.join(home, "Library", "Application Support", "vpro"))

    xdg_data = env_map.get("XDG_DATA_HOME", "").strip()
    if xdg_data and posixpath.isabs(xdg_data):
        return path_mod.normpath(path_mod.join(xdg_data, "vpro"))
    home = _home_dir(env_map, plat)
    return path_mod.normpath(path_mod.join(home, ".local", "share", "vpro"))


def resolve_vpro_data_dir(
    *,
    env: Mapping[str, str] | None = None,
    platform: str | None = None,
) -> Path:
    return Path(resolve_vpro_data_dir_str(env=env, platform=platform))


def _walk_up_for_file(start: Path, filename: str) -> Path | None:
    current = start.resolve()
    if current.is_file():
        current = current.parent
    while True:
        candidate = current / filename
        if candidate.is_file():
            return candidate
        if current.parent == current:
            return None
        current = current.parent


def resolve_manifest_path(
    manifest_arg: str | Path | None = None,
    *,
    env: Mapping[str, str] | None = None,
) -> Path:
    env_map = os.environ if env is None else env
    if manifest_arg is not None and str(manifest_arg).strip():
        return Path(os.path.abspath(os.path.expanduser(str(manifest_arg).strip())))
    env_val = env_map.get(ENV_FIXTURES_MANIFEST, "").strip()
    if env_val:
        return Path(os.path.abspath(os.path.expanduser(env_val)))
    for start in (Path(__file__).resolve().parent, Path.cwd()):
        found = _walk_up_for_file(start, "fixtures.manifest.yml")
        if found is not None:
            return found
    raise FixtureError(
        "could not locate fixtures.manifest.yml (set VPRO_FIXTURES_MANIFEST or run from inside the repository)"
    )


def resolve_local_file_path(
    manifest_path: Path,
    local_file_arg: str | Path | None = None,
    *,
    env: Mapping[str, str] | None = None,
) -> Path:
    env_map = os.environ if env is None else env
    if local_file_arg is not None and str(local_file_arg).strip():
        return Path(os.path.abspath(os.path.expanduser(str(local_file_arg).strip())))
    env_val = env_map.get(ENV_FIXTURES_FILE, "").strip()
    if env_val:
        return Path(os.path.abspath(os.path.expanduser(env_val)))
    return manifest_path.parent / "fixtures.local.yml"


def compute_sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as fh:
        while True:
            chunk = fh.read(_CHUNK_SIZE)
            if not chunk:
                break
            digest.update(chunk)
    return digest.hexdigest()


def _path_matches_kind(path: Path, kind: str) -> bool:
    if kind == "dir":
        return path.is_dir()
    return path.is_file()


def resolve_fixture(
    entry: FixtureEntry,
    overrides: Mapping[str, str],
    cache_dir: Path,
    *,
    local_file_dir: Path | None = None,
) -> ResolvedFixture:
    override_raw = overrides.get(entry.key, "").strip()
    if override_raw:
        expanded = Path(os.path.expanduser(override_raw))
        if not expanded.is_absolute() and local_file_dir is not None:
            path = Path(os.path.abspath(str(local_file_dir / expanded)))
        else:
            path = Path(os.path.abspath(str(expanded)))
        exists = _path_matches_kind(path, entry.kind)
        return ResolvedFixture(
            key=entry.key,
            path=path,
            tier=entry.tier,
            kind=entry.kind,
            source="override" if exists else "missing",
            exists=exists,
            overridden=True,
            entry=entry,
        )

    path = safe_resolve_under(cache_dir, entry.rel_path)
    exists = _path_matches_kind(path, entry.kind)
    return ResolvedFixture(
        key=entry.key,
        path=path,
        tier=entry.tier,
        kind=entry.kind,
        source="cache" if exists else "missing",
        exists=exists,
        overridden=False,
        entry=entry,
    )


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
            fd, tmp_name = tempfile.mkstemp(prefix=".map.", suffix=".tmp", dir=str(maps_dir))
            tmp_path = Path(tmp_name)
            try:
                with resolved.path.open("rb") as src, os.fdopen(fd, "wb") as dst:
                    shutil.copyfileobj(src, dst, length=_CHUNK_SIZE)
                    dst.flush()
                    os.fsync(dst.fileno())
                os.replace(tmp_path, dest)
            except Exception:
                tmp_path.unlink(missing_ok=True)
                raise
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
