import gzip
import importlib.util
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest


REPO_ROOT = Path(__file__).resolve().parents[2]
PLUGIN_SRC = REPO_ROOT / "scripts" / "okf_checks.d" / "vpro_domain_parity.py"
OKF_TOML_SRC = REPO_ROOT / "okf.toml"


def load_script_module(script_name: str, mod_name: str):
    script_path = Path(__file__).resolve().parents[1] / script_name
    spec = importlib.util.spec_from_file_location(mod_name, script_path)
    mod = importlib.util.module_from_spec(spec)
    assert spec and spec.loader
    sys.modules[mod_name] = mod
    spec.loader.exec_module(mod)
    return mod


CHECK_OKF = load_script_module("check-okf.py", "check_okf")
SHIM_MOD = load_script_module("check-okf-hygiene.py", "check_okf_hygiene")


def make_fixture_repo(tmp: Path, *, export_count: int = 89, claimed_exports: int = 89) -> Path:
    (tmp / "app").mkdir(parents=True)
    (tmp / "r").mkdir(parents=True)
    (tmp / ".github").mkdir(parents=True)
    (tmp / ".agents" / "skills" / "okf-curator").mkdir(parents=True)
    (tmp / "okf" / "01_history_and_evolution").mkdir(parents=True)
    (tmp / "okf" / "02_present_state" / "oracles").mkdir(parents=True)
    (tmp / "okf" / "03_future_architecture").mkdir(parents=True)
    (tmp / "okf" / "04_evidence_and_sources").mkdir(parents=True)
    (tmp / "okf" / "05_engineering_and_agents").mkdir(parents=True)
    (tmp / "archive" / "sep2026-r-prototype-notes").mkdir(parents=True)
    (tmp / "scripts" / "okf_checks.d").mkdir(parents=True)

    shutil.copy2(OKF_TOML_SRC, tmp / "okf.toml")
    shutil.copy2(PLUGIN_SRC, tmp / "scripts" / "okf_checks.d" / "vpro_domain_parity.py")

    (tmp / "README.md").write_text("# VPro\n", encoding="utf-8")
    (tmp / "CONTRIBUTING.md").write_text("# Contributing\nSee [AGENTS.md](./AGENTS.md).\n", encoding="utf-8")
    (tmp / "AGENTS.md").write_text(
        "# Root\nSee [okf/AGENTS.md](./okf/AGENTS.md) and [okf/index.md](./okf/index.md).\n",
        encoding="utf-8",
    )
    (tmp / "CLAUDE.md").write_text("@AGENTS.md\n", encoding="utf-8")
    (tmp / "app" / "AGENTS.md").write_text("# App\nSee [../AGENTS.md](../AGENTS.md).\n", encoding="utf-8")
    (tmp / "r" / "AGENTS.md").write_text("# R\nSee [../AGENTS.md](../AGENTS.md).\n", encoding="utf-8")
    (tmp / "okf" / "AGENTS.md").write_text("# OKF\nSee [index.md](./index.md).\n", encoding="utf-8")
    (tmp / ".github" / "copilot-instructions.md").write_text(
        "# Copilot\nSee [AGENTS.md](../AGENTS.md).\n", encoding="utf-8"
    )
    (tmp / ".agents" / "skills" / "okf-curator" / "SKILL.md").write_text(
        "---\nname: okf-curator\n---\nSee [okf/AGENTS.md](../../../okf/AGENTS.md).\n",
        encoding="utf-8",
    )

    (tmp / "okf" / "01_history_and_evolution" / "version_matrix.md").write_text(
        "---\ntitle: \"Version Matrix\"\nstatus: frozen\ntype: history\nverified_at: \"2026-12-01\"\n---\n\n"
        "# History\nHistorical mention of vpro_wails is permitted in 01_history_and_evolution.\n",
        encoding="utf-8",
    )
    (tmp / "okf" / "02_present_state" / "oracles" / "VEGETATION_OPTIMIZATION_POLICY.md").write_text(
        "---\ntitle: \"Vegetation Optimization Policy\"\nstatus: active\ntype: oracle\nverified_at: \"2026-12-01\"\n---\n\n"
        "# Deterministic Vegetation Optimization & Duplicate Diagnosis Policy\n"
        "**Status: approved and implemented (`app/internal/projectops/optimizeveg.go`, 2026-11-15).**\n",
        encoding="utf-8",
    )
    (tmp / "okf" / "04_evidence_and_sources" / "decisions_and_gaps.md").write_text(
        "---\ntitle: \"Decisions & Gaps\"\nstatus: active\ntype: decision-log\nverified_at: \"2026-12-01\"\n---\n\n"
        "# Decisions\n",
        encoding="utf-8",
    )
    (tmp / "okf" / "05_engineering_and_agents" / "r_sdk_engineering.md").write_text(
        "---\ntitle: \"R SDK Engineering\"\nstatus: active\ntype: playbook\nverified_at: \"2026-12-01\"\n---\n\n"
        "# R SDK\n",
        encoding="utf-8",
    )

    (tmp / "okf" / "index.md").write_text(
        "---\n"
        'okf_version: "0.3"\n'
        'title: "VPro 2.0 — OKF"\n'
        'description: "Fixture OKF index"\n'
        'verified_at: "2026-12-01"\n'
        "---\n\n"
        "# Index\n"
        f"**Audit Baseline Date:** `2026-12-01` (`{claimed_exports}` exports)\n\n"
        "- [OKF Rules](./AGENTS.md)\n"
        "- [Version Matrix](./01_history_and_evolution/version_matrix.md)\n"
        "- [Veg Optimization](./02_present_state/oracles/VEGETATION_OPTIMIZATION_POLICY.md)\n"
        "- [Decisions](./04_evidence_and_sources/decisions_and_gaps.md)\n"
        "- [R SDK](./05_engineering_and_agents/r_sdk_engineering.md)\n",
        encoding="utf-8",
    )

    ns_lines = ["export(vpro_connect)", "S3method(print,vpro_pg_conn)"]
    ns_lines.extend(f"export(fn_{i})" for i in range(max(0, export_count - 1)))
    (tmp / "r" / "NAMESPACE").write_text("\n".join(ns_lines) + "\n", encoding="utf-8")

    return tmp


