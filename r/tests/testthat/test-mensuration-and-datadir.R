# Mensuration (_TreePlot & _Trees) Readers and config.yml System.DataDir Parity

create_mensuration_tables <- function(con, prefix = "Sample") {
  tp_tbl <- paste0('"', prefix, '_TreePlot"')
  t_tbl <- paste0('"', prefix, '_Trees"')
  DBI::dbExecute(
    con,
    paste0(
      "CREATE TABLE ", tp_tbl, " (",
      '"PlotNumber" TEXT NOT NULL, ',
      '"SubPlot" TEXT NOT NULL, ',
      '"MeasurementID" INTEGER NOT NULL, ',
      '"MensurationID" TEXT, ',
      '"Zone" TEXT, ',
      '"SubZone" TEXT, ',
      '"FIZ" TEXT, ',
      '"TreeSurveyor" TEXT, ',
      '"Date" TEXT, ',
      '"CruisePlot" INTEGER, ',
      '"CWDPlot" INTEGER, ',
      '"WildlifePlot" INTEGER, ',
      '"InformalPlot" INTEGER, ',
      '"SiteIndexPlot" INTEGER, ',
      '"BAF" REAL, ',
      '"DBHLimit" REAL, ',
      '"StandAge" INTEGER, ',
      '"PlotSize" REAL, ',
      '"SeralStage" TEXT, ',
      '"FSRegionDistrict" TEXT, ',
      '"Location" TEXT, ',
      '"BECSiteUnit" TEXT, ',
      '"StandAgeVPro" INTEGER, ',
      '"SiteSeries" TEXT, ',
      '"Comment" TEXT, ',
      '"DataSource" TEXT, ',
      'PRIMARY KEY ("PlotNumber", "SubPlot", "MeasurementID"))'
    )
  )
  DBI::dbExecute(
    con,
    paste0(
      "CREATE TABLE ", t_tbl, " (",
      '"PlotNumber" TEXT NOT NULL, ',
      '"SubPlot" TEXT, ',
      '"MeasurementID" INTEGER, ',
      '"TreeNum" INTEGER, ',
      '"TreeSpp" TEXT, ',
      '"DBH" REAL, ',
      '"DBHClass" REAL, ',
      '"TotalHtCalc" REAL, ',
      '"HeightClass" REAL, ',
      '"CountAge" INTEGER, ',
      '"CountHT" REAL, ',
      '"TotalAge" INTEGER, ',
      '"AgeNote" TEXT, ',
      '"TreeHealth" INTEGER, ',
      '"TreeOrigin" TEXT, ',
      '"Conks" INTEGER, ',
      '"BlindConks" INTEGER, ',
      '"Scars" INTEGER, ',
      '"ForkOrCrook" INTEGER, ',
      '"FrostCrack" INTEGER, ',
      '"Mistletoe" INTEGER, ',
      '"RottenBranch" INTEGER, ',
      '"DeadOrBrokenTop" INTEGER, ',
      '"DamageType" TEXT, ',
      '"DamageSeverity" TEXT, ',
      '"CrownClass" TEXT, ',
      '"Ht2LiveCrown" REAL, ',
      '"Appearance" INTEGER, ',
      '"CrownCondition" INTEGER, ',
      '"BarkRetention" INTEGER, ',
      '"WoodCondition" INTEGER, ',
      '"LichenLoading" INTEGER, ',
      '"MossLoading" INTEGER, ',
      '"WildLifeUse" TEXT, ',
      '"TreeNotes" TEXT, ',
      '"LiveDead" TEXT, ',
      '"CuVolume" REAL, ',
      '"SPH" REAL, ',
      '"BasalArea" REAL, ',
      '"SiteIndexID" INTEGER, ',
      '"SiteIndex" REAL, ',
      '"SiteIndex24" REAL, ',
      '"SI50" REAL)'
    )
  )
}

