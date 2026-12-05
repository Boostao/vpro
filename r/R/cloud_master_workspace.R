# PostgreSQL BECMaster Audit, Standards Queries & Ephemeral Workspace --------

.vpro_master_audit_cloud <- function(
  pg,
  plots_clean,
  zones_clean,
  subzones_clean,
  project_ids_clean,
  merge_tx_clean,
  limit_int,
  verify_chain
) {
  payload <- list(verifyChain = isTRUE(verify_chain))
  if (length(plots_clean) > 0L) payload$plots <- I(plots_clean)
  if (length(zones_clean) > 0L) payload$zones <- I(zones_clean)
  if (length(subzones_clean) > 0L) payload$subzones <- I(subzones_clean)
  if (length(project_ids_clean) > 0L) payload$projectIds <- I(project_ids_clean)
  if (length(merge_tx_clean) > 0L) payload$mergeTxId <- I(merge_tx_clean)
  if (!is.null(limit_int)) payload$limit <- as.integer(limit_int)

  resp <- vpro_cloud_request_auth(
    pg = pg,
    method = "POST",
    path = "/api/cloud/v1/query/audit",
    body = payload,
    action = "Query BECMaster audit trail",
    simplify_vector = FALSE
  )

  df <- vpro_cloud_rows_to_df(resp$columns, resp$rows, resp$types)
  audit_spec <- vpro_pg_vp08_specs("Audit")
  if (nrow(df) > 0L || ncol(df) > 0L) {
    present_a <- intersect(audit_spec$name, names(df))
    if (length(present_a) > 0L) {
      canon <- vpro_pg_canonicalize_to_tidy(df[, present_a, drop = FALSE], audit_spec[audit_spec$name %in% present_a, , drop = FALSE])
      for (nm in names(canon)) {
        df[[nm]] <- canon[[nm]]
      }
    }
  }
  if (!("PlotNumber" %in% names(df))) {
    df$PlotNumber <- character(nrow(df))
  } else {
    df$PlotNumber <- as.character(df$PlotNumber)
  }
  for (bc in intersect(c("Restore", "Flag"), names(df))) {
    df[[bc]] <- vpro_access_to_logical(df[[bc]])
  }
  for (tc in intersect(c("merge_tx_id", "prev_hash", "row_hash"), names(df))) {
    df[[tc]] <- as.character(df[[tc]])
  }

  tbl <- tibble::as_tibble(df)
  if (isTRUE(verify_chain)) {
    cv <- resp$chainVerification
    if (is.null(cv) && identical(pg$role, "custodian")) {
      v_lim <- if (is.null(limit_int)) 0L else as.integer(limit_int)
      cv <- vpro_cloud_request_auth(
        pg = pg,
        method = "POST",
        path = "/api/cloud/v1/audit/verify",
        body = list(limit = v_lim),
        action = "Verify BECMaster audit chain",
        simplify_vector = TRUE
      )
    }
    if (is.list(cv)) {
      v_rows <- if (!is.null(cv$verifiedRows)) as.integer(cv$verifiedRows[[1L]]) else 0L
      p_win <- isTRUE(cv$partialWindow)
      det_str <- vpro_auth_scalar_chr(
        cv$detail,
        sprintf(
          "Verified %d audit row(s)%s.",
          v_rows,
          if (p_win) " (partial window anchored to predecessor)" else " from genesis"
        )
      )
      attr(tbl, "chain_verification") <- list(
        verified_rows = v_rows,
        valid = isTRUE(cv$valid),
        partial_window = p_win,
        tail_hash = vpro_auth_scalar_chr(cv$tailHash, .vpro_genesis_audit_hash),
        detail = det_str
      )
    }
  }
  tbl
}

