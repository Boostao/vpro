# Hermetic end-to-end tests for all /api/cloud/v1/* endpoints via mock HTTP transport
# (zero live network calls, zero RPostgres required).

make_cloud_test_conn <- function(role = "custodian", server = "https://vpro.devl.boostao.ca", env = parent.frame()) {
  cfg <- withr::local_tempdir(.local_envir = env)
  dat <- withr::local_tempdir(.local_envir = env)
  tok <- paste0("eyJhbGciOiJFZERTQSJ9.eyJzdWIiOiJ1LTEiLCJlbWFpbCI6InRlc3RAZ292LmJjLmNhIiwicm9sZSI6Ii", role, "In0.c2ln")
  withr::local_envvar(
    c(
      VPRO_CONFIG_DIR = cfg,
      VPRO_DATA_DIR = dat,
      VPRO_AUTH_ACCESS_TOKEN = tok,
      VPRO_AUTH_SERVER_URL = server
    ),
    .local_envir = env
  )
  withr::local_options(list(vpro.config_dir = NULL, vpro.data_dir = NULL, vpro.auth_server_url = NULL), .local_envir = env)
  list(config_dir = cfg, data_dir = dat, token = tok, server = server)
}

build_mini_vp08_project_db <- function(dest_db, project_name = "TestPrj") {
  file.copy(vpro:::vpro_bundled_db("Sample.db"), dest_db, overwrite = TRUE)
  con <- DBI::dbConnect(RSQLite::SQLite(), dest_db)
  on.exit(if (DBI::dbIsValid(con)) DBI::dbDisconnect(con), add = TRUE)

  tbls <- DBI::dbGetQuery(con, "SELECT name FROM sqlite_master WHERE type = 'table' AND name LIKE 'Sample_%'")$name
  for (tb in tbls) {
    new_tb <- sub("^Sample_", paste0(project_name, "_"), tb)
    DBI::dbExecute(con, paste0('ALTER TABLE "', tb, '" RENAME TO "', new_tb, '"'))
  }
  if (DBI::dbExistsTable(con, "_table_metadata")) {
    DBI::dbExecute(
      con,
      "UPDATE \"_table_metadata\" SET \"table_name\" = ? || substr(\"table_name\", 7) WHERE \"table_name\" LIKE 'Sample_%'",
      params = list(project_name)
    )
  }
  env_tbl <- paste0(project_name, "_Env")
  for (cc in c("StrataCoverTree", "StrataCoverShrub", "StrataCoverHerb", "StrataCoverMoss")) {
    DBI::dbExecute(con, paste0('UPDATE "', env_tbl, '" SET "', cc, '" = 99 WHERE "', cc, '" >= 100'))
  }
  DBI::dbExecute(con, "PRAGMA wal_checkpoint(TRUNCATE)")
  dest_db
}

gzip_file_bytes <- function(src_path) {
  gz_tmp <- tempfile(fileext = ".gz")
  on.exit(unlink(gz_tmp, force = TRUE), add = TRUE)
  vpro:::vpro_gzip_file_to(src_path, gz_tmp)
  readBin(gz_tmp, what = "raw", n = file.info(gz_tmp)$size)
}

status_json_for_role <- function(role) {
  list(
    connected = TRUE,
    activeRoleMode = role,
    configSource = "vpro_account",
    latencyMs = 7L,
    serverVersion = "16.4",
    postgisVersion = "3.4.2",
    database = "becmaster",
    sslMode = "require",
    schemasBootstrapped = TRUE,
    canReadMaster = TRUE,
    canSubmitStaging = role %in% c("contributor", "custodian"),
    canMergeMaster = identical(role, "custodian"),
    canBootstrapSchema = identical(role, "custodian"),
    becmasterPlotCount = 2L,
    becmasterVegCount = 3L,
    pendingSubmissionCount = 1L,
    snapshotCount = 1L,
    latestSnapshotTag = "BECMaster_2026_11",
    activeStandardsRelease = "2026.1",
    activeBecVersion = "BECdb_v13_2026",
    activeTaxonomyVersion = "BCPlantTaxa_v19_2025",
    activeVListsSha256 = strrep("b", 64L),
    checkedAt = "2026-12-04T18:00:00Z"
  )
}