test_that("vpro_read_mensuration returns graceful empty 26/43-col tibbles when mensuration tables are absent", {
  scratch <- withr::local_tempdir()
  ws <- vpro_connect("Sample", data_dir = scratch, config_dir = scratch)

  m_ws <- vpro_read_mensuration(ws)
  expect_s3_class(m_ws, "vpro_mensuration")
  expect_identical(m_ws$project, "Sample")
  expect_false(m_ws$has_tables)
  expect_false(m_ws$has_tree_plot)
  expect_false(m_ws$has_trees)
  expect_true(is.na(m_ws$tree_plot_table))
  expect_true(is.na(m_ws$trees_table))
  expect_s3_class(m_ws$tree_plot, "tbl_df")
  expect_s3_class(m_ws$trees, "tbl_df")
  expect_identical(nrow(m_ws$tree_plot), 0L)
  expect_identical(ncol(m_ws$tree_plot), 26L)
  expect_identical(nrow(m_ws$trees), 0L)
  expect_identical(ncol(m_ws$trees), 43L)
  expect_type(m_ws$tree_plot$PlotNumber, "character")
  expect_type(m_ws$tree_plot$CruisePlot, "logical")
  expect_type(m_ws$tree_plot$CWDPlot, "logical")
  expect_type(m_ws$tree_plot$WildlifePlot, "logical")
  expect_type(m_ws$tree_plot$InformalPlot, "logical")
  expect_type(m_ws$tree_plot$SiteIndexPlot, "logical")
  expect_type(m_ws$trees$PlotNumber, "character")
  expect_type(m_ws$trees$DBH, "double")
  expect_type(m_ws$trees$TreeNum, "integer")

  expect_no_error(capture.output(print(m_ws), type = "message"))
  expect_identical(tibble::as_tibble(m_ws), m_ws$trees)

  # Direct file path without mensuration tables
  m_path <- vpro_read_mensuration(ws$project_path)
  expect_false(m_path$has_tables)
  expect_identical(ncol(m_path$tree_plot), 26L)
  expect_identical(ncol(m_path$trees), 43L)

  # Convenience wrappers match
  expect_identical(vpro_tree_plot(ws), m_ws$tree_plot)
  expect_identical(vpro_trees(ws), m_ws$trees)
  expect_identical(vpro_tree_plot(ws$project_path), m_path$tree_plot)
  expect_identical(vpro_trees(ws$project_path), m_path$trees)
})

