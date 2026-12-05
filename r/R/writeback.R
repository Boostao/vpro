# Guarded Non-Destructive Project Write-Back ---------------------------------

#' Write or replace a working `*_SU` or candidate Site Unit table
#'
#' Saves plot-to-SiteUnit assignments to `<su>_SU` (or, when
#' `candidate = TRUE`, `<Prefix>_ClusterCandidate_SU`) inside `ws$project_path`
#' in one safe transaction, strictly refusing `Master*`, `USys*`, `BECSiteUnit`,
#' and core `VP08` tables. Requires `create = TRUE` when creating a new table
#' (default `TRUE` when `candidate = TRUE`) and `overwrite = TRUE` when replacing
#' an existing table.
#'
#' @param ws A `vpro_workspace` handle referencing a writable user `.db`.
#' @param memberships A `vpro_clusters` object or a `data.frame` containing
#'   literal character `PlotNumber` and `SiteUnit` (or `Cluster`).
#' @param su Target working site-unit name (with or without `_SU` suffix). When
#'   `candidate = TRUE` and `su = NULL`, defaults to
#'   `paste0(ws$project, "_ClusterCandidate")`.
#' @param create Logical; must be `TRUE` to create a table that does not yet
#'   exist (defaults to `FALSE` for working `*_SU` tables and `TRUE` when
#'   `candidate = TRUE`).
#' @param overwrite Logical; must be `TRUE` to replace an existing `*_SU` table.
#' @param candidate Logical; if `TRUE`, writes a staging
#'   `<Prefix>_ClusterCandidate_SU` table (`MaterializeClusterCandidate` audit)
#'   instead of a working `*_SU` table.
#' @param actor Username recorded in `<Project>_Audit`.
#' @return Invisibly returns an updated `vpro_workspace` with `ws$su` switched
#'   to the written `*_SU` table.
#' @export
vpro_write_su <- function(
  ws,
  memberships,
  su = NULL,
  create = FALSE,
  overwrite = FALSE,
  candidate = FALSE,
  actor = Sys.info()[["user"]]
) {
  vpro_assert_workspace(ws)
  vpro_assert_writable_project_db(ws$project_path, con = ws)

  is_candidate <- isTRUE(candidate)
  if (missing(create) && is_candidate) {
    create <- TRUE
  }
  if (is_candidate) {
    if (is.null(su)) {
      base <- if (grepl("master", ws$project, ignore.case = TRUE)) "Proj" else trimws(enc2utf8(as.character(ws$project)))
      raw_nm <- paste0(substr(base, 1L, 14L), "_ClusterCandidate")
    } else {
      if (!is.character(su) || length(su) != 1L || is.na(su) || !nzchar(trimws(su))) {
        cli::cli_abort("`su` must be a single non-empty character string.", class = c("vpro_error_writeback", "vpro_error"))
      }
      raw_nm <- trimws(enc2utf8(su))
      vpro_assert_safe_prefix(raw_nm, raw_nm, ws$project, kind = "candidate_su")
      base <- sub("_SU$", "", raw_nm, ignore.case = TRUE)
      base <- sub("_ClusterCandidate$", "", base, ignore.case = TRUE)
      if (!nzchar(base)) {
        base <- if (grepl("master", ws$project, ignore.case = TRUE)) "Proj" else trimws(enc2utf8(as.character(ws$project)))
      }
    }
    if (!validUTF8(base) || !grepl("^[A-Za-z][A-Za-z0-9_]*$", base)) {
      cli::cli_abort(.vpro_cli_escape(paste0(
        "Candidate prefix `",
        base,
        "` must start with an ASCII letter and contain only ASCII letters, digits, or underscores (max 14 characters)."
      )), class = c("vpro_error_writeback", "vpro_error"))
    }
    if (tolower(base) %in% c("none", "filtered", "usyssutabledynamic") || grepl("^usys", base, ignore.case = TRUE)) {
      cli::cli_abort(.vpro_cli_escape(paste0("Candidate prefix `", base, "` is reserved by VPro.")), class = c("vpro_error_writeback", "vpro_error"))
    }
    if (nchar(base) > 14L) {
      base <- substr(base, 1L, 14L)
    }
    if (tolower(base) %in% c("none", "filtered") || !grepl("^[A-Za-z][A-Za-z0-9_]{0,13}$", base)) {
      cli::cli_abort(.vpro_cli_escape(paste0(
        "Candidate prefix `",
        base,
        "` must start with an ASCII letter and contain only ASCII letters, digits, or underscores (max 14 characters)."
      )), class = c("vpro_error_writeback", "vpro_error"))
    }
    cand_prefix <- paste0(base, "_ClusterCandidate")
    target_table <- paste0(cand_prefix, "_SU")
    vpro_assert_safe_prefix(cand_prefix, target_table, ws$project, kind = "candidate_su")
  } else {
    if (is.null(su)) {
      cli::cli_abort("`su` must be a single non-empty character string when `candidate = FALSE`.", class = c("vpro_error_writeback", "vpro_error"))
    }
    if (!is.character(su) || length(su) != 1L || is.na(su) || !nzchar(trimws(su))) {
      cli::cli_abort("`su` must be a single non-empty character string.", class = c("vpro_error_writeback", "vpro_error"))
    }
    raw_nm <- trimws(enc2utf8(su))
    base <- sub("_SU$", "", raw_nm, ignore.case = TRUE)
    target_table <- paste0(base, "_SU")
    vpro_assert_safe_prefix(raw_nm, target_table, ws$project, kind = "su")
    if (tolower(base) %in% c("none", "usyssutabledynamic", "filtered")) {
      cli::cli_abort(.vpro_cli_escape(paste0("Target SU name `", base, "` is reserved by VPro.")), class = c("vpro_error_writeback", "vpro_error"))
    }
    if (grepl("_clustercandidate$", base, ignore.case = TRUE)) {
      cli::cli_abort("Pass `candidate = TRUE` to `vpro_write_su()` when writing `*_ClusterCandidate_SU` staging tables.", class = c("vpro_error_writeback", "vpro_error"))
    }
    if (!grepl("^[A-Za-z][A-Za-z0-9_]{0,30}$", base)) {
      cli::cli_abort(.vpro_cli_escape(paste0(
        "Target SU name `",
        base,
        "` must start with an ASCII letter, contain only ASCII letters, digits, or underscores, and be at most 31 characters."
      )), class = c("vpro_error_writeback", "vpro_error"))
    }
  }

  clean_df <- vpro_extract_su_memberships(memberships)
  actor_clean <- vpro_normalize_actor(actor)

  written_table <- vpro_with_immediate_tx(ws$project_path, con = ws, fn = function(dbc) {
    existing <- vpro_find_existing_table_ci(dbc, target_table)
    if (is.null(existing) && !isTRUE(create)) {
      cli::cli_abort(.vpro_cli_escape(paste0(
        "Target SU table `",
        target_table,
        "` does not exist; set `create = TRUE` to create a new working `*_SU` table."
      )), class = c("vpro_error_writeback", "vpro_error"))
    }
    if (!is.null(existing) && !isTRUE(overwrite)) {
      cli::cli_abort(.vpro_cli_escape(paste0(
        "Target SU table `",
        existing,
        "` already exists; set `overwrite = TRUE` to replace it."
      )), class = c("vpro_error_writeback", "vpro_error"))
    }

    actual_tbl <- if (is.null(existing)) target_table else existing
    q_tbl <- vpro_quote_ident(actual_tbl)
    q_uidx <- vpro_quote_ident(paste0("uidx_", actual_tbl, "_PlotNumber"))
    q_idx <- vpro_quote_ident(paste0("idx_", actual_tbl, "_SiteUnit"))

    if (!is.null(existing)) {
      DBI::dbExecute(dbc, paste0("DROP TABLE IF EXISTS main.", q_tbl))
    }
    DBI::dbExecute(dbc, paste0("CREATE TABLE main.", q_tbl, ' ("PlotNumber" VARCHAR, "SiteUnit" VARCHAR)'))
    DBI::dbExecute(dbc, paste0("CREATE UNIQUE INDEX IF NOT EXISTS main.", q_uidx, " ON ", q_tbl, ' ("PlotNumber")'))
    DBI::dbExecute(dbc, paste0("CREATE INDEX IF NOT EXISTS main.", q_idx, " ON ", q_tbl, ' ("SiteUnit")'))
    vpro_upsert_table_metadata_in_tx(dbc, actual_tbl, "VP04")

    DBI::dbExecute(
      dbc,
      paste0("INSERT INTO main.", q_tbl, ' ("PlotNumber", "SiteUnit") VALUES (?, ?)'),
      params = list(clean_df$PlotNumber, clean_df$SiteUnit)
    )

    before_desc <- if (is.null(existing)) "created" else "overwritten (confirmed)"
    action_nm <- if (is_candidate) "MaterializeClusterCandidate" else "WriteWorkingSU"
    after_desc <- if (is_candidate) {
      sprintf("%d plots", nrow(clean_df))
    } else {
      sprintf("%d plots (%d units)", nrow(clean_df), length(unique(clean_df$SiteUnit)))
    }
    vpro_append_project_audit_in_tx(
      dbc = dbc,
      project_name = ws$project,
      actor = actor_clean,
      table_name = actual_tbl,
      edit_field = action_nm,
      before_val = before_desc,
      after_val = after_desc
    )
    details_list <- if (is_candidate) {
      list(
        tableName = actual_tbl,
        rows = nrow(clean_df),
        overwrote = !is.null(existing),
        actor = actor_clean
      )
    } else {
      list(
        tableName = actual_tbl,
        overwrote = !is.null(existing),
        rows = nrow(clean_df),
        units = length(unique(clean_df$SiteUnit)),
        actor = actor_clean
      )
    }
    vpro_append_rsidecar_history_in_tx(
      dbc = dbc,
      action = action_nm,
      details = details_list
    )
    actual_tbl
  })

  ws_next <- ws
  ws_next$su_path <- ws$project_path
  ws_out <- vpro_use(ws_next, su = written_table)
  ws_out$table <- written_table
  invisible(ws_out)
}