#' Query hash-chained audit records from `becmaster.audit`
#'
#' Retrieves audit trail entries filtered by `plots`, `zones` / `subzones` /
#' `project_ids` (via `becmaster.env`), and/or `merge_tx_id`, ordered by
#' `audit_seq DESC`. Optionally verifies the cryptographic SHA-256 hash chain
#' and attaches the result as `attr(result, "chain_verification")`.
#'
#' @param pg A `vpro_pg_conn` handle.
#' @param plots Optional character vector of `PlotNumber` values.
#' @param zones Optional character vector of BEC zone codes.
#' @param subzones Optional character vector of BEC subzone/variant codes.
#' @param project_ids Optional character vector of `ProjectID` values.
#' @param merge_tx_id Optional merge transaction ID(s).
#' @param limit Optional positive integer row limit (defaults to `1000L`, or
#'   `NULL` for all matching rows).
#' @param verify_chain Logical; if `TRUE`, verifies the SHA-256 hash chain and
#'   attaches its report to `attr(result, "chain_verification")`.
#' @return A tibble of `becmaster.audit` records.
#' @export
vpro_master_audit <- function(
  pg,
  plots = NULL,
  zones = NULL,
  subzones = NULL,
  project_ids = NULL,
  merge_tx_id = NULL,
  limit = 1000L,
  verify_chain = FALSE
) {
  vpro_assert_pg_conn(pg, require_custodian = FALSE)
  verify_chain <- vpro_pg_validate_flag(verify_chain, "verify_chain")
  limit_int <- vpro_pg_validate_limit(limit, allow_null = TRUE)

  plots_clean <- vpro_pg_clean_tokens(plots, "plots")
  zones_clean <- vpro_pg_clean_tokens(zones, "zones")
  subzones_clean <- vpro_pg_clean_tokens(subzones, "subzones")
  project_ids_clean <- vpro_pg_clean_tokens(project_ids, "project_ids")
  merge_tx_clean <- vpro_pg_clean_tokens(merge_tx_id, "merge_tx_id")

  if (vpro_is_cloud_conn(pg)) {
    return(.vpro_master_audit_cloud(
      pg = pg,
      plots_clean = plots_clean,
      zones_clean = zones_clean,
      subzones_clean = subzones_clean,
      project_ids_clean = project_ids_clean,
      merge_tx_clean = merge_tx_clean,
      limit_int = limit_int,
      verify_chain = verify_chain
    ))
  }

  clauses <- character()
  param_state <- new.env(parent = emptyenv())
  param_state$params <- list()
  next_param <- function(val) {
    param_state$params[[length(param_state$params) + 1L]] <- val
    paste0("$", length(param_state$params))
  }

  if (length(plots_clean) > 0L) {
    p <- next_param(vpro_pg_text_array(plots_clean))
    clauses <- c(clauses, paste0('a."PlotNumber" = ANY(', p, "::text[])"))
  }

  env_sub <- character()
  if (length(zones_clean) > 0L) {
    p <- next_param(vpro_pg_text_array(zones_clean))
    env_sub <- c(env_sub, paste0('e."Zone" = ANY(', p, "::text[])"))
  }
  if (length(subzones_clean) > 0L) {
    p <- next_param(vpro_pg_text_array(subzones_clean))
    env_sub <- c(env_sub, paste0('e."SubZone" = ANY(', p, "::text[])"))
  }
  if (length(project_ids_clean) > 0L) {
    p <- next_param(vpro_pg_text_array(project_ids_clean))
    env_sub <- c(env_sub, paste0('e."ProjectID" = ANY(', p, "::text[])"))
  }
  if (length(env_sub) > 0L) {
    clauses <- c(
      clauses,
      paste0(
        'EXISTS (SELECT 1 FROM becmaster.env AS e WHERE e."PlotNumber" = a."PlotNumber" AND ',
        paste(env_sub, collapse = " AND "),
        ")"
      )
    )
  }

  if (length(merge_tx_clean) > 0L) {
    p <- next_param(vpro_pg_text_array(merge_tx_clean))
    clauses <- c(clauses, paste0("a.merge_tx_id::text = ANY(", p, "::text[])"))
  }

  audit_spec <- vpro_pg_vp08_specs("Audit")
  vp08_sel <- paste(
    vapply(
      as.character(audit_spec$name),
      function(f) {
        qf <- vpro_quote_ident(f)
        if (identical(f, "PlotNumber")) {
          'CAST(a."PlotNumber" AS TEXT) AS "PlotNumber"'
        } else {
          paste0("a.", qf, " AS ", qf)
        }
      },
      character(1)
    ),
    collapse = ", "
  )

  where_part <- if (length(clauses) > 0L) paste0(" WHERE ", paste(clauses, collapse = " AND ")) else ""
  limit_part <- if (!is.null(limit_int)) sprintf(" LIMIT %d", limit_int) else ""
  sql <- paste0(
    "SELECT a.audit_seq, ",
    vp08_sel,
    ", CAST(a.merge_tx_id AS TEXT) AS merge_tx_id, a.prev_hash, a.row_hash",
    " FROM becmaster.audit AS a",
    where_part,
    " ORDER BY a.audit_seq DESC",
    limit_part
  )

  df <- vpro_pg_query(
    pg,
    sql,
    params = if (length(param_state$params) > 0L) param_state$params else NULL,
    action = "query becmaster.audit"
  )

  canon <- vpro_pg_canonicalize_to_tidy(
    df[, intersect(audit_spec$name, names(df)), drop = FALSE],
    audit_spec
  )
  for (nm in names(canon)) {
    df[[nm]] <- canon[[nm]]
  }
  df$PlotNumber <- as.character(df$PlotNumber)
  for (bc in intersect(c("Restore", "Flag"), names(df))) {
    df[[bc]] <- vpro_access_to_logical(df[[bc]])
  }
  if ("merge_tx_id" %in% names(df)) {
    df$merge_tx_id <- as.character(df$merge_tx_id)
  }
  if ("prev_hash" %in% names(df)) {
    df$prev_hash <- as.character(df$prev_hash)
  }
  if ("row_hash" %in% names(df)) {
    df$row_hash <- as.character(df$row_hash)
  }

  tbl <- tibble::as_tibble(df)
  if (isTRUE(verify_chain)) {
    v_lim <- if (is.null(limit_int)) 1000L else limit_int
    attr(tbl, "chain_verification") <- .vpro_master_verify_audit(pg, limit = v_lim)
  }
  tbl
}

