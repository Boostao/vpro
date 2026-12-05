"""Manifest parsing, safe path validation, and cross-OS resolution for VPro fixtures."""

from __future__ import annotations

from dataclasses import dataclass, field
import hashlib
import json
import ntpath
import os
from pathlib import Path, PurePosixPath
import posixpath
import re
import sys
import tempfile
from typing import Mapping


ENV_FIXTURE_DIR = "VPRO_FIXTURE_DIR"
ENV_FIXTURES_MANIFEST = "VPRO_FIXTURES_MANIFEST"
ENV_FIXTURES_FILE = "VPRO_FIXTURES_FILE"
ENV_DATA_DIR = "VPRO_DATA_DIR"

DEFAULT_CACHE_SUBDIR = "vpro-fixtures"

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
