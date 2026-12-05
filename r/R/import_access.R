# Streaming Access (.accdb / .mdb) -> VP08 SQLite Converter ------------------

.vpro_import_find_src_table <- function(tbl_lookup, src_prj, suffix, required = TRUE) {
  nm <- unname(tbl_lookup[tolower(paste0(src_prj, "_", suffix))])
  if ((length(nm) == 0L || is.na(nm)) && required) {
    cli::cli_abort(
      .vpro_cli_escape(paste0("Missing required Access table: ", src_prj, "_", suffix)),
      class = c("vpro_error_import", "vpro_error")
    )
  }
  if (length(nm) == 0L || is.na(nm)) NULL else nm
}

.vpro_import_log_quarantine <- function(sq_con, src_tbl, row_nums, plots, reason, df_sub) {
  if (length(row_nums) == 0L) {
    return(invisible(NULL))
  }
  payloads <- vapply(
    seq_len(nrow(df_sub)),
    function(i) {
      as.character(jsonlite::toJSON(as.list(df_sub[i, , drop = FALSE]), auto_unbox = TRUE, na = "null"))
    },
    character(1)
  )
  q_df <- data.frame(
    SourceTable = rep(src_tbl, length(row_nums)),
    SourceRow = as.integer(row_nums),
    PlotNumber = ifelse(is.na(plots), "", as.character(plots)),
    Reason = rep(reason, length(row_nums)),
    PayloadJSON = payloads,
    stringsAsFactors = FALSE
  )
  DBI::dbAppendTable(sq_con, "__VPRO_ImportQuarantine", q_df)
}

.vpro_import_remap_env_chunk <- function(chunk, ver) {
  work <- chunk
  if (ver == "VP07") {
    for (dst_c in names(.vp07_env_map)) {
      src_c <- .vp07_env_map[[dst_c]]
      m_idx <- match(tolower(src_c), tolower(names(work)))
      if (!is.na(m_idx)) work[[dst_c]] <- work[[m_idx]]
    }
  } else if (ver == "VP05") {
    if (!all(c("longitudedegrees", "latitudedegrees") %in% tolower(names(work)))) {
      cli::cli_abort(
        "VP05 Env table is missing required `LongitudeDegrees` or `LatitudeDegrees` columns.",
        class = c("vpro_error_import", "vpro_error")
      )
    }
    for (dst_c in names(.vp05_env_renames)) {
      src_c <- .vp05_env_renames[[dst_c]]
      m_idx <- match(tolower(src_c), tolower(names(work)))
      if (!is.na(m_idx)) work[[dst_c]] <- work[[m_idx]]
    }
    get_num <- function(nm, default_na = TRUE) {
      ix <- match(tolower(nm), tolower(names(work)))
      if (is.na(ix)) rep(if (default_na) NA_real_ else 0, nrow(work)) else suppressWarnings(as.numeric(work[[ix]]))
    }
    lon_d <- get_num("LongitudeDegrees", default_na = TRUE)
    lat_d <- get_num("LatitudeDegrees", default_na = TRUE)
    lon_m <- get_num("LongitudeMinutes", default_na = FALSE)
    lon_s <- get_num("LongitudeSeconds", default_na = FALSE)
    lat_m <- get_num("LatitudeMinutes", default_na = FALSE)
    lat_s <- get_num("LatitudeSeconds", default_na = FALSE)
    work$Longitude <- ifelse(is.na(lon_d), NA_real_, lon_d + (ifelse(is.na(lon_m), 0, lon_m) + ifelse(is.na(lon_s), 0, lon_s) / 60) / 60)
    work$Latitude <- ifelse(is.na(lat_d), NA_real_, lat_d + (ifelse(is.na(lat_m), 0, lat_m) + ifelse(is.na(lat_s), 0, lat_s) / 60) / 60)
  }
  work
}