test_that("cloud status, bootstrap, standards tables, and standards_sync work hermetically", {
  ctx <- make_cloud_test_conn("custodian")
  vlists_src <- vpro:::vpro_bundled_db("VLists.db")
  vlists_sha <- vpro:::vpro_sha256_file(vlists_src)
  vlists_gz <- gzip_file_bytes(vlists_src)
  dl_calls <- 0L

  withr::local_options(list(
    vpro.cloud_http_fn = function(req) {
      p <- sub("^https://[^/]+", "", req$url)
      if (identical(p, "/api/cloud/v1/status")) {
        return(list(status = 200L, headers = c("content-type" = "application/json"), body = status_json_for_role("custodian")))
      }
      if (identical(p, "/api/cloud/v1/admin/bootstrap")) {
        expect_identical(req$method, "POST")
        return(list(
          status = 200L,
          headers = c("content-type" = "application/json"),
          body = list(
            schemaVersion = 1L,
            appliedMigrations = list("1:v1_becmaster_staging_standards"),
            schemasVerified = list("becmaster", "staging", "standards"),
            postgisEnabled = TRUE,
            pgcryptoEnabled = TRUE,
            roleGrantsApplied = TRUE,
            contributorRoleSet = TRUE,
            bootstrappedAt = "2026-12-04T18:01:00Z"
          )
        ))
      }
      if (identical(p, "/api/cloud/v1/standards/tables/releases")) {
        return(list(
          status = 200L,
          headers = c("content-type" = "application/json"),
          body = list(
            table = "releases",
            columns = list("release_id", "bec_version", "taxonomy_version", "vlists_sha256", "is_current", "vlists_gzip_bytes"),
            rows = list(list("2026.1", "BECdb_v13_2026", "BCPlantTaxa_v19_2025", vlists_sha, TRUE, length(vlists_gz)))
          )
        ))
      }
      if (identical(p, "/api/cloud/v1/standards/tables/usys_all_specs")) {
        return(list(
          status = 200L,
          headers = c("content-type" = "application/json"),
          body = list(
            table = "usys_all_specs",
            columns = list("Code", "ScientificName", "EnglishName", "Lifeform", "Codetype"),
            rows = list(list("PSEUMEN", "Pseudotsuga menziesii", "Douglas-fir", 1L, "U"))
          )
        ))
      }
      if (identical(p, "/api/cloud/v1/standards/current")) {
        inm <- if ("If-None-Match" %in% names(req$headers)) unname(req$headers[["If-None-Match"]]) else NULL
        if (!is.null(inm) && identical(inm, paste0('"', vlists_sha, '"'))) {
          return(list(
            status = 304L,
            headers = c(
              "x-vpro-release-id" = "2026.1",
              "x-vpro-bec-version" = "BECdb_v13_2026",
              "x-vpro-taxonomy-version" = "BCPlantTaxa_v19_2025"
            ),
            body = raw(0L)
          ))
        }
        return(list(
          status = 200L,
          headers = c("content-type" = "application/json"),
          body = list(
            releaseId = "2026.1",
            becVersion = "BECdb_v13_2026",
            taxonomyVersion = "BCPlantTaxa_v19_2025",
            vlistsSha256 = vlists_sha,
            publishedAt = "2026-12-04T12:00:00Z",
            vlistsGzipBytes = length(vlists_gz)
          )
        ))
      }
      if (identical(p, "/api/cloud/v1/standards/current/vlists.db.gz")) {
        dl_calls <<- dl_calls + 1L
        writeBin(vlists_gz, req$dest_file)
        return(list(
          status = 200L,
          headers = c(
            "content-type" = "application/gzip",
            "x-vpro-sha256" = vlists_sha,
            "x-vpro-release-id" = "2026.1"
          ),
          dest_file = req$dest_file
        ))
      }
      list(status = 404L, headers = character(), body = list(error = p, code = "not_found"))
    }
  ))

  pg <- vpro_master_connect(mode = "cloud", bootstrap = TRUE, config_dir = ctx$config_dir)
  expect_identical(pg$transport, "cloud")
  expect_identical(pg$role, "custodian")

  st <- vpro_master_status(pg)
  expect_s3_class(st, "vpro_pg_status")
  expect_true(isTRUE(st$connected))
  expect_identical(st$becmaster_plots, 2L)
  expect_identical(tibble::as_tibble(st)$config_source, "vpro_account")

  boot <- vpro_master_bootstrap(pg)
  expect_identical(boot$schema_version, 1L)
  expect_identical(boot$schemas_verified, c("becmaster", "staging", "standards"))
  expect_true(isTRUE(boot$postgis_enabled))

  rel_tbl <- vpro_master_standards(pg, "releases")
  expect_identical(nrow(rel_tbl), 1L)
  expect_true(isTRUE(rel_tbl$is_current[[1L]]))
  expect_identical(rel_tbl$vlists_sha256[[1L]], vlists_sha)

  spp_tbl <- vpro_master_standards(pg, "usys_all_specs")
  expect_identical(spp_tbl$Code[[1L]], "PSEUMEN")
  expect_identical(spp_tbl$Lifeform[[1L]], 1L)

  # First sync downloads, decompresses, verifies SHA-256, and installs VLists.db
  sync1 <- vpro_master_standards_sync(pg, data_dir = ctx$data_dir)
  expect_true(isTRUE(sync1$updated))
  expect_false(isTRUE(sync1$already_current))
  expect_identical(sync1$local_sha256, vlists_sha)
  expect_identical(dl_calls, 1L)
  expect_true(file.exists(sync1$vlists_path))

  # Second sync receives 304 Not Modified and skips download
  sync2 <- vpro_master_standards_sync(pg, data_dir = ctx$data_dir)
  expect_false(isTRUE(sync2$updated))
  expect_true(isTRUE(sync2$already_current))
  expect_identical(dl_calls, 1L)
})

