# PostgreSQL & Cloud BECMaster Subset Checkout to Local VP08 SQLite ----------

.vpro_master_pull_cloud <- function(
  pg,
  dest_resolved,
  project_name,
  zones,
  subzones,
  project_ids,
  plots,
  bbox,
  overwrite,
  limit_int,
  allow_full,
  log_download,
  unit_col,
  unit_col_fallback,
  redact_sensitive
) {
  filt <- vpro_cloud_subset_filter(
    zones = zones,
    subzones = subzones,
    project_ids = project_ids,
    plots = plots,
    bbox = bbox,
    limit = limit_int,
    allow_full = allow_full
  )

  dir.create(dirname(dest_resolved), recursive = TRUE, showWarnings = FALSE)
  tmp_gz <- tempfile(pattern = ".vpro-cloud-pull-", tmpdir = dirname(dest_resolved), fileext = ".db.gz")
  tmp_db <- tempfile(pattern = ".vpro-cloud-pull-", tmpdir = dirname(dest_resolved), fileext = ".db")
  published <- FALSE
  on.exit(
    {
      unlink(tmp_gz, force = TRUE)
      if (!published) {
        unlink(tmp_db, force = TRUE)
      }
      unlink(c(paste0(tmp_db, "-wal"), paste0(tmp_db, "-shm")), force = TRUE)
    },
    add = TRUE
  )

  resp <- vpro_cloud_request_auth(
    pg = pg,
    method = "POST",
    path = "/api/cloud/v1/subset/pull",
    body = list(
      filter = filt,
      targetProject = project_name,
      maskSensitiveCoordinates = isTRUE(redact_sensitive),
      logDownload = isTRUE(log_download)
    ),
    headers = c(Accept = "application/gzip"),
    dest_file = tmp_gz,
    accept_status = 200L,
    timeout = max(120, if (!is.null(pg$timeout)) pg$timeout else 120),
    action = "Pull BECMaster cloud subset",
    parse_json = FALSE
  )

  vpro_gunzip_file_to(tmp_gz, tmp_db)
  hdr_sha <- vpro_cloud_header_val(resp$headers, "x-vpro-sha256")
  vpro_verify_file_sha256(tmp_db, hdr_sha, label = "BECMaster subset database")

  hdr_proj <- vpro_cloud_header_val(resp$headers, "x-vpro-target-project")
  eff_proj <- if (!is.na(hdr_proj) && nzchar(hdr_proj)) hdr_proj else project_name

  sq_con <- DBI::dbConnect(RSQLite::SQLite(), tmp_db, flags = RSQLite::SQLITE_RW)
  counts <- tryCatch(
    {
      su_tbl <- paste0(eff_proj, "_SU")
      has_su <- DBI::dbExistsTable(sq_con, su_tbl)
      su_n <- if (!has_su || !is.null(unit_col)) {
        if (has_su) {
          DBI::dbExecute(sq_con, paste0("DROP TABLE ", vpro_quote_ident(su_tbl)))
        }
        .vpro_pull_build_su_table(sq_con, eff_proj, unit_col, unit_col_fallback)
      } else {
        as.integer(DBI::dbGetQuery(sq_con, paste0("SELECT COUNT(*) AS n FROM ", vpro_quote_ident(su_tbl)))$n[[1L]])
      }
      cnt_tbl <- function(sfx) {
        t_nm <- paste0(eff_proj, "_", sfx)
        if (!DBI::dbExistsTable(sq_con, t_nm)) return(0L)
        as.integer(DBI::dbGetQuery(sq_con, paste0("SELECT COUNT(*) AS n FROM ", vpro_quote_ident(t_nm)))$n[[1L]])
      }
      list(
        plot = cnt_tbl("Env"),
        veg = cnt_tbl("Veg"),
        humus = cnt_tbl("Humus"),
        mineral = cnt_tbl("Mineral"),
        other = cnt_tbl("Other"),
        metadata = cnt_tbl("Metadata"),
        su = as.integer(su_n)
      )
    },
    finally = if (DBI::dbIsValid(sq_con)) DBI::dbDisconnect(sq_con)
  )

  pick_cnt <- function(hdr_nm, fallback_n) {
    hv <- vpro_cloud_header_int(resp$headers, hdr_nm)
    if (is.na(hv)) as.integer(fallback_n) else as.integer(hv)
  }
  masked_n <- vpro_cloud_header_int(resp$headers, "x-vpro-masked-sensitive-plots")
  dl_log_id <- vpro_cloud_header_int(resp$headers, "x-vpro-download-log-id")
  eff_redacted <- isTRUE(redact_sensitive) || !identical(pg$role, "custodian") || (!is.na(masked_n) && masked_n > 0L)

  pub <- .vpro_pull_publish_sqlite_workspace(
    tmp_db = tmp_db,
    dest_resolved = dest_resolved,
    project_name = eff_proj,
    overwrite = overwrite,
    redact_sensitive = eff_redacted,
    sens_codes = character(0L),
    role = pg$role
  )
  published <- TRUE
  attr(pub$ws, "cloud_server_redacted") <- isTRUE(eff_redacted)
  attr(pub$ws, "masked_sensitive_plots") <- if (is.na(masked_n)) 0L else as.integer(masked_n)

  st <- pg$status
  snap_meta <- list(
    bec_version = if (is.list(st) && !is.na(st$bec_version) && nzchar(st$bec_version)) st$bec_version else "BECdb_v13_2026",
    taxonomy_version = if (is.list(st) && !is.na(st$taxonomy_version) && nzchar(st$taxonomy_version)) st$taxonomy_version else "BCPlantTaxa_v19_2025",
    tail_audit_hash = .vpro_genesis_audit_hash
  )

  list(
    dest_path = pub$dest_final,
    project_name = eff_proj,
    sha256 = pub$sha256,
    plot_count = pick_cnt("x-vpro-plot-count", counts$plot),
    veg_count = pick_cnt("x-vpro-veg-count", counts$veg),
    humus_count = pick_cnt("x-vpro-humus-count", counts$humus),
    mineral_count = pick_cnt("x-vpro-mineral-count", counts$mineral),
    other_count = pick_cnt("x-vpro-other-count", counts$other),
    metadata_count = pick_cnt("x-vpro-metadata-count", counts$metadata),
    su_count = counts$su,
    masked_sensitive_plots = if (is.na(masked_n)) 0L else as.integer(masked_n),
    download_log_id = dl_log_id,
    snapshot_meta = snap_meta,
    workspace = pub$ws
  )
}