.vpro_import_stream_env <- function(mdb_con, sq_con, tbl_lookup, src_prj, dst_prj, ver, batch_rows, q_state) {
  env_target <- paste0(dst_prj, "_Env")
  admin_target <- paste0(dst_prj, "_Admin")
  env_fields <- DBI::dbListFields(sq_con, env_target)
  admin_fields <- DBI::dbListFields(sq_con, admin_target)
  env_bools <- c("SpeciesListComplete", "Flag", "SV_FloodPlain")
  admin_bools <- c("UpdatedFromCards")

  src_env <- .vpro_import_find_src_table(tbl_lookup, src_prj, "Env", required = TRUE)
  cur <- mdbr::mdb_stream_table(mdb_con, src_env)
  on.exit(if (DBI::dbIsValid(cur)) DBI::dbClearResult(cur), add = TRUE)
  offset <- 0L

  repeat {
    chunk <- DBI::dbFetch(cur, n = as.integer(batch_rows))
    if (nrow(chunk) == 0L) {
      break
    }
    row_ids <- seq.int(offset + 1L, length.out = nrow(chunk))
    offset <- offset + nrow(chunk)

    work <- .vpro_import_remap_env_chunk(chunk, ver)
    p_col <- match("plotnumber", tolower(names(work)))
    plots <- if (!is.na(p_col)) as.character(work[[p_col]]) else rep(NA_character_, nrow(work))
    u16_len <- vpro_utf16_len(plots)
    bad <- is.na(plots) | !nzchar(trimws(plots)) | is.na(u16_len) | u16_len > 7L
    dup <- logical(length(plots))
    good_idx <- which(!bad)
    if (length(good_idx) > 0L) {
      g_plots <- plots[good_idx]
      already <- vapply(unique(g_plots), function(pk) exists(pk, envir = q_state$valid_plots, inherits = FALSE), logical(1))
      already_set <- names(already)[already]
      is_d <- (g_plots %in% already_set) | duplicated(g_plots)
      dup[good_idx[is_d]] <- TRUE
      for (pk in unique(g_plots[!is_d])) {
        assign(pk, TRUE, envir = q_state$valid_plots)
      }
    }
    if (any(bad)) {
      q_state$malformed <- q_state$malformed + sum(bad)
      .vpro_import_log_quarantine(sq_con, src_env, row_ids[bad], plots[bad], "missing_plot_number", chunk[bad, , drop = FALSE])
    }
    if (any(dup)) {
      q_state$malformed <- q_state$malformed + sum(dup)
      .vpro_import_log_quarantine(sq_con, src_env, row_ids[dup], plots[dup], "duplicate_plot_key", chunk[dup, , drop = FALSE])
    }
    keep <- !(bad | dup)
    if (any(keep)) {
      env_norm <- vpro_normalize_access_chunk(work[keep, , drop = FALSE], env_fields, env_bools)
      DBI::dbAppendTable(sq_con, env_target, env_norm)
      if (ver != "VP08") {
        adm_map <- switch(ver, VP07 = .vp07_admin_map, VP06 = .vp06_admin_map, VP05 = .vp05_admin_map)
        adm_work <- data.frame(matrix(nrow = sum(keep), ncol = 0))
        sub_src <- chunk[keep, , drop = FALSE]
        for (dst_c in names(adm_map)) {
          ix <- match(tolower(adm_map[[dst_c]]), tolower(names(sub_src)))
          if (!is.na(ix)) adm_work[[dst_c]] <- sub_src[[ix]]
        }
        adm_norm <- vpro_normalize_access_chunk(adm_work, admin_fields, admin_bools)
        DBI::dbAppendTable(sq_con, admin_target, adm_norm)
      }
    }
  }
  DBI::dbClearResult(cur)
  invisible(NULL)
}

.vpro_import_reserve_child_ids <- function(sq_con, dst_tbl, raw_ids) {
  ids <- suppressWarnings(as.numeric(raw_ids))
  ids <- unique(as.integer(ids[!is.na(ids) & is.finite(ids) & ids > 0 & ids <= .Machine$integer.max & ids == trunc(ids)]))
  if (length(ids) > 0L) {
    DBI::dbExecute(
      sq_con,
      'INSERT OR IGNORE INTO "__VPRO_ChildIdentity" ("ChildTable", "ID") VALUES (?, ?)',
      params = list(rep(vpro_quote_ident(dst_tbl), length(ids)), ids)
    )
  }
  invisible(NULL)
}