test_that("vpro_read_mensuration reads live WAL DBs with leading-zero PlotNumbers, -1/0/NA booleans, and multi-tree plots", {
  scratch <- withr::local_tempdir()
  db_path <- file.path(scratch, "Sample.db")
  file.copy(vpro_connect("Sample", data_dir = scratch, config_dir = scratch)$project_path, db_path)

  wcon <- DBI::dbConnect(RSQLite::SQLite(), db_path)
  on.exit(if (DBI::dbIsValid(wcon)) DBI::dbDisconnect(wcon), add = TRUE)
  DBI::dbExecute(wcon, "PRAGMA journal_mode = WAL")
  create_mensuration_tables(wcon, "Sample")

  # Insert leading-zero plot '00337' (not in Sample_SU) and '0002801' (added to Env & SU),
  # testing -1/0/NA booleans, leading-zero SubPlot '01', multiple measurements, and multiple trees
  DBI::dbExecute(
    wcon,
    'INSERT INTO "Sample_Env" ("PlotNumber", "Zone", "SubZone") VALUES (\'0002801\', \'CWH\', \'vm\')'
  )
  DBI::dbExecute(
    wcon,
    'INSERT INTO "Sample_SU" ("PlotNumber", "SiteUnit") VALUES (\'0002801\', \'CWHvm1/01\')'
  )

  DBI::dbExecute(
    wcon,
    paste(
      'INSERT INTO "Sample_TreePlot"',
      '("PlotNumber", "SubPlot", "MeasurementID", "MensurationID", "Zone", "SubZone", "FIZ",',
      '"TreeSurveyor", "Date", "CruisePlot", "CWDPlot", "WildlifePlot", "InformalPlot", "SiteIndexPlot",',
      '"BAF", "DBHLimit", "StandAge", "PlotSize", "SeralStage", "FSRegionDistrict", "Location",',
      '"BECSiteUnit", "StandAgeVPro", "SiteSeries", "Comment", "DataSource") VALUES',
      "('00337', '01', 2, 'M-337-2', 'CWH', 'vm', 'C', 'W. MacKenzie', '2026-07-15', -1, 0, -1, 0, -1, 8.0, 7.5, 145, 0.04, '6', 'RCO/DSQ', 'Squamish', 'CWHvm1/01', 140, '01', 'Re-measurement', 'SIBEC'),",
      "('00337', '01', 1, 'M-337-1', 'CWH', 'vm', 'C', 'W. MacKenzie', '2016-07-10', 0, -1, NULL, 0, 1, 6.0, 12.5, 135, 0.04, '6', 'RCO/DSQ', 'Squamish', 'CWHvm1/01', 130, '01', 'Initial', 'SIBEC'),",
      "('0002801', 'A', 1, 'M-2801-A', 'SBS', 'mc', 'G', 'J. Doe', '2026-08-01', -1, -1, 0, -1, 0, 5.0, 7.5, 95, 0.05, '5', 'RNI/DND', 'Smithers', 'SBSmc2/01', 95, '01', 'Multi-tree plot', 'SIBEC')"
    )
  )

  DBI::dbExecute(
    wcon,
    paste(
      'INSERT INTO "Sample_Trees"',
      '("PlotNumber", "SubPlot", "MeasurementID", "TreeNum", "TreeSpp", "DBH", "DBHClass",',
      '"TotalHtCalc", "HeightClass", "CountAge", "CountHT", "TotalAge", "AgeNote", "TreeHealth",',
      '"TreeOrigin", "Conks", "BlindConks", "Scars", "ForkOrCrook", "FrostCrack", "Mistletoe",',
      '"RottenBranch", "DeadOrBrokenTop", "DamageType", "DamageSeverity", "CrownClass", "Ht2LiveCrown",',
      '"Appearance", "CrownCondition", "BarkRetention", "WoodCondition", "LichenLoading", "MossLoading",',
      '"WildLifeUse", "TreeNotes", "LiveDead", "CuVolume", "SPH", "BasalArea", "SiteIndexID",',
      '"SiteIndex", "SiteIndex24", "SI50") VALUES',
      "('0002801', 'A', 1, 3, 'Sx', 34.2, 35.0, 27.4, 28.0, 88, 1.3, 96, 'Pith hit', 1, 'N', 0, 0, 1, 0, 0, 0, 0, 0, 'IBM', 'L', 'D', 12.1, 1, 1, 1, 1, 2, 1, 'None', 'Dominant spruce', 'Live', 1.15, 54.4, 5.0, 1001, 22.4, 22.8, 22.5),",
      "('0002801', 'A', 1, 1, 'Pl', 28.5, 30.0, 24.8, 25.0, 82, 1.3, 90, 'Good core', 1, 'N', 0, 0, 0, 0, 0, 2, 0, 0, 'DMP', 'M', 'C', 14.0, 1, 2, 1, 1, 1, 0, 'Nest', 'Pine sample', 'Live', 0.78, 78.3, 5.0, 1002, 20.1, 20.4, 20.2),",
      "('0002801', 'A', 1, 2, 'Bl', 21.0, 20.0, 19.2, 20.0, NULL, NULL, NULL, NULL, 2, 'N', 1, 0, 0, 1, 0, 0, 1, 0, NULL, NULL, 'I', 8.5, 2, 2, 2, 2, 3, 2, NULL, NULL, 'Dead', 0.34, 144.3, 5.0, NULL, NULL, NULL, NULL),",
      "('00337', '01', 1, 1, 'Cw', 68.4, 70.0, 38.6, 39.0, 130, 1.3, 142, 'Heart rot', 1, 'N', 0, 0, 0, 0, 0, 0, 0, 0, NULL, NULL, 'D', 18.2, 1, 1, 1, 1, 1, 3, 'Cavity', 'Old cedar', 'Live', 4.82, 16.3, 6.0, 2001, 28.9, 29.1, 29.0)"
    )
  )

  # Keep wcon open (WAL mode active!) while reading read-only via file path and workspace
  m <- vpro_read_mensuration(db_path)
  expect_s3_class(m, "vpro_mensuration")
  expect_identical(m$project, "Sample")
  expect_true(m$has_tables)
  expect_true(m$has_tree_plot)
  expect_true(m$has_trees)
  expect_identical(m$tree_plot_table, "Sample_TreePlot")
  expect_identical(m$trees_table, "Sample_Trees")

  # Exact 26-column and 43-column schemas
  expect_identical(ncol(m$tree_plot), 26L)
  expect_identical(ncol(m$trees), 43L)
  expect_identical(
    names(m$tree_plot),
    c(
      "PlotNumber", "SubPlot", "MeasurementID", "MensurationID",
      "Zone", "SubZone", "FIZ", "TreeSurveyor", "Date",
      "CruisePlot", "CWDPlot", "WildlifePlot", "InformalPlot", "SiteIndexPlot",
      "BAF", "DBHLimit", "StandAge", "PlotSize",
      "SeralStage", "FSRegionDistrict", "Location", "BECSiteUnit",
      "StandAgeVPro", "SiteSeries", "Comment", "DataSource"
    )
  )
  expect_identical(
    names(m$trees),
    c(
      "PlotNumber", "SubPlot", "MeasurementID", "TreeNum", "TreeSpp",
      "DBH", "DBHClass", "TotalHtCalc", "HeightClass",
      "CountAge", "CountHT", "TotalAge", "AgeNote",
      "TreeHealth", "TreeOrigin",
      "Conks", "BlindConks", "Scars", "ForkOrCrook", "FrostCrack",
      "Mistletoe", "RottenBranch", "DeadOrBrokenTop",
      "DamageType", "DamageSeverity", "CrownClass", "Ht2LiveCrown",
      "Appearance", "CrownCondition", "BarkRetention", "WoodCondition",
      "LichenLoading", "MossLoading", "WildLifeUse", "TreeNotes", "LiveDead",
      "CuVolume", "SPH", "BasalArea",
      "SiteIndexID", "SiteIndex", "SiteIndex24", "SI50"
    )
  )

  # Deterministic ordering: '0002801' before '00337'; MeasurementID 1 before 2; TreeNum 1, 2, 3
  expect_identical(m$tree_plot$PlotNumber, c("0002801", "00337", "00337"))
  expect_identical(m$tree_plot$SubPlot, c("A", "01", "01"))
  expect_identical(m$tree_plot$MeasurementID, c(1L, 1L, 2L))

  # Exact Access -1/0/1/NA -> logical conversion on all 5 boolean flags
  expect_identical(m$tree_plot$CruisePlot, c(TRUE, FALSE, TRUE))
  expect_identical(m$tree_plot$CWDPlot, c(TRUE, TRUE, FALSE))
  expect_identical(m$tree_plot$WildlifePlot, c(FALSE, NA, TRUE))
  expect_identical(m$tree_plot$InformalPlot, c(TRUE, FALSE, FALSE))
  expect_identical(m$tree_plot$SiteIndexPlot, c(FALSE, TRUE, TRUE))

  # Multi-tree ordering & numeric fidelity
  expect_identical(m$trees$PlotNumber, c("0002801", "0002801", "0002801", "00337"))
  expect_identical(m$trees$TreeNum, c(1L, 2L, 3L, 1L))
  expect_identical(m$trees$TreeSpp, c("Pl", "Bl", "Sx", "Cw"))
  expect_equal(m$trees$DBH, c(28.5, 21.0, 34.2, 68.4))
  expect_equal(m$trees$SI50, c(20.2, NA_real_, 22.5, 29.0))
  expect_identical(m$trees$SiteIndexID, c(1002L, NA_integer_, 1001L, 2001L))

  # Plot filtering preserves literal leading zeroes: '337' never matches '00337'
  m_strip <- vpro_read_mensuration(db_path, plots = "337")
  expect_true(m_strip$has_tables)
  expect_identical(nrow(m_strip$tree_plot), 0L)
  expect_identical(nrow(m_strip$trees), 0L)

  m_exact <- vpro_read_mensuration(db_path, plots = "00337")
  expect_identical(nrow(m_exact$tree_plot), 2L)
  expect_identical(m_exact$tree_plot$PlotNumber, c("00337", "00337"))
  expect_identical(nrow(m_exact$trees), 1L)
  expect_identical(m_exact$trees$TreeSpp, "Cw")

  m_empty_filter <- vpro_read_mensuration(db_path, plots = character(0))
  expect_identical(nrow(m_empty_filter$tree_plot), 0L)
  expect_identical(ncol(m_empty_filter$tree_plot), 26L)
  expect_identical(nrow(m_empty_filter$trees), 0L)
  expect_identical(ncol(m_empty_filter$trees), 43L)

  # Workspace handle + SU scope vs project scope
  ws <- vpro_connect(db_path, su = "Sample_SU", data_dir = scratch, config_dir = scratch)
  m_su <- vpro_read_mensuration(ws, scope = "su")
  expect_identical(m_su$tree_plot$PlotNumber, "0002801")
  expect_identical(nrow(m_su$trees), 3L)

  # vpro_tree_plot / vpro_trees default to SU scope on workspace, project scope on path
  expect_identical(vpro_tree_plot(ws)$PlotNumber, "0002801")
  expect_identical(vpro_tree_plot(ws, scope = "project")$PlotNumber, c("0002801", "00337", "00337"))
  expect_identical(nrow(vpro_trees(ws)), 3L)
  expect_identical(nrow(vpro_trees(ws, scope = "project")), 4L)
  expect_identical(nrow(vpro_trees(ws, scope = "su", plots = "00337")), 0L)

  # vpro_list_projects counts _TreePlot and _Trees as optional tables
  listed <- vpro_list_projects(path = db_path)
  expect_gte(listed$optional_tables[[1L]], 5L)

  # S3 print & as_tibble methods
  expect_no_error(capture.output(print(m), type = "message"))
  expect_identical(tibble::as_tibble(m), m$trees)
})

