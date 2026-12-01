"""VPro domain-specific OKF v0.3 parity plugin for `scripts/check-okf.py`.

Enforces VPro invariants that go beyond generic Blueprint hygiene:
1. Oracle status banner guard on `okf/02_present_state/oracles/VEGETATION_OPTIMIZATION_POLICY.md`.
2. `r/NAMESPACE` export count parity and `vpro_*` call/backtick symbol parity (including
   Go-registered SQLite scalar functions and known R S3 classes).
3. Absence of dead `app/build/linux/appimage` packaging directory.
4. Byte-for-byte SHA-256 parity between `app/resources/database-family/*.db` and compressed
   `r/inst/extdata/*.db.gz` seeds (plus presence of `Sample.db.gz` and no uncompressed DBs).
"""

from __future__ import annotations

import gzip
import hashlib
from pathlib import Path
import re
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


def _sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def check(context: dict[str, Any]) -> list[dict[str, Any]]:
    """Run VPro-specific oracle, R namespace/symbol parity, AppImage, and 7-DB seed checks."""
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

    return findings