.vpro_import_check_veg_chunk <- function(ch, keep) {
  sp_ix <- match("species", tolower(names(ch)))
  if (!is.na(sp_ix)) {
    sp_u16 <- vpro_utf16_len(ch[[sp_ix]])
    bad_sp <- keep & (is.na(sp_u16) | sp_u16 == 0L | sp_u16 > 8L)
  } else {
    bad_sp <- rep(FALSE, nrow(ch))
  }
  cov_ix <- grep("^(cover[0-9a-c]+|total[ab])$", tolower(names(ch)))
  bad_cov <- rep(FALSE, nrow(ch))
  for (ci in cov_ix) {
    nv <- vpro_narrow_float32(suppressWarnings(as.numeric(ch[[ci]])))
    bad_cov <- bad_cov | (!is.na(nv) & (nv < 0 | nv >= 100))
    ch[[ci]] <- nv
  }
  list(ch = ch, mal = keep & (bad_sp | bad_cov))
}

.vpro_import_stream_child_table <- function(
  mdb_con,
  sq_con,
  tbl_lookup,
  src_prj,
  dst_prj,
  ver,
  batch_rows,
  valid_plot_vec,
  q_state,
  suffix,
  plot_col = "PlotNumber",
  req_env = TRUE,
  dedupe = FALSE,
  bool_cols = "Flag"
) {
  src_tbl <- .vpro_import_find_src_table(
    tbl_lookup,
    src_prj,
    suffix,
    required = (suffix != "Metadata" && suffix != "Admin") || ver == "VP08"
  )
  if (is.null(src_tbl)) {
    return(invisible(NULL))
  }
  dst_tbl <- paste0(dst_prj, "_", suffix)
  dst_fields <- DBI::dbListFields(sq_con, dst_tbl)
  is_child_id_tbl <- suffix %in% c("Veg", "Humus", "Mineral", "Other", "Metadata", "Audit")
  seen_vec <- character()

  c_cur <- mdbr::mdb_stream_table(mdb_con, src_tbl)
  on.exit(if (DBI::dbIsValid(c_cur)) DBI::dbClearResult(c_cur), add = TRUE)
  off <- 0L

  repeat {
    ch <- DBI::dbFetch(c_cur, n = as.integer(batch_rows))
    if (nrow(ch) == 0L) {
      break
    }
    r_ids <- seq.int(off + 1L, length.out = nrow(ch))
    off <- off + nrow(ch)

    keep <- rep(TRUE, nrow(ch))
    if (!is.null(plot_col)) {
      px <- match(tolower(plot_col), tolower(names(ch)))
      pvals <- if (!is.na(px)) as.character(ch[[px]]) else rep(NA_character_, nrow(ch))
      if (req_env) {
        orph <- is.na(pvals) | !nzchar(pvals) | !(pvals %in% valid_plot_vec)
        if (any(orph)) {
          q_state$orphans <- q_state$orphans + sum(orph)
          .vpro_import_log_quarantine(sq_con, src_tbl, r_ids[orph], pvals[orph], "orphan_missing_env_plot", ch[orph, , drop = FALSE])
          keep[orph] <- FALSE
        }
      }
      if (dedupe && any(keep)) {
        k_idx <- which(keep)
        kp <- pvals[k_idx]
        is_dup <- (kp %in% seen_vec) | duplicated(kp)
        if (any(is_dup)) {
          d_rows <- k_idx[is_dup]
          q_state$malformed <- q_state$malformed + length(d_rows)
          .vpro_import_log_quarantine(sq_con, src_tbl, r_ids[d_rows], pvals[d_rows], "duplicate_plot_key", ch[d_rows, , drop = FALSE])
          keep[d_rows] <- FALSE
        }
        seen_vec <- unique(c(seen_vec, kp[!is_dup]))
      }
    }

    if (identical(suffix, "Veg") && any(keep)) {
      veg_chk <- .vpro_import_check_veg_chunk(ch, keep)
      ch <- veg_chk$ch
      mal <- veg_chk$mal
      if (any(mal)) {
        q_state$malformed <- q_state$malformed + sum(mal)
        px <- match(tolower(plot_col), tolower(names(ch)))
        mp <- if (!is.na(px)) as.character(ch[[px]][mal]) else rep("", sum(mal))
        .vpro_import_log_quarantine(sq_con, src_tbl, r_ids[mal], mp, "invalid_veg_species_or_cover", ch[mal, , drop = FALSE])
        keep[mal] <- FALSE
      }
    }

    if (is_child_id_tbl) {
      id_ix <- match("id", tolower(names(ch)))
      if (!is.na(id_ix) && any(!keep)) {
        .vpro_import_reserve_child_ids(sq_con, dst_tbl, ch[[id_ix]][!keep])
      }
    }

    if (any(keep)) {
      norm_df <- vpro_normalize_access_chunk(ch[keep, , drop = FALSE], dst_fields, bool_cols)
      if ("ID" %in% names(norm_df) && anyDuplicated(norm_df$ID[!is.na(norm_df$ID)])) {
        if (is_child_id_tbl) {
          .vpro_import_reserve_child_ids(sq_con, dst_tbl, norm_df$ID)
        }
        norm_df$ID <- NULL
      }
      DBI::dbAppendTable(sq_con, dst_tbl, norm_df)
    }
  }
  DBI::dbClearResult(c_cur)
  invisible(NULL)
}