vpro_master_pull_impl <- function(
  pg,
  dest_path,
  project_name,
  zones = NULL,
  subzones = NULL,
  project_ids = NULL,
  plots = NULL,
  bbox = NULL,
  overwrite = FALSE,
  limit = NULL,
  allow_full = FALSE,
  log_download = TRUE,
  allow_reserved_name = FALSE,
  unit_col = NULL,
  unit_col_fallback = TRUE,
  redact_sensitive = !identical(pg$role, "custodian")
) {
  vpro_assert_pg_conn(pg, require_custodian = FALSE)
  overwrite <- vpro_pg_validate_flag(overwrite, "overwrite")
  allow_full <- vpro_pg_validate_flag(allow_full, "allow_full")
  log_download <- vpro_pg_validate_flag(log_download, "log_download")
  redact_sensitive <- vpro_pg_validate_flag(redact_sensitive, "redact_sensitive")
  limit_int <- vpro_pg_validate_limit(limit, allow_null = TRUE)

  project_name <- vpro_validate_splinter_project_name(
    project_name,
    allow_reserved_name = allow_reserved_name
  )
  dest_resolved <- .vpro_pull_resolve_dest_path(dest_path, overwrite)

  if (vpro_is_cloud_conn(pg)) {
    return(.vpro_master_pull_cloud(
      pg = pg,
      dest_resolved = dest_resolved,
      project_name = project_name,
      zones = zones,
      subzones = subzones,
      project_ids = project_ids,
      plots = plots,
      bbox = bbox,
      overwrite = overwrite,
      limit_int = limit_int,
      allow_full = allow_full,
      log_download = log_download,
      unit_col = unit_col,
      unit_col_fallback = unit_col_fallback,
      redact_sensitive = redact_sensitive
    ))
  }

  sub <- vpro_pg_subset_where(
    pg = pg,
    zones = zones,
    subzones = subzones,
    project_ids = project_ids,
    plots = plots,
    bbox = bbox,
    table_alias = "e",
    allow_full = allow_full,
    has_limit = !is.null(limit_int)
  )

  tx_open <- FALSE
  on.exit(
    {
      if (tx_open) {
        tryCatch(
          vpro_pg_execute(pg, "ROLLBACK", params = NULL, action = "rollback subset snapshot transaction"),
          error = function(e) NULL
        )
      }
    },
    add = TRUE
  )

  vpro_pg_exec_safe(
    function() vpro_pg_begin_isolated_tx(pg$conn, "BEGIN TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY", "vpro_master_pull"),
    action = "begin subset snapshot transaction"
  )
  tx_open <- TRUE

  sens_codes <- if (isTRUE(redact_sensitive)) {
    .vpro_sensitive_species_codes(pg = pg, require_populated = TRUE)
  } else {
    character(0L)
  }

  where_part <- if (nzchar(sub$where_sql)) paste0(" ", sub$where_sql) else ""
  limit_part <- if (!is.null(limit_int)) sprintf(" LIMIT %d", limit_int) else ""
  plot_sql <- paste0(
    'SELECT CAST(e."PlotNumber" AS TEXT) AS "PlotNumber" FROM becmaster.env AS e',
    where_part,
    ' ORDER BY e."PlotNumber"',
    limit_part
  )
  matched_df <- vpro_pg_query(
    pg,
    plot_sql,
    params = if (length(sub$params) > 0L) sub$params else NULL,
    action = "query matching BECMaster plots"
  )
  plot_list <- as.character(matched_df$PlotNumber)
  plot_list <- plot_list[!is.na(plot_list) & nzchar(plot_list)]
  if (length(plot_list) == 0L) {
    cli::cli_abort(
      "Subset filter matched 0 plots in {.code becmaster.env}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  sensitive_plots <- if (isTRUE(redact_sensitive)) {
    .vpro_sensitive_plots_in_pg(pg, plot_list, sens_codes)
  } else {
    character(0L)
  }

  dir.create(dirname(dest_resolved), recursive = TRUE, showWarnings = FALSE)
  tmp_db <- tempfile(pattern = ".vpro-pgsubset-", tmpdir = dirname(dest_resolved), fileext = ".db")
  published <- FALSE
  on.exit(
    {
      if (!published) {
        unlink(tmp_db, force = TRUE)
      }
      unlink(c(paste0(tmp_db, "-wal"), paste0(tmp_db, "-shm")), force = TRUE)
    },
    add = TRUE
  )

  sq_con <- DBI::dbConnect(RSQLite::SQLite(), tmp_db)
  on.exit(if (DBI::dbIsValid(sq_con)) DBI::dbDisconnect(sq_con), add = TRUE)
  DBI::dbExecute(sq_con, "PRAGMA foreign_keys = OFF")
  DBI::dbExecute(sq_con, "PRAGMA journal_mode = DELETE")
  DBI::dbExecute(sq_con, "PRAGMA synchronous = NORMAL")

  plot_chunks <- split(plot_list, ceiling(seq_along(plot_list) / 20000L))
  veg_n <- 0L
  humus_n <- 0L
  mineral_n <- 0L
  other_n <- 0L
  meta_n <- 0L
  su_n <- 0L

  DBI::dbWithTransaction(sq_con, {
    deferred_idx <- vpro_clone_sample_schema(sq_con, project_name)

    DBI::dbExecute(
      sq_con,
      'CREATE TABLE "_table_metadata" ("table_name" TEXT PRIMARY KEY, "description" TEXT)'
    )
    for (sfx in .vpro_core_project_suffixes) {
      DBI::dbExecute(
        sq_con,
        'INSERT INTO "_table_metadata" ("table_name", "description") VALUES (?, \'VP08\')',
        params = list(paste0(project_name, "_", sfx))
      )
    }
    DBI::dbExecute(
      sq_con,
      'CREATE TABLE IF NOT EXISTS "__VPRO_ChildIdentity" ("ChildTable" TEXT NOT NULL, "ID" INTEGER NOT NULL, PRIMARY KEY ("ChildTable", "ID"))'
    )

    .vpro_pull_stream_plot_table(pg, sq_con, project_name, plot_chunks, sensitive_plots, "env", "PlotNumber", "Env")
    .vpro_pull_stream_plot_table(pg, sq_con, project_name, plot_chunks, sensitive_plots, "admin", "Plot", "Admin")
    veg_n <- .vpro_pull_stream_plot_table(pg, sq_con, project_name, plot_chunks, sensitive_plots, "veg", "PlotNumber", "Veg")
    humus_n <- .vpro_pull_stream_plot_table(pg, sq_con, project_name, plot_chunks, sensitive_plots, "humus", "PlotNumber", "Humus")
    mineral_n <- .vpro_pull_stream_plot_table(pg, sq_con, project_name, plot_chunks, sensitive_plots, "mineral", "PlotNumber", "Mineral")
    other_n <- .vpro_pull_stream_plot_table(pg, sq_con, project_name, plot_chunks, sensitive_plots, "other", "PlotNumber", "Other")
    .vpro_pull_stream_plot_table(pg, sq_con, project_name, plot_chunks, sensitive_plots, "audit", "PlotNumber", "Audit")

    DBI::dbExecute(
      sq_con,
      paste0("UPDATE ", vpro_quote_ident(paste0(project_name, "_Audit")), ' SET "Project" = ?'),
      params = list(project_name)
    )

    meta_n <- .vpro_pull_populate_metadata_and_ids(pg, sq_con, project_name)
    su_n <- .vpro_pull_build_su_table(sq_con, project_name, unit_col, unit_col_fallback)

    for (idx_sql in deferred_idx) {
      DBI::dbExecute(sq_con, idx_sql)
    }
  })

  snap_meta <- .vpro_pull_capture_snapshot_meta(pg)

  vpro_pg_execute(pg, "ROLLBACK", params = NULL, action = "close subset snapshot transaction")
  tx_open <- FALSE

  DBI::dbDisconnect(sq_con)

  pub <- .vpro_pull_publish_sqlite_workspace(
    tmp_db = tmp_db,
    dest_resolved = dest_resolved,
    project_name = project_name,
    overwrite = overwrite,
    redact_sensitive = redact_sensitive,
    sens_codes = sens_codes,
    role = pg$role
  )
  published <- TRUE

  download_log_id <- if (isTRUE(log_download)) {
    .vpro_pull_record_download_log(pg, sub$filters, limit_int, allow_full, length(plot_list))
  } else {
    NA_integer_
  }

  list(
    dest_path = pub$dest_final,
    project_name = project_name,
    sha256 = pub$sha256,
    plot_count = as.integer(length(plot_list)),
    veg_count = as.integer(veg_n),
    humus_count = as.integer(humus_n),
    mineral_count = as.integer(mineral_n),
    other_count = as.integer(other_n),
    metadata_count = as.integer(meta_n),
    su_count = as.integer(su_n),
    download_log_id = download_log_id,
    snapshot_meta = snap_meta,
    workspace = pub$ws
  )
}

#' Pull a snapshot-consistent PostgreSQL `BECMaster` subset into a local VPro `.db`
#'
#' Streams a filtered regional or project checkout from PostgreSQL `becmaster.*`
#' inside a snapshot-consistent read into a clean `VP08` VPro project database
#' (`_Env`, `_Admin`, `_Veg`, `_Humus`, `_Mineral`, `_Other`, `_Audit`,
#' `_Metadata`, `_SU`), verifies compatibility via [vpro_project_inspect()], and
#' records a download receipt in `becmaster.download_log`.
#'
#' @inheritParams vpro_master_env
#' @param dest_db Destination VPro `.db` file path (`.db` is appended if no file
#'   extension is present).
#' @param project Target `VP08` project prefix (must start with an ASCII
#'   letter, contain only letters, digits, or underscores up to 31 characters,
#'   and cannot be `"None"`, `"Sample"`, or contain `"master"`).
#' @param overwrite Logical; if `TRUE`, replaces an existing `dest_db` when it
#'   is not open in an active VPro session.
#' @return A list containing `dest_path`, `project_name`, `sha256`, `plot_count`,
#'   `veg_count`, `humus_count`, `mineral_count`, `other_count`,
#'   `metadata_count`, `download_log_id`, and `workspace` (`vpro_workspace`).
#' @export
vpro_master_pull <- function(
  pg,
  dest_db,
  project,
  zones = NULL,
  subzones = NULL,
  project_ids = NULL,
  plots = NULL,
  bbox = NULL,
  overwrite = FALSE,
  limit = NULL,
  allow_full = FALSE
) {
  res <- vpro_master_pull_impl(
    pg = pg,
    dest_path = dest_db,
    project_name = project,
    zones = zones,
    subzones = subzones,
    project_ids = project_ids,
    plots = plots,
    bbox = bbox,
    overwrite = overwrite,
    limit = limit,
    allow_full = allow_full,
    log_download = TRUE,
    allow_reserved_name = FALSE,
    unit_col = NULL,
    unit_col_fallback = TRUE
  )
  res$su_count <- NULL
  res
}
