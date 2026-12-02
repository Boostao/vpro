"""Unit tests for `scripts/okf_checks.d/vpro_domain_parity.py` Check #5 path guards."""

from __future__ import annotations

import importlib.util
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest


REPO_ROOT = Path(__file__).resolve().parents[2]
PLUGIN_SRC = REPO_ROOT / "scripts" / "okf_checks.d" / "vpro_domain_parity.py"
CHECK_OKF_SRC = REPO_ROOT / "scripts" / "check-okf.py"
OKF_TOML_SRC = REPO_ROOT / "okf.toml"


def _load_module(path: Path, mod_name: str):
    spec = importlib.util.spec_from_file_location(mod_name, path)
    assert spec and spec.loader
    mod = importlib.util.module_from_spec(spec)
    sys.modules[mod_name] = mod
    spec.loader.exec_module(mod)
    return mod


PLUGIN = _load_module(PLUGIN_SRC, "vpro_domain_parity_under_test")
CHECK_OKF = _load_module(CHECK_OKF_SRC, "check_okf_for_parity_tests")


def _make_minimal_repo(tmp: Path) -> Path:
    """Create a minimal OKF-valid temp repository with zero domain/path findings."""
    (tmp / "app").mkdir(parents=True)
    (tmp / "r").mkdir(parents=True)
    (tmp / ".github").mkdir(parents=True)
    (tmp / ".agents" / "skills" / "okf-curator").mkdir(parents=True)
    (tmp / "okf" / "01_history_and_evolution").mkdir(parents=True)
    (tmp / "okf" / "02_present_state" / "oracles").mkdir(parents=True)
    (tmp / "okf" / "04_evidence_and_sources").mkdir(parents=True)
    (tmp / "okf" / "05_engineering_and_agents").mkdir(parents=True)
    (tmp / "archive" / "oct2026-parity-ledgers").mkdir(parents=True)
    (tmp / "scripts" / "okf_checks.d").mkdir(parents=True)

    shutil.copy2(OKF_TOML_SRC, tmp / "okf.toml")
    shutil.copy2(PLUGIN_SRC, tmp / "scripts" / "okf_checks.d" / "vpro_domain_parity.py")

    (tmp / "README.md").write_text("# VPro\n", encoding="utf-8")
    (tmp / "AGENTS.md").write_text("# Root\nSee [okf/index.md](./okf/index.md).\n", encoding="utf-8")
    (tmp / "CLAUDE.md").write_text("@AGENTS.md\n", encoding="utf-8")
    (tmp / "okf" / "AGENTS.md").write_text("# OKF\nSee [index.md](./index.md).\n", encoding="utf-8")
    (tmp / ".github" / "copilot-instructions.md").write_text("# Copilot\n", encoding="utf-8")

    (tmp / "okf" / "01_history_and_evolution" / "legacy.md").write_text(
        '---\ntitle: "Legacy"\nstatus: frozen\ntype: history\nverified_at: "2026-12-01"\n---\n\n'
        "Historical source: `../VPRO_ACCESS/VPro64/VPro64.accdb` and `VPRO_ACCESS_1`.\n",
        encoding="utf-8",
    )
    (tmp / "okf" / "02_present_state" / "oracles" / "VEGETATION_OPTIMIZATION_POLICY.md").write_text(
        '---\ntitle: "Veg Opt"\nstatus: active\ntype: oracle\nverified_at: "2026-12-01"\n---\n\n'
        "**Status: approved and implemented.**\n"
        "Source: `../VPRO_ACCESS/VPro64_forAI/Modules/V7mdlOptimizeVeg.txt`.\n",
        encoding="utf-8",
    )
    (tmp / "okf" / "04_evidence_and_sources" / "decisions_and_gaps.md").write_text(
        '---\ntitle: "Decisions"\nstatus: active\ntype: decision-log\nverified_at: "2026-12-01"\n---\n\n'
        "Historical citation of `VPRO_ACCESS_1`.\n",
        encoding="utf-8",
    )
    (tmp / "okf" / "05_engineering_and_agents" / "r_sdk_engineering.md").write_text(
        '---\ntitle: "R SDK"\nstatus: active\ntype: playbook\nverified_at: "2026-12-01"\n---\n\n'
        "# R SDK (`1` exports)\n",
        encoding="utf-8",
    )
    (tmp / "okf" / "index.md").write_text(
        "---\n"
        'okf_version: "0.3"\n'
        'title: "VPro"\n'
        'description: "Temp OKF index"\n'
        'verified_at: "2026-12-01"\n'
        "---\n\n"
        "# Index (`1` exports)\n"
        "- [Legacy](./01_history_and_evolution/legacy.md)\n"
        "- [Oracle](./02_present_state/oracles/VEGETATION_OPTIMIZATION_POLICY.md)\n"
        "- [Decisions](./04_evidence_and_sources/decisions_and_gaps.md)\n"
        "- [R SDK](./05_engineering_and_agents/r_sdk_engineering.md)\n",
        encoding="utf-8",
    )
    (tmp / "r" / "NAMESPACE").write_text("export(vpro_connect)\n", encoding="utf-8")
    return tmp


