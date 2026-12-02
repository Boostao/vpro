"""VPro domain-specific OKF v0.3 parity plugin for `scripts/check-okf.py`.

Enforces VPro invariants that go beyond generic Blueprint hygiene:
1. Oracle status banner guard on `okf/02_present_state/oracles/VEGETATION_OPTIMIZATION_POLICY.md`.
2. `r/NAMESPACE` export count parity and `vpro_*` call/backtick symbol parity (including
   Go-registered SQLite scalar functions and known R S3 classes).
3. Absence of dead `app/build/linux/appimage` packaging directory.
4. Byte-for-byte SHA-256 parity between `app/resources/database-family/*.db` and compressed
   `r/inst/extdata/*.db.gz` seeds (plus presence of `Sample.db.gz` and no uncompressed DBs).
5. Code-wide personal machine path (`vpro-personal-path`) and hardcoded external sibling
   directory (`vpro-external-sibling-path`) guards across all tracked/walked text files.
"""

from __future__ import annotations

import fnmatch
import gzip
import hashlib
import os
from pathlib import Path, PurePosixPath
import re
import subprocess
from typing import Any

# Custom SQLite scalar functions registered in Go (`app/internal/classification/projectprofiling.go`),
# distinct from R package exports in `r/NAMESPACE`.
SQLITE_SCALAR_FUNCTIONS = frozenset({
    "vpro_profile_bool",
    "vpro_profile_cover_decimal_compare",
    "vpro_profile_cover_single_decimal_compare",
    "vpro_profile_env_decimal_compare",
    "vpro_profile_max",
    "vpro_profile_number",
    "vpro_profile_single_sum",
    "vpro_profile_single_sum_decimal_compare",
    "vpro_profile_text",
})

KNOWN_S3_CLASSES = frozenset({
    "vpro_workspace",
    "vpro_pg_conn",
    "vpro_layers",
    "vpro_matrix",
    "vpro_hierarchy",
    "vpro_tax_audit",
})

VENDOR_EXEMPT_MD = frozenset({
    "app/internal/accessreader/third_party/mdbtools/ORIGIN.md",
})

EXPORT_NAME_RE = re.compile(r"^\s*export\(([A-Za-z0-9_.]+)\)\s*$", re.MULTILINE)
S3_METHOD_CLASS_RE = re.compile(
    r"^\s*S3method\([^,]+,\s*([A-Za-z0-9_.]+)\)\s*$", re.MULTILINE
)
EXPORTS_CLAIM_RE = re.compile(r"`?(\d+)`?\s+exports\b", re.IGNORECASE)
VPRO_CALL_RE = re.compile(r"\b(vpro_[a-z0-9_]+)\s*\(")
VPRO_BACKTICK_RE = re.compile(r"`(vpro_[a-z0-9_]+)`")

# Check #5: Code-wide personal path & external sibling directory enforcement
MAX_SCAN_BYTES = 2 * 1024 * 1024

CODE_SCAN_EXTENSIONS = frozenset({
    ".go",
    ".r",
    ".rmd",
    ".qmd",
    ".js",
    ".cjs",
    ".mjs",
    ".ts",
    ".svelte",
    ".py",
    ".sh",
    ".ps1",
    ".json",
    ".yml",
    ".yaml",
    ".toml",
    ".txt",
    ".md",
    ".bas",
    ".sql",
    ".csv",
})

DEFAULT_SCAN_PRUNE_DIRS: tuple[str, ...] = (
    ".git",
    "node_modules",
    "dist",
    "dist-web",
    "site/dist",
    "build/bin",
    "*.Rcheck",
    "__pycache__",
    ".task",
    "bin",
    "dist-artifacts",
)

# Blueprint's PLACEHOLDER_USERS plus VPro synthetic test usernames (case-insensitive).
ALLOWED_PLACEHOLDER_USERS = frozenset({
    "user",
    "username",
    "youruser",
    "your-user",
    "your_user",
    "yourname",
    "your-name",
    "name",
    "me",
    "dev",
    "developer",
    "alice",
    "bob",
    "example",
    "runner",
    "vscode",
    "codespace",
    "root",
    "ubuntu",
    "app",
    # VPro synthetic test placeholders
    "fieldcrew",
    "ecologist",
    "public",
    "x",
    "sshadmin",
    "jane",
})