test_that("vpro_read_mensuration handles standalone tree-only DBs, partial schemas, and validation errors", {
  scratch <- withr::local_tempdir()

  # 1. Standalone tree-only database (no _Env table, only _Trees with subset of lowercase columns)
  trees_only_db <- file.path(scratch, "SIBEC_Archive.db")
  con1 <- DBI::dbConnect(RSQLite::SQLite(), trees_only_db)
  on.exit(if (DBI::dbIsValid(con1)) DBI::dbDisconnect(con1), add = TRUE)
  DBI::dbExecute(
    con1,
    'CREATE TABLE "SIBEC_All_2026_trees" ("plotnumber" TEXT NOT NULL, "treenum" INTEGER, "treespp" TEXT, "dbh" REAL)'
  )
  DBI::dbExecute(
    con1,
    "INSERT INTO \"SIBEC_All_2026_trees\" VALUES ('00105', 2, 'Fd', 41.2), ('00105', 1, 'Cw', 52.0)"
  )
  DBI::dbDisconnect(con1)

  m_only <- vpro_read_mensuration(trees_only_db)
  expect_identical(m_only$project, "SIBEC_All_2026")
  expect_true(m_only$has_tables)
  expect_false(m_only$has_tree_plot)
  expect_true(m_only$has_trees)
  expect_identical(nrow(m_only$tree_plot), 0L)
  expect_identical(ncol(m_only$tree_plot), 26L)
  expect_identical(nrow(m_only$trees), 2L)
  expect_identical(ncol(m_only$trees), 43L)
  expect_identical(m_only$trees$TreeNum, c(1L, 2L))
  expect_identical(m_only$trees$TreeSpp, c("Cw", "Fd"))
  expect_true(all(is.na(m_only$trees$SI50)))
  expect_type(m_only$trees$SI50, "double")

  # Explicit non-matching prefix returns graceful empty result
  m_other <- vpro_read_mensuration(trees_only_db, prefix = "NoSuchPrefix")
  expect_false(m_other$has_tables)
  expect_identical(nrow(m_other$trees), 0L)
  expect_identical(ncol(m_other$trees), 43L)

  # 2. Validation errors use vpro_error subclasses and escape literal braces
  missing_path <- file.path(scratch, "missing-{project}.db")
  expect_error(vpro_read_mensuration(missing_path), "does not exist", class = "vpro_error_workspace")
  expect_error(vpro_read_mensuration(trees_only_db, plots = 105), "character vector", class = "vpro_error_read")
  expect_error(vpro_read_mensuration(trees_only_db, prefix = ""), "single non-empty", class = "vpro_error_read")
  expect_error(vpro_read_mensuration(trees_only_db, scope = "su"), "vpro_workspace", class = "vpro_error_read")
  expect_error(vpro_tree_plot(trees_only_db, scope = "su"), "vpro_workspace", class = "vpro_error_read")
  expect_error(
    vpro_read_mensuration(structure(list(), class = "vpro_pg_conn")),
    "cloud connection",
    class = "vpro_error_workspace"
  )
})

