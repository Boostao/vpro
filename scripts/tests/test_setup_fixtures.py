from __future__ import annotations

import hashlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import importlib.util
import io
import os
from pathlib import Path
import stat
import tempfile
import threading
import unittest
from unittest import mock
import zipfile


def load_module():
    script_path = Path(__file__).resolve().parents[1] / "setup-fixtures.py"
    spec = importlib.util.spec_from_file_location("setup_fixtures", script_path)
    assert spec and spec.loader
    mod = importlib.util.module_from_spec(spec)
    # Register in sys.modules before exec_module so dataclasses resolves string annotations.
    import sys

    sys.modules[spec.name] = mod
    spec.loader.exec_module(mod)
    return mod


MOD = load_module()
REPO_ROOT = Path(__file__).resolve().parents[2]


def sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


class _FixtureHTTPServer:
    """In-process local HTTP server for hermetic fetch tests (zero network)."""

    def __init__(self, routes: dict[str, bytes]):
        self.routes = dict(routes)
        self.request_counts: dict[str, int] = {}
        parent = self

        class Handler(BaseHTTPRequestHandler):
            def do_GET(self):  # noqa: N802
                parent.request_counts[self.path] = parent.request_counts.get(self.path, 0) + 1
                payload = parent.routes.get(self.path)
                if payload is None:
                    self.send_response(404)
                    self.end_headers()
                    return
                self.send_response(200)
                self.send_header("Content-Type", "application/octet-stream")
                self.send_header("Content-Length", str(len(payload)))
                self.end_headers()
                self.wfile.write(payload)

            def log_message(self, format, *args):  # noqa: A002
                pass

        self._server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.base_url = f"http://127.0.0.1:{self._server.server_address[1]}"
        self._thread = threading.Thread(target=self._server.serve_forever, daemon=True)

    def __enter__(self) -> "_FixtureHTTPServer":
        self._thread.start()
        return self

    def __exit__(self, exc_type, exc, tb) -> None:
        self._server.shutdown()
        self._server.server_close()
        self._thread.join(timeout=5)