test_that("cloud env, veg, soil, and audit queries preserve VP08 invariants, LMH25 order, and redaction metadata", {
  ctx <- make_cloud_test_conn("contributor")
  seen_bodies <- list()

  withr::local_options(list(
    vpro.cloud_http_fn = function(req) {
      p <- sub("^https://[^/]+", "", req$url)
      if (!is.null(req$body_raw)) {
        seen_bodies[[p]] <<- jsonlite::fromJSON(rawToChar(req$body_raw), simplifyVector = FALSE)
      }
      if (identical(p, "/api/cloud/v1/status")) {
        return(list(status = 200L, headers = c("content-type" = "application/json"), body = status_json_for_role("contributor")))
      }
      if (identical(p, "/api/cloud/v1/query/env")) {
        return(list(
          status = 200L,
          headers = c("content-type" = "application/json"),
          body = list(
            columns = list("PlotNumber", "SiteUnit", "Zone", "Latitude", "Longitude", "SpeciesListComplete", "Flag", "StrataCoverTree"),
            types = list("text", "text", "text", "double precision", "double precision", "smallint", "smallint", "double precision"),
            rows = list(
              list("00337", "CWHvm1/01", "CWH", 49.1, -123.6, -1L, 0L, 99.999996)
            ),
            sensitivePlotsMasked = 1L,
            coordinatesMasked = TRUE
          )
        ))
      }
      if (identical(p, "/api/cloud/v1/query/veg")) {
        return(list(
          status = 200L,
          headers = c("content-type" = "application/json"),
          body = list(
            columns = list("PlotNumber", "Species", "Layer", "Cover1", "Cover4", "Cover6", "TotalA", "TotalB", "Flag", "ID", "SiteUnit"),
            types = list("text", "text", "text", "double precision", "double precision", "double precision", "double precision", "double precision", "smallint", "bigint", "text"),
            rows = list(
              list("00337", "PSEUMEN", "1", 60.0, NULL, NULL, NULL, NULL, 0L, 101L, "CWHvm1/01"),
              list("00337", "THUJPLI", "1", 55.0, NULL, NULL, NULL, NULL, 0L, 102L, "CWHvm1/01")
            )
          )
        ))
      }
      if (identical(p, "/api/cloud/v1/query/soil")) {
        return(list(
          status = 200L,
          headers = c("content-type" = "application/json"),
          body = list(
            humus = list(
              columns = list("PlotNumber", "Horizon", "UpperDepth", "LowerDepth", "Flag", "ID"),
              types = list("text", "text", "double precision", "double precision", "smallint", "bigint"),
              rows = list(
                list("00337", "H", 2.0, 0.0, 0L, 1L),
                list("00337", "L", 8.0, 5.0, -1L, 2L),
                list("00337", "F", 5.0, 2.0, 0L, 3L)
              )
            ),
            mineral = list(
              columns = list("PlotNumber", "Horizon", "UpperDepth", "LowerDepth", "Flag", "ID"),
              types = list("text", "text", "double precision", "double precision", "smallint", "bigint"),
              rows = list(
                list("00337", "Bf", 15.0, 45.0, 0L, 4L),
                list("00337", "Ae", 0.0, 15.0, 0L, 5L)
              )
            )
          )
        ))
      }
      if (identical(p, "/api/cloud/v1/query/audit")) {
        return(list(
          status = 200L,
          headers = c("content-type" = "application/json"),
          body = list(
            columns = list("audit_seq", "Project", "User", "PlotNumber", "Table", "EditField", "EditWhen", "BeforeEdit", "AfterEdit", "Restore", "Flag", "ID", "merge_tx_id", "prev_hash", "row_hash"),
            types = list("bigint", "text", "text", "text", "text", "text", "text", "text", "text", "smallint", "smallint", "bigint", "text", "text", "text"),
            rows = list(
              list(1L, "BECMaster", "custodian@gov.bc.ca", "00337", "_Env", "Zone", "2026-12-04 18:00:00", "SBS", "CWH", 0L, -1L, NULL, "tx-1", strrep("0", 64L), strrep("c", 64L))
            ),
            chainVerification = list(
              verifiedRows = 1L,
              totalRows = 1L,
              valid = TRUE,
              partialWindow = FALSE,
              tailHash = strrep("c", 64L)
            )
          )
        ))
      }
      list(status = 404L, headers = character(), body = list(error = p, code = "not_found"))
    }
  ))

  pg <- vpro_master_connect(mode = "cloud", config_dir = ctx$config_dir)

  # Env query: literal "00337", Access booleans, float32 cover, redaction attrs
  env_tbl <- vpro_master_env(pg, zones = "CWH", plots = "00337")
  expect_identical(env_tbl$PlotNumber, "00337")
  expect_true(isTRUE(env_tbl$SpeciesListComplete[[1L]]))
  expect_false(isTRUE(env_tbl$Flag[[1L]]))
  expect_lt(env_tbl$StrataCoverTree[[1L]], 100)
  expect_true(isTRUE(attr(env_tbl, "cloud_redacted", exact = TRUE)))
  expect_true(isTRUE(attr(env_tbl, "coordinates_masked", exact = TRUE)))
  expect_identical(attr(env_tbl, "sensitive_plots_masked", exact = TRUE), 1L)
  expect_identical(seen_bodies[["/api/cloud/v1/query/env"]]$filter$zones, list("CWH"))
  expect_true(isTRUE(seen_bodies[["/api/cloud/v1/query/env"]]$maskSensitiveCoordinates))

  # Numeric plots refused before HTTP call
  expect_error(vpro_master_env(pg, plots = 337), "leading-zero")

  # Veg query with lumping 99% cap (60 + 55 -> 99%)
  lump_df <- data.frame(SppCode = c("PSEUMEN", "THUJPLI"), LumpCode = c("CONIF", "CONIF"), Use = c(TRUE, TRUE))
  veg_tbl <- vpro_master_veg(pg, zones = "CWH", strata = "total", combine = "sum", lump = lump_df)
  expect_identical(veg_tbl$PlotNumber, "00337")
  expect_identical(veg_tbl$Species, "CONIF")
  expect_equal(veg_tbl$Cover, 99)

  # Cloud-only synonym returned via ResolvedSpecies resolves species and keys server taxonomy
  withr::with_options(list(
    vpro.cloud_http_fn = function(req) {
      p <- sub("^https://[^/]+", "", req$url)
      if (identical(p, "/api/cloud/v1/query/veg")) {
        return(list(
          status = 200L,
          headers = c("content-type" = "application/json"),
          body = list(
            columns = list(
              "PlotNumber", "Species", "ResolvedSpecies", "ScientificName", "EnglishName", "Lifeform",
              "Layer", "Cover6", "Flag", "ID", "SiteUnit"
            ),
            types = list(
              "text", "text", "text", "text", "text", "integer",
              "text", "double precision", "smallint", "bigint", "text"
            ),
            rows = list(
              list("00337", "CLOUDOLD", "CLOUDNEW", "Cloudia nova", "Cloud Fern", 6L, "6", 15.0, 0L, 201L, "CWHvm1/01")
            )
          )
        ))
      }
      list(status = 404L, headers = character(), body = list(error = p, code = "not_found"))
    }
  ), {
    veg_syn <- vpro_master_veg(pg, zones = "CWH", strata = "total", resolve_synonyms = TRUE)
    expect_identical(veg_syn$PlotNumber, "00337")
    expect_identical(veg_syn$Species, "CLOUDNEW")
    expect_identical(veg_syn$ScientificName, "Cloudia nova")
    expect_identical(veg_syn$EnglishName, "Cloud Fern")
    expect_identical(veg_syn$Lifeform, 6L)

    veg_nosyn <- vpro_master_veg(pg, zones = "CWH", strata = "total", resolve_synonyms = FALSE)
    expect_identical(veg_nosyn$Species, "CLOUDOLD")
  })

  # Soil query: LMH25 ordering (upland L/F/H UpperDepth DESC, mineral UpperDepth ASC)
  soil_obj <- vpro_master_soil(pg, zones = "CWH", type = "both")
  expect_s3_class(soil_obj, "vpro_soil")
  expect_identical(soil_obj$humus$PlotNumber, c("00337", "00337", "00337"))
  expect_identical(soil_obj$humus$Horizon, c("L", "F", "H"))
  expect_identical(soil_obj$humus$Flag, c(TRUE, FALSE, FALSE))
  expect_identical(soil_obj$mineral$Horizon, c("Ae", "Bf"))

  # Audit query with verify_chain = TRUE
  aud_tbl <- vpro_master_audit(pg, plots = "00337", verify_chain = TRUE)
  expect_identical(aud_tbl$PlotNumber, "00337")
  expect_true(isTRUE(aud_tbl$Flag[[1L]]))
  expect_false(isTRUE(aud_tbl$Restore[[1L]]))
  cv <- attr(aud_tbl, "chain_verification", exact = TRUE)
  expect_true(isTRUE(cv$valid))
  expect_identical(cv$verified_rows, 1L)
  expect_identical(cv$tail_hash, strrep("c", 64L))
})