test_that("vpro_data_dir enforces precedence: option > VPRO_DATA_DIR > config.yml System.DataDir > OS default", {
  scratch <- withr::local_tempdir()
  cfg_dir <- file.path(scratch, "cfg")
  dir.create(cfg_dir, recursive = TRUE)

  opt_dir <- file.path(scratch, "from_option")
  env_dir <- file.path(scratch, "from_env")
  yaml_dir <- file.path(scratch, "from_yaml")
  xdg_dir <- file.path(scratch, "from_xdg")

  yaml::write_yaml(
    list(
      Current = list(CurrProject = "Sample"),
      System = list(DataDir = yaml_dir, RunOnce = TRUE)
    ),
    file.path(cfg_dir, "config.yml")
  )

  clean_p <- function(p) vpro:::vpro_lexical_clean_path(p)

  # 1. Option beats VPRO_DATA_DIR, config.yml, and OS default
  withr::with_options(list(vpro.data_dir = opt_dir, vpro.config_dir = cfg_dir), {
    withr::with_envvar(c(VPRO_DATA_DIR = env_dir, XDG_DATA_HOME = xdg_dir), {
      expect_identical(vpro_data_dir(), clean_p(opt_dir))
    })
  })

  # 2. VPRO_DATA_DIR beats config.yml and OS default when option is NULL or empty
  withr::with_options(list(vpro.data_dir = "", vpro.config_dir = cfg_dir), {
    withr::with_envvar(c(VPRO_DATA_DIR = env_dir, XDG_DATA_HOME = xdg_dir), {
      expect_identical(vpro_data_dir(), clean_p(env_dir))
    })
  })

  # 3. config.yml System.DataDir beats OS default when option and VPRO_DATA_DIR are unset/empty
  withr::with_options(list(vpro.data_dir = NULL, vpro.config_dir = cfg_dir), {
    withr::with_envvar(
      c(VPRO_DATA_DIR = "", VPRO_CONFIG_DIR = "", XDG_DATA_HOME = xdg_dir, LOCALAPPDATA = xdg_dir),
      {
        expect_identical(vpro_data_dir(), clean_p(yaml_dir))
      }
    )
  })

  # 4. Cross-OS normalization for System.DataDir (Windows drive paths & ~ expansion)
  win_cfg <- file.path(scratch, "win_cfg")
  dir.create(win_cfg, recursive = TRUE)
  yaml::write_yaml(
    list(System = list(DataDir = "D:\\VProData\\Field2026\\")),
    file.path(win_cfg, "config.yml")
  )
  expect_identical(
    vpro:::vpro_resolve_data_dir(
      os = "Windows",
      opt = NULL,
      env_data = "",
      localappdata = "C:/Users/ecologist/AppData/Local",
      userprofile = "C:/Users/ecologist",
      config_dir = win_cfg
    ),
    "D:/VProData/Field2026"
  )

  tilde_cfg <- file.path(scratch, "tilde_cfg")
  dir.create(tilde_cfg, recursive = TRUE)
  yaml::write_yaml(
    list(System = list(DataDir = "~/custom_vpro_data")),
    file.path(tilde_cfg, "config.yml")
  )
  expect_identical(
    vpro:::vpro_resolve_data_dir(
      os = "Linux",
      opt = NULL,
      env_data = "",
      xdg_data = "/var/xdg-data",
      home = "/home/ecologist",
      config_dir = tilde_cfg
    ),
    "/home/ecologist/custom_vpro_data"
  )
})