class SetupFixturesTests(unittest.TestCase):
    def test_real_repo_manifest_parses_canonically(self):
        manifest_path = REPO_ROOT / "fixtures.manifest.yml"
        manifest = MOD.load_manifest(manifest_path)
        self.assertEqual(manifest.schema_version, 1)
        self.assertEqual(manifest.default_cache_subdir, "vpro-fixtures")
        self.assertEqual(len(manifest.fixtures), 21)

        vpro64 = manifest.fixtures["vpro64_accdb"]
        self.assertEqual(vpro64.tier, "public")
        self.assertEqual(vpro64.kind, "file")
        self.assertEqual(vpro64.source_type, "zip_member")
        self.assertEqual(vpro64.zip_member, "VPro64/VPro64.accdb")
        self.assertEqual(
            vpro64.sha256,
            "01481b94569c7172f32a812e65365f78cea5e440dd63220d91a37dade5778423",
        )

        becdb = manifest.fixtures["becdb_v13_zip"]
        self.assertEqual(becdb.tier, "public")
        self.assertEqual(becdb.source_type, "http")
        self.assertIn("!publish/becweb/BECdb/BECdb_v13_2026.zip", becdb.url)

        admin_pm = manifest.fixtures["spatial_admin_pmtiles"]
        self.assertEqual(admin_pm.tier, "spatial")
        self.assertIn("ERC_ECOSECTIONS_SP", admin_pm.wfs_layers)
        self.assertIn("ADM_NR_DISTRICTS_SPG", admin_pm.wfs_layers)

        exports = manifest.fixtures["vpro64_for_ai"]
        self.assertEqual(exports.tier, "access_exports")
        self.assertEqual(exports.kind, "dir")
        self.assertEqual(exports.sparse_path, "VPro64_forAI")

        for priv_key in (
            "becmaster_fixing_accdb",
            "haida_gwaii_2019_accdb",
            "manning_tem_vpro19_accdb",
            "sibec_all_2026_zip",
        ):
            self.assertEqual(manifest.fixtures[priv_key].tier, "private")
            self.assertEqual(manifest.fixtures[priv_key].source_type, "local")

    def test_yaml_parsing_quotes_comments_and_validation_errors(self):
        sample = """
schema_version: 1 # inline comment
default_cache_subdir: "vpro-fixtures"
fixtures:
  alpha_file:
    tier: public
    kind: file
    rel_path: 'nested/alpha.bin' # single quoted
    source_type: http
    url: "http://example.org/alpha.bin"
"""
        m = MOD.parse_manifest_text(sample)
        self.assertEqual(m.fixtures["alpha_file"].rel_path, "nested/alpha.bin")
        self.assertEqual(m.fixtures["alpha_file"].url, "http://example.org/alpha.bin")

        with self.assertRaises(MOD.FixtureError):
            MOD.parse_manifest_text("schema_version: 2\nfixtures:\n")

        with self.assertRaises(MOD.FixtureError):
            MOD.parse_manifest_text(
                "schema_version: 1\nfixtures:\n  bad:\n    tier: public\n    kind: file\n    rel_path: ../escape.bin\n    source_type: http\n"
            )

        with self.assertRaises(MOD.FixtureError):
            MOD.parse_manifest_text(
                "schema_version: 1\nfixtures:\n\tbad:\n    tier: public\n    kind: file\n    rel_path: a.bin\n    source_type: http\n"
            )

        overrides = MOD.parse_local_overrides_text(
            '# comment\nfirst: "/home/ecologist/data/a.accdb"\nsecond: \'C:\\Users\\ecologist\\b.accdb\'\n'
        )
        self.assertEqual(overrides["first"], "/home/ecologist/data/a.accdb")
        self.assertEqual(overrides["second"], r"C:\Users\ecologist\b.accdb")

    def test_cache_dir_and_vpro_data_dir_cross_os_resolution(self):
        self.assertEqual(
            MOD.resolve_cache_dir_str(
                env={"HOME": "/home/ecologist", "XDG_CACHE_HOME": "/srv/cache"},
                platform="linux",
            ),
            "/srv/cache/vpro-fixtures",
        )
        self.assertEqual(
            MOD.resolve_cache_dir_str(
                env={"HOME": "/home/ecologist", "XDG_CACHE_HOME": "relative/ignored"},
                platform="linux",
            ),
            "/home/ecologist/.cache/vpro-fixtures",
        )
        self.assertEqual(
            MOD.resolve_cache_dir_str(
                env={"HOME": "/home/ecologist", "VPRO_FIXTURE_DIR": "~/custom-cache"},
                platform="linux",
            ),
            "/home/ecologist/custom-cache",
        )
        self.assertEqual(
            MOD.resolve_cache_dir_str(
                cache_dir="/opt/cli-cache",
                env={"HOME": "/home/ecologist", "VPRO_FIXTURE_DIR": "/env/ignored"},
                platform="linux",
            ),
            "/opt/cli-cache",
        )
        self.assertEqual(
            MOD.resolve_cache_dir_str(
                env={"HOME": "/Users/ecologist"},
                platform="darwin",
            ),
            "/Users/ecologist/Library/Caches/vpro-fixtures",
        )
        self.assertEqual(
            MOD.resolve_cache_dir_str(
                env={"LOCALAPPDATA": r"C:\Users\ecologist\AppData\Local"},
                platform="win32",
            ),
            r"C:\Users\ecologist\AppData\Local\vpro-fixtures",
        )
        self.assertEqual(
            MOD.resolve_cache_dir_str(
                env={"USERPROFILE": r"C:\Users\ecologist"},
                platform="win32",
            ),
            r"C:\Users\ecologist\AppData\Local\vpro-fixtures",
        )

        # VPro data dir parity with Go sqlutil.UserDataDir() and R vpro_data_dir()
        self.assertEqual(
            MOD.resolve_vpro_data_dir_str(
                env={"HOME": "/home/ecologist", "VPRO_DATA_DIR": "~/vpro-data"},
                platform="linux",
            ),
            "/home/ecologist/vpro-data",
        )
        self.assertEqual(
            MOD.resolve_vpro_data_dir_str(
                env={"HOME": "/home/ecologist", "XDG_DATA_HOME": "/var/xdg"},
                platform="linux",
            ),
            "/var/xdg/vpro",
        )
        self.assertEqual(
            MOD.resolve_vpro_data_dir_str(
                env={"HOME": "/Users/ecologist"},
                platform="darwin",
            ),
            "/Users/ecologist/Library/Application Support/vpro",
        )
        self.assertEqual(
            MOD.resolve_vpro_data_dir_str(
                env={"LOCALAPPDATA": r"C:\Users\ecologist\AppData\Local"},
                platform="win32",
            ),
            r"C:\Users\ecologist\AppData\Local\vpro",
        )

    def test_fetch_deduplicates_zip_verifies_sha256_and_handles_http_errors(self):
        member_a = b"synthetic VPro64.accdb payload"
        member_b = b"synthetic VLists.accda payload"
        direct_c = b"synthetic BECdb_v13_2026.zip payload"

        zip_buf = io.BytesIO()
        with zipfile.ZipFile(zip_buf, "w", compression=zipfile.ZIP_DEFLATED) as zf:
            zf.writestr("VPro64/VPro64.accdb", member_a)
            zf.writestr("VPro64/VLists.accda", member_b)
        zip_bytes = zip_buf.getvalue()

        routes = {
            "/vpro64/VPro64-bundle.zip": zip_bytes,
            "/becweb/BECdb_v13_2026.zip": direct_c,
        }

        with _FixtureHTTPServer(routes) as srv, tempfile.TemporaryDirectory() as td:
            root = Path(td)
            cache_dir = root / "cache"
            manifest_path = root / "fixtures.manifest.yml"
            manifest_path.write_text(
                f"""schema_version: 1
default_cache_subdir: vpro-fixtures
fixtures:
  vpro64_accdb:
    tier: public
    kind: file
    rel_path: vuser/VPro64/VPro64.accdb
    source_type: zip_member
    url: {srv.base_url}/vpro64/VPro64-bundle.zip
    zip_member: VPro64/VPro64.accdb
    sha256: {sha256_bytes(member_a)}
  vlists_accda:
    tier: public
    kind: file
    rel_path: vuser/VPro64/VLists.accda
    source_type: zip_member
    url: {srv.base_url}/vpro64/VPro64-bundle.zip
    zip_member: VPro64/VLists.accda
    sha256: {sha256_bytes(member_b)}
  becdb_v13_zip:
    tier: public
    kind: file
    rel_path: becweb/BECdb_v13_2026.zip
    source_type: http
    url: {srv.base_url}/becweb/BECdb_v13_2026.zip
    sha256: {sha256_bytes(direct_c)}
  becmaster_fixing_accdb:
    tier: private
    kind: file
    rel_path: private/BECMaster_fixing.accdb
    source_type: local
""",
                encoding="utf-8",
            )

            # Dry run makes zero network requests and writes nothing
            out = io.StringIO()
            err = io.StringIO()
            rc = MOD.main(
                ["fetch", "--manifest", str(manifest_path), "--cache-dir", str(cache_dir), "--dry-run"],
                out=out,
                err=err,
            )
            self.assertEqual(rc, 0, err.getvalue())
            self.assertEqual(srv.request_counts, {})
            self.assertFalse((cache_dir / "vuser" / "VPro64" / "VPro64.accdb").exists())

            # Real fetch downloads the zip archive ONCE for both zip_member fixtures
            out = io.StringIO()
            err = io.StringIO()
            rc = MOD.main(
                ["fetch", "--manifest", str(manifest_path), "--cache-dir", str(cache_dir)],
                out=out,
                err=err,
            )
            self.assertEqual(rc, 0, err.getvalue())
            self.assertEqual(srv.request_counts.get("/vpro64/VPro64-bundle.zip"), 1)
            self.assertEqual(srv.request_counts.get("/becweb/BECdb_v13_2026.zip"), 1)
            self.assertEqual((cache_dir / "vuser/VPro64/VPro64.accdb").read_bytes(), member_a)
            self.assertEqual((cache_dir / "vuser/VPro64/VLists.accda").read_bytes(), member_b)
            self.assertEqual((cache_dir / "becweb/BECdb_v13_2026.zip").read_bytes(), direct_c)

            # Second fetch without --force hits cache and makes ZERO additional HTTP requests
            out = io.StringIO()
            rc = MOD.main(
                ["fetch", "--manifest", str(manifest_path), "--cache-dir", str(cache_dir)],
                out=out,
                err=err,
            )
            self.assertEqual(rc, 0)
            self.assertEqual(srv.request_counts.get("/vpro64/VPro64-bundle.zip"), 1)
            self.assertEqual(srv.request_counts.get("/becweb/BECdb_v13_2026.zip"), 1)

            # Verify passes for public tier (private is optional by default)
            out = io.StringIO()
            err = io.StringIO()
            rc = MOD.main(
                ["verify", "--manifest", str(manifest_path), "--cache-dir", str(cache_dir)],
                out=out,
                err=err,
            )
            self.assertEqual(rc, 0, err.getvalue())
            self.assertIn("cache", out.getvalue())
            self.assertIn("ok", out.getvalue())

            # SHA-256 mismatch on HTTP download fails cleanly and leaves no corrupt file
            bad_manifest = root / "bad.manifest.yml"
            bad_manifest.write_text(
                f"""schema_version: 1
default_cache_subdir: vpro-fixtures
fixtures:
  becdb_v13_zip:
    tier: public
    kind: file
    rel_path: becweb/BECdb_v13_2026.zip
    source_type: http
    url: {srv.base_url}/becweb/BECdb_v13_2026.zip
    sha256: {'0' * 64}
""",
                encoding="utf-8",
            )
            bad_cache = root / "bad-cache"
            out = io.StringIO()
            err = io.StringIO()
            rc = MOD.main(
                ["fetch", "--manifest", str(bad_manifest), "--cache-dir", str(bad_cache)],
                out=out,
                err=err,
            )
            self.assertNotEqual(rc, 0)
            self.assertIn("SHA-256 mismatch", err.getvalue())
            self.assertFalse((bad_cache / "becweb/BECdb_v13_2026.zip").exists())

            # HTTP 404 on BECWeb URL emits actionable hint pointing to BECWeb portal and link command
            missing_manifest = root / "missing.manifest.yml"
            missing_manifest.write_text(
                f"""schema_version: 1
default_cache_subdir: vpro-fixtures
fixtures:
  becdb_v13_zip:
    tier: public
    kind: file
    rel_path: becweb/BECdb_v13_2026.zip
    source_type: http
    url: {srv.base_url}/becweb/moved-404.zip
""",
                encoding="utf-8",
            )
            out = io.StringIO()
            err = io.StringIO()
            rc = MOD.main(
                ["fetch", "--manifest", str(missing_manifest), "--cache-dir", str(bad_cache)],
                out=out,
                err=err,
            )
            self.assertNotEqual(rc, 0)
            self.assertIn("https://www.for.gov.bc.ca/hre/becweb/", err.getvalue())
            self.assertIn("link becdb_v13_zip=", err.getvalue())

    def test_zip_slip_and_symlink_rejection(self):
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            cache_dir = root / "cache"
            cache_dir.mkdir()
            zip_path = root / "evil.zip"

            with zipfile.ZipFile(zip_path, "w") as zf:
                zf.writestr("../escape.txt", b"evil")
                zf.writestr("/abs/evil.txt", b"evil")
                zf.writestr(r"nested\..\..\escape.txt", b"evil")

                sym_info = zipfile.ZipInfo("VPro64/link.accdb")
                sym_info.create_system = 3  # Unix
                sym_info.external_attr = (stat.S_IFLNK | 0o777) << 16
                zf.writestr(sym_info, b"/etc/passwd")

                zf.writestr("VPro64/good.accdb", b"safe")

            for bad_member in ("../escape.txt", "/abs/evil.txt", r"nested\..\..\escape.txt", "VPro64/link.accdb"):
                with self.assertRaises(MOD.FixtureError, msg=f"expected rejection for {bad_member}"):
                    MOD.extract_zip_member(
                        zip_path,
                        bad_member,
                        cache_dir / "vuser/out.bin",
                        cache_root=cache_dir,
                    )

            # Destination path outside cache_root is also rejected
            with self.assertRaises(MOD.FixtureError):
                MOD.extract_zip_member(
                    zip_path,
                    "VPro64/good.accdb",
                    root / "outside.accdb",
                    cache_root=cache_dir,
                )

    def test_link_status_and_verify_workflows(self):
        public_bytes = b"verified public archive"
        public_sha = sha256_bytes(public_bytes)

        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            cache_dir = root / "cache"
            local_file = root / "fixtures.local.yml"
            manifest_path = root / "fixtures.manifest.yml"
            manifest_path.write_text(
                f"""schema_version: 1
default_cache_subdir: vpro-fixtures
fixtures:
  sample_pub:
    tier: public
    kind: file
    rel_path: pub/sample.bin
    source_type: http
    url: http://127.0.0.1:1/sample.bin
    sha256: {public_sha}
  sample_priv:
    tier: private
    kind: file
    rel_path: private/client.accdb
    source_type: local
  sample_dir:
    tier: spatial
    kind: dir
    rel_path: spatial
    source_type: wfs_tippecanoe
""",
                encoding="utf-8",
            )

            pub_src = root / "local-pub.bin"
            pub_src.write_bytes(public_bytes)
            wrong_pub_src = root / "wrong-pub.bin"
            wrong_pub_src.write_bytes(b"wrong contents")
            priv_src = root / "BECMaster_local.accdb"
            priv_src.write_bytes(b"private data")
            spatial_dir = root / "my-spatial"
            spatial_dir.mkdir()

            # Reject unknown key
            out, err = io.StringIO(), io.StringIO()
            rc = MOD.main(
                ["link", "--manifest", str(manifest_path), "--local-file", str(local_file), f"nope={priv_src}"],
                out=out,
                err=err,
            )
            self.assertNotEqual(rc, 0)
            self.assertIn("unknown fixture key", err.getvalue())

            # Reject SHA-256 mismatch when linking a file with manifest hash
            out, err = io.StringIO(), io.StringIO()
            rc = MOD.main(
                [
                    "link",
                    "--manifest",
                    str(manifest_path),
                    "--local-file",
                    str(local_file),
                    f"sample_pub={wrong_pub_src}",
                ],
                out=out,
                err=err,
            )
            self.assertNotEqual(rc, 0)
            self.assertIn("SHA-256 mismatch", err.getvalue())

            # Link valid public + private fixtures
            out, err = io.StringIO(), io.StringIO()
            rc = MOD.main(
                [
                    "link",
                    "--manifest",
                    str(manifest_path),
                    "--local-file",
                    str(local_file),
                    f"sample_pub={pub_src}",
                    f"sample_priv={priv_src}",
                ],
                out=out,
                err=err,
            )
            self.assertEqual(rc, 0, err.getvalue())
            self.assertTrue(local_file.is_file())

            # Subsequent link updates/adds while preserving earlier entries
            out, err = io.StringIO(), io.StringIO()
            rc = MOD.main(
                [
                    "link",
                    "--manifest",
                    str(manifest_path),
                    "--local-file",
                    str(local_file),
                    f"sample_dir={spatial_dir}",
                ],
                out=out,
                err=err,
            )
            self.assertEqual(rc, 0, err.getvalue())
            overrides = MOD.load_local_overrides(local_file)
            self.assertEqual(set(overrides.keys()), {"sample_pub", "sample_priv", "sample_dir"})

            # status --verify-hash shows override + ok
            out, err = io.StringIO(), io.StringIO()
            rc = MOD.main(
                [
                    "status",
                    "--manifest",
                    str(manifest_path),
                    "--local-file",
                    str(local_file),
                    "--cache-dir",
                    str(cache_dir),
                    "--verify-hash",
                ],
                out=out,
                err=err,
            )
            self.assertEqual(rc, 0, err.getvalue())
            self.assertIn("override", out.getvalue())
            self.assertIn("ok", out.getvalue())

            # verify succeeds for public + private + spatial
            out, err = io.StringIO(), io.StringIO()
            rc = MOD.main(
                [
                    "verify",
                    "--manifest",
                    str(manifest_path),
                    "--local-file",
                    str(local_file),
                    "--cache-dir",
                    str(cache_dir),
                    "--with-private",
                    "--with-spatial",
                ],
                out=out,
                err=err,
            )
            self.assertEqual(rc, 0, err.getvalue())

            # Corrupting the linked public file causes verify to exit non-zero
            pub_src.write_bytes(b"corrupted!")
            out, err = io.StringIO(), io.StringIO()
            rc = MOD.main(
                [
                    "verify",
                    "--manifest",
                    str(manifest_path),
                    "--local-file",
                    str(local_file),
                    "--cache-dir",
                    str(cache_dir),
                ],
                out=out,
                err=err,
            )
            self.assertNotEqual(rc, 0)
            self.assertIn("MISMATCH", out.getvalue())
            self.assertIn("SHA-256 mismatch", err.getvalue())

    def test_install_maps_into_temp_vpro_data_dir(self):
        bgc_bytes = b"PMTiles\x03synthetic-bgc"
        admin_bytes = b"PMTiles\x03synthetic-admin"

        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            cache_dir = root / "cache"
            data_dir = root / "vpro-data"
            local_file = root / "fixtures.local.yml"
            manifest_path = root / "fixtures.manifest.yml"
            manifest_path.write_text(
                """schema_version: 1
default_cache_subdir: vpro-fixtures
fixtures:
  spatial_assets_dir:
    tier: spatial
    kind: dir
    rel_path: spatial
    source_type: wfs_tippecanoe
  spatial_bgc_v13_pmtiles:
    tier: spatial
    kind: file
    rel_path: spatial/bc-bgc-v13.pmtiles
    source_type: wfs_tippecanoe
    wfs_layer: pub:WHSE_FOREST_VEGETATION.BEC_BIOGEOCLIMATIC_POLY
  spatial_admin_pmtiles:
    tier: spatial
    kind: file
    rel_path: spatial/bc-admin-ecosections-districts.pmtiles
    source_type: wfs_tippecanoe
    wfs_layers: pub:WHSE_TERRESTRIAL_ECOLOGY.ERC_ECOSECTIONS_SP,pub:WHSE_ADMIN_BOUNDARIES.ADM_NR_DISTRICTS_SPG
""",
                encoding="utf-8",
            )

            # Put BGC PMTiles in cache and link Admin PMTiles via fixtures.local.yml
            cached_bgc = cache_dir / "spatial" / "bc-bgc-v13.pmtiles"
            cached_bgc.parent.mkdir(parents=True, exist_ok=True)
            cached_bgc.write_bytes(bgc_bytes)

            linked_admin = root / "external" / "bc-admin-ecosections-districts.pmtiles"
            linked_admin.parent.mkdir(parents=True, exist_ok=True)
            linked_admin.write_bytes(admin_bytes)
            MOD.write_local_overrides(local_file, {"spatial_admin_pmtiles": str(linked_admin)})

            with mock.patch.dict(os.environ, {"VPRO_DATA_DIR": str(data_dir)}):
                # Dry-run creates nothing
                out, err = io.StringIO(), io.StringIO()
                rc = MOD.main(
                    [
                        "fetch",
                        "--manifest",
                        str(manifest_path),
                        "--local-file",
                        str(local_file),
                        "--cache-dir",
                        str(cache_dir),
                        "--install-maps",
                        "--dry-run",
                    ],
                    out=out,
                    err=err,
                )
                self.assertEqual(rc, 0, err.getvalue())
                self.assertFalse((data_dir / "maps").exists())

                # Real install copies both archives into <VPRO_DATA_DIR>/maps/
                out, err = io.StringIO(), io.StringIO()
                rc = MOD.main(
                    [
                        "fetch",
                        "--manifest",
                        str(manifest_path),
                        "--local-file",
                        str(local_file),
                        "--cache-dir",
                        str(cache_dir),
                        "--install-maps",
                    ],
                    out=out,
                    err=err,
                )
                self.assertEqual(rc, 0, err.getvalue())
                self.assertEqual((data_dir / "maps" / "bc-bgc-v13.pmtiles").read_bytes(), bgc_bytes)
                self.assertEqual(
                    (data_dir / "maps" / "bc-admin-ecosections-districts.pmtiles").read_bytes(),
                    admin_bytes,
                )

                # Symlink mode installs symlinks cleanly
                symlink_data_dir = root / "vpro-data-sym"
                with mock.patch.dict(os.environ, {"VPRO_DATA_DIR": str(symlink_data_dir)}):
                    out, err = io.StringIO(), io.StringIO()
                    rc = MOD.main(
                        [
                            "fetch",
                            "--manifest",
                            str(manifest_path),
                            "--local-file",
                            str(local_file),
                            "--cache-dir",
                            str(cache_dir),
                            "--install-maps",
                            "--symlink-maps",
                        ],
                        out=out,
                        err=err,
                    )
                    self.assertEqual(rc, 0, err.getvalue())
                    bgc_link = symlink_data_dir / "maps" / "bc-bgc-v13.pmtiles"
                    self.assertTrue(bgc_link.is_symlink())
                    self.assertEqual(bgc_link.resolve(), cached_bgc.resolve())


if __name__ == "__main__":
    unittest.main()
