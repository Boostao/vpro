test_that("oracle opt-in env flags parse 1/true case-insensitively and default to FALSE", {
  withr::with_envvar(
    c(VPRO_RUN_ORACLE_TESTS = NA, VPRO_RUN_PRIVATE_ORACLE_TESTS = NA),
    {
      expect_false(vpro_test_oracle_enabled())
      expect_false(vpro_test_private_oracle_enabled())
    }
  )

  for (falsy in c("", "0", "false", "FALSE", "no", "off")) {
    withr::with_envvar(
      c(VPRO_RUN_ORACLE_TESTS = falsy, VPRO_RUN_PRIVATE_ORACLE_TESTS = falsy),
      {
        expect_false(vpro_test_oracle_enabled(), info = falsy)
        expect_false(vpro_test_private_oracle_enabled(), info = falsy)
      }
    )
  }

  for (truthy in c("1", "true", "TRUE", " True ", " 1 ")) {
    withr::with_envvar(
      c(VPRO_RUN_ORACLE_TESTS = truthy, VPRO_RUN_PRIVATE_ORACLE_TESTS = truthy),
      {
        expect_true(vpro_test_oracle_enabled(), info = truthy)
        expect_true(vpro_test_private_oracle_enabled(), info = truthy)
      }
    )
  }
})

test_that("vpro_test_resolve_cache_dir matches OS defaults and VPRO_FIXTURE_DIR override", {
  expect_equal(
    vpro_test_resolve_cache_dir(
      os = "Linux",
      env_dir = "/tmp/custom-fixtures/",
      home = "/home/ecologist"
    ),
    "/tmp/custom-fixtures"
  )
  expect_equal(
    vpro_test_resolve_cache_dir(
      os = "Linux",
      env_dir = "~/my-fixtures",
      home = "/home/ecologist"
    ),
    "/home/ecologist/my-fixtures"
  )

  # Windows: LOCALAPPDATA/vpro-fixtures with USERPROFILE/AppData/Local fallback
  expect_equal(
    vpro_test_resolve_cache_dir(
      os = "Windows",
      env_dir = "",
      localappdata = "C:/Users/ecologist/AppData/Local",
      userprofile = "C:/Users/ecologist"
    ),
    "C:/Users/ecologist/AppData/Local/vpro-fixtures"
  )
  expect_equal(
    vpro_test_resolve_cache_dir(
      os = "Windows",
      env_dir = "",
      localappdata = "",
      userprofile = "C:/Users/ecologist"
    ),
    "C:/Users/ecologist/AppData/Local/vpro-fixtures"
  )

  # macOS (Darwin): ~/Library/Caches/vpro-fixtures
  expect_equal(
    vpro_test_resolve_cache_dir(
      os = "Darwin",
      env_dir = "",
      home = "/Users/ecologist"
    ),
    "/Users/ecologist/Library/Caches/vpro-fixtures"
  )

  # Linux/Unix: XDG_CACHE_HOME/vpro-fixtures or ~/.cache/vpro-fixtures
  expect_equal(
    vpro_test_resolve_cache_dir(
      os = "Linux",
      env_dir = "",
      xdg_cache = "/var/cache/xdg",
      home = "/home/ecologist"
    ),
    "/var/cache/xdg/vpro-fixtures"
  )
  expect_equal(
    vpro_test_resolve_cache_dir(
      os = "Linux",
      env_dir = "",
      xdg_cache = "",
      home = "/home/ecologist"
    ),
    "/home/ecologist/.cache/vpro-fixtures"
  )
  expect_equal(
    vpro_test_resolve_cache_dir(
      os = "Linux",
      env_dir = "",
      xdg_cache = "",
      home = "/home/ecologist",
      subdir = "custom-sub"
    ),
    "/home/ecologist/.cache/custom-sub"
  )
})