#' Write or replace a taxonomic lumping (`*_Lump`) table
#'
#' Validates `LumpCode` (up to 50 characters), `SppCode` (up to 8 characters,
#' unique, and distinct from `LumpCode`), normalizes `Use` to VPro's boolean
#' format, and saves `<lump>_Lump` alongside project metadata and audit history
#' in one safe transaction.
#'
#' @param ws A `vpro_workspace` handle referencing a writable user `.db`.
#' @param lump_df A `data.frame` containing `LumpCode`, `SppCode`, and optional
#'   `Use` (defaults to `TRUE` when omitted).
#' @param lump Target lump table name (with or without `_Lump` suffix).
#' @param create Logical; if `TRUE` (default), allows creating a new `*_Lump` table.
#' @param overwrite Logical; must be `TRUE` to replace an existing `*_Lump` table.
#' @param actor Username recorded in `<Project>_Audit`.
#' @return Invisibly returns an updated `vpro_workspace` with `ws$lump` switched
#'   to the written `*_Lump` table.
#' @export
vpro_write_lump <- function(
  ws,
  lump_df,
  lump,
  create = TRUE,
  overwrite = FALSE,
  actor = Sys.info()[["user"]]
) {
  vpro_assert_workspace(ws)
  vpro_assert_writable_project_db(ws$project_path, con = ws)

  if (!is.character(lump) || length(lump) != 1L || is.na(lump) || !nzchar(trimws(lump))) {
    cli::cli_abort("`lump` must be a single non-empty character string.", class = c("vpro_error_writeback", "vpro_error"))
  }
  raw_nm <- trimws(lump)
  base <- sub("_Lump$", "", raw_nm, ignore.case = TRUE)
  target_table <- paste0(base, "_Lump")

  vpro_assert_safe_prefix(raw_nm, target_table, ws$project, kind = "lump")

  if (tolower(base) %in% c("none", "combinedspp", "attribute", "filtered")) {
    cli::cli_abort(.vpro_cli_escape(paste0("Lump table name `", base, "` is reserved by VPro.")), class = c("vpro_error_writeback", "vpro_error"))
  }
  if (!grepl("^[A-Za-z][A-Za-z0-9_]{0,30}$", base)) {
    cli::cli_abort(.vpro_cli_escape(paste0(
      "Lump table name `",
      base,
      "` must start with an ASCII letter, contain only ASCII letters, digits, or underscores, and be at most 31 characters."
    )), class = c("vpro_error_writeback", "vpro_error"))
  }

  if (!is.data.frame(lump_df)) {
    cli::cli_abort("`lump_df` must be a `data.frame` containing `LumpCode` and `SppCode` columns.", class = c("vpro_error_writeback", "vpro_error"))
  }
  nms_low <- tolower(names(lump_df))
  l_ix <- match("lumpcode", nms_low)
  s_ix <- match("sppcode", nms_low)
  u_ix <- match("use", nms_low)
  if (is.na(l_ix) || is.na(s_ix)) {
    cli::cli_abort("`lump_df` must contain `LumpCode` and `SppCode` columns.", class = c("vpro_error_writeback", "vpro_error"))
  }

  n_rows <- nrow(lump_df)
  if (n_rows > 0L) {
    raw_lump <- lump_df[[l_ix]]
    raw_spp <- lump_df[[s_ix]]
    if (anyNA(raw_lump) || anyNA(raw_spp)) {
      cli::cli_abort("`LumpCode` and `SppCode` must not contain `NA` values.", class = c("vpro_error_writeback", "vpro_error"))
    }
    clean_lump <- toupper(trimws(as.character(raw_lump)))
    clean_spp <- toupper(trimws(as.character(raw_spp)))
    if (any(!nzchar(clean_lump)) || any(!nzchar(clean_spp))) {
      cli::cli_abort("`LumpCode` and `SppCode` must not be blank.", class = c("vpro_error_writeback", "vpro_error"))
    }
    u16_lump <- vpro_utf16_len(clean_lump)
    u16_spp <- vpro_utf16_len(clean_spp)
    if (anyNA(u16_lump) || anyNA(u16_spp)) {
      cli::cli_abort("`LumpCode` and `SppCode` must be valid UTF-8 without unpaired surrogates.", class = c("vpro_error_writeback", "vpro_error"))
    }
    if (any(u16_lump > 50L)) {
      bad_l <- clean_lump[which(u16_lump > 50L)[[1L]]]
      cli::cli_abort(.vpro_cli_escape(paste0("`LumpCode` '", bad_l, "' exceeds the 50-character limit.")), class = c("vpro_error_writeback", "vpro_error"))
    }
    if (any(u16_spp > 8L)) {
      bad_s <- clean_spp[which(u16_spp > 8L)[[1L]]]
      cli::cli_abort(.vpro_cli_escape(paste0("`SppCode` '", bad_s, "' exceeds the 8-character limit (8 UTF-16 code units).")), class = c("vpro_error_writeback", "vpro_error"))
    }
    if (any(clean_lump == clean_spp)) {
      same_c <- clean_spp[which(clean_lump == clean_spp)[[1L]]]
      cli::cli_abort(.vpro_cli_escape(paste0("`LumpCode` and `SppCode` cannot be identical ('", same_c, "').")), class = c("vpro_error_writeback", "vpro_error"))
    }
    if (anyDuplicated(clean_spp) > 0L) {
      dup_s <- clean_spp[duplicated(clean_spp)][[1L]]
      cli::cli_abort(.vpro_cli_escape(paste0("`SppCode` must be unique in `*_Lump`; duplicate '", dup_s, "' found.")), class = c("vpro_error_writeback", "vpro_error"))
    }
    use_int <- if (is.na(u_ix)) {
      rep(-1L, n_rows)
    } else {
      conv <- vpro_logical_to_access(lump_df[[u_ix]])
      conv[is.na(conv)] <- 0L
      as.integer(conv)
    }
  } else {
    clean_lump <- character()
    clean_spp <- character()
    use_int <- integer()
  }

  actor_clean <- vpro_normalize_actor(actor)

  written_table <- vpro_with_immediate_tx(ws$project_path, con = ws, fn = function(dbc) {
    existing <- vpro_find_existing_table_ci(dbc, target_table)
    if (is.null(existing) && !isTRUE(create)) {
      cli::cli_abort(.vpro_cli_escape(paste0(
        "Target lump table `",
        target_table,
        "` does not exist; set `create = TRUE` to create it."
      )), class = c("vpro_error_writeback", "vpro_error"))
    }
    if (!is.null(existing) && !isTRUE(overwrite)) {
      cli::cli_abort(.vpro_cli_escape(paste0(
        "Target lump table `",
        existing,
        "` already exists; set `overwrite = TRUE` to confirm replacing it."
      )), class = c("vpro_error_writeback", "vpro_error"))
    }

    actual_tbl <- if (is.null(existing)) target_table else existing
    actual_base <- sub("_Lump$", "", actual_tbl, ignore.case = TRUE)
    q_tbl <- vpro_quote_ident(actual_tbl)
    q_idx <- vpro_quote_ident(paste0("idx_", actual_base, "_Lump_LumpCode"))
    q_uidx <- vpro_quote_ident(paste0("uidx_", actual_base, "_Lump_SppCode"))

    if (!is.null(existing)) {
      DBI::dbExecute(dbc, paste0("DROP TABLE IF EXISTS main.", q_tbl))
    }
    DBI::dbExecute(
      dbc,
      paste0("CREATE TABLE main.", q_tbl, ' ("LumpCode" VARCHAR(50), "SppCode" VARCHAR(8) UNIQUE, "Use" BOOLEAN)')
    )
    DBI::dbExecute(dbc, paste0("CREATE INDEX IF NOT EXISTS main.", q_idx, " ON ", q_tbl, ' ("LumpCode")'))
    DBI::dbExecute(dbc, paste0("CREATE UNIQUE INDEX IF NOT EXISTS main.", q_uidx, " ON ", q_tbl, ' ("SppCode")'))
    vpro_upsert_table_metadata_in_tx(dbc, actual_tbl, "VP05")

    if (n_rows > 0L) {
      DBI::dbExecute(
        dbc,
        paste0("INSERT INTO main.", q_tbl, ' ("LumpCode", "SppCode", "Use") VALUES (?, ?, ?)'),
        params = list(clean_lump, clean_spp, use_int)
      )
    }

    n_active <- sum(use_int == -1L)
    before_desc <- if (is.null(existing)) "created" else "overwritten (confirmed)"
    vpro_append_project_audit_in_tx(
      dbc = dbc,
      project_name = ws$project,
      actor = actor_clean,
      table_name = actual_tbl,
      edit_field = "WriteLumpTable",
      before_val = before_desc,
      after_val = sprintf("%d mappings (%d active)", n_rows, n_active)
    )
    vpro_append_rsidecar_history_in_tx(
      dbc = dbc,
      action = "WriteLumpTable",
      details = list(
        tableName = actual_tbl,
        overwrote = !is.null(existing),
        rows = n_rows,
        activeRows = n_active,
        distinctLumpCodes = length(unique(clean_lump)),
        actor = actor_clean
      )
    )
    actual_tbl
  })

  ws_next <- ws
  ws_next$lump_path <- ws$project_path
  ws_out <- vpro_use(ws_next, lump = written_table)
  ws_out$table <- written_table
  invisible(ws_out)
}
