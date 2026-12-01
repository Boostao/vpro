#!/usr/bin/env python3
"""Compatibility shim delegating to Boostao Blueprint's `scripts/check-okf.py`."""

from __future__ import annotations

import importlib.util
from pathlib import Path
import sys
from typing import Any


def _load_check_okf() -> Any:
    script_path = Path(__file__).resolve().with_name("check-okf.py")
    spec = importlib.util.spec_from_file_location("blueprint_vendored_check_okf", script_path)
    if spec is None or spec.loader is None:
        raise RuntimeError(f"Unable to load {script_path}")
    mod = importlib.util.module_from_spec(spec)
    sys.modules["blueprint_vendored_check_okf"] = mod
    spec.loader.exec_module(mod)
    return mod


def check_hygiene(repo_root: Path) -> list[str]:
    """Run `scripts/check-okf.py` (including `scripts/okf_checks.d/*`) and return formatted errors."""
    mod = _load_check_okf()
    result = mod.check_hygiene(Path(repo_root))
    return [finding.format_human() for finding in result.errors]


def main(argv: list[str] | None = None) -> int:
    mod = _load_check_okf()
    return int(mod.main(argv))


if __name__ == "__main__":
    raise SystemExit(main())
