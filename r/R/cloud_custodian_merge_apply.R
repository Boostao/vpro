# Conflict-Checked Custodian 3-Way Merge Row & Plot Mutators -----------------

.vpro_merge_pg_tbl_map <- c(
  Env = "env",
  Admin = "admin",
  Veg = "veg",
  Humus = "humus",
  Mineral = "mineral",
  Other = "other"
)

.vpro_merge_new_state <- function() {
  st <- new.env(parent = emptyenv())
  st$aud_plot <- character(0L)
  st$aud_tbl <- character(0L)
  st$aud_fld <- character(0L)
  st$aud_before <- character(0L)
  st$aud_after <- character(0L)
  st$aud_id <- numeric(0L)
  st$allocated_ids <- numeric(0L)
  st$reserved_deleted_ids <- numeric(0L)
  st$added_plots <- 0L
  st$updated_plots <- 0L
  st$skipped_plots <- 0L
  st
}

.vpro_merge_record_audit <- function(state, plot_s, suffix_s, fld_s, before_v, after_v, child_id = NA_real_) {
  k <- length(state$aud_plot) + 1L
  state$aud_plot[[k]] <- as.character(plot_s)
  state$aud_tbl[[k]] <- paste0("_", suffix_s)
  state$aud_fld[[k]] <- as.character(fld_s)
  state$aud_before[[k]] <- if (is.null(before_v) || length(before_v) == 0L || is.na(before_v[[1L]])) {
    NA_character_
  } else {
    as.character(before_v[[1L]])
  }
  state$aud_after[[k]] <- if (is.null(after_v) || length(after_v) == 0L || is.na(after_v[[1L]])) {
    NA_character_
  } else {
    as.character(after_v[[1L]])
  }
  state$aud_id[[k]] <- if (is.null(child_id) || length(child_id) == 0L || is.na(child_id[[1L]])) {
    NA_real_
  } else {
    as.double(child_id[[1L]])
  }
}

.vpro_merge_resolve_choice <- function(item_row, field_res, plot_res, default_resolution) {
  cid <- item_row$conflict_id[[1L]]
  pnum <- item_row$PlotNumber[[1L]]
  if (cid %in% names(field_res)) {
    return(unname(field_res[[cid]]))
  }
  if (isTRUE(item_row$custodian_protected[[1L]])) {
    return("keep_target")
  }
  if (pnum %in% names(plot_res)) {
    return(unname(plot_res[[pnum]]))
  }
  knd <- item_row$kind[[1L]]
  if (knd %in% c("FastForward", "TargetModifiedOnly")) {
    return(item_row$default_resolution[[1L]])
  }
  default_resolution
}

