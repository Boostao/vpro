# Conflict-Checked Custodian 3-Way Merge Execution ---------------------------

.vpro_merge_sync_metadata <- function(conn, state, sub_id, meta_spec) {
  meta_csv <- paste(vapply(meta_spec$name, vpro_quote_ident, character(1L)), collapse = ", ")
  new_meta <- DBI::dbGetQuery(
    conn,
    paste0(
      "SELECT ",
      meta_csv,
      " FROM staging.metadata AS s ",
      "WHERE s.submission_id = $1::uuid ",
      '  AND s."ProjectID" IS NOT NULL AND s."ProjectID" <> \'\' ',
      '  AND NOT EXISTS (SELECT 1 FROM becmaster.metadata AS m WHERE m."ProjectID" = s."ProjectID")'
    ),
    params = list(sub_id)
  )
  if (nrow(new_meta) == 0L) {
    return(invisible(NULL))
  }

  m_placeholders <- paste0("$", seq_len(nrow(meta_spec)), "::", tolower(meta_spec$pg_type))
  ins_meta_sql <- paste0(
    "INSERT INTO becmaster.metadata (",
    meta_csv,
    ") VALUES (",
    paste(m_placeholders, collapse = ", "),
    ') ON CONFLICT ("ProjectID") DO NOTHING'
  )
  for (mi in seq_len(nrow(new_meta))) {
    new_m_id <- vpro_allocate_master_child_id(conn, "metadata")
    m_params <- vector("list", nrow(meta_spec))
    for (ci in seq_len(nrow(meta_spec))) {
      c_row <- meta_spec[ci, , drop = FALSE]
      cn <- c_row$name[[1L]]
      if (identical(cn, "ID")) {
        m_params[[ci]] <- vpro_pg_param_for_spec(c_row, new_m_id)
      } else {
        m_params[[ci]] <- vpro_pg_param_for_spec(c_row, new_meta[[cn]][[mi]])
      }
    }
    m_aff <- DBI::dbExecute(conn, ins_meta_sql, params = m_params)
    if (identical(as.integer(m_aff), 1L)) {
      .vpro_merge_record_audit(
        state,
        "",
        "Metadata",
        "ProjectID",
        NA_character_,
        as.character(new_meta$ProjectID[[mi]]),
        new_m_id
      )
    }
  }
  invisible(NULL)
}

.vpro_merge_append_audit_chain <- function(conn, state, actor_eff, now_edit_str, merge_tx_id) {
  tail_df <- DBI::dbGetQuery(
    conn,
    "SELECT row_hash FROM becmaster.audit ORDER BY audit_seq DESC LIMIT 1"
  )
  prev_hash <- if (nrow(tail_df) >= 1L && !is.na(tail_df$row_hash[[1L]]) && nzchar(trimws(tail_df$row_hash[[1L]]))) {
    tolower(trimws(as.character(tail_df$row_hash[[1L]])))
  } else {
    .vpro_genesis_audit_hash
  }

  n_aud <- length(state$aud_plot)
  if (n_aud == 0L) {
    return(list(prev_hash = prev_hash, n_aud = 0L))
  }

  prev_vec <- character(n_aud)
  hash_vec <- character(n_aud)
  for (ai in seq_len(n_aud)) {
    aid <- state$aud_id[[ai]]
    id_cell <- if (is.na(aid)) {
      NA_integer_
    } else if (abs(aid) <= .Machine$integer.max) {
      as.integer(aid)
    } else {
      sprintf("%.0f", aid)
    }
    vp08_vals <- list(
      "BECMaster",
      actor_eff,
      state$aud_plot[[ai]],
      state$aud_tbl[[ai]],
      state$aud_fld[[ai]],
      now_edit_str,
      state$aud_before[[ai]],
      state$aud_after[[ai]],
      0L,
      0L,
      id_cell
    )
    r_hash <- vpro_compute_audit_row_hash(prev_hash, merge_tx_id, vp08_vals)
    prev_vec[[ai]] <- prev_hash
    hash_vec[[ai]] <- r_hash
    prev_hash <- r_hash
  }

  aud_id <- state$aud_id
  id_col_out <- if (all(is.na(aud_id) | abs(aud_id) <= .Machine$integer.max)) {
    out_i <- rep(NA_integer_, n_aud)
    ok_i <- !is.na(aud_id)
    if (any(ok_i)) {
      out_i[ok_i] <- as.integer(aud_id[ok_i])
    }
    out_i
  } else {
    out_c <- rep(NA_character_, n_aud)
    ok_c <- !is.na(aud_id)
    if (any(ok_c)) {
      out_c[ok_c] <- sprintf("%.0f", aud_id[ok_c])
    }
    out_c
  }

  audit_df <- data.frame(
    Project = rep("BECMaster", n_aud),
    User = rep(actor_eff, n_aud),
    PlotNumber = state$aud_plot,
    Table = state$aud_tbl,
    EditField = state$aud_fld,
    EditWhen = rep(now_edit_str, n_aud),
    BeforeEdit = state$aud_before,
    AfterEdit = state$aud_after,
    Restore = rep(0L, n_aud),
    Flag = rep(0L, n_aud),
    ID = id_col_out,
    merge_tx_id = rep(merge_tx_id, n_aud),
    prev_hash = prev_vec,
    row_hash = hash_vec,
    stringsAsFactors = FALSE
  )
  rownames(audit_df) <- NULL
  DBI::dbAppendTable(
    conn,
    DBI::Id(schema = "becmaster", table = "audit"),
    audit_df
  )

  list(prev_hash = prev_hash, n_aud = n_aud)
}