test_that("vpro_test_resolve_fixture resolves cache, overrides, dir/file kinds, and errors on unknown keys", {
  root <- tempfile("vpro-fixtures-test-")
  cache_dir <- file.path(root, "cache")
  nested_dir <- file.path(root, "sub", "deep")
  dir.create(file.path(cache_dir, "vuser", "VPro64"), recursive = TRUE)
  dir.create(file.path(cache_dir, "exports", "VPro64_forAI"), recursive = TRUE)
  dir.create(nested_dir, recursive = TRUE)
  on.exit(unlink(root, recursive = TRUE, force = TRUE), add = TRUE)

  pub_file <- file.path(cache_dir, "vuser", "VPro64", "VPro64.accdb")
  writeLines("synthetic-vpro64", pub_file)

  linked_priv <- file.path(root, "linked_haida.accdb")
  writeLines("synthetic-haida", linked_priv)

  mf_path <- file.path(root, "fixtures.manifest.yml")
  yaml::write_yaml(
    list(
      schema_version = 1L,
      default_cache_subdir = "vpro-fixtures",
      fixtures = list(
        vpro64_accdb = list(
          tier = "public",
          kind = "file",
          rel_path = "vuser/VPro64/VPro64.accdb",
          source_type = "zip_member"
        ),
        vlists_accda = list(
          tier = "public",
          kind = "file",
          rel_path = "vuser/VPro64/VLists.accda",
          source_type = "zip_member"
        ),
        vpro64_for_ai = list(
          tier = "access_exports",
          kind = "dir",
          rel_path = "exports/VPro64_forAI",
          source_type = "git_sparse"
        ),
        haida_gwaii_2019_accdb = list(
          tier = "private",
          kind = "file",
          rel_path = "private/Haida_Gwaii_2019.accdb",
          source_type = "local"
        ),
        manning_tem_vpro19_accdb = list(
          tier = "private",
          kind = "file",
          rel_path = "private/Manning_TEM_Vpro19.accdb",
          source_type = "local"
        )
      )
    ),
    mf_path
  )

  # 1. Cache resolution for existing public file and directory
  res_pub <- vpro_test_resolve_fixture(
    "vpro64_accdb",
    manifest_path = mf_path,
    local_file = "",
    cache_dir = cache_dir
  )
  expect_true(res_pub$exists)
  expect_false(res_pub$overridden)
  expect_equal(res_pub$source, "cache")
  expect_equal(res_pub$tier, "public")
  expect_equal(res_pub$kind, "file")
  expect_equal(res_pub$path, normalizePath(pub_file, winslash = "/", mustWork = TRUE))

  res_dir <- vpro_test_resolve_fixture(
    "vpro64_for_ai",
    manifest_path = mf_path,
    local_file = "",
    cache_dir = cache_dir
  )
  expect_true(res_dir$exists)
  expect_equal(res_dir$kind, "dir")
  expect_equal(res_dir$source, "cache")

  # 2. Missing public file reports exists = FALSE, source = "missing"
  res_missing <- vpro_test_resolve_fixture(
    "vlists_accda",
    manifest_path = mf_path,
    local_file = "",
    cache_dir = cache_dir
  )
  expect_false(res_missing$exists)
  expect_false(res_missing$overridden)
  expect_equal(res_missing$source, "missing")

  # 3. fixtures.local.yml override (auto-discovered beside manifest)
  local_yml <- file.path(root, "fixtures.local.yml")
  yaml::write_yaml(
    list(
      haida_gwaii_2019_accdb = linked_priv,
      manning_tem_vpro19_accdb = file.path(root, "broken_manning.accdb")
    ),
    local_yml
  )

  withr::with_envvar(
    c(VPRO_FIXTURES_MANIFEST = mf_path, VPRO_FIXTURES_FILE = NA, VPRO_FIXTURE_DIR = cache_dir),
    {
      res_hg <- vpro_test_resolve_fixture("haida_gwaii_2019_accdb")
      expect_true(res_hg$exists)
      expect_true(res_hg$overridden)
      expect_equal(res_hg$source, "override")
      expect_equal(res_hg$tier, "private")
      expect_equal(res_hg$path, normalizePath(linked_priv, winslash = "/", mustWork = TRUE))

      res_broken <- vpro_test_resolve_fixture("manning_tem_vpro19_accdb")
      expect_false(res_broken$exists)
      expect_true(res_broken$overridden)
      expect_equal(res_broken$source, "override")
    }
  )

  # 4. VPRO_FIXTURES_FILE overrides auto-discovered fixtures.local.yml
  alt_local <- file.path(root, "alt.local.yml")
  yaml::write_yaml(list(vlists_accda = linked_priv), alt_local)
  withr::with_envvar(
    c(VPRO_FIXTURES_MANIFEST = mf_path, VPRO_FIXTURES_FILE = alt_local, VPRO_FIXTURE_DIR = cache_dir),
    {
      res_alt <- vpro_test_resolve_fixture("vlists_accda")
      expect_true(res_alt$exists)
      expect_true(res_alt$overridden)
      expect_equal(res_alt$path, normalizePath(linked_priv, winslash = "/", mustWork = TRUE))
    }
  )

  # 5. kind = "file" does NOT treat a directory as an existing file
  dir_override <- file.path(root, "dir_as_file.yml")
  yaml::write_yaml(list(vlists_accda = nested_dir), dir_override)
  res_wrong_kind <- vpro_test_resolve_fixture(
    "vlists_accda",
    manifest_path = mf_path,
    local_file = dir_override,
    cache_dir = cache_dir
  )
  expect_false(res_wrong_kind$exists)
  expect_true(res_wrong_kind$overridden)

  # 6. Unknown key fails loudly
  expect_error(
    vpro_test_resolve_fixture("nonexistent_key", manifest_path = mf_path, local_file = "", cache_dir = cache_dir),
    "Unknown fixture key"
  )

  # 7. Ancestor walk-up finds fixtures.manifest.yml from a nested working directory
  withr::with_envvar(c(VPRO_FIXTURES_MANIFEST = NA), {
    withr::with_dir(nested_dir, {
      testthat::local_mocked_bindings(
        test_path = function(...) nested_dir,
        .package = "testthat"
      )
      expect_equal(
        vpro_test_find_manifest(),
        normalizePath(mf_path, winslash = "/", mustWork = TRUE)
      )
    })
  })
})