.vpro_merge_lock_submission <- function(conn, sub_id, actor_clean) {
  lock_df <- DBI::dbGetQuery(
    conn,
    paste(
      "SELECT status, current_user AS db_user, source_db_sha256,",
      "       to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS') AS now_edit_str,",
      "       to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS\"Z\"') AS now_iso_str",
      "FROM staging.submissions",
      "WHERE submission_id = $1::uuid",
      "FOR UPDATE"
    ),
    params = list(sub_id)
  )
  if (nrow(lock_df) == 0L) {
    cli::cli_abort(
      "Staging submission {.val {sub_id}} was not found.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  cur_status <- as.character(lock_df$status[[1L]])
  if (!identical(cur_status, "pending")) {
    cli::cli_abort(
      "Staging submission {.val {sub_id}} has status {.val {cur_status}} (only {.val pending} submissions can be merged).",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  list(
    actor_eff = if (!is.na(actor_clean)) actor_clean else as.character(lock_df$db_user[[1L]]),
    src_sha = as.character(lock_df$source_db_sha256[[1L]]),
    now_edit_str = as.character(lock_df$now_edit_str[[1L]]),
    now_iso_str = as.character(lock_df$now_iso_str[[1L]])
  )
}

.vpro_merge_insert_parent_row <- function(conn, state, src_snap, spec_cache, suffix, plot) {
  spec <- spec_cache[[suffix]]
  key_col <- if (identical(suffix, "Admin")) "Plot" else "PlotNumber"
  p_raw_df <- src_snap$raw[[suffix]][[plot]]
  p_comp_df <- src_snap$comp[[suffix]][[plot]]
  if (is.null(p_raw_df) || !(suffix %in% rownames(p_raw_df))) {
    cli::cli_abort(
      "Staging plot {.val {plot}} is missing required {.val {suffix}} row.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  raw_row <- p_raw_df[suffix, , drop = FALSE]
  comp_row <- p_comp_df[suffix, , drop = FALSE]

  placeholders <- character(nrow(spec))
  params <- vector("list", nrow(spec))
  for (i in seq_len(nrow(spec))) {
    c_row <- spec[i, , drop = FALSE]
    cn <- c_row$name[[1L]]
    placeholders[[i]] <- paste0("$", i, "::", tolower(c_row$pg_type[[1L]]))
    if (identical(cn, key_col)) {
      vpro_validate_merge_cell_value(suffix, c_row, plot, plot = plot)
      params[[i]] <- plot
    } else {
      rv <- raw_row[[cn]][[1L]]
      vpro_validate_merge_cell_value(suffix, c_row, rv, plot = plot)
      params[[i]] <- vpro_pg_param_for_spec(c_row, rv)
    }
  }

  col_csv <- paste(vapply(spec$name, vpro_quote_ident, character(1L)), collapse = ", ")
  ins_sql <- paste0(
    "INSERT INTO becmaster.",
    vpro_quote_ident(.vpro_merge_pg_tbl_map[[suffix]]),
    " (",
    col_csv,
    ") VALUES (",
    paste(placeholders, collapse = ", "),
    ")"
  )
  DBI::dbExecute(conn, ins_sql, params = params)

  .vpro_merge_record_audit(state, plot, suffix, key_col, NA_character_, plot, NA_real_)
  for (i in seq_len(nrow(spec))) {
    cn <- spec$name[[i]]
    if (identical(cn, key_col)) {
      next
    }
    cv <- comp_row[[cn]][[1L]]
    if (!is.na(cv)) {
      .vpro_merge_record_audit(state, plot, suffix, cn, NA_character_, cv, NA_real_)
    }
  }
}

.vpro_merge_insert_child_row <- function(conn, state, src_snap, spec_cache, suffix, plot, rk) {
  spec <- spec_cache[[suffix]]
  pg_tbl <- .vpro_merge_pg_tbl_map[[suffix]]
  raw_row <- src_snap$raw[[suffix]][[plot]][rk, , drop = FALSE]
  comp_row <- src_snap$comp[[suffix]][[plot]][rk, , drop = FALSE]

  if (suffix %in% c("Humus", "Mineral")) {
    vpro_validate_lmh25_merge_horizon(
      suffix = suffix,
      horizon = comp_row[["Horizon"]][[1L]],
      upper_depth = raw_row[["UpperDepth"]][[1L]],
      lower_depth = raw_row[["LowerDepth"]][[1L]],
      plot = plot
    )
  }

  new_id <- vpro_allocate_master_child_id(conn, pg_tbl)
  state$allocated_ids <- c(state$allocated_ids, new_id)

  placeholders <- character(nrow(spec))
  params <- vector("list", nrow(spec))
  for (i in seq_len(nrow(spec))) {
    c_row <- spec[i, , drop = FALSE]
    cn <- c_row$name[[1L]]
    placeholders[[i]] <- paste0("$", i, "::", tolower(c_row$pg_type[[1L]]))
    if (identical(cn, "PlotNumber")) {
      params[[i]] <- plot
    } else if (identical(cn, "ID")) {
      params[[i]] <- vpro_pg_param_for_spec(c_row, new_id)
    } else {
      rv <- raw_row[[cn]][[1L]]
      vpro_validate_merge_cell_value(suffix, c_row, rv, plot = plot)
      params[[i]] <- vpro_pg_param_for_spec(c_row, rv)
    }
  }

  col_csv <- paste(vapply(spec$name, vpro_quote_ident, character(1L)), collapse = ", ")
  ins_sql <- paste0(
    "INSERT INTO becmaster.",
    vpro_quote_ident(pg_tbl),
    " (",
    col_csv,
    ") VALUES (",
    paste(placeholders, collapse = ", "),
    ")"
  )
  DBI::dbExecute(conn, ins_sql, params = params)

  for (i in seq_len(nrow(spec))) {
    cn <- spec$name[[i]]
    if (cn %in% c("PlotNumber", "ID")) {
      next
    }
    cv <- comp_row[[cn]][[1L]]
    if (is.na(cv) || (identical(cn, "Flag") && identical(cv, "0"))) {
      next
    }
    .vpro_merge_record_audit(state, plot, suffix, cn, NA_character_, cv, new_id)
  }
}

.vpro_merge_insert_whole_plot <- function(conn, state, src_snap, spec_cache, plot) {
  u16_p <- vpro_utf16_len(plot)
  if (is.na(u16_p) || u16_p > 7L) {
    cli::cli_abort(
      "PlotNumber {.val {plot}} exceeds 7 characters or contains invalid text.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  .vpro_merge_insert_parent_row(conn, state, src_snap, spec_cache, "Env", plot)
  .vpro_merge_insert_parent_row(conn, state, src_snap, spec_cache, "Admin", plot)
  for (suffix in c("Veg", "Humus", "Mineral", "Other")) {
    c_df <- src_snap$raw[[suffix]][[plot]]
    if (is.null(c_df) || nrow(c_df) == 0L) {
      next
    }
    rks <- sort(rownames(c_df), method = "radix")
    for (rk in rks) {
      .vpro_merge_insert_child_row(conn, state, src_snap, spec_cache, suffix, plot, rk)
    }
  }
}

.vpro_merge_apply_parent_item <- function(conn, state, src_snap, spec_cache, plot, item) {
  suffix <- item$table[[1L]]
  pg_tbl <- .vpro_merge_pg_tbl_map[[suffix]]
  spec <- spec_cache[[suffix]]
  fld <- item$field[[1L]]
  key_col <- if (identical(suffix, "Admin")) "Plot" else "PlotNumber"

  if (identical(fld, "*")) {
    if (!is.na(item$source_val[[1L]]) && is.na(item$target_val[[1L]])) {
      .vpro_merge_insert_parent_row(conn, state, src_snap, spec_cache, suffix, plot)
      return(TRUE)
    }
    return(FALSE)
  }

  c_idx <- match(fld, spec$name)
  if (is.na(c_idx)) {
    cli::cli_abort(
      "Unknown column {suffix}.{fld}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  c_row <- spec[c_idx, , drop = FALSE]
  rv <- src_snap$raw[[suffix]][[plot]][suffix, fld, drop = TRUE]
  vpro_validate_merge_cell_value(suffix, c_row, rv, plot = plot)
  param_val <- vpro_pg_param_for_spec(c_row, rv)
  upd_sql <- paste0(
    "UPDATE becmaster.",
    vpro_quote_ident(pg_tbl),
    " SET ",
    vpro_quote_ident(fld),
    " = $1::",
    tolower(c_row$pg_type[[1L]]),
    " WHERE ",
    vpro_quote_ident(key_col),
    " = $2"
  )
  aff <- DBI::dbExecute(conn, upd_sql, params = list(param_val, plot))
  if (!identical(as.integer(aff), 1L)) {
    cli::cli_abort(
      "Merge update on {suffix}.{fld} for plot {.val {plot}} matched {aff} rows (expected 1).",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  .vpro_merge_record_audit(state, plot, suffix, fld, item$target_val[[1L]], item$source_val[[1L]], NA_real_)
  TRUE
}

.vpro_merge_apply_child_wildcard <- function(conn, state, src_snap, tgt_snap, spec_cache, plot, item) {
  suffix <- item$table[[1L]]
  pg_tbl <- .vpro_merge_pg_tbl_map[[suffix]]
  spec <- spec_cache[[suffix]]
  rk <- item$key[[1L]]

  if (!is.na(item$source_val[[1L]]) && is.na(item$target_val[[1L]])) {
    .vpro_merge_insert_child_row(conn, state, src_snap, spec_cache, suffix, plot, rk)
    return(TRUE)
  }
  if (is.na(item$source_val[[1L]]) && !is.na(item$target_val[[1L]])) {
    t_raw_row <- tgt_snap$raw[[suffix]][[plot]][rk, , drop = FALSE]
    t_comp_row <- tgt_snap$comp[[suffix]][[plot]][rk, , drop = FALSE]
    tgt_id <- t_raw_row[["ID"]][[1L]]
    if (is.na(tgt_id)) {
      cli::cli_abort(
        "Target {suffix} row in plot {.val {plot}} lacks an integer ID.",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
    vpro_reserve_master_child_id(conn, pg_tbl, tgt_id)
    state$reserved_deleted_ids <- c(state$reserved_deleted_ids, as.double(tgt_id))

    del_sql <- paste0(
      "DELETE FROM becmaster.",
      vpro_quote_ident(pg_tbl),
      ' WHERE "PlotNumber" = $1 AND "ID" = $2::bigint'
    )
    aff <- DBI::dbExecute(conn, del_sql, params = list(plot, sprintf("%.0f", tgt_id)))
    if (!identical(as.integer(aff), 1L)) {
      cli::cli_abort(
        "Child delete on {suffix} (plot {.val {plot}}, ID {sprintf('%.0f', tgt_id)}) matched {aff} rows.",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
    for (ci in seq_len(nrow(spec))) {
      cn <- spec$name[[ci]]
      if (cn %in% c("PlotNumber", "ID")) {
        next
      }
      old_v <- t_comp_row[[cn]][[1L]]
      if (is.na(old_v) || (identical(cn, "Flag") && identical(old_v, "0"))) {
        next
      }
      .vpro_merge_record_audit(state, plot, suffix, cn, old_v, NA_character_, tgt_id)
    }
    return(TRUE)
  }
  FALSE
}

.vpro_merge_apply_child_field <- function(conn, state, src_snap, tgt_snap, spec_cache, plot, item, th_env) {
  suffix <- item$table[[1L]]
  pg_tbl <- .vpro_merge_pg_tbl_map[[suffix]]
  spec <- spec_cache[[suffix]]
  fld <- item$field[[1L]]
  full_key <- item$key[[1L]]
  suffix_dot <- paste0(".", fld)

  if (!endsWith(full_key, suffix_dot) || nchar(full_key) <= nchar(suffix_dot)) {
    cli::cli_abort(
      "Malformed child conflict key {.val {full_key}}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  rk <- substr(full_key, 1L, nchar(full_key) - nchar(suffix_dot))

  c_idx <- match(fld, spec$name)
  if (is.na(c_idx)) {
    cli::cli_abort(
      "Unknown child column {suffix}.{fld}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  c_row <- spec[c_idx, , drop = FALSE]
  rv <- src_snap$raw[[suffix]][[plot]][rk, fld, drop = TRUE]
  vpro_validate_merge_cell_value(suffix, c_row, rv, plot = plot)
  param_val <- vpro_pg_param_for_spec(c_row, rv)

  tgt_id <- tgt_snap$raw[[suffix]][[plot]][rk, "ID", drop = TRUE]
  if (is.na(tgt_id)) {
    cli::cli_abort(
      "Target {suffix} row in plot {.val {plot}} lacks an integer ID.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  upd_sql <- paste0(
    "UPDATE becmaster.",
    vpro_quote_ident(pg_tbl),
    " SET ",
    vpro_quote_ident(fld),
    " = $1::",
    tolower(c_row$pg_type[[1L]]),
    ' WHERE "PlotNumber" = $2 AND "ID" = $3::bigint'
  )
  aff <- DBI::dbExecute(conn, upd_sql, params = list(param_val, plot, sprintf("%.0f", tgt_id)))
  if (!identical(as.integer(aff), 1L)) {
    cli::cli_abort(
      "Child update on {suffix}.{fld} (plot {.val {plot}}, ID {sprintf('%.0f', tgt_id)}) matched {aff} rows.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  .vpro_merge_record_audit(state, plot, suffix, fld, item$target_val[[1L]], item$source_val[[1L]], tgt_id)

  if (suffix %in% c("Humus", "Mineral")) {
    th_key <- paste0(suffix, "::", plot, "::", sprintf("%.0f", tgt_id))
    th_env$items[[th_key]] <- list(suffix = suffix, plot = plot, id = tgt_id)
  }
  TRUE
}

.vpro_merge_apply_plot_items <- function(
  conn,
  state,
  src_snap,
  tgt_snap,
  spec_cache,
  plot,
  p_items,
  field_res,
  plot_res,
  default_resolution
) {
  plot_modified <- FALSE
  th_env <- new.env(parent = emptyenv())
  th_env$items <- list()

  for (ii in seq_len(nrow(p_items))) {
    item <- p_items[ii, , drop = FALSE]
    choice <- .vpro_merge_resolve_choice(item, field_res, plot_res, default_resolution)
    if (!identical(choice, "accept_source")) {
      next
    }
    suffix <- item$table[[1L]]
    fld <- item$field[[1L]]

    did_mod <- if (suffix %in% c("Env", "Admin")) {
      .vpro_merge_apply_parent_item(conn, state, src_snap, spec_cache, plot, item)
    } else if (identical(fld, "*")) {
      .vpro_merge_apply_child_wildcard(conn, state, src_snap, tgt_snap, spec_cache, plot, item)
    } else {
      .vpro_merge_apply_child_field(conn, state, src_snap, tgt_snap, spec_cache, plot, item, th_env)
    }
    plot_modified <- plot_modified || did_mod
  }

  for (th in th_env$items) {
    hz_df <- DBI::dbGetQuery(
      conn,
      paste0(
        'SELECT "Horizon", "UpperDepth", "LowerDepth" FROM becmaster.',
        vpro_quote_ident(.vpro_merge_pg_tbl_map[[th$suffix]]),
        ' WHERE "PlotNumber" = $1 AND "ID" = $2::bigint'
      ),
      params = list(th$plot, sprintf("%.0f", th$id))
    )
    if (nrow(hz_df) >= 1L) {
      vpro_validate_lmh25_merge_horizon(
        suffix = th$suffix,
        horizon = hz_df$Horizon[[1L]],
        upper_depth = hz_df$UpperDepth[[1L]],
        lower_depth = hz_df$LowerDepth[[1L]],
        plot = th$plot
      )
    }
  }

  plot_modified
}