.vpro_import_optional_tables <- function(mdb_con, sq_con, table_names, src_prj, dst_prj, q_state) {
  for (src_tbl in table_names) {
    if (grepl("^USys", src_tbl, ignore.case = TRUE)) {
      next
    }
    if (grepl("_SU$", src_tbl, ignore.case = TRUE)) {
      su_prefix <- sub("_SU$", "", src_tbl, ignore.case = TRUE)
      if (!grepl("^[A-Za-z][A-Za-z0-9_]{0,30}$", su_prefix)) {
        next
      }
      dst_su <- if (tolower(su_prefix) == tolower(src_prj)) paste0(dst_prj, "_SU") else paste0(su_prefix, "_SU")
      q_su <- vpro_quote_ident(dst_su)
      DBI::dbExecute(sq_con, paste0("CREATE TABLE ", q_su, ' ("PlotNumber" VARCHAR, "SiteUnit" VARCHAR)'))
      su_df <- DBI::dbReadTable(mdb_con, src_tbl)
      p_ix <- match("plotnumber", tolower(names(su_df)))
      u_ix <- match("siteunit", tolower(names(su_df)))
      if (!is.na(p_ix) && !is.na(u_ix) && nrow(su_df) > 0L) {
        pvals <- as.character(su_df[[p_ix]])
        uvals <- as.character(su_df[[u_ix]])
        orph <- is.na(pvals) | !vapply(pvals, function(pk) !is.na(pk) && nzchar(pk) && exists(pk, envir = q_state$valid_plots, inherits = FALSE), logical(1))
        if (any(orph)) {
          q_state$orphans <- q_state$orphans + sum(orph)
          .vpro_import_log_quarantine(sq_con, src_tbl, which(orph), pvals[orph], "orphan_missing_env_plot", su_df[orph, , drop = FALSE])
        }
        keep_idx <- which(!orph)
        if (length(keep_idx) > 0L) {
          sub_su <- data.frame(PlotNumber = pvals[keep_idx], SiteUnit = uvals[keep_idx], stringsAsFactors = FALSE)
          dup_su <- duplicated(sub_su$PlotNumber)
          if (any(dup_su)) {
            q_state$malformed <- q_state$malformed + sum(dup_su)
            .vpro_import_log_quarantine(sq_con, src_tbl, keep_idx[dup_su], sub_su$PlotNumber[dup_su], "duplicate_plot_key", su_df[keep_idx[dup_su], , drop = FALSE])
            sub_su <- sub_su[!dup_su, , drop = FALSE]
          }
          if (nrow(sub_su) > 0L) DBI::dbAppendTable(sq_con, dst_su, sub_su)
        }
        DBI::dbExecute(sq_con, paste0("CREATE UNIQUE INDEX ", vpro_quote_ident(paste0("uidx_", dst_su, "_PlotNumber")), " ON ", q_su, ' ("PlotNumber")'))
        DBI::dbExecute(sq_con, paste0("CREATE INDEX ", vpro_quote_ident(paste0("idx_", dst_su, "_SiteUnit")), " ON ", q_su, ' ("SiteUnit")'))
        DBI::dbExecute(sq_con, 'INSERT OR REPLACE INTO "_table_metadata" ("table_name", "description") VALUES (?, \'VP04\')', params = list(dst_su))
        q_state$imported_su <- c(q_state$imported_su, dst_su)
      }
    } else if (grepl("_(Hierarchy|Lump|Profile)$", src_tbl, ignore.case = TRUE)) {
      sfx <- sub("^.*_(Hierarchy|Lump|Profile)$", "\\1", src_tbl, ignore.case = TRUE)
      pfx <- sub("_(Hierarchy|Lump|Profile)$", "", src_tbl, ignore.case = TRUE)
      if (!grepl("^[A-Za-z][A-Za-z0-9_]{0,30}$", pfx)) {
        next
      }
      dst_opt <- if (tolower(pfx) == tolower(src_prj)) paste0(dst_prj, "_", sfx) else paste0(pfx, "_", sfx)
      opt_df <- tryCatch(DBI::dbReadTable(mdb_con, src_tbl), error = function(e) NULL)
      if (!is.null(opt_df)) {
        for (bc in intersect(c("Use", "Flag"), names(opt_df))) {
          opt_df[[bc]] <- vpro_logical_to_access(opt_df[[bc]])
        }
        DBI::dbWriteTable(sq_con, dst_opt, opt_df, overwrite = TRUE)
        tag <- switch(tolower(sfx), hierarchy = "VP04", lump = "VP05", profile = "VP05-2")
        DBI::dbExecute(sq_con, 'INSERT OR REPLACE INTO "_table_metadata" ("table_name", "description") VALUES (?, ?)', params = list(dst_opt, tag))
      }
    }
  }
  invisible(NULL)
}