.vpro_merge_finalize_ledger <- function(
  conn,
  state,
  preview,
  merge_tx_id,
  sub_id,
  actor_eff,
  now_iso_str,
  src_sha,
  rev_notes_clean,
  prev_hash,
  n_aud
) {
  summary_json <- as.character(jsonlite::toJSON(
    list(
      sourceProject = preview$source_project,
      previewDigest = preview$preview_digest,
      addedPlots = as.integer(state$added_plots),
      updatedPlots = as.integer(state$updated_plots),
      skippedPlots = as.integer(state$skipped_plots),
      auditRowsWritten = as.integer(n_aud),
      allocatedChildIds = as.integer(length(state$allocated_ids)),
      reservedDeletedIds = as.integer(length(state$reserved_deleted_ids)),
      tailAuditHash = prev_hash
    ),
    auto_unbox = TRUE
  ))

  DBI::dbExecute(
    conn,
    paste(
      "INSERT INTO becmaster.merge_ledger (",
      "  merge_tx_id, submission_id, actor, merged_at, source_sha256,",
      "  added_plots, updated_plots, summary_json",
      ") VALUES (",
      "  $1::uuid, $2::uuid, $3, $4::timestamptz, $5,",
      "  $6::int, $7::int, $8::jsonb",
      ")"
    ),
    params = list(
      merge_tx_id,
      sub_id,
      actor_eff,
      now_iso_str,
      src_sha,
      as.integer(state$added_plots),
      as.integer(state$updated_plots),
      summary_json
    )
  )

  DBI::dbExecute(
    conn,
    paste(
      "UPDATE staging.submissions",
      "SET status = 'merged',",
      "    reviewed_by = $2,",
      "    reviewed_at = $3::timestamptz,",
      "    reviewer_notes = COALESCE($4::text, reviewer_notes),",
      "    merged_tx_id = $5::uuid",
      "WHERE submission_id = $1::uuid"
    ),
    params = list(sub_id, actor_eff, now_iso_str, rev_notes_clean, merge_tx_id)
  )
}