test_that("vpro_data_dir falls back cleanly to OS default on missing, blank, malformed, or adversarial config.yml", {
  scratch <- withr::local_tempdir()
  expected_fallback <- "/home/ecologist/.local/share/vpro"

  resolve_linux <- function(cfg_d) {
    vpro:::vpro_resolve_data_dir(
      os = "Linux",
      opt = NULL,
      env_data = "",
      xdg_data = "",
      home = "/home/ecologist",
      config_dir = cfg_d
    )
  }

  # Missing directory / missing config.yml
  expect_identical(resolve_linux(file.path(scratch, "does_not_exist")), expected_fallback)
  empty_dir <- file.path(scratch, "empty_dir")
  dir.create(empty_dir, recursive = TRUE)
  expect_identical(resolve_linux(empty_dir), expected_fallback)

  # Directory named config.yml
  dir_cfg <- file.path(scratch, "dir_cfg")
  dir.create(file.path(dir_cfg, "config.yml"), recursive = TRUE)
  expect_identical(resolve_linux(dir_cfg), expected_fallback)

  # Various invalid / empty / malformed config.yml payloads
  bad_payloads <- list(
    empty_file = "",
    malformed_yaml = "System:\n  DataDir: [unclosed\n",
    scalar_root = "just a string\n",
    seq_root = "- a\n- b\n",
    no_system = "Current:\n  CurrProject: Sample\n",
    scalar_system = "System: not_a_mapping\n",
    empty_datadir = "System:\n  DataDir: ''\n",
    whitespace_datadir = "System:\n  DataDir: '   '\n",
    null_datadir = "System:\n  DataDir: null\n",
    numeric_datadir = "System:\n  DataDir: 42\n",
    bool_datadir = "System:\n  DataDir: true\n",
    list_datadir = "System:\n  DataDir:\n    - /a\n    - /b\n",
    multiline_datadir = "System:\n  DataDir: |\n    /line1\n    /line2\n"
  )

  for (nm in names(bad_payloads)) {
    d <- file.path(scratch, paste0("bad_", nm))
    dir.create(d, recursive = TRUE)
    writeLines(bad_payloads[[nm]], file.path(d, "config.yml"))
    expect_no_warning(
      res <- resolve_linux(d)
    )
    expect_identical(res, expected_fallback, info = nm)
  }

  # Adversarial !expr tag must NEVER execute even if yaml.eval.expr = TRUE
  expr_dir <- file.path(scratch, "expr_cfg")
  dir.create(expr_dir, recursive = TRUE)
  sentinel <- file.path(scratch, "pwned_sentinel")
  writeLines(
    c("System:", paste0("  DataDir: !expr file.create('", sentinel, "')")),
    file.path(expr_dir, "config.yml")
  )
  withr::with_options(list(yaml.eval.expr = TRUE), {
    res <- resolve_linux(expr_dir)
    expect_false(file.exists(sentinel))
    expect_identical(res, expected_fallback)
  })

  # Explicit option / VPRO_DATA_DIR still work even if config_dir cannot resolve (empty HOME)
  withr::with_options(list(vpro.data_dir = NULL, vpro.config_dir = NULL), {
    withr::with_envvar(
      c(VPRO_DATA_DIR = "/tmp/vpro-explicit", VPRO_CONFIG_DIR = "", XDG_CONFIG_HOME = "", HOME = ""),
      {
        expect_identical(vpro_data_dir(), "/tmp/vpro-explicit")
      }
    )
  })
})