class OkfHygieneTests(unittest.TestCase):
    def test_real_repo_passes_okf_hygiene_with_zero_errors_and_warnings(self):
        res = CHECK_OKF.check_hygiene(REPO_ROOT)
        self.assertEqual(res.errors, [])
        self.assertEqual(res.warnings, [])
        self.assertEqual(SHIM_MOD.check_hygiene(REPO_ROOT), [])

    def test_fixture_passes_cleanly(self):
        with tempfile.TemporaryDirectory() as td:
            root = make_fixture_repo(Path(td))
            res = CHECK_OKF.check_hygiene(root)
            self.assertEqual(res.errors, [])
            self.assertEqual(res.warnings, [])

    def test_detects_stray_markdown_file(self):
        with tempfile.TemporaryDirectory() as td:
            root = make_fixture_repo(Path(td))
            (root / "r" / "data-raw" / "projects").mkdir(parents=True)
            (root / "r" / "data-raw" / "projects" / "STRAY_NOTES.md").write_text(
                "# Stray\n", encoding="utf-8"
            )
            errs = SHIM_MOD.check_hygiene(root)
            self.assertTrue(
                any("stray-markdown" in e and "r/data-raw/projects/STRAY_NOTES.md" in e for e in errs),
                errs,
            )

    def test_detects_unindexed_okf_document_and_missing_frontmatter(self):
        with tempfile.TemporaryDirectory() as td:
            root = make_fixture_repo(Path(td))
            (root / "okf" / "02_present_state" / "NEW_UNINDEXED.md").write_text(
                "# New Spec\n", encoding="utf-8"
            )
            errs = SHIM_MOD.check_hygiene(root)
            self.assertTrue(
                any("unindexed-okf-doc" in e and "okf/02_present_state/NEW_UNINDEXED.md" in e for e in errs),
                errs,
            )
            self.assertTrue(
                any("missing-frontmatter" in e and "okf/02_present_state/NEW_UNINDEXED.md" in e for e in errs),
                errs,
            )

    def test_detects_broken_relative_link_across_root_and_agents_and_ignores_fences(self):
        with tempfile.TemporaryDirectory() as td:
            root = make_fixture_repo(Path(td))
            (root / "okf" / "05_engineering_and_agents" / "r_sdk_engineering.md").write_text(
                "---\ntitle: \"R SDK\"\nstatus: active\ntype: playbook\nverified_at: \"2026-12-01\"\n---\n\n"
                "# R SDK\n"
                "```markdown\n"
                "[ignored_inside_fence](./missing_in_fence.md)\n"
                "```\n"
                "[external](https://example.com/ok)\n"
                "[anchor](#section)\n"
                "[broken](./does_not_exist.md#frag)\n",
                encoding="utf-8",
            )
            (root / "CONTRIBUTING.md").write_text(
                "See [missing](./no_such_doc.md).\n", encoding="utf-8"
            )
            (root / ".agents" / "skills" / "okf-curator" / "SKILL.md").write_text(
                "---\nname: okf-curator\n---\nSee [missing](./missing_skill_ref.md).\n",
                encoding="utf-8",
            )
            errs = SHIM_MOD.check_hygiene(root)
            self.assertEqual(len(errs), 3, errs)
            self.assertTrue(any("broken-link" in e and "CONTRIBUTING.md" in e for e in errs), errs)
            self.assertTrue(any("broken-link" in e and ".agents/skills/okf-curator/SKILL.md" in e for e in errs), errs)
            self.assertTrue(
                any("broken-link" in e and "okf/05_engineering_and_agents/r_sdk_engineering.md" in e for e in errs),
                errs,
            )

    def test_detects_rule_budget_and_personal_path_leak(self):
        with tempfile.TemporaryDirectory() as td:
            root = make_fixture_repo(Path(td))
            (root / "AGENTS.md").write_text("x" * 24000 + "\nSee /home/alice_real/Work/foo\n", encoding="utf-8")
            errs = SHIM_MOD.check_hygiene(root)
            self.assertTrue(any("rule-budget" in e and "AGENTS.md" in e for e in errs), errs)
            self.assertTrue(any("personal-path-leak" in e and "/home/alice_real/" in e for e in errs), errs)

    def test_detects_anti_drift_regressions_and_banned_tokens_in_skills(self):
        with tempfile.TemporaryDirectory() as td:
            root = make_fixture_repo(Path(td), export_count=90, claimed_exports=89)
            (root / "okf" / "02_present_state" / "oracles" / "VEGETATION_OPTIMIZATION_POLICY.md").write_text(
                "---\ntitle: \"Veg Opt\"\nstatus: active\ntype: oracle\nverified_at: \"2026-12-01\"\n---\n\n"
                "**Status: design proposal, not approved or implemented.**\n",
                encoding="utf-8",
            )
            (root / ".agents" / "skills" / "okf-curator" / "SKILL.md").write_text(
                "---\nname: okf-curator\n---\nMentions stale vpro_wails.\n",
                encoding="utf-8",
            )
            (root / "okf" / "05_engineering_and_agents" / "r_sdk_engineering.md").write_text(
                "---\ntitle: \"R SDK\"\nstatus: active\ntype: playbook\nverified_at: \"2026-12-01\"\n---\n\n"
                "Uses entry_hash, confirm_overwrite = TRUE, and `vpro_master_con`.\n",
                encoding="utf-8",
            )
            errs = SHIM_MOD.check_hygiene(root)
            self.assertTrue(any("not approved or implemented" in e for e in errs), errs)
            self.assertTrue(any("vpro_wails" in e and "SKILL.md" in e for e in errs), errs)
            self.assertTrue(any("entry_hash" in e for e in errs), errs)
            self.assertTrue(any("confirm_overwrite" in e for e in errs), errs)
            self.assertTrue(any("vpro_master_con" in e for e in errs), errs)
            self.assertTrue(any("R export count mismatch" in e for e in errs), errs)

    def test_detects_unknown_vpro_r_symbols_and_allows_exported_and_s3_classes(self):
        with tempfile.TemporaryDirectory() as td:
            root = make_fixture_repo(Path(td))
            (root / "okf" / "05_engineering_and_agents" / "r_sdk_engineering.md").write_text(
                "---\ntitle: \"R SDK\"\nstatus: active\ntype: playbook\nverified_at: \"2026-12-01\"\n---\n\n"
                "Valid: `vpro_connect()`, S3 `vpro_pg_conn`, SQLite scalar `vpro_profile_single_sum`.\n"
                "Invalid: `vpro_diagnostic_classify()` and `vpro_bogus_symbol`.\n",
                encoding="utf-8",
            )
            errs = SHIM_MOD.check_hygiene(root)
            self.assertEqual(len(errs), 1, errs)
            self.assertIn("vpro_bogus_symbol", errs[0])
            self.assertIn("vpro_diagnostic_classify", errs[0])

    def test_detects_support_db_drift_spaces_and_dead_appimage(self):
        with tempfile.TemporaryDirectory() as td:
            root = make_fixture_repo(Path(td))
            (root / "app" / "build" / "linux" / "appimage").mkdir(parents=True)
            (root / "app" / "build" / "linux" / "appimage" / "build.sh").write_text("#!/bin/bash\n", encoding="utf-8")
            (root / "r" / "data-raw").mkdir(parents=True)
            (root / "r" / "data-raw" / "File With Spaces.csv").write_text("a,b\n", encoding="utf-8")

            app_fam = root / "app" / "resources" / "database-family"
            r_ext = root / "r" / "inst" / "extdata"
            app_fam.mkdir(parents=True)
            r_ext.mkdir(parents=True)
            (app_fam / "VLists.db").write_bytes(b"vlists-bytes")
            (app_fam / "VPics.db").write_bytes(b"vpics-bytes")
            (r_ext / "Sample.db.gz").write_bytes(gzip.compress(b"sample-bytes"))
            (r_ext / "VLists.db.gz").write_bytes(gzip.compress(b"wrong-vlists-bytes"))
            (r_ext / "VMetaData.db").write_bytes(b"uncompressed-db")

            errs = SHIM_MOD.check_hygiene(root)
            self.assertTrue(
                any("filename-space" in e and "r/data-raw/File With Spaces.csv" in e for e in errs),
                errs,
            )
            self.assertTrue(any("Dead AppImage packaging directory present" in e for e in errs), errs)
            self.assertTrue(any("Uncompressed SQLite seed in r/inst/extdata" in e for e in errs), errs)
            self.assertTrue(any("Missing compressed support-DB seed in r/inst/extdata for VPics.db" in e for e in errs), errs)
            self.assertTrue(any("Support-DB SHA-256 drift between app/resources/database-family/VLists.db" in e for e in errs), errs)

    def test_format_r_script_succeeds_when_air_missing_from_path(self):
        script = REPO_ROOT / "scripts" / "format-r.sh"
        self.assertTrue(script.is_file(), f"Missing {script}")
        with tempfile.TemporaryDirectory() as bin_dir:
            for tool in ("dirname", "pwd"):
                for cand in (f"/usr/bin/{tool}", f"/bin/{tool}"):
                    if os.path.exists(cand):
                        os.symlink(cand, os.path.join(bin_dir, tool))
                        break
            env = {**os.environ, "PATH": bin_dir}
            proc = subprocess.run(
                ["/bin/bash", str(script)],
                capture_output=True,
                text=True,
                env=env,
                check=False,
            )
            self.assertEqual(proc.returncode, 0, proc.stderr)
            self.assertIn("air", proc.stderr)


if __name__ == "__main__":
    unittest.main()