.vpro_staging_merge_cloud <- function(
  pg,
  sub_id,
  default_resolution,
  plot_res,
  field_res,
  expected_clean,
  rev_notes_clean,
  actor_clean,
  base_info = NULL
) {
  req_obj <- list(
    submissionId = sub_id,
    defaultConflictResolution = default_resolution
  )
  if (!is.na(expected_clean)) req_obj$expectedPreviewDigest <- expected_clean
  if (length(plot_res) > 0L) req_obj$plotResolutions <- as.list(plot_res)
  if (length(field_res) > 0L) req_obj$fieldResolutions <- as.list(field_res)
  if (!is.na(rev_notes_clean)) req_obj$reviewerNotes <- rev_notes_clean
  if (!is.na(actor_clean)) req_obj$actor <- actor_clean
  if (!is.null(base_info)) req_obj$baseProject <- base_info$project

  path <- paste0("/api/cloud/v1/staging/submissions/", sub_id, "/merge")
  if (is.null(base_info)) {
    resp <- vpro_cloud_request_auth(
      pg = pg,
      method = "POST",
      path = path,
      body = req_obj,
      timeout = max(120, if (!is.null(pg$timeout)) pg$timeout else 120),
      action = "Execute cloud staging-to-BECMaster merge",
      simplify_vector = TRUE
    )
  } else {
    snap <- vpro_create_wal_consistent_snapshot(base_info$path)
    on.exit(snap$cleanup(), add = TRUE)
    tmp_gz <- tempfile(pattern = "vpro-merge-base-", fileext = ".db.gz")
    on.exit(unlink(tmp_gz, force = TRUE), add = TRUE)
    vpro_gzip_file_to(snap$path, tmp_gz)
    meta_json <- as.character(jsonlite::toJSON(req_obj, auto_unbox = TRUE, null = "null"))
    resp <- vpro_cloud_request_auth(
      pg = pg,
      method = "POST",
      path = path,
      multipart = list(
        meta = list(value = meta_json, type = "application/json"),
        baseDatabase = list(
          path = tmp_gz,
          type = "application/gzip",
          filename = paste0(base_info$project, ".db.gz")
        )
      ),
      timeout = max(120, if (!is.null(pg$timeout)) pg$timeout else 120),
      action = "Execute cloud staging-to-BECMaster merge",
      simplify_vector = TRUE
    )
  }

  norm_ids <- function(v) {
    if (is.null(v) || length(v) == 0L) {
      return(integer(0L))
    }
    nums <- suppressWarnings(as.double(unlist(v, use.names = FALSE)))
    nums <- sort(nums[!is.na(nums) & is.finite(nums)])
    if (length(nums) == 0L) {
      return(integer(0L))
    }
    if (all(abs(nums) <= .Machine$integer.max)) as.integer(nums) else nums
  }
  int_or0 <- function(v) {
    if (is.null(v) || length(v) == 0L || is.na(v[[1L]])) 0L else as.integer(v[[1L]])
  }

  list(
    merge_tx_id = vpro_auth_scalar_chr(resp$mergeTxId, NA_character_),
    submission_id = vpro_auth_scalar_chr(resp$submissionId, sub_id),
    source_project = vpro_auth_scalar_chr(resp$sourceProject, ""),
    added_plots = int_or0(resp$addedPlots),
    updated_plots = int_or0(resp$updatedPlots),
    skipped_plots = int_or0(resp$skippedPlots),
    allocated_child_ids = norm_ids(resp$allocatedChildIds),
    reserved_deleted_ids = norm_ids(resp$reservedDeletedIds),
    audit_rows_written = int_or0(resp$auditRowsWritten),
    tail_audit_hash = vpro_auth_scalar_chr(resp$tailAuditHash, .vpro_genesis_audit_hash),
    merged_at = vpro_auth_scalar_chr(resp$mergedAt, format(Sys.time(), "%Y-%m-%dT%H:%M:%SZ", tz = "UTC"))
  )
}

