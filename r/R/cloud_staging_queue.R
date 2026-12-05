# PostgreSQL & Cloud HTTPS BECMaster Staging Queue Listing & Rejection -------

.vpro_cloud_staging_summary_list_to_df <- function(items) {
  if (is.null(items) || length(items) == 0L) {
    return(data.frame(stringsAsFactors = FALSE))
  }
  get_c <- function(it, k) vpro_auth_scalar_chr(it[[k]], NA_character_)
  get_i <- function(it, k) {
    v <- it[[k]]
    if (is.null(v) || length(v) == 0L || is.na(v[[1L]])) NA_integer_ else suppressWarnings(as.integer(v[[1L]]))
  }
  get_l <- function(it, k) {
    v <- it[[k]]
    if (is.null(v) || length(v) == 0L || is.na(v[[1L]])) NA else isTRUE(vpro_access_to_logical(v[[1L]]))
  }
  data.frame(
    submission_id = vapply(items, get_c, character(1L), "submissionId"),
    project_name = vapply(items, get_c, character(1L), "projectName"),
    project_id = vapply(items, get_c, character(1L), "projectId"),
    submitted_by = vapply(items, get_c, character(1L), "submittedBy"),
    db_role = vapply(items, get_c, character(1L), "dbRole"),
    submitted_at = vapply(items, get_c, character(1L), "submittedAt"),
    status = vapply(items, get_c, character(1L), "status"),
    plot_count = vapply(items, get_i, integer(1L), "plotCount"),
    veg_row_count = vapply(items, get_i, integer(1L), "vegRowCount"),
    source_db_sha256 = vapply(items, get_c, character(1L), "sourceDbSha256"),
    compliance_passed = vapply(items, get_l, logical(1L), "compliancePassed"),
    user_species_count = vapply(items, get_i, integer(1L), "userSpeciesCount"),
    lump_row_count = vapply(items, get_i, integer(1L), "lumpRowCount"),
    su_row_count = vapply(items, get_i, integer(1L), "suRowCount"),
    submitter_notes = vapply(items, get_c, character(1L), "submitterNotes"),
    base_snapshot_tag = vapply(items, get_c, character(1L), "baseSnapshotTag"),
    reviewer_notes = vapply(items, get_c, character(1L), "reviewerNotes"),
    reviewed_by = vapply(items, get_c, character(1L), "reviewedBy"),
    reviewed_at = vapply(items, get_c, character(1L), "reviewedAt"),
    merged_tx_id = vapply(items, get_c, character(1L), "mergedTxId"),
    stringsAsFactors = FALSE
  )
}

vpro_format_staging_queue_df <- function(df) {
  .vpro_register_sync_s3()
  n <- nrow(df)
  chr_col <- function(nm) {
    if (nm %in% names(df)) as.character(df[[nm]]) else rep(NA_character_, n)
  }
  int_col <- function(nm) {
    if (nm %in% names(df)) suppressWarnings(as.integer(as.character(df[[nm]]))) else rep(NA_integer_, n)
  }
  lgl_col <- function(nm) {
    if (nm %in% names(df)) vpro_access_to_logical(df[[nm]]) else rep(NA, n)
  }

  tbl <- tibble::tibble(
    submission_id = chr_col("submission_id"),
    project_name = chr_col("project_name"),
    project_id = chr_col("project_id"),
    submitted_by = chr_col("submitted_by"),
    db_role = chr_col("db_role"),
    submitted_at = chr_col("submitted_at"),
    status = chr_col("status"),
    plot_count = int_col("plot_count"),
    veg_row_count = int_col("veg_row_count"),
    source_db_sha256 = chr_col("source_db_sha256"),
    compliance_passed = lgl_col("compliance_passed"),
    user_species_count = int_col("user_species_count"),
    lump_row_count = int_col("lump_row_count"),
    su_row_count = int_col("su_row_count"),
    submitter_notes = chr_col("submitter_notes"),
    base_snapshot_tag = chr_col("base_snapshot_tag"),
    reviewer_notes = chr_col("reviewer_notes"),
    reviewed_by = chr_col("reviewed_by"),
    reviewed_at = chr_col("reviewed_at"),
    merged_tx_id = chr_col("merged_tx_id")
  )
  structure(tbl, class = c("vpro_staging_queue", "tbl_df", "tbl", "data.frame"))
}