test_that("vpro_test_require_oracle_fixture enforces default skip, tarball safety, and fail-loud rules", {
  root <- tempfile("vpro-require-test-")
  cache_dir <- file.path(root, "cache")
  dir.create(file.path(cache_dir, "vuser", "VPro64"), recursive = TRUE)
  on.exit(unlink(root, recursive = TRUE, force = TRUE), add = TRUE)

  pub_present <- file.path(cache_dir, "vuser", "VPro64", "VPro64.accdb")
  writeLines("vpro64", pub_present)
  priv_present <- file.path(root, "BECMaster_fixing.accdb")
  writeLines("becmaster", priv_present)

  mf_path <- file.path(root, "fixtures.manifest.yml")
  yaml::write_yaml(
    list(
      schema_version = 1L,
      default_cache_subdir = "vpro-fixtures",
      fixtures = list(
        vpro64_accdb = list(
          tier = "public",
          kind = "file",
          rel_path = "vuser/VPro64/VPro64.accdb",
          source_type = "zip_member"
        ),
        vlists_accda = list(
          tier = "public",
          kind = "file",
          rel_path = "vuser/VPro64/VLists.accda",
          source_type = "zip_member"
        ),
        becmaster_fixing_accdb = list(
          tier = "private",
          kind = "file",
          rel_path = "private/BECMaster_fixing.accdb",
          source_type = "local"
        ),
        haida_gwaii_2019_accdb = list(
          tier = "private",
          kind = "file",
          rel_path = "private/Haida_Gwaii_2019.accdb",
          source_type = "local"
        )
      )
    ),
    mf_path
  )

  # 1. Default (VPRO_RUN_ORACLE_TESTS unset) skips BEFORE touching manifest
  #    (critical so R CMD check on built tarball passes even with no manifest file!)
  withr::with_envvar(
    c(
      VPRO_RUN_ORACLE_TESTS = NA,
      VPRO_RUN_PRIVATE_ORACLE_TESTS = NA,
      VPRO_RUN_BECMASTER = NA,
      VPRO_FIXTURES_MANIFEST = file.path(root, "does-not-exist.yml")
    ),
    {
      expect_condition(
        vpro_test_require_oracle_fixture("becmaster_fixing_accdb", extra_opt_in_env = "VPRO_RUN_BECMASTER"),
        class = "skip"
      )
      expect_condition(
        vpro_test_require_oracle_fixture("vpro64_accdb"),
        class = "skip"
      )
    }
  )

  # 2. VPRO_RUN_ORACLE_TESTS=1 returns existing public fixture path
  withr::with_envvar(
    c(
      VPRO_RUN_ORACLE_TESTS = "1",
      VPRO_RUN_PRIVATE_ORACLE_TESTS = NA,
      VPRO_FIXTURES_MANIFEST = mf_path,
      VPRO_FIXTURES_FILE = NA,
      VPRO_FIXTURE_DIR = cache_dir
    ),
    {
      expect_equal(
        vpro_test_require_oracle_fixture("vpro64_accdb"),
        normalizePath(pub_present, winslash = "/", mustWork = TRUE)
      )

      # 3. Missing PUBLIC fixture fails loudly (never silent skip!)
      expect_error(
        vpro_test_require_oracle_fixture("vlists_accda"),
        "missing"
      )

      # 4. Unlinked missing PRIVATE fixture skips when VPRO_RUN_PRIVATE_ORACLE_TESTS is unset
      expect_condition(
        vpro_test_require_oracle_fixture("haida_gwaii_2019_accdb"),
        class = "skip"
      )

      # 5. Unknown key fails loudly
      expect_error(
        vpro_test_require_oracle_fixture("unknown_fixture_key"),
        "Unknown fixture key"
      )
    }
  )

  # 6. Missing PRIVATE fixture fails loudly when VPRO_RUN_PRIVATE_ORACLE_TESTS=1
  withr::with_envvar(
    c(
      VPRO_RUN_ORACLE_TESTS = "true",
      VPRO_RUN_PRIVATE_ORACLE_TESTS = "1",
      VPRO_FIXTURES_MANIFEST = mf_path,
      VPRO_FIXTURES_FILE = NA,
      VPRO_FIXTURE_DIR = cache_dir
    ),
    {
      expect_error(
        vpro_test_require_oracle_fixture("haida_gwaii_2019_accdb"),
        "private oracle fixture"
      )
    }
  )

  # 7. Broken local override for a PRIVATE fixture fails loudly even when VPRO_RUN_PRIVATE_ORACLE_TESTS is unset
  local_yml <- file.path(root, "fixtures.local.yml")
  yaml::write_yaml(
    list(
      becmaster_fixing_accdb = priv_present,
      haida_gwaii_2019_accdb = file.path(root, "missing_override.accdb")
    ),
    local_yml
  )
  withr::with_envvar(
    c(
      VPRO_RUN_ORACLE_TESTS = "1",
      VPRO_RUN_PRIVATE_ORACLE_TESTS = NA,
      VPRO_FIXTURES_MANIFEST = mf_path,
      VPRO_FIXTURES_FILE = local_yml,
      VPRO_FIXTURE_DIR = cache_dir
    ),
    {
      expect_equal(
        vpro_test_require_oracle_fixture("becmaster_fixing_accdb"),
        normalizePath(priv_present, winslash = "/", mustWork = TRUE)
      )
      expect_error(
        vpro_test_require_oracle_fixture("haida_gwaii_2019_accdb"),
        "override path does not exist"
      )
    }
  )

  # 8. Legacy extra_opt_in_env (e.g. VPRO_RUN_BECMASTER=true) enables oracle test even when VPRO_RUN_ORACLE_TESTS is unset
  withr::with_envvar(
    c(
      VPRO_RUN_ORACLE_TESTS = NA,
      VPRO_RUN_BECMASTER = "true",
      VPRO_RUN_PRIVATE_ORACLE_TESTS = NA,
      VPRO_FIXTURES_MANIFEST = mf_path,
      VPRO_FIXTURES_FILE = local_yml,
      VPRO_FIXTURE_DIR = cache_dir
    ),
    {
      expect_equal(
        vpro_test_require_oracle_fixture("becmaster_fixing_accdb", extra_opt_in_env = "VPRO_RUN_BECMASTER"),
        normalizePath(priv_present, winslash = "/", mustWork = TRUE)
      )
    }
  )
})