.vpro_master_standards_cloud <- function(pg, table) {
  resp <- vpro_cloud_request_auth(
    pg = pg,
    method = "GET",
    path = paste0("/api/cloud/v1/standards/tables/", table),
    action = paste0("Query cloud standards.", table),
    simplify_vector = FALSE
  )
  df <- vpro_cloud_rows_to_df(resp$columns, resp$rows, resp$types)

  if (identical(table, "releases")) {
    for (tc in intersect(
      c(
        "release_id",
        "published_by",
        "bec_version",
        "taxonomy_version",
        "vlists_sha256",
        "bec_db_sha256",
        "vmetadata_sha256",
        "notes"
      ),
      names(df)
    )) {
      df[[tc]] <- as.character(df[[tc]])
    }
    if ("is_current" %in% names(df)) {
      df$is_current <- vpro_access_to_logical(df$is_current)
    }
    if ("vlists_gzip_bytes" %in% names(df)) {
      df$vlists_gzip_bytes <- suppressWarnings(as.integer(as.character(df$vlists_gzip_bytes)))
    }
    return(tibble::as_tibble(df))
  }

  spec <- vpro_pg_standards_specs(table)
  df <- vpro_pg_canonicalize_to_tidy(df, spec)
  text_cols <- as.character(spec$name[!is.na(spec$pg_type) & toupper(spec$pg_type) == "TEXT"])
  for (tc in intersect(text_cols, names(df))) {
    df[[tc]] <- as.character(df[[tc]])
  }
  bool_cols <- as.character(spec$name[
    (!is.na(spec$is_bool) & spec$is_bool) |
      (!is.na(spec$sqlite_type) & toupper(spec$sqlite_type) == "BOOLEAN")
  ])
  for (bc in intersect(bool_cols, names(df))) {
    df[[bc]] <- vpro_access_to_logical(df[[bc]])
  }
  if ("Lifeform" %in% names(df)) {
    df$Lifeform <- suppressWarnings(as.integer(as.character(df$Lifeform)))
  }
  tibble::as_tibble(df)
}