#' Execute a conflict-checked custodian merge from `staging` into `BECMaster`
#'
#' Locks the pending `staging.submissions` record inside a single
#' conflict-checked database transaction, re-verifies the 3-way merge preview
#' (enforcing `expected_digest` when supplied), resolves every plot and
#' field/row change using VPro Desktop custodial precedence (`field_resolutions`
#' -> custodian-protected `keep_target` guard -> `plot_resolutions` ->
#' `FastForward`/`TargetModifiedOnly` item defaults -> `default_resolution`),
#' validates text length limits, cover bounds (`0` to under `100%`), and
#' `LMH25 (2023)` soil horizon depth signs, allocates non-reused child `ID`s
#' via `becmaster.child_identity_watermark` + `becmaster.child_identity`,
#' appends SHA-256 hash-chained rows to `becmaster.audit` (verifiable via
#' `vpro_master_audit(pg, verify_chain = TRUE)`), and records provenance in
#' `becmaster.merge_ledger` and `staging.submissions`.
#'
#' @param pg A custodian `vpro_pg_conn` connection (`role == "custodian"`) from
#'   [vpro_master_connect()].
#' @param submission_id Pending staging submission ID string.
#' @param default_resolution Fallback resolution for unresolved `Conflict` items:
#'   `"keep_target"` (default) or `"accept_source"`.
#' @param plot_resolutions Optional named character vector (`PlotNumber ->
#'   "keep_target" | "accept_source"`). Note: custodian-protected `Admin` fields
#'   (`BECSiteUnit`, `BEC_Use`, `GIS_BGC`) still default to `"keep_target"`
#'   unless explicitly listed in `field_resolutions`.
#' @param field_resolutions Optional named character vector (`conflict_id ->
#'   "keep_target" | "accept_source"`).
#' @param expected_digest Optional 64-character SHA-256 `preview_digest` from
#'   [vpro_staging_diff()] for optimistic concurrency verification.
#' @param reviewer_notes Optional custodian review note stored on
#'   `staging.submissions`.
#' @param base_db Optional common ancestor `VP08` SQLite `.db` path or
#'   `vpro_workspace` handle matching [vpro_staging_diff()].
#' @param base_project Optional project prefix inside `base_db`.
#' @param actor Optional custodian actor name recorded in `becmaster.audit` and
#'   `becmaster.merge_ledger` (defaults to PostgreSQL `current_user`).
#' @return A named list with `merge_tx_id`, `submission_id`, `source_project`,
#'   `added_plots`, `updated_plots`, `skipped_plots`, `allocated_child_ids`,
#'   `reserved_deleted_ids`, `audit_rows_written`, `tail_audit_hash`, and
#'   `merged_at`.
#' @export
vpro_staging_merge <- function(
  pg,
  submission_id,
  default_resolution = c("keep_target", "accept_source"),
  plot_resolutions = NULL,
  field_resolutions = NULL,
  expected_digest = NULL,
  reviewer_notes = NULL,
  base_db = NULL,
  base_project = NULL,
  actor = NULL
) {
  vpro_assert_pg_conn(pg, require_custodian = TRUE)
  sub_id <- vpro_validate_uuid_arg(submission_id, "submission_id")
  default_resolution <- match.arg(default_resolution)
  plot_res <- vpro_validate_merge_resolution_vec(plot_resolutions, "plot_resolutions")
  field_res <- vpro_validate_merge_resolution_vec(field_resolutions, "field_resolutions")
  expected_clean <- vpro_validate_optional_scalar_chr(expected_digest, "expected_digest")
  rev_notes_clean <- vpro_validate_optional_scalar_chr(reviewer_notes, "reviewer_notes")
  actor_clean <- vpro_validate_optional_scalar_chr(actor, "actor")

  base_info <- vpro_resolve_sqlite_base_db(base_db, base_project)

  if (vpro_is_cloud_conn(pg)) {
    return(.vpro_staging_merge_cloud(
      pg = pg,
      sub_id = sub_id,
      default_resolution = default_resolution,
      plot_res = plot_res,
      field_res = field_res,
      expected_clean = expected_clean,
      rev_notes_clean = rev_notes_clean,
      actor_clean = actor_clean,
      base_info = base_info
    ))
  }

  preloaded_base <- vpro_load_sqlite_base_tables(base_info)

  spec_cache <- stats::setNames(
    lapply(c(.vpro_merge_table_suffixes, "Metadata", "Audit"), vpro_pg_vp08_specs),
    c(.vpro_merge_table_suffixes, "Metadata", "Audit")
  )

  vpro_pg_exec_safe(
    function() {
      tx_committed <- FALSE
      vpro_pg_begin_isolated_tx(pg$conn, "BEGIN ISOLATION LEVEL SERIALIZABLE", "vpro_staging_merge")
      on.exit(
        {
          if (!tx_committed && isTRUE(tryCatch(DBI::dbIsValid(pg$conn), error = function(e) FALSE))) {
            tryCatch(DBI::dbExecute(pg$conn, "ROLLBACK"), error = function(e) NULL)
          }
        },
        add = TRUE
      )

      locked <- .vpro_merge_lock_submission(pg$conn, sub_id, actor_clean)

      built <- vpro_build_pg_merge_preview_on_conn(
        conn = pg$conn,
        sub_id = sub_id,
        base_info = base_info,
        preloaded_base_tables = preloaded_base
      )
      preview <- built$preview
      snaps <- attr(preview, "snapshots", exact = TRUE)
      src_snap <- snaps$src
      tgt_snap <- snaps$tgt

      if (!is.na(expected_clean) && !identical(preview$preview_digest, tolower(expected_clean))) {
        cli::cli_abort(
          "Staging or BECMaster plots changed since preview (expected digest {.val {expected_clean}}, got {.val {preview$preview_digest}}); re-run {.fn vpro_staging_diff} before merging.",
          class = c("vpro_error_cloud", "vpro_error")
        )
      }

      merge_tx_id <- vpro_uuid_v4()
      state <- .vpro_merge_new_state()

      items_by_plot <- if (nrow(preview$items) > 0L) {
        split(preview$items, preview$items$PlotNumber)
      } else {
        list()
      }

      for (pi in seq_len(nrow(preview$plots))) {
        plot <- preview$plots$PlotNumber[[pi]]
        cat_p <- preview$plots$category[[pi]]

        if (cat_p %in% c("Identical", "TargetOnly")) {
          state$skipped_plots <- state$skipped_plots + 1L
          next
        }

        if (identical(cat_p, "Added")) {
          if ((plot %in% names(plot_res)) && identical(unname(plot_res[[plot]]), "keep_target")) {
            state$skipped_plots <- state$skipped_plots + 1L
            next
          }
          .vpro_merge_insert_whole_plot(pg$conn, state, src_snap, spec_cache, plot)
          state$added_plots <- state$added_plots + 1L
          next
        }

        p_items <- items_by_plot[[plot]]
        if (is.null(p_items) || nrow(p_items) == 0L) {
          state$skipped_plots <- state$skipped_plots + 1L
          next
        }

        if (nrow(p_items) == 1L && identical(p_items$key[[1L]], "Plot") && !(plot %in% tgt_snap$plots) && (plot %in% src_snap$plots)) {
          choice_one <- .vpro_merge_resolve_choice(p_items[1L, , drop = FALSE], field_res, plot_res, default_resolution)
          if (identical(choice_one, "accept_source")) {
            .vpro_merge_insert_whole_plot(pg$conn, state, src_snap, spec_cache, plot)
            state$added_plots <- state$added_plots + 1L
          } else {
            state$skipped_plots <- state$skipped_plots + 1L
          }
          next
        }

        plot_modified <- .vpro_merge_apply_plot_items(
          conn = pg$conn,
          state = state,
          src_snap = src_snap,
          tgt_snap = tgt_snap,
          spec_cache = spec_cache,
          plot = plot,
          p_items = p_items,
          field_res = field_res,
          plot_res = plot_res,
          default_resolution = default_resolution
        )
        if (plot_modified) {
          state$updated_plots <- state$updated_plots + 1L
        } else {
          state$skipped_plots <- state$skipped_plots + 1L
        }
      }

      if (state$added_plots > 0L || state$updated_plots > 0L) {
        .vpro_merge_sync_metadata(pg$conn, state, sub_id, spec_cache$Metadata)
      }

      aud_res <- .vpro_merge_append_audit_chain(
        conn = pg$conn,
        state = state,
        actor_eff = locked$actor_eff,
        now_edit_str = locked$now_edit_str,
        merge_tx_id = merge_tx_id
      )

      .vpro_merge_finalize_ledger(
        conn = pg$conn,
        state = state,
        preview = preview,
        merge_tx_id = merge_tx_id,
        sub_id = sub_id,
        actor_eff = locked$actor_eff,
        now_iso_str = locked$now_iso_str,
        src_sha = locked$src_sha,
        rev_notes_clean = rev_notes_clean,
        prev_hash = aud_res$prev_hash,
        n_aud = aud_res$n_aud
      )

      DBI::dbExecute(pg$conn, "COMMIT")
      tx_committed <- TRUE

      norm_id_vec <- function(v) {
        if (length(v) == 0L) {
          return(integer(0L))
        }
        v <- sort(v)
        if (all(abs(v) <= .Machine$integer.max)) as.integer(v) else v
      }

      list(
        merge_tx_id = merge_tx_id,
        submission_id = sub_id,
        source_project = preview$source_project,
        added_plots = as.integer(state$added_plots),
        updated_plots = as.integer(state$updated_plots),
        skipped_plots = as.integer(state$skipped_plots),
        allocated_child_ids = norm_id_vec(state$allocated_ids),
        reserved_deleted_ids = norm_id_vec(unique(state$reserved_deleted_ids)),
        audit_rows_written = as.integer(aud_res$n_aud),
        tail_audit_hash = aud_res$prev_hash,
        merged_at = locked$now_iso_str
      )
    },
    action = "execute custodian staging-to-BECMaster merge"
  )
}