test_that("cloud pull, workspace, RDS roundtrip, and fail-closed SHA-256 verification work", {
  ctx <- make_cloud_test_conn("contributor")
  src_db <- file.path(ctx$data_dir, "srv_subset.db")
  build_mini_vp08_project_db(src_db, "CoastSub")
  db_sha <- vpro:::vpro_sha256_file(src_db)
  db_gz <- gzip_file_bytes(src_db)
  pull_bodies <- list()
  tamper_sha <- FALSE

  withr::local_options(list(
    vpro.cloud_http_fn = function(req) {
      p <- sub("^https://[^/]+", "", req$url)
      if (identical(p, "/api/cloud/v1/status")) {
        return(list(status = 200L, headers = c("content-type" = "application/json"), body = status_json_for_role("contributor")))
      }
      if (identical(p, "/api/cloud/v1/subset/pull")) {
        body_obj <- jsonlite::fromJSON(rawToChar(req$body_raw), simplifyVector = TRUE)
        pull_bodies[[length(pull_bodies) + 1L]] <<- body_obj
        # Rebuild DB matching requested targetProject so vpro_project_inspect passes
        tmp_src <- tempfile(fileext = ".db")
        on.exit(unlink(tmp_src, force = TRUE), add = TRUE)
        build_mini_vp08_project_db(tmp_src, body_obj$targetProject)
        if (identical(body_obj$targetProject, "EphemeralNoSU")) {
          c_tmp <- DBI::dbConnect(RSQLite::SQLite(), tmp_src)
          tryCatch(
            DBI::dbExecute(c_tmp, 'UPDATE "EphemeralNoSU_Admin" SET "UserSiteUnit" = NULL'),
            finally = if (DBI::dbIsValid(c_tmp)) DBI::dbDisconnect(c_tmp)
          )
        }
        sha_real <- vpro:::vpro_sha256_file(tmp_src)
        gz_real <- gzip_file_bytes(tmp_src)
        writeBin(gz_real, req$dest_file)
        return(list(
          status = 200L,
          headers = c(
            "content-type" = "application/gzip",
            "x-vpro-target-project" = body_obj$targetProject,
            "x-vpro-sha256" = if (tamper_sha) strrep("f", 64L) else sha_real,
            "x-vpro-masked-sensitive-plots" = "2",
            "x-vpro-download-log-id" = if (isTRUE(body_obj$logDownload)) "77" else ""
          ),
          dest_file = req$dest_file
        ))
      }
      list(status = 404L, headers = character(), body = list(error = p, code = "not_found"))
    }
  ))

  pg <- vpro_master_connect(mode = "cloud", config_dir = ctx$config_dir)

  dest_db <- file.path(ctx$data_dir, "CoastSub.db")
  pulled <- vpro_master_pull(pg, dest_db = dest_db, project = "CoastSub", zones = "CWH")
  expect_identical(pulled$project_name, "CoastSub")
  expect_identical(pulled$download_log_id, 77L)
  expect_identical(pulled$masked_sensitive_plots, 2L)
  expect_true(isTRUE(attr(pulled$workspace, "cloud_redacted", exact = TRUE)))
  expect_true(isTRUE(attr(pulled$workspace, "cloud_server_redacted", exact = TRUE)))
  expect_true("00337" %in% vpro_env(pulled$workspace, scope = "project")$PlotNumber)
  expect_true(isTRUE(pull_bodies[[1L]]$logDownload))
  expect_true(isTRUE(pull_bodies[[1L]]$maskSensitiveCoordinates))

  # Export & re-import RDS on server-redacted cloud workspace works seamlessly
  rds_out <- file.path(ctx$data_dir, "coast.rds")
  rds_res <- vpro_export_rds(pulled$workspace, rds_out)
  expect_true(file.exists(rds_res$path))
  rds_ws <- vpro_import_rds(rds_res$path)
  expect_true("00337" %in% vpro_env(rds_ws, scope = "project")$PlotNumber)

  # Ephemeral workspace sets logDownload = FALSE and source = "cloud_workspace"
  cws <- vpro_master_workspace(pg, zones = "CWH", project_name = "EphemeralCWH")
  expect_s3_class(cws, "vpro_workspace")
  expect_identical(cws$source, "cloud_workspace")
  expect_false(isTRUE(pull_bodies[[2L]]$logDownload))

  # Empty SU assignment preserves explicit NULL "su" slot without partial-$ match to su_path
  cws_no_su <- withr::with_options(
    list(warnPartialMatchDollar = TRUE),
    vpro_master_workspace(pg, zones = "CWH", unit_col = "UserSiteUnit", project_name = "EphemeralNoSU")
  )
  expect_true("su" %in% names(cws_no_su))
  expect_null(withr::with_options(list(warnPartialMatchDollar = TRUE), cws_no_su$su))

  # Tampered SHA-256 fails closed
  tamper_sha <- TRUE
  expect_error(
    vpro_master_pull(pg, dest_db = file.path(ctx$data_dir, "BadSha.db"), project = "BadSha", zones = "CWH"),
    "Checksum mismatch"
  )
})