#' Read provincial BEC and taxonomy standards tables from `standards.*`
#'
#' Queries either release metadata (`table = "releases"`, omitting the binary
#' `vlists_gzip` payload and reporting `vlists_gzip_bytes`) or one of the six
#' relational standards catalogues (`usys_all_specs`, `usys_table_of_lists`,
#' `bec_site_series`, `master_site_unit_list`, `usys_zone_list`,
#' `project_metadata`) ordered by `row_seq`.
#'
#' @param pg A `vpro_pg_conn` handle.
#' @param table Standards table to read: `"releases"`, `"usys_all_specs"`,
#'   `"usys_table_of_lists"`, `"bec_site_series"`, `"master_site_unit_list"`,
#'   `"usys_zone_list"`, or `"project_metadata"`.
#' @return A tibble of standards release metadata or catalogue records.
#' @export
vpro_master_standards <- function(
  pg,
  table = c(
    "releases",
    "usys_all_specs",
    "usys_table_of_lists",
    "bec_site_series",
    "master_site_unit_list",
    "usys_zone_list",
    "project_metadata"
  )
) {
  vpro_assert_pg_conn(pg, require_custodian = FALSE)
  table <- match.arg(table)
  if (vpro_is_cloud_conn(pg)) {
    return(.vpro_master_standards_cloud(pg, table))
  }

  if (identical(table, "releases")) {
    sql <- paste(
      "SELECT release_id, published_at, published_by, bec_version, taxonomy_version,",
      "       vlists_sha256, bec_db_sha256, vmetadata_sha256, notes, is_current,",
      "       octet_length(vlists_gzip) AS vlists_gzip_bytes",
      "FROM standards.library_releases",
      "ORDER BY published_at DESC, release_id DESC"
    )
    df <- vpro_pg_query(pg, sql, params = NULL, action = "query standards.library_releases")
    for (tc in intersect(
      c(
        "release_id",
        "published_by",
        "bec_version",
        "taxonomy_version",
        "vlists_sha256",
        "bec_db_sha256",
        "vmetadata_sha256",
        "notes"
      ),
      names(df)
    )) {
      df[[tc]] <- as.character(df[[tc]])
    }
    if ("is_current" %in% names(df)) {
      df$is_current <- vpro_access_to_logical(df$is_current)
    }
    if ("vlists_gzip_bytes" %in% names(df)) {
      df$vlists_gzip_bytes <- suppressWarnings(as.integer(as.character(df$vlists_gzip_bytes)))
    }
    return(tibble::as_tibble(df))
  }

  spec <- vpro_pg_standards_specs(table)
  col_names <- as.character(spec$name)
  quoted_cols <- paste(vapply(col_names, vpro_quote_ident, character(1)), collapse = ", ")
  sql <- paste0(
    "SELECT ",
    quoted_cols,
    " FROM standards.",
    vpro_quote_ident(table),
    " ORDER BY row_seq"
  )
  df <- vpro_pg_query(pg, sql, params = NULL, action = paste0("query standards.", table))
  df <- vpro_pg_canonicalize_to_tidy(df, spec)

  text_cols <- as.character(spec$name[!is.na(spec$pg_type) & toupper(spec$pg_type) == "TEXT"])
  for (tc in intersect(text_cols, names(df))) {
    df[[tc]] <- as.character(df[[tc]])
  }
  bool_cols <- as.character(spec$name[
    (!is.na(spec$is_bool) & spec$is_bool) |
      (!is.na(spec$sqlite_type) & toupper(spec$sqlite_type) == "BOOLEAN")
  ])
  for (bc in intersect(bool_cols, names(df))) {
    df[[bc]] <- vpro_access_to_logical(df[[bc]])
  }
  if ("Lifeform" %in% names(df)) {
    df$Lifeform <- suppressWarnings(as.integer(as.character(df$Lifeform)))
  }

  tibble::as_tibble(df)
}

#' Materialize a temporary local `vpro_workspace` from a PostgreSQL `BECMaster` subset
#'
#' Pulls a snapshot-consistent cloud subset into a session-temporary VPro
#' project database (`log_download = FALSE`), populates `<Project>_SU` from
#' `unit_col`, attaches a garbage-collector / session-exit finalizer to remove
#' the temporary database automatically, and returns a `vpro_workspace` handle
#' ready for [vpro_matrix()], [vpro_cluster()], [vpro_diagnostics()],
#' [vpro_climate()], and [vpro_render_guide()].
#'
#' @inheritParams vpro_master_env
#' @param unit_col Classification column used to populate `<Project>_SU`:
#'   `"BECSiteUnit"` (default), `"UserSiteUnit"`, or `"SiteSeries"`.
#' @param project_name Project prefix inside the temporary workspace database
#'   (defaults to `"CloudSubset"`).
#' @return An S3 `vpro_workspace` object with `ws$source == "cloud_workspace"`.
#' @export
vpro_master_workspace <- function(
  pg,
  zones = NULL,
  subzones = NULL,
  project_ids = NULL,
  plots = NULL,
  bbox = NULL,
  unit_col = c("BECSiteUnit", "UserSiteUnit", "SiteSeries"),
  project_name = "CloudSubset",
  limit = NULL
) {
  unit_col_explicit <- !missing(unit_col)
  unit_col <- match.arg(unit_col)

  tmp_ws_db <- tempfile(pattern = "vpro-cloud-ws-", fileext = ".db")
  res <- vpro_master_pull_impl(
    pg = pg,
    dest_path = tmp_ws_db,
    project_name = project_name,
    zones = zones,
    subzones = subzones,
    project_ids = project_ids,
    plots = plots,
    bbox = bbox,
    overwrite = TRUE,
    limit = limit,
    allow_full = FALSE,
    log_download = FALSE,
    allow_reserved_name = FALSE,
    unit_col = unit_col,
    unit_col_fallback = !unit_col_explicit
  )

  ws <- res$workspace
  ws$source <- "cloud_workspace"
  if (identical(res$su_count, 0L)) {
    ws["su"] <- list(NULL)
  }

  cleanup_env <- new.env(parent = emptyenv())
  cleanup_env$db_path <- res$dest_path
  reg.finalizer(
    cleanup_env,
    function(e) {
      p <- e$db_path
      if (is.character(p) && length(p) == 1L && !is.na(p) && nzchar(p)) {
        unlink(c(p, paste0(p, "-wal"), paste0(p, "-shm")), force = TRUE)
      }
    },
    onexit = TRUE
  )
  ws$.cloud_cleanup <- cleanup_env
  attr(ws, "cloud_cleanup") <- cleanup_env
  ws
}