def _run_plugin(root: Path) -> list[dict]:
    return PLUGIN.check({"repo_root": root, "okf_dir": root / "okf", "active_md_files": {}})


def _findings_by_code(findings: list[dict], code: str) -> list[dict]:
    return [f for f in findings if f.get("code") == code]


class VproDomainParityPathGuardTests(unittest.TestCase):
    def test_clean_minimal_repo_passes_check_hygiene(self):
        with tempfile.TemporaryDirectory() as td:
            root = _make_minimal_repo(Path(td))
            res = CHECK_OKF.check_hygiene(root)
            self.assertEqual(res.errors, [])
            self.assertEqual(res.warnings, [])

    def test_detects_personal_paths_across_code_scripts_and_json(self):
        with tempfile.TemporaryDirectory() as td:
            root = _make_minimal_repo(Path(td))

            (root / "app" / "leak_test.go").write_text(
                'package app\n'
                'const unixLeak = "/home/bruno/projects/Sample.db"\n'
                'const macLeak = "/Users/BrunoTremblay/Desktop/test.accdb"\n'
                'const scratchLeak = "/tmp/.gemini/antigravity/brain/abc/file.zip"\n',
                encoding="utf-8",
            )
            (root / "app" / "win_provenance.json").write_text(
                '{"Path": "C:\\\\Users\\\\BrunoTremblay\\\\Docs\\\\BECdb.accdb"}\n',
                encoding="utf-8",
            )
            (root / "r" / "probe.ps1").write_text(
                '$source = "C:\\Users\\BrunoTremblay\\Docs\\VPro64.accdb"\n',
                encoding="utf-8",
            )

            findings = _findings_by_code(_run_plugin(root), "vpro-personal-path")
            by_file_line = {(f["path"], f["line"]) for f in findings}

            self.assertIn(("app/leak_test.go", 2), by_file_line, findings)
            self.assertIn(("app/leak_test.go", 3), by_file_line, findings)
            self.assertIn(("app/leak_test.go", 4), by_file_line, findings)
            self.assertIn(("app/win_provenance.json", 1), by_file_line, findings)
            self.assertIn(("r/probe.ps1", 1), by_file_line, findings)

    def test_allows_synthetic_placeholder_usernames_case_insensitively(self):
        with tempfile.TemporaryDirectory() as td:
            root = _make_minimal_repo(Path(td))
            (root / "app" / "placeholders_test.go").write_text(
                'package app\n'
                'var okPaths = []string{\n'
                '    "/home/user/vpro/Sample.db",\n'
                '    "/home/ecologist/.local/share/vpro/projects/Sample.db",\n'
                '    "/home/jane/Pictures/Plot 00337.jpg",\n'
                '    "/home/x/data",\n'
                '    "/Users/alice/Documents/test.db",\n'
                '    `C:\\Users\\FieldCrew\\AppData\\Local\\vpro\\config.yml`,\n'
                '    `C:\\Users\\Public\\VPro\\script.R`,\n'
                '    `C:\\Users\\sshadmin\\oracle\\out.json`,\n'
                '    `C:\\Users\\RUNNER\\work\\vpro`,\n'
                '}\n',
                encoding="utf-8",
            )

            findings = _findings_by_code(_run_plugin(root), "vpro-personal-path")
            self.assertEqual(findings, [])

    def test_personal_path_exemptions_respected(self):
        with tempfile.TemporaryDirectory() as td:
            root = _make_minimal_repo(Path(td))
            (root / "archive" / "oct2026-parity-ledgers" / "HANDOFF.md").write_text(
                "Legacy path C:\\Users\\BrunoTremblay\\Work\\VPRO_ACCESS\n",
                encoding="utf-8",
            )
            (root / "r" / "data-raw" / "pics").mkdir(parents=True)
            (root / "r" / "data-raw" / "pics" / "tblVPics.csv").write_text(
                '"1","C:\\Users\\BrunoTremblay\\Pictures\\Pic01.jpg"\n',
                encoding="utf-8",
            )
            (root / "r" / "data-raw" / "oracle").mkdir(parents=True)
            (root / "r" / "data-raw" / "oracle" / "sample.json").write_text(
                '{"db": "C:\\\\Users\\\\BrunoTremblay\\\\oracle.accdb"}\n',
                encoding="utf-8",
            )
            (root / "r" / "data-raw" / "oracle" / "sample.tsv").write_text(
                "path\t/home/bruno/oracle.accdb\n",
                encoding="utf-8",
            )
            (root / ".agents.local.md").write_text("/home/bruno/local-notes\n", encoding="utf-8")
            (root / "CLAUDE.local.md").write_text("/home/bruno/claude-notes\n", encoding="utf-8")
            (root / "fixtures.local.yml").write_text(
                'becmaster_fixing_accdb: "/home/bruno/private/BECMaster_fixing.accdb"\n',
                encoding="utf-8",
            )
            (root / "scripts" / "check-okf.py").write_text(
                'EXAMPLE = "/home/bruno/example"\n', encoding="utf-8"
            )
            (root / "scripts" / "tests").mkdir(parents=True)
            (root / "scripts" / "tests" / "test_vpro_domain_parity.py").write_text(
                'SAMPLE = "/home/bruno/test"\n', encoding="utf-8"
            )
            (root / "scripts" / "tests" / "test_okf_hygiene.py").write_text(
                'SAMPLE = "/home/alice_real/Work/foo"\n', encoding="utf-8"
            )
            # Non-exempt .ps1 in r/data-raw/oracle/ MUST still be flagged!
            (root / "r" / "data-raw" / "oracle" / "probe.ps1").write_text(
                "$src = 'C:\\Users\\BrunoTremblay\\VPro64.accdb'\n", encoding="utf-8"
            )

            findings = _findings_by_code(_run_plugin(root), "vpro-personal-path")
            self.assertEqual([f["path"] for f in findings], ["r/data-raw/oracle/probe.ps1"])

    def test_detects_external_sibling_paths_across_code_and_active_docs(self):
        with tempfile.TemporaryDirectory() as td:
            root = _make_minimal_repo(Path(td))
            (root / "app" / "sibling.go").write_text(
                'package app\n'
                'import "path/filepath"\n'
                'func f(home, repoRoot string) []string {\n'
                '    // ~/Work/spatial_assets\n'
                '    a := filepath.Join(home, "Work", "foo")\n'
                '    b := filepath.Join(filepath.Dir(repoRoot), "spatial_assets")\n'
                '    c := filepath.Join("VPRO_ACCESS", "VPro64", "VPro64.accdb")\n'
                '    d := "VPRO_ACCESS_1/VPro64/BECMaster_fixing.accdb"\n'
                '    e := "becweb_standards_2025_2026/BECdb_v13_2026.zip"\n'
                '    return []string{a, b, c, d, e}\n'
                '}\n',
                encoding="utf-8",
            )
            (root / "r" / "init.R").write_text(
                'p1 <- "../VPRO_ACCESS/VPro64/VPro64.accdb"\n'
                'p2 <- "../spatial_assets/bc-bgc-v13.pmtiles"\n',
                encoding="utf-8",
            )
            (root / "okf" / "05_engineering_and_agents" / "r_sdk_engineering.md").write_text(
                '---\ntitle: "R SDK"\nstatus: active\ntype: playbook\nverified_at: "2026-12-01"\n---\n\n'
                "- `<WORK_DIR>/MoF-Skeena-Research/BEC_R_working`\n"
                "- `<WORK_DIR>/bcgov_ref/BEC_ReportR`\n"
                "- `<WORK_DIR>/VPRO_ACCESS/LMH25_2023_web.pdf`\n"
                "- `<WORK_DIR>/spatial_assets/`\n"
                "- `<WORK_DIR>/becweb_standards_2025_2026/`\n",
                encoding="utf-8",
            )

            findings = _findings_by_code(_run_plugin(root), "vpro-external-sibling-path")
            by_file_line = {(f["path"], f["line"]) for f in findings}

            for ln in (4, 5, 6, 7, 8, 9):
                self.assertIn(("app/sibling.go", ln), by_file_line, findings)
            self.assertIn(("r/init.R", 1), by_file_line, findings)
            self.assertIn(("r/init.R", 2), by_file_line, findings)
            for ln in (8, 9, 10, 11, 12):
                self.assertIn(
                    ("okf/05_engineering_and_agents/r_sdk_engineering.md", ln),
                    by_file_line,
                    findings,
                )

    def test_allows_clean_upstream_github_urls_and_exempt_okf_sections(self):
        with tempfile.TemporaryDirectory() as td:
            root = _make_minimal_repo(Path(td))
            (root / "app" / "upstream_refs.go").write_text(
                "package app\n"
                "// Mirrors https://github.com/MoF-Skeena-Research/BEC_plots_Shiny\n"
                "// Uses https://github.com/bcgov/climr\n"
                "// Sparse exports: https://github.com/boostao/vpro_access.git\n",
                encoding="utf-8",
            )
            (root / "fixtures.manifest.yml").write_text(
                "schema_version: 1\n"
                "fixtures:\n"
                "  vpro64_for_ai:\n"
                "    rel_path: vpro_access/VPro64_forAI\n"
                "    url: https://github.com/boostao/vpro_access.git\n",
                encoding="utf-8",
            )
            # archive/, 01_history_and_evolution/, 02_present_state/oracles/, 04_evidence_and_sources/
            # are already populated with ../VPRO_ACCESS and VPRO_ACCESS_1 in _make_minimal_repo.
            (root / "archive" / "oct2026-parity-ledgers" / "LEGACY.md").write_text(
                "See ../VPRO_ACCESS and ~/Work/spatial_assets and VPRO_ACCESS_1.\n",
                encoding="utf-8",
            )

            findings = _findings_by_code(_run_plugin(root), "vpro-external-sibling-path")
            self.assertEqual(findings, [])

    def test_prunes_build_artifacts_skips_binary_and_oversized_files_but_scans_app_build_scripts(self):
        with tempfile.TemporaryDirectory() as td:
            root = _make_minimal_repo(Path(td))
            pruned_files = [
                "node_modules/pkg/index.js",
                "app/frontend/dist/bundle.js",
                "app/frontend/dist-web/bundle.js",
                "site/dist/index.html.js",
                "app/build/bin/helper.sh",
                "r/vpro.Rcheck/check.txt",
                "scripts/__pycache__/mod.py",
                ".task/cache.json",
                "bin/tool.sh",
                "dist-artifacts/notes.txt",
            ]
            for rel in pruned_files:
                p = root / rel
                p.parent.mkdir(parents=True, exist_ok=True)
                p.write_text('const x = "/home/bruno/Work/VPRO_ACCESS_1";\n', encoding="utf-8")

            # Binary file with NUL bytes must be skipped
            (root / "app" / "binary.txt").write_bytes(b"hdr\x00/home/bruno/Work/VPRO_ACCESS_1\n")
            # Oversized (> 2 MB) file must be skipped
            (root / "app" / "huge.txt").write_text(
                "/home/bruno/Work/VPRO_ACCESS_1\n" + ("a" * (2 * 1024 * 1024 + 64)),
                encoding="utf-8",
            )
            # Non-scanned extension must be skipped
            (root / "app" / "blob.bin").write_text("/home/bruno/Work/VPRO_ACCESS_1\n", encoding="utf-8")

            # Tracked app/build/*.yml MUST still be scanned (only build/bin is pruned, not build/)
            (root / "app" / "build").mkdir(parents=True, exist_ok=True)
            (root / "app" / "build" / "Taskfile.yml").write_text(
                "vars:\n  BAD: /home/bruno/leak\n", encoding="utf-8"
            )

            findings = _run_plugin(root)
            path_findings = [
                f
                for f in findings
                if f.get("code") in {"vpro-personal-path", "vpro-external-sibling-path"}
            ]
            self.assertEqual(len(path_findings), 1, path_findings)
            self.assertEqual(path_findings[0]["path"], "app/build/Taskfile.yml")
            self.assertEqual(path_findings[0]["code"], "vpro-personal-path")

    def test_check_hygiene_surfaces_plugin_path_errors_end_to_end(self):
        with tempfile.TemporaryDirectory() as td:
            root = _make_minimal_repo(Path(td))
            (root / "app" / "bad_test.go").write_text(
                'package app\nconst p = "/home/bruno/Work/VPRO_ACCESS_1/BECMaster.accdb"\n',
                encoding="utf-8",
            )
            res = CHECK_OKF.check_hygiene(root)
            codes = {e.code for e in res.errors}
            self.assertIn("vpro-personal-path", codes)
            self.assertIn("vpro-external-sibling-path", codes)

    def test_git_repo_mode_scans_tracked_files_and_skips_gitignored_files(self):
        with tempfile.TemporaryDirectory() as td:
            root = _make_minimal_repo(Path(td))
            (root / ".gitignore").write_text("local_scratch.txt\nfixtures.local.yml\n", encoding="utf-8")
            (root / "local_scratch.txt").write_text("/home/bruno/Work/VPRO_ACCESS_1\n", encoding="utf-8")
            (root / "app" / "tracked_leak.go").write_text(
                'package app\nconst s = "/home/bruno/leak"\n', encoding="utf-8"
            )
            subprocess.run(["git", "-C", str(root), "init", "-q"], check=True)
            subprocess.run(["git", "-C", str(root), "add", ".gitignore", "app/tracked_leak.go"], check=True)

            findings = _run_plugin(root)
            path_findings = [
                f
                for f in findings
                if f.get("code") in {"vpro-personal-path", "vpro-external-sibling-path"}
            ]
            self.assertEqual([f["path"] for f in path_findings], ["app/tracked_leak.go"])


if __name__ == "__main__":
    unittest.main()
