"""Unit tests for extracted scripts/lib/ helpers and repository script hygiene invariants."""

from __future__ import annotations

import ast
import io
from pathlib import Path
import re
import runpy
import shutil
import subprocess
import sys
import tarfile
import tempfile
import unittest
from unittest import mock

ROOT = Path(__file__).resolve().parents[2]
SCRIPTS_DIR = ROOT / "scripts"
if str(SCRIPTS_DIR) not in sys.path:
    sys.path.insert(0, str(SCRIPTS_DIR))

from lib import fixtures_fetch, release_binary, release_manifests  # noqa: E402


class ScriptsLibHelperTests(unittest.TestCase):
    def test_standards_metadata_resolves_repo_root_from_lib_package(self):
        standards = release_manifests.standards_metadata()
        self.assertIn("BECdb v13", standards["becVersion"])
        self.assertIn("BCPlantTaxonomy v19", standards["taxonomyVersion"])
        self.assertEqual(standards["lmh25Edition"], "LMH25 (2023)")

    def test_runpy_entrypoints_succeed_without_scripts_on_sys_path(self):
        for rel_script in ("scripts/release.py", "scripts/setup-fixtures.py"):
            original = list(sys.path)
            try:
                sys.path[:] = [p for p in sys.path if Path(p).resolve() != SCRIPTS_DIR.resolve()]
                ns = runpy.run_path(str(ROOT / rel_script))
                self.assertIn("main", ns)
            finally:
                sys.path[:] = original

    def test_tar_payload_rejects_missing_and_returns_exact_bytes(self):
        buf = io.BytesIO()
        with tarfile.open(fileobj=buf, mode="w:gz") as archive:
            payload = b"hello-vpro"
            info = tarfile.TarInfo("usr/bin/VPro")
            info.size = len(payload)
            archive.addfile(info, io.BytesIO(payload))
        self.assertEqual(release_binary.tar_payload(buf.getvalue(), "usr/bin/VPro"), b"hello-vpro")
        with self.assertRaises(ValueError):
            release_binary.tar_payload(buf.getvalue(), "usr/bin/Missing")

    def test_atomic_copy_file_leaves_no_temp_file_on_missing_source(self):
        with tempfile.TemporaryDirectory() as tmp:
            tmp_dir = Path(tmp)
            missing_src = tmp_dir / "does-not-exist.pmtiles"
            dest = tmp_dir / "out.pmtiles"
            with self.assertRaises(FileNotFoundError):
                fixtures_fetch._atomic_copy_file(missing_src, dest)
            self.assertEqual(list(tmp_dir.iterdir()), [])

    def test_atomic_copy_file_cleans_up_temp_file_on_replace_failure(self):
        with tempfile.TemporaryDirectory() as tmp:
            tmp_dir = Path(tmp)
            src = tmp_dir / "src.pmtiles"
            src.write_bytes(b"pmtiles-payload")
            dest = tmp_dir / "out.pmtiles"
            with mock.patch("lib.fixtures_fetch.os.replace", side_effect=OSError("disk full")):
                with self.assertRaises(OSError):
                    fixtures_fetch._atomic_copy_file(src, dest)
            self.assertEqual([p.name for p in tmp_dir.iterdir()], ["src.pmtiles"])

    def test_non_vendored_scripts_satisfy_hygiene_and_line_budget(self):
        py_files = sorted(
            p
            for p in SCRIPTS_DIR.rglob("*.py")
            if "__pycache__" not in p.parts
            and "tests" not in p.parts
            and p.name != "check-okf.py"  # verbatim Blueprint-managed script
        )
        self.assertGreaterEqual(len(py_files), 10)
        for path in py_files:
            src = path.read_text(encoding="utf-8")
            lines = src.splitlines()
            self.assertLessEqual(
                len(lines),
                700,
                f"{path.relative_to(ROOT)} exceeds 700-line maintainability budget ({len(lines)}L)",
            )
            tree = ast.parse(src, filename=str(path))
            all_exports: set[str] = set()
            for node in tree.body:
                if isinstance(node, ast.Assign):
                    for target in node.targets:
                        if (
                            isinstance(target, ast.Name)
                            and target.id == "__all__"
                            and isinstance(node.value, (ast.List, ast.Tuple))
                        ):
                            for elt in node.value.elts:
                                if isinstance(elt, ast.Constant) and isinstance(elt.value, str):
                                    all_exports.add(elt.value)
            imported: dict[str, int] = {}
            for node in ast.walk(tree):
                if isinstance(node, ast.Import):
                    for alias in node.names:
                        imported[alias.asname or alias.name.split(".")[0]] = node.lineno
                elif isinstance(node, ast.ImportFrom) and node.module != "__future__":
                    for alias in node.names:
                        if alias.name != "*":
                            imported[alias.asname or alias.name] = node.lineno
            used_names = set(all_exports)
            for node in ast.walk(tree):
                if isinstance(node, ast.Name):
                    used_names.add(node.id)
                elif isinstance(node, ast.ExceptHandler):
                    self.assertIsNotNone(
                        node.type,
                        f"Bare except found in {path.relative_to(ROOT)}:{node.lineno}",
                    )
            unused = {k: ln for k, ln in imported.items() if k not in used_names}
            self.assertEqual(
                unused,
                {},
                f"Unused imports in {path.relative_to(ROOT)}: {unused}",
            )
            for line_no, line in enumerate(lines, start=1):
                for match in re.finditer(r'\bf"([^"]*)"', line):
                    expr = match.group(1)
                    self.assertEqual(
                        expr.count("{") - expr.count("{{"),
                        expr.count("}") - expr.count("}}"),
                        f"Python 3.12-only nested f-string quote in {path.relative_to(ROOT)}:{line_no}",
                    )

    def test_build_docs_src_compile_helper_matches_checked_in_bundle(self):
        if shutil.which("node") is None:
            self.skipTest("node not installed")
        proc = subprocess.run(
            [
                "node",
                "-e",
                (
                    "import fs from 'node:fs'; "
                    "import { compileHelpBundle } from './scripts/build-docs-src.mjs'; "
                    "const { bundle, json } = compileHelpBundle(); "
                    "const existing = fs.readFileSync('app/resources/help_bundle.json', 'utf8'); "
                    "if (json !== existing) { console.error('mismatch'); process.exit(1); } "
                    "const ids = new Set(bundle.fields.map((f) => f.id)); "
                    "for (const req of ['mensuration.tree_plot', 'mensuration.trees', 'mensuration.tree_damage_wildlife']) { "
                    "  if (!ids.has(req)) { console.error('missing ' + req); process.exit(1); } "
                    "} "
                    "const steps = bundle.tours.flatMap((t) => t.steps); "
                    "if (!steps.some((s) => s.view === 'summary-vegetation' && s.target === '[data-tour=\"summary-veg-report-root\"]')) { "
                    "  console.error('missing summary-vegetation tour step'); process.exit(1); "
                    "} "
                    "if (!steps.some((s) => s.view === 'home' && s.target === '#project-context [data-ws-auth-card]')) { "
                    "  console.error('missing account sign-in tour step'); process.exit(1); "
                    "}"
                ),
            ],
            cwd=ROOT,
            capture_output=True,
            text=True,
            check=False,
        )
        self.assertEqual(proc.returncode, 0, proc.stderr)


if __name__ == "__main__":
    unittest.main()