LOCAL_IGNORED_FILENAMES = frozenset({
    ".agents.local.md",
    "CLAUDE.local.md",
    "fixtures.local.yml",
})

PERSONAL_PATH_USER_RES: tuple[re.Pattern[str], ...] = (
    re.compile(r"(?<![A-Za-z0-9_.-])/(?:home|Users)/([A-Za-z0-9._-]+)/"),
    re.compile(
        r"(?<![A-Za-z0-9_.-])[A-Za-z]:(?:\\{1,2}|/)Users(?:\\{1,2}|/)([A-Za-z0-9._-]+)(?:\\{1,2}|/)"
    ),
)
PERSONAL_PATH_AGENT_RE = re.compile(r"\.gemini(?:\\{1,2}|/)antigravity(?:\\{1,2}|/)")

PERSONAL_PATH_EXEMPT_EXACT = frozenset({
    "r/data-raw/pics/tblVPics.csv",
    "scripts/check-okf.py",
    "scripts/okf_checks.d/vpro_domain_parity.py",
    "scripts/tests/test_vpro_domain_parity.py",
    "scripts/tests/test_okf_hygiene.py",
})

EXTERNAL_SIBLING_PATTERNS: tuple[tuple[str, re.Pattern[str]], ...] = (
    ("home Work directory", re.compile(r"~(?:\\{1,2}|/)Work(?:\\{1,2}|/)")),
    (
        "filepath.Join Work directory",
        re.compile(r'filepath\.Join\((?:[^()\n]|\([^()\n]*\))*"Work"'),
    ),
    ("relative VPRO_ACCESS sibling", re.compile(r"\.\.(?:\\{1,2}|/)VPRO_ACCESS")),
    (
        "filepath.Join VPRO_ACCESS sibling",
        re.compile(r'filepath\.Join\((?:[^()\n]|\([^()\n]*\))*"VPRO_ACCESS"'),
    ),
    ("VPRO_ACCESS_1 sibling", re.compile(r"\bVPRO_ACCESS_1\b")),
    ("becweb_standards_2025_2026 sibling", re.compile(r"\bbecweb_standards_2025_2026\b")),
    ("relative spatial_assets sibling", re.compile(r"\.\.(?:\\{1,2}|/)spatial_assets")),
    (
        "filepath.Join spatial_assets sibling",
        re.compile(r'filepath\.Join\((?:[^()\n]|\([^()\n]*\))*"spatial_assets"'),
    ),
    (
        "<WORK_DIR> external sibling",
        re.compile(
            r"<WORK_DIR>(?:\\{1,2}|/)(?:"
            r"MoF-Skeena-Research|bcgov_ref|VPRO_ACCESS|spatial_assets|becweb_standards|go-mdbtools"
            r")"
        ),
    ),
)

EXTERNAL_SIBLING_EXEMPT_PREFIXES: tuple[str, ...] = (
    "archive/",
    "okf/01_history_and_evolution/",
    "okf/02_present_state/oracles/",
    "okf/04_evidence_and_sources/",
)

EXTERNAL_SIBLING_EXEMPT_EXACT = frozenset({
    "scripts/okf_checks.d/vpro_domain_parity.py",
    "scripts/tests/test_vpro_domain_parity.py",
})


def _sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def _dir_parts_pruned(dir_parts: tuple[str, ...], prune_entries: tuple[str, ...]) -> bool:
    if not dir_parts:
        return False
    for entry in prune_entries:
        if "/" in entry:
            entry_parts = PurePosixPath(entry).parts
            span = len(entry_parts)
            if span == 0 or span > len(dir_parts):
                continue
            for idx in range(len(dir_parts) - span + 1):
                if all(
                    fnmatch.fnmatchcase(dir_parts[idx + offset], entry_parts[offset])
                    for offset in range(span)
                ):
                    return True
        else:
            if any(fnmatch.fnmatchcase(part, entry) for part in dir_parts):
                return True
    return False