test_that("cloud staging submit, list, inspect, diff, merge, reject, and snapshots work end-to-end", {
  ctx <- make_cloud_test_conn("custodian")
  sub_uuid <- "11111111-2222-4333-8444-555555555555"
  merge_tx_uuid <- "99999999-8888-4777-8666-555555555555"
  digest_hex <- strrep("d", 64L)

  # Build a compliant local VP08 project (renamed from Sample so it is not rejected as "Sample")
  local_db <- file.path(ctx$data_dir, "FieldPrj.db")
  build_mini_vp08_project_db(local_db, "FieldPrj")
  local_ws <- vpro_connect(local_db, data_dir = ctx$data_dir, config_dir = ctx$config_dir)

  captured <- list()
  conflict_merge <- FALSE

  withr::local_options(list(
    vpro.cloud_http_fn = function(req) {
      p <- sub("^https://[^/]+", "", req$url)
      p_noq <- sub("\\?.*$", "", p)
      captured[[paste(req$method, p_noq)]] <<- req

      if (identical(p_noq, "/api/cloud/v1/status")) {
        return(list(status = 200L, headers = c("content-type" = "application/json"), body = status_json_for_role("custodian")))
      }
      if (identical(req$method, "POST") && identical(p_noq, "/api/cloud/v1/staging/submissions")) {
        expect_true(is.list(req$multipart))
        expect_true(all(c("meta", "database") %in% names(req$multipart)))
        expect_true(file.exists(req$multipart$database$path))
        meta_parsed <- jsonlite::fromJSON(req$multipart$meta$value, simplifyVector = TRUE)
        expect_identical(meta_parsed$projectName, "FieldPrj")
        return(list(
          status = 201L,
          headers = c("content-type" = "application/json"),
          body = list(
            submissionId = sub_uuid,
            projectName = "FieldPrj",
            projectId = "PRJ_FIELD",
            submittedBy = "test@gov.bc.ca",
            dbRole = "custodian",
            status = "pending",
            plotCount = 51L,
            vegRowCount = 500L,
            userSpeciesCount = 0L,
            sourceDbSha256 = strrep("e", 64L),
            compliancePassed = TRUE,
            submittedAt = "2026-12-04T18:05:00Z"
          )
        ))
      }
      if (identical(req$method, "GET") && identical(p_noq, "/api/cloud/v1/staging/submissions")) {
        return(list(
          status = 200L,
          headers = c("content-type" = "application/json"),
          body = list(
            submissions = list(list(
              submissionId = sub_uuid,
              projectName = "FieldPrj",
              projectId = "PRJ_FIELD",
              submittedBy = "test@gov.bc.ca",
              dbRole = "custodian",
              submittedAt = "2026-12-04T18:05:00Z",
              status = "pending",
              plotCount = 51L,
              vegRowCount = 500L,
              sourceDbSha256 = strrep("e", 64L),
              compliancePassed = TRUE,
              userSpeciesCount = 0L,
              lumpRowCount = 1L,
              suRowCount = 51L,
              submitterNotes = "Ready for review"
            ))
          )
        ))
      }
      if (identical(req$method, "GET") && identical(p_noq, paste0("/api/cloud/v1/staging/submissions/", sub_uuid))) {
        return(list(
          status = 200L,
          headers = c("content-type" = "application/json"),
          body = list(
            summary = list(
              submissionId = sub_uuid,
              projectName = "FieldPrj",
              submittedBy = "test@gov.bc.ca",
              dbRole = "custodian",
              submittedAt = "2026-12-04T18:05:00Z",
              status = "pending",
              plotCount = 51L,
              vegRowCount = 500L,
              sourceDbSha256 = strrep("e", 64L),
              compliancePassed = TRUE,
              userSpeciesCount = 1L,
              lumpRowCount = 1L,
              suRowCount = 1L
            ),
            complianceReport = list(passed = TRUE, blockingCount = 0L),
            userSpeciesManifest = list(
              species = list(list(code = "MYSPP1", scientificName = "Myosotis sp.", lifeForm = 6L, englishName = "Provisional"))
            ),
            provisionalSpeciesDiffs = list(list(
              code = "MYSPP1",
              scientificName = "Myosotis sp.",
              lifeForm = 6L,
              status = "new_provisional"
            )),
            lumpRows = list(list(lumpCode = "CONIF", sppCode = "PSEUMEN", use = TRUE)),
            suRows = list(list(plotNumber = "00337", siteUnit = "CWHvm1/01"))
          )
        ))
      }
      if (identical(req$method, "POST") && identical(p_noq, paste0("/api/cloud/v1/staging/submissions/", sub_uuid, "/merge-preview"))) {
        return(list(
          status = 200L,
          headers = c("content-type" = "application/json"),
          body = list(
            submissionId = sub_uuid,
            sourceProject = "FieldPrj",
            targetProject = "BECMaster",
            previewDigest = digest_hex,
            addedCount = 1L,
            identicalCount = 0L,
            fastForwardCount = 0L,
            conflictCount = 1L,
            targetOnlyCount = 0L,
            plots = list(
              list(plotNumber = "00337", category = "Conflict", items = list(list(
                conflictId = "00337::Env::Zone",
                plotNumber = "00337",
                table = "Env",
                key = "Zone",
                field = "Zone",
                sourceVal = "CWH",
                targetVal = "CDF",
                kind = "Conflict",
                defaultResolution = "keep_target",
                custodianProtected = FALSE
              ))),
              list(plotNumber = "00339", category = "Added", items = list())
            ),
            conflicts = list(list(
              conflictId = "00337::Env::Zone",
              plotNumber = "00337",
              table = "Env",
              key = "Zone",
              field = "Zone",
              sourceVal = "CWH",
              targetVal = "CDF",
              kind = "Conflict",
              defaultResolution = "keep_target",
              custodianProtected = FALSE
            )),
            custodianProtectedDiffs = list()
          )
        ))
      }
      if (identical(req$method, "POST") && identical(p_noq, paste0("/api/cloud/v1/staging/submissions/", sub_uuid, "/merge"))) {
        if (conflict_merge) {
          return(list(
            status = 409L,
            headers = c("content-type" = "application/json"),
            body = list(error = "preview digest stale", code = "conflict")
          ))
        }
        return(list(
          status = 200L,
          headers = c("content-type" = "application/json"),
          body = list(
            mergeTxId = merge_tx_uuid,
            submissionId = sub_uuid,
            sourceProject = "FieldPrj",
            addedPlots = 1L,
            updatedPlots = 1L,
            skippedPlots = 0L,
            allocatedChildIds = list(100000001L, 100000002L),
            reservedDeletedIds = list(),
            auditRowsWritten = 12L,
            tailAuditHash = strrep("9", 64L),
            mergedAt = "2026-12-04T18:10:00Z"
          )
        ))
      }
      if (identical(req$method, "POST") && identical(p_noq, paste0("/api/cloud/v1/staging/submissions/", sub_uuid, "/reject"))) {
        return(list(
          status = 200L,
          headers = c("content-type" = "application/json"),
          body = list(
            submissionId = sub_uuid,
            projectName = "FieldPrj",
            submittedBy = "test@gov.bc.ca",
            dbRole = "custodian",
            submittedAt = "2026-12-04T18:05:00Z",
            status = "rejected",
            plotCount = 51L,
            vegRowCount = 500L,
            sourceDbSha256 = strrep("e", 64L),
            compliancePassed = TRUE,
            reviewerNotes = "Missing humus depths",
            reviewedBy = "test@gov.bc.ca",
            reviewedAt = "2026-12-04T18:12:00Z"
          )
        ))
      }
      if (identical(req$method, "GET") && identical(p_noq, "/api/cloud/v1/snapshots")) {
        return(list(
          status = 200L,
          headers = c("content-type" = "application/json"),
          body = list(
            snapshots = list(list(
              snapshotTag = "BECMaster_2026_11",
              createdAt = "2026-11-15T12:00:00Z",
              createdBy = "custodian@gov.bc.ca",
              plotCount = 51L,
              vegCount = 500L,
              becVersion = "BECdb_v13_2026",
              taxonomyVersion = "BCPlantTaxa_v19_2025",
              manifestSha256 = strrep("7", 64L),
              notes = "Fall 2026 release"
            ))
          )
        ))
      }
      if (identical(req$method, "POST") && identical(p_noq, "/api/cloud/v1/snapshots")) {
        b <- jsonlite::fromJSON(rawToChar(req$body_raw), simplifyVector = TRUE)
        return(list(
          status = 201L,
          headers = c("content-type" = "application/json"),
          body = list(
            snapshotTag = b$snapshotTag,
            createdAt = "2026-12-04T18:15:00Z",
            createdBy = "custodian@gov.bc.ca",
            plotCount = 51L,
            vegCount = 500L,
            becVersion = "BECdb_v13_2026",
            taxonomyVersion = "BCPlantTaxa_v19_2025",
            manifestSha256 = strrep("8", 64L),
            notes = if (!is.null(b$notes)) b$notes else ""
          )
        ))
      }
      if (identical(req$method, "POST") && identical(p_noq, "/api/cloud/v1/subset/pull")) {
        b <- jsonlite::fromJSON(rawToChar(req$body_raw), simplifyVector = TRUE)
        tmp_src <- tempfile(fileext = ".db")
        on.exit(unlink(tmp_src, force = TRUE), add = TRUE)
        build_mini_vp08_project_db(tmp_src, b$targetProject)
        sha_real <- vpro:::vpro_sha256_file(tmp_src)
        writeBin(gzip_file_bytes(tmp_src), req$dest_file)
        return(list(
          status = 200L,
          headers = c(
            "content-type" = "application/gzip",
            "x-vpro-target-project" = b$targetProject,
            "x-vpro-sha256" = sha_real,
            "x-vpro-masked-sensitive-plots" = "1"
          ),
          dest_file = req$dest_file
        ))
      }
      list(status = 404L, headers = character(), body = list(error = p, code = "not_found"))
    }
  ))

  pg <- vpro_master_connect(mode = "cloud", config_dir = ctx$config_dir)

  # Submit (custodian_override = TRUE in case synthetic Sample has minor validation warning/error)
  sub_res <- vpro_staging_submit(
    pg,
    ws = local_ws,
    submitter = "Field Analyst",
    notes = "Ready for review",
    custodian_override = TRUE
  )
  expect_identical(sub_res$submission_id, sub_uuid)
  expect_identical(sub_res$project_name, "FieldPrj")
  expect_identical(sub_res$status, "pending")

  # List
  q_tbl <- vpro_staging_list(pg, status = "pending", limit = 25L)
  expect_s3_class(q_tbl, "vpro_staging_queue")
  expect_identical(nrow(q_tbl), 1L)
  expect_identical(q_tbl$submission_id[[1L]], sub_uuid)

  # Inspect
  insp <- vpro_staging_inspect(pg, sub_uuid)
  expect_s3_class(insp$summary, "vpro_staging_queue")
  expect_identical(insp$user_species$Code, "MYSPP1")
  expect_identical(insp$provisional_diffs$status, "new_provisional")
  expect_identical(insp$su$PlotNumber, "00337")

  # Diff (2-way JSON and 3-way multipart with base_db)
  prev2 <- vpro_staging_diff(pg, sub_uuid)
  expect_s3_class(prev2, "vpro_merge_preview")
  expect_identical(prev2$preview_digest, digest_hex)
  expect_identical(prev2$conflict_count, 1L)
  expect_identical(tibble::as_tibble(prev2, "conflicts")$PlotNumber, "00337")

  prev3 <- vpro_staging_diff(pg, sub_uuid, base_db = local_db)
  expect_identical(prev3$base_project, "FieldPrj")
  req_diff3 <- captured[[paste("POST", paste0("/api/cloud/v1/staging/submissions/", sub_uuid, "/merge-preview"))]]
  expect_true(is.list(req_diff3$multipart) && "baseDatabase" %in% names(req_diff3$multipart))

  # Merge (success + 409 conflict handling)
  m_res <- vpro_staging_merge(
    pg,
    submission_id = sub_uuid,
    field_resolutions = c("00337::Env::Zone" = "accept_source"),
    expected_digest = digest_hex,
    reviewer_notes = "Approved"
  )
  expect_identical(m_res$merge_tx_id, merge_tx_uuid)
  expect_identical(m_res$allocated_child_ids, c(100000001L, 100000002L))
  expect_identical(m_res$audit_rows_written, 12L)

  conflict_merge <- TRUE
  expect_error(
    vpro_staging_merge(pg, submission_id = sub_uuid, expected_digest = digest_hex),
    class = "vpro_cloud_code_conflict"
  )

  # Reject
  rej <- vpro_staging_reject(pg, sub_uuid, reviewer_notes = "Missing humus depths")
  expect_s3_class(rej, "vpro_staging_queue")
  expect_identical(rej$status[[1L]], "rejected")

  # List snapshots
  snaps <- vpro_master_list_snapshots(pg, limit = 10L)
  expect_identical(nrow(snaps), 1L)
  expect_identical(snaps$snapshot_tag[[1L]], "BECMaster_2026_11")
  expect_s3_class(snaps$created_at, "POSIXct")

  # Publish snapshot (sqlite + rds + csv with redact_sensitive = TRUE)
  snap_dir <- file.path(ctx$data_dir, "snap_out")
  pub_snap <- vpro_master_publish_snapshot(
    pg,
    snapshot_tag = "BECMaster_2026_12",
    out_dir = snap_dir,
    formats = c("sqlite", "rds", "csv"),
    notes = "Winter 2026 snapshot",
    zones = "CWH",
    redact_sensitive = TRUE
  )
  expect_identical(pub_snap$snapshot_tag, "BECMaster_2026_12")
  expect_identical(sort(pub_snap$artifacts$format), c("csv", "rds", "sqlite"))
  expect_true(all(file.exists(pub_snap$artifacts$path)))
})