.vpro_import_publish_stage_db <- function(stage_db, target_db) {
  if (file.exists(target_db)) {
    if (file.exists(paste0(target_db, "-wal")) || file.exists(paste0(target_db, "-shm"))) {
      cli::cli_abort(
        .vpro_cli_escape(paste0("Refusing to overwrite ", target_db, " while it is open in another VPro or database session.")),
        class = c("vpro_error_import", "vpro_error")
      )
    }
    unlink(target_db)
  }
  if (!file.rename(stage_db, target_db)) {
    if (!file.copy(stage_db, target_db, overwrite = TRUE)) {
      cli::cli_abort(
        .vpro_cli_escape(paste0("Failed to publish converted SQLite database to: ", target_db)),
        class = c("vpro_error_import", "vpro_error")
      )
    }
  }
  invisible(NULL)
}

#' Convert a Microsoft Access `.accdb` / `.mdb` project (`VP05`--`VP08`) to `VP08` SQLite
#'
#' Streams Access tables via `mdbr` in bounded row batches into a clean `VP08`
#' SQLite project database matching VPro Desktop. Never mutates the source
#' Access file. Duplicate plot keys, malformed values, and orphaned child
#' records without a parent plot are saved to an import quarantine log rather
#' than silently dropped.
#'
#' @param path Path to source `.accdb` or `.mdb` archive.
#' @param dest_db Destination SQLite `.db` path.
#' @param project Optional source project prefix inside `path` (auto-detected if
#'   only one project exists).
#' @param dest_project Optional destination project prefix (defaults to a
#'   sanitized identifier derived from `project`).
#' @param batch_rows Positive integer batch size for streaming reads.
#' @param overwrite Logical; if `TRUE`, replaces an existing `dest_db`.
#' @return A list summarizing `source_path`, `source_project`, `source_version`,
#'   `target_project`, `target_db`, `plot_count`, `quarantined_orphan_rows`,
#'   `quarantined_malformed_rows`, and `imported_su`.
#' @export
vpro_import_access <- function(
  path,
  dest_db,
  project = NULL,
  dest_project = NULL,
  batch_rows = 5000L,
  overwrite = FALSE
) {
  rlang::check_installed("mdbr", reason = "to stream Microsoft Access (.accdb/.mdb) tables.")
  insp <- vpro_access_inspect(path)
  if (nrow(insp$projects) == 0L) {
    cli::cli_abort(
      .vpro_cli_escape(paste0("No `<Project>_Env` tables found in Access file: ", insp$source_path)),
      class = c("vpro_error_import", "vpro_error")
    )
  }
  src_prj <- if (is.null(project)) {
    insp$projects$project[[1L]]
  } else {
    hit <- insp$projects$project[tolower(insp$projects$project) == tolower(trimws(project))]
    if (length(hit) == 0L) {
      cli::cli_abort(
        .vpro_cli_escape(paste0("Project `", project, "` not found in ", insp$source_path)),
        class = c("vpro_error_import", "vpro_error")
      )
    }
    hit[[1L]]
  }
  ver <- insp$projects$version[insp$projects$project == src_prj][[1L]]
  if (!(ver %in% c("VP05", "VP06", "VP07", "VP08"))) {
    cli::cli_abort(
      .vpro_cli_escape(paste0("Unsupported Access project version `", ver, "` (expected VP05--VP08).")),
      class = c("vpro_error_import", "vpro_error")
    )
  }

  sanitize_name <- function(x) {
    s <- gsub("[^A-Za-z0-9_]", "_", trimws(x))
    if (!nzchar(s) || !grepl("^[A-Za-z]", s)) s <- paste0("P_", s)
    substr(s, 1L, 31L)
  }
  dst_prj <- if (is.null(dest_project)) sanitize_name(src_prj) else vpro_project_name(dest_project)

  target_db <- vpro_abs_path(dest_db)
  if (identical(target_db, insp$source_path)) {
    cli::cli_abort(
      "`dest_db` must not overwrite the source Access archive.",
      class = c("vpro_error_import", "vpro_error")
    )
  }
  if (file.exists(target_db)) {
    if (!isTRUE(overwrite)) {
      cli::cli_abort(
        .vpro_cli_escape(paste0("Destination already exists (use `overwrite = TRUE` to replace): ", target_db)),
        class = c("vpro_error_import", "vpro_error")
      )
    }
    if (file.exists(paste0(target_db, "-wal")) || file.exists(paste0(target_db, "-shm"))) {
      cli::cli_abort(
        .vpro_cli_escape(paste0("Refusing to overwrite ", target_db, " while it is open in another VPro or database session.")),
        class = c("vpro_error_import", "vpro_error")
      )
    }
  }
  dir.create(dirname(target_db), recursive = TRUE, showWarnings = FALSE)
  stage_db <- tempfile(pattern = "vpro-import-", tmpdir = dirname(target_db), fileext = ".db")
  on.exit(unlink(c(stage_db, paste0(stage_db, "-wal"), paste0(stage_db, "-shm"))), add = TRUE)

  mdb_con <- DBI::dbConnect(mdbr::mdb(), insp$source_path)
  on.exit(DBI::dbDisconnect(mdb_con), add = TRUE)

  sq_con <- DBI::dbConnect(RSQLite::SQLite(), stage_db)
  on.exit(if (DBI::dbIsValid(sq_con)) DBI::dbDisconnect(sq_con), add = TRUE)
  DBI::dbExecute(sq_con, "PRAGMA foreign_keys = OFF")
  DBI::dbExecute(sq_con, "PRAGMA journal_mode = MEMORY")
  DBI::dbExecute(sq_con, "PRAGMA synchronous = OFF")

  tbl_lookup <- stats::setNames(insp$tables$table_name, tolower(insp$tables$table_name))
  q_state <- new.env(parent = emptyenv())
  q_state$orphans <- 0L
  q_state$malformed <- 0L
  q_state$valid_plots <- new.env(hash = TRUE, parent = emptyenv())
  q_state$imported_su <- character()

  DBI::dbWithTransaction(sq_con, {
    deferred_idx <- vpro_clone_sample_schema(sq_con, dst_prj)
    DBI::dbExecute(sq_con, 'CREATE TABLE "_table_metadata" ("table_name" TEXT PRIMARY KEY, "description" TEXT)')
    for (sfx in .vpro_core_project_suffixes) {
      DBI::dbExecute(
        sq_con,
        'INSERT INTO "_table_metadata" ("table_name", "description") VALUES (?, \'VP08\')',
        params = list(paste0(dst_prj, "_", sfx))
      )
    }
    DBI::dbExecute(
      sq_con,
      paste(
        'CREATE TABLE "__VPRO_ImportQuarantine" (',
        '"ID" INTEGER PRIMARY KEY AUTOINCREMENT,',
        '"SourceTable" TEXT NOT NULL,',
        '"SourceRow" INTEGER NOT NULL,',
        '"PlotNumber" TEXT NOT NULL,',
        '"Reason" TEXT NOT NULL,',
        '"PayloadJSON" TEXT NOT NULL)'
      )
    )
    DBI::dbExecute(
      sq_con,
      'CREATE TABLE IF NOT EXISTS "__VPRO_ChildIdentity" ("ChildTable" TEXT NOT NULL, "ID" INTEGER NOT NULL, PRIMARY KEY ("ChildTable", "ID"))'
    )

    .vpro_import_stream_env(mdb_con, sq_con, tbl_lookup, src_prj, dst_prj, ver, batch_rows, q_state)
    valid_plot_vec <- ls(q_state$valid_plots, all.names = TRUE)

    for (csfx in c("Veg", "Humus", "Mineral", "Other")) {
      .vpro_import_stream_child_table(
        mdb_con, sq_con, tbl_lookup, src_prj, dst_prj, ver, batch_rows, valid_plot_vec, q_state, csfx, "PlotNumber",
        req_env = TRUE, bool_cols = "Flag"
      )
    }
    .vpro_import_stream_child_table(
      mdb_con, sq_con, tbl_lookup, src_prj, dst_prj, ver, batch_rows, valid_plot_vec, q_state, "Audit",
      plot_col = NULL, req_env = FALSE, bool_cols = c("Restore", "Flag")
    )
    if (ver %in% c("VP07", "VP08")) {
      .vpro_import_stream_child_table(
        mdb_con, sq_con, tbl_lookup, src_prj, dst_prj, ver, batch_rows, valid_plot_vec, q_state, "Metadata",
        plot_col = NULL, req_env = FALSE, bool_cols = character()
      )
    }
    if (ver == "VP08") {
      .vpro_import_stream_child_table(
        mdb_con, sq_con, tbl_lookup, src_prj, dst_prj, ver, batch_rows, valid_plot_vec, q_state, "Admin", "Plot",
        req_env = TRUE, dedupe = TRUE, bool_cols = "UpdatedFromCards"
      )
    }

    vpro_seed_imported_child_identities(sq_con, src_prj, dst_prj)
    .vpro_import_optional_tables(mdb_con, sq_con, insp$tables$table_name, src_prj, dst_prj, q_state)

    for (idx_sql in deferred_idx) {
      tryCatch(DBI::dbExecute(sq_con, idx_sql), error = function(e) NULL)
    }
  })

  plot_count <- as.integer(DBI::dbGetQuery(sq_con, paste0("SELECT COUNT(*) AS n FROM ", vpro_quote_ident(paste0(dst_prj, "_Env"))))$n[[1L]])
  DBI::dbExecute(sq_con, "PRAGMA journal_mode = WAL")
  DBI::dbDisconnect(sq_con)
  .vpro_import_publish_stage_db(stage_db, target_db)

  list(
    source_path = insp$source_path,
    source_project = src_prj,
    source_version = ver,
    target_project = dst_prj,
    target_db = target_db,
    plot_count = plot_count,
    quarantined_orphan_rows = as.integer(q_state$orphans),
    quarantined_malformed_rows = as.integer(q_state$malformed),
    imported_su = q_state$imported_su
  )
}