def _is_pruned_rel_path(rel_posix: str, prune_entries: tuple[str, ...]) -> bool:
    parts = PurePosixPath(rel_posix).parts
    return _dir_parts_pruned(parts[:-1], prune_entries)


def _merge_scan_prune_dirs(context: dict[str, Any]) -> tuple[str, ...]:
    cfg_prune = context.get("config", {}).get("paths", {}).get("prune_dirs", [])
    seen: set[str] = set()
    merged: list[str] = []
    for raw in (*DEFAULT_SCAN_PRUNE_DIRS, *(cfg_prune or [])):
        entry = str(raw).strip("/")
        # Keep tracked app/build/*.yml and app/build/**/*.sh in scope while still pruning build/bin.
        if not entry or entry == "build" or entry in seen:
            continue
        seen.add(entry)
        merged.append(entry)
    return tuple(merged)


def _git_ls_files(repo_root: Path) -> list[str] | None:
    if not (repo_root / ".git").exists():
        return None
    try:
        proc = subprocess.run(
            ["git", "-C", str(repo_root), "ls-files", "-z", "--cached", "--others", "--exclude-standard"],
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            check=False,
        )
    except OSError:
        return None
    if proc.returncode != 0:
        return None
    return [entry for entry in proc.stdout.split("\0") if entry]


def _collect_scan_files(repo_root: Path, prune_entries: tuple[str, ...]) -> list[str]:
    git_files = _git_ls_files(repo_root)
    if git_files is not None:
        out: list[str] = []
        seen: set[str] = set()
        for rel_posix in git_files:
            if rel_posix in seen or _is_pruned_rel_path(rel_posix, prune_entries):
                continue
            if not (repo_root / rel_posix).is_file():
                continue
            seen.add(rel_posix)
            out.append(rel_posix)
        return sorted(out)

    walked: list[str] = []
    for dirpath, dirnames, filenames in os.walk(repo_root):
        rel_dir = Path(dirpath).relative_to(repo_root)
        base_parts = () if rel_dir == Path(".") else rel_dir.parts
        dirnames[:] = [
            d
            for d in sorted(dirnames)
            if not _dir_parts_pruned((*base_parts, d), prune_entries)
        ]
        for fname in sorted(filenames):
            rel_posix = (Path(dirpath) / fname).relative_to(repo_root).as_posix()
            walked.append(rel_posix)
    return sorted(walked)


def _is_personal_path_exempt(rel_posix: str) -> bool:
    name = PurePosixPath(rel_posix).name
    if name in LOCAL_IGNORED_FILENAMES or rel_posix in PERSONAL_PATH_EXEMPT_EXACT:
        return True
    if rel_posix.startswith("archive/"):
        return True
    if rel_posix.startswith("r/data-raw/oracle/") and (
        fnmatch.fnmatchcase(rel_posix, "r/data-raw/oracle/*.json")
        or fnmatch.fnmatchcase(rel_posix, "r/data-raw/oracle/*.tsv")
    ):
        return True
    return False


def _is_external_sibling_exempt(rel_posix: str) -> bool:
    name = PurePosixPath(rel_posix).name
    if name in LOCAL_IGNORED_FILENAMES or rel_posix in EXTERNAL_SIBLING_EXEMPT_EXACT:
        return True
    return rel_posix.startswith(EXTERNAL_SIBLING_EXEMPT_PREFIXES)