.vpro_staging_summary_select_sql <- paste(
  "SELECT",
  "  submission_id::text AS submission_id,",
  "  project_name,",
  "  project_id,",
  "  submitted_by,",
  "  db_role,",
  "  to_char(submitted_at AT TIME ZONE 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS\"Z\"') AS submitted_at,",
  "  status,",
  "  plot_count,",
  "  veg_row_count,",
  "  source_db_sha256,",
  "  compliance_passed,",
  "  COALESCE((user_species_manifest->>'rowCount')::int, 0) AS user_species_count,",
  "  COALESCE(jsonb_array_length(lump_rows), 0) AS lump_row_count,",
  "  COALESCE(jsonb_array_length(su_rows), 0) AS su_row_count,",
  "  submitter_notes,",
  "  base_snapshot_tag,",
  "  reviewer_notes,",
  "  reviewed_by,",
  "  CASE WHEN reviewed_at IS NULL THEN NULL",
  "       ELSE to_char(reviewed_at AT TIME ZONE 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS\"Z\"') END AS reviewed_at,",
  "  merged_tx_id::text AS merged_tx_id",
  "FROM staging.submissions"
)

#' List submissions in the PostgreSQL `staging.submissions` queue
#'
#' Queries contributor staging submissions ordered newest-first (`submitted_at DESC`)
#' with optional parameterized status and submitter filters.
#'
#' @param pg A `vpro_pg_conn` handle from [vpro_master_connect()].
#' @param status Queue status filter: `"pending"` (default), `"approved"`,
#'   `"rejected"`, `"merged"`, or `NULL` / `"all"` to return all statuses.
#' @param submitted_by Optional submitter name filter (`submitted_by = $n`).
#' @param limit Positive integer maximum rows to return (default `100L`).
#' @return A tibble of class `vpro_staging_queue` summarizing matching
#'   submissions.
#' @export
vpro_staging_list <- function(
  pg,
  status = "pending",
  submitted_by = NULL,
  limit = 100L
) {
  vpro_assert_pg_conn(pg, require_custodian = FALSE)
  .vpro_register_sync_s3()
  limit_int <- vpro_pg_validate_limit(limit, allow_null = FALSE)

  clauses <- character(0L)
  param_state <- new.env(parent = emptyenv())
  param_state$params <- list()
  next_param <- function(val) {
    param_state$params[[length(param_state$params) + 1L]] <- val
    paste0("$", length(param_state$params))
  }

  status_query <- NULL
  if (!is.null(status)) {
    if (!is.character(status) || length(status) != 1L || is.na(status)) {
      cli::cli_abort(
        "{.arg status} must be {.code NULL}, {.val all}, or one of {.val pending}, {.val approved}, {.val rejected}, {.val merged}.",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
    st_clean <- tolower(trimws(status))
    if (nzchar(st_clean) && !identical(st_clean, "all")) {
      valid_st <- c("pending", "approved", "rejected", "merged")
      if (!(st_clean %in% valid_st)) {
        cli::cli_abort(
          "{.arg status} must be {.code NULL}, {.val all}, or one of {.or {.val {valid_st}}}.",
          class = c("vpro_error_cloud", "vpro_error")
        )
      }
      status_query <- st_clean
      clauses <- c(clauses, paste0("status = ", next_param(st_clean)))
    }
  }

  sub_by_clean <- vpro_validate_optional_scalar_chr(submitted_by, "submitted_by")
  if (!is.na(sub_by_clean)) {
    clauses <- c(clauses, paste0("submitted_by = ", next_param(sub_by_clean)))
  }

  if (vpro_is_cloud_conn(pg)) {
    resp <- vpro_cloud_request_auth(
      pg = pg,
      method = "GET",
      path = "/api/cloud/v1/staging/submissions",
      query = list(
        status = status_query,
        submittedBy = if (is.na(sub_by_clean)) NULL else sub_by_clean,
        limit = limit_int
      ),
      action = "List cloud staging submissions",
      simplify_vector = FALSE
    )
    subs <- if (is.list(resp$submissions)) resp$submissions else list()
    return(vpro_format_staging_queue_df(.vpro_cloud_staging_summary_list_to_df(subs)))
  }

  lim_p <- next_param(limit_int)
  where_sql <- if (length(clauses) > 0L) paste0(" WHERE ", paste(clauses, collapse = " AND ")) else ""
  sql <- paste0(
    .vpro_staging_summary_select_sql,
    where_sql,
    " ORDER BY submitted_at DESC LIMIT ",
    lim_p
  )

  df <- vpro_pg_query(pg, sql, params = param_state$params, action = "list staging.submissions")
  vpro_format_staging_queue_df(df)
}

#' Print a `vpro_staging_queue` submission queue tibble
#'
#' @param x A `vpro_staging_queue` object returned by [vpro_staging_list()].
#' @param ... Additional arguments passed to the underlying tibble `print()`
#'   method.
#' @return `x`, invisibly.
#' @export
print.vpro_staging_queue <- function(x, ...) {
  n <- nrow(x)
  if (n == 0L) {
    cli::cli_h3("vpro_staging_queue (0 submissions)")
  } else {
    counts <- table(x$status)
    parts <- paste0(names(counts), "=", as.integer(counts))
    summary_str <- paste(parts, collapse = ", ")
    cli::cli_h3(paste0("vpro_staging_queue ({n} submission{?s}: ", .vpro_cli_escape(summary_str), ")"))
  }
  NextMethod()
  invisible(x)
}

# Custodian Queue Review & Rejection -------------------------------------------

#' Reject a pending staging submission with custodian review notes
#'
#' Marks a `"pending"` submission in `staging.submissions` as `"rejected"`,
#' recording `reviewer_notes`, `reviewed_by`, and `reviewed_at`.
#'
#' @param pg A custodian `vpro_pg_conn` connection (`role == "custodian"`) from
#'   [vpro_master_connect()].
#' @param submission_id Pending staging submission ID string.
#' @param reviewer_notes Non-empty character string explaining why the
#'   submission was rejected.
#' @param actor Optional custodian reviewer name (defaults to PostgreSQL
#'   `current_user`).
#' @return A 1-row `vpro_staging_queue` tibble containing the updated submission
#'   record.
#' @export
vpro_staging_reject <- function(pg, submission_id, reviewer_notes, actor = NULL) {
  is_cloud <- vpro_is_cloud_conn(pg)
  vpro_assert_pg_conn(pg, require_custodian = !is_cloud)
  .vpro_register_sync_s3()
  sub_id <- vpro_validate_uuid_arg(submission_id, "submission_id")

  if (!is.character(reviewer_notes) || length(reviewer_notes) != 1L || is.na(reviewer_notes) || !nzchar(trimws(reviewer_notes))) {
    cli::cli_abort(
      "{.arg reviewer_notes} must be a single non-empty character string.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  notes_clean <- trimws(reviewer_notes)
  actor_clean <- vpro_validate_optional_scalar_chr(actor, "actor")

  if (is_cloud) {
    if (identical(pg$role, "viewer")) {
      cli::cli_abort(
        "Read-only {.val viewer} accounts cannot reject staging submissions.",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
    payload <- list(reviewerNotes = notes_clean)
    if (!is.na(actor_clean)) {
      payload$actor <- actor_clean
    }
    resp <- vpro_cloud_request_auth(
      pg = pg,
      method = "POST",
      path = paste0("/api/cloud/v1/staging/submissions/", sub_id, "/reject"),
      body = payload,
      action = "Reject cloud staging submission",
      simplify_vector = FALSE
    )
    return(vpro_format_staging_queue_df(.vpro_cloud_staging_summary_list_to_df(list(resp))))
  }

  actor_param <- if (is.na(actor_clean)) "" else actor_clean

  aff <- vpro_pg_execute(
    pg,
    paste(
      "UPDATE staging.submissions",
      "SET status = 'rejected',",
      "    reviewer_notes = $2,",
      "    reviewed_by = COALESCE(NULLIF($3, ''), current_user),",
      "    reviewed_at = now()",
      "WHERE submission_id = $1::uuid AND status = 'pending'"
    ),
    params = list(sub_id, notes_clean, actor_param),
    action = "reject staging submission"
  )
  if (identical(as.integer(aff), 0L)) {
    cli::cli_abort(
      "Staging submission {.val {sub_id}} is not in {.val pending} status or does not exist.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  row_df <- vpro_pg_query(
    pg,
    paste0(.vpro_staging_summary_select_sql, " WHERE submission_id = $1::uuid"),
    params = list(sub_id),
    action = "fetch rejected staging submission"
  )
  vpro_format_staging_queue_df(row_df)
}