test_that("cloud HTTP errors surface structured API codes and redact Bearer/JWT tokens", {
  ctx <- make_cloud_test_conn("viewer")
  withr::local_options(list(
    vpro.cloud_http_fn = function(req) {
      p <- sub("^https://[^/]+", "", req$url)
      if (identical(p, "/api/cloud/v1/status")) {
        return(list(status = 200L, headers = c("content-type" = "application/json"), body = status_json_for_role("viewer")))
      }
      if (identical(p, "/api/cloud/v1/query/env")) {
        return(list(
          status = 503L,
          headers = c("content-type" = "application/json"),
          body = list(
            error = paste0("Redaction metadata missing for Bearer ", ctx$token),
            code = "redaction_metadata_missing"
          )
        ))
      }
      list(status = 403L, headers = c("content-type" = "application/json"), body = list(error = "forbidden", code = "forbidden"))
    }
  ))

  pg <- vpro_master_connect(mode = "cloud", config_dir = ctx$config_dir)
  err <- expect_error(
    vpro_master_env(pg, zones = "CWH"),
    class = "vpro_cloud_code_redaction_metadata_missing"
  )
  full_msg <- paste(c(conditionMessage(err), format(err)), collapse = "\n")
  expect_false(grepl(ctx$token, full_msg, fixed = TRUE))

  # Viewer blocked locally from rejecting staging submissions
  expect_error(
    vpro_staging_reject(pg, "11111111-2222-4333-8444-555555555555", "no access"),
    "viewer"
  )
})