def _scan_personal_and_sibling_paths(
    repo_root: Path,
    prune_entries: tuple[str, ...],
    err: Any,
) -> None:
    for rel_posix in _collect_scan_files(repo_root, prune_entries):
        suffix = PurePosixPath(rel_posix).suffix.lower()
        if suffix not in CODE_SCAN_EXTENSIONS:
            continue
        exempt_personal = _is_personal_path_exempt(rel_posix)
        exempt_sibling = _is_external_sibling_exempt(rel_posix)
        if exempt_personal and exempt_sibling:
            continue

        file_path = repo_root / rel_posix
        try:
            if not file_path.is_file() or file_path.stat().st_size > MAX_SCAN_BYTES:
                continue
            raw = file_path.read_bytes()
        except OSError:
            continue
        if b"\x00" in raw:
            continue

        text = raw.decode("utf-8", errors="replace")
        for lineno, line in enumerate(text.splitlines(), start=1):
            if not exempt_personal:
                seen_personal: set[str] = set()
                for pat in PERSONAL_PATH_USER_RES:
                    for match in pat.finditer(line):
                        username = match.group(1)
                        if username.lower() in ALLOWED_PLACEHOLDER_USERS:
                            continue
                        token = match.group(0)
                        if token in seen_personal:
                            continue
                        seen_personal.add(token)
                        err(
                            "vpro-personal-path",
                            f"Hardcoded personal machine path '{token}' found "
                            "(use fixtures.manifest.yml / fixtures.local.yml or synthetic placeholders)",
                            path=rel_posix,
                            line=lineno,
                        )
                for match in PERSONAL_PATH_AGENT_RE.finditer(line):
                    token = match.group(0)
                    if token in seen_personal:
                        continue
                    seen_personal.add(token)
                    err(
                        "vpro-personal-path",
                        f"Hardcoded local agent workspace path '{token}' found "
                        "(remove machine-specific scratch path)",
                        path=rel_posix,
                        line=lineno,
                    )

            if not exempt_sibling:
                seen_sibling: set[str] = set()
                for label, pat in EXTERNAL_SIBLING_PATTERNS:
                    for match in pat.finditer(line):
                        token = match.group(0)
                        if token in seen_sibling:
                            continue
                        seen_sibling.add(token)
                        err(
                            "vpro-external-sibling-path",
                            f"Hardcoded external sibling path ({label}: '{token}') found "
                            "(resolve via fixtures.manifest.yml / scripts/setup-fixtures.py or VPRO_SPATIAL_ASSETS_DIR)",
                            path=rel_posix,
                            line=lineno,
                        )


def check(context: dict[str, Any]) -> list[dict[str, Any]]:
    """Run VPro oracle, R namespace/symbol parity, AppImage, 7-DB seed, and path-leak checks."""
    repo_root = Path(context["repo_root"])
    okf_dir = Path(context.get("okf_dir", repo_root / "okf"))
    active_md_files: dict[str, str] = context.get("active_md_files", {})
    findings: list[dict[str, Any]] = []

    def err(code: str, message: str, path: str | None = None, line: int | None = None) -> None:
        item: dict[str, Any] = {
            "severity": "error",
            "code": code,
            "message": message,
        }
        if path:
            item["path"] = path
        if line is not None:
            item["line"] = line
        findings.append(item)

    # 1. Oracle status banner guard
    veg_policy_rel = "okf/02_present_state/oracles/VEGETATION_OPTIMIZATION_POLICY.md"
    veg_policy_path = okf_dir / "02_present_state" / "oracles" / "VEGETATION_OPTIMIZATION_POLICY.md"
    if not veg_policy_path.is_file():
        err(
            "vpro-oracle-missing",
            f"Missing required oracle document: {veg_policy_rel}",
            path=veg_policy_rel,
        )
    else:
        veg_text = veg_policy_path.read_text(encoding="utf-8")
        if "not approved or implemented" in veg_text.lower():
            err(
                "vpro-oracle-banner",
                f"Stale status banner in {veg_policy_rel}: contains 'not approved or implemented'",
                path=veg_policy_rel,
            )

    # 2. R NAMESPACE export count & vpro_* symbol parity across active docs
    namespace_path = repo_root / "r" / "NAMESPACE"
    if not namespace_path.is_file():
        err(
            "vpro-r-namespace-missing",
            "Missing required R namespace file: r/NAMESPACE",
            path="r/NAMESPACE",
        )
    else:
        ns_text = namespace_path.read_text(encoding="utf-8")
        r_exports = set(EXPORT_NAME_RE.findall(ns_text))
        r_s3_classes = {
            cls for cls in S3_METHOD_CLASS_RE.findall(ns_text) if cls.startswith("vpro_")
        } | KNOWN_S3_CLASSES
        actual_exports = len(r_exports)

        for count_doc in (
            "okf/index.md",
            "okf/05_engineering_and_agents/r_sdk_engineering.md",
        ):
            doc_file = repo_root / count_doc
            if doc_file.is_file():
                doc_text = doc_file.read_text(encoding="utf-8")
                for lineno, line in enumerate(doc_text.splitlines(), start=1):
                    for match in EXPORTS_CLAIM_RE.finditer(line):
                        claimed = int(match.group(1))
                        if claimed != actual_exports:
                            err(
                                "vpro-r-export-count",
                                f"R export count mismatch in {count_doc}: claims {claimed} exports, "
                                f"but r/NAMESPACE has {actual_exports} export(...) entries",
                                path=count_doc,
                                line=lineno,
                            )

        valid_call_symbols = r_exports | SQLITE_SCALAR_FUNCTIONS
        valid_backtick_symbols = valid_call_symbols | r_s3_classes

        for rel_posix, content in sorted(active_md_files.items()):
            if rel_posix in VENDOR_EXEMPT_MD:
                continue
            unknown_syms: set[str] = set()
            for sym in VPRO_CALL_RE.findall(content):
                if sym not in valid_call_symbols:
                    unknown_syms.add(sym)
            for sym in VPRO_BACKTICK_RE.findall(content):
                if sym not in valid_backtick_symbols:
                    unknown_syms.add(sym)
            if unknown_syms:
                joined = ", ".join(sorted(unknown_syms))
                err(
                    "vpro-r-unknown-symbol",
                    f"Unknown/unexported R vpro_* symbol(s) in {rel_posix} "
                    f"(absent from r/NAMESPACE): {joined}",
                    path=rel_posix,
                )

    # 3. Dead AppImage packaging directory guard
    dead_appimage_dir = repo_root / "app" / "build" / "linux" / "appimage"
    if dead_appimage_dir.exists():
        err(
            "vpro-dead-appimage",
            "Dead AppImage packaging directory present: app/build/linux/appimage",
            path="app/build/linux/appimage",
        )

    # 4. 7-DB support seed SHA-256 parity between app/resources/database-family/*.db and r/inst/extdata/*.db.gz
    r_extdata = repo_root / "r" / "inst" / "extdata"
    app_family = repo_root / "app" / "resources" / "database-family"
    if r_extdata.is_dir():
        for entry in sorted(r_extdata.iterdir()):
            if entry.is_file() and entry.suffix.lower() in {".db", ".sqlite", ".sqlite3"}:
                err(
                    "vpro-uncompressed-seed",
                    f"Uncompressed SQLite seed in r/inst/extdata (must be .db.gz): {entry.name}",
                    path=f"r/inst/extdata/{entry.name}",
                )
        if not (r_extdata / "Sample.db.gz").is_file():
            err(
                "vpro-missing-sample-seed",
                "Missing bundled project seed: r/inst/extdata/Sample.db.gz",
                path="r/inst/extdata/Sample.db.gz",
            )

        if app_family.is_dir():
            for app_db in sorted(app_family.glob("*.db")):
                gz_seed = r_extdata / f"{app_db.name}.gz"
                if not gz_seed.is_file():
                    err(
                        "vpro-missing-support-seed",
                        f"Missing compressed support-DB seed in r/inst/extdata for {app_db.name}: "
                        f"expected r/inst/extdata/{app_db.name}.gz",
                        path=f"r/inst/extdata/{app_db.name}.gz",
                    )
                    continue
                try:
                    raw_r = gzip.decompress(gz_seed.read_bytes())
                except OSError as exc:
                    err(
                        "vpro-corrupt-support-seed",
                        f"Corrupt gzip seed r/inst/extdata/{gz_seed.name}: {exc}",
                        path=f"r/inst/extdata/{gz_seed.name}",
                    )
                    continue
                if _sha256_bytes(raw_r) != _sha256_bytes(app_db.read_bytes()):
                    err(
                        "vpro-support-db-drift",
                        f"Support-DB SHA-256 drift between app/resources/database-family/{app_db.name} "
                        f"and gunzipped r/inst/extdata/{gz_seed.name}",
                        path=f"r/inst/extdata/{gz_seed.name}",
                    )

    # 5. Code-wide personal machine path & hardcoded external sibling path guards
    _scan_personal_and_sibling_paths(repo_root, _merge_scan_prune_dirs(context), err)

    return findings
