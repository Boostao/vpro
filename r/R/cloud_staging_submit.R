# PostgreSQL & Cloud HTTPS BECMaster Contributor Staging Submission ----------

.vpro_staging_submit_cloud <- function(
  pg,
  ws_snap,
  snap_path,
  source_db_sha256,
  submitter_clean,
  notes_clean,
  scope,
  base_tag_clean,
  custodian_override,
  compliance_passed,
  total_blocking,
  comp_summary,
  comp_payload,
  artifacts
) {
  tmp_gz <- tempfile(pattern = "vpro-staging-upload-", fileext = ".db.gz")
  on.exit(unlink(tmp_gz, force = TRUE), add = TRUE)
  vpro_gzip_file_to(snap_path, tmp_gz)

  meta_obj <- list(
    projectName = ws_snap$project,
    projectId = if (nzchar(artifacts$project_id)) artifacts$project_id else "",
    submittedBy = submitter_clean,
    custodianOverride = isTRUE(custodian_override),
    useActiveSu = identical(scope, "su"),
    scopedPlots = I(as.character(artifacts$scoped_plots)),
    compliance = list(
      passed = isTRUE(compliance_passed),
      blockingCount = as.integer(total_blocking),
      summary = comp_summary,
      report = comp_payload
    ),
    userSpeciesManifest = artifacts$user_manifest,
    lumpRows = artifacts$lump_records,
    suRows = artifacts$su_records
  )
  if (!is.na(notes_clean)) meta_obj$submitterNotes <- notes_clean
  if (!is.na(base_tag_clean)) meta_obj$baseSnapshotTag <- base_tag_clean

  meta_json <- as.character(jsonlite::toJSON(meta_obj, dataframe = "rows", auto_unbox = TRUE, null = "null"))
  resp <- vpro_cloud_request_auth(
    pg = pg,
    method = "POST",
    path = "/api/cloud/v1/staging/submissions",
    multipart = list(
      meta = list(value = meta_json, type = "application/json"),
      database = list(
        path = tmp_gz,
        type = "application/gzip",
        filename = paste0(ws_snap$project, ".db.gz")
      )
    ),
    accept_status = c(200L, 201L),
    timeout = max(120, if (!is.null(pg$timeout)) pg$timeout else 120),
    action = "Submit project to cloud staging"
  )

  list(
    submission_id = vpro_auth_scalar_chr(resp$submissionId, NA_character_),
    project_name = vpro_auth_scalar_chr(resp$projectName, ws_snap$project),
    project_id = vpro_auth_scalar_chr(resp$projectId, artifacts$project_id),
    submitted_by = vpro_auth_scalar_chr(resp$submittedBy, submitter_clean),
    db_role = vpro_auth_scalar_chr(resp$dbRole, as.character(pg$role)),
    status = vpro_auth_scalar_chr(resp$status, "pending"),
    plot_count = if (!is.null(resp$plotCount)) as.integer(resp$plotCount[[1L]]) else as.integer(nrow(artifacts$tables$env)),
    veg_row_count = if (!is.null(resp$vegRowCount)) as.integer(resp$vegRowCount[[1L]]) else as.integer(nrow(artifacts$tables$veg)),
    user_species_count = if (!is.null(resp$userSpeciesCount)) as.integer(resp$userSpeciesCount[[1L]]) else as.integer(artifacts$user_manifest$rowCount),
    source_db_sha256 = vpro_auth_scalar_chr(resp$sourceDbSha256, source_db_sha256),
    compliance_passed = if (!is.null(resp$compliancePassed)) isTRUE(resp$compliancePassed) else isTRUE(compliance_passed),
    submitted_at = vpro_auth_scalar_chr(resp$submittedAt, format(Sys.time(), "%Y-%m-%dT%H:%M:%SZ", tz = "UTC"))
  )
}

#' Submit a local `VP08` project to `BECMaster` staging
#'
#' Runs mandatory pre-flight standards, referential, `LMH25 (2023)` pedological,
#' text character-length (`PlotNumber <= 7`, `Species <= 8`, `Horizon <= 8`,
#' `Texture <= 4`, `Colour <= 14`, quality labels `<= 15`), and cover (`0` to
#' under `100%`) validation ([vpro_validate()] + [vpro_narrow_float32()]),
#' captures a point-in-time snapshot of the project, packages referenced
#' personal species from `VUser.db` (`USysUserSpp`) alongside active
#' `<Project>_Lump` and `*_SU` assignments, and uploads all eight `VP08` tables
#' into `staging.*` in one safe transaction.
#'
#' @param pg An active `vpro_pg_conn` connection from [vpro_master_connect()].
#' @param ws Either a `vpro_workspace` handle from [vpro_connect()] or a
#'   character project name / `.db` file path. The built-in `"Sample"` project
#'   is rejected.
#' @param submitter Non-empty character string identifying the submitting
#'   analyst or ecologist.
#' @param notes Optional character note for custodian review.
#' @param scope Plot submission scope: `"project"` (all valid plots with text
#'   `PlotNumber` keys in `<Project>_Env`) or `"su"` (restricted to plots in the
#'   active `*_SU` table).
#' @param base_snapshot_tag Optional `BECMaster` baseline snapshot tag from
#'   which the regional working copy was originally checked out.
#' @param custodian_override Logical; if `TRUE` on a `"custodian"` connection,
#'   permits staging upload when [vpro_validate()] reports blocking QA errors
#'   (recording `compliance_passed = FALSE` for custodial remediation).
#' @return A named list with `submission_id`, `project_name`, `project_id`,
#'   `submitted_by`, `db_role`, `status`, `plot_count`, `veg_row_count`,
#'   `user_species_count`, `source_db_sha256`, `compliance_passed`, and
#'   `submitted_at`.
#' @export
vpro_staging_submit <- function(
  pg,
  ws,
  submitter,
  notes = NULL,
  scope = c("project", "su"),
  base_snapshot_tag = NULL,
  custodian_override = FALSE
) {
  vpro_assert_pg_conn(pg, require_custodian = FALSE)
  scope <- match.arg(scope)
  custodian_override <- vpro_pg_validate_flag(custodian_override, "custodian_override")

  if (!is.character(submitter) || length(submitter) != 1L || is.na(submitter) || !nzchar(trimws(submitter))) {
    cli::cli_abort(
      "{.arg submitter} must be a single non-empty character string.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  submitter_clean <- trimws(submitter)
  notes_clean <- vpro_validate_optional_scalar_chr(notes, "notes")
  base_tag_clean <- vpro_validate_optional_scalar_chr(base_snapshot_tag, "base_snapshot_tag")

  ws <- if (inherits(ws, "vpro_workspace")) {
    ws
  } else if (is.character(ws) && length(ws) == 1L && !is.na(ws) && nzchar(trimws(ws))) {
    vpro_connect(ws)
  } else {
    cli::cli_abort(
      "{.arg ws} must be a {.cls vpro_workspace} handle or a single non-empty project name / SQLite path.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  vpro_assert_workspace(ws)

  if (identical(tolower(trimws(ws$project)), "sample")) {
    cli::cli_abort(
      "The built-in {.val Sample} project cannot be submitted to provincial {.code BECMaster} staging.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  if (
    identical(scope, "su") &&
      (is.null(ws$su) || !nzchar(trimws(ws$su)) || identical(tolower(trimws(ws$su)), "none"))
  ) {
    cli::cli_abort(
      "{.code scope = \"su\"} requires an active {.file *_SU} site-unit table on {.arg ws}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  snap <- vpro_create_wal_consistent_snapshot(ws$project_path)
  on.exit(snap$cleanup(), add = TRUE)
  snap_path <- snap$path
  source_db_sha256 <- tolower(trimws(unname(as.character(vpro_sha256_file(snap_path)))))

  ws_snap <- ws
  ws_snap$project_path <- snap_path
  if (identical(ws$lump_path, ws$project_path)) {
    ws_snap$lump_path <- snap_path
  }
  if (identical(ws$su_path, ws$project_path)) {
    ws_snap$su_path <- snap_path
  }

  val <- vpro_validate(ws_snap, scope = scope)

  scoped_filter_plots <- NULL
  if (identical(scope, "su")) {
    su_df <- vpro_site_units(ws_snap, exclude_modifiers = FALSE)
    scoped_filter_plots <- unique(as.character(su_df$PlotNumber))
  }

  dbc_bounds <- vpro_sqlite_ro(snap_path)
  bounds_res <- tryCatch(
    vpro_staging_preflight_bounds(dbc_bounds, ws_snap$project, scoped_plots = scoped_filter_plots),
    finally = DBI::dbDisconnect(dbc_bounds)
  )

  val_err_mask <- val$issues$severity == "error"
  n_val_errors <- as.integer(sum(val_err_mask))
  n_val_warnings <- as.integer(sum(val$issues$severity == "warning"))
  n_utf16_errors <- as.integer(bounds_res$n_utf16_errors)
  n_cover_errors <- as.integer(bounds_res$n_cover_errors)
  total_blocking <- n_val_errors + n_utf16_errors + n_cover_errors
  compliance_passed <- isTRUE(val$passed) && (n_utf16_errors == 0L) && (n_cover_errors == 0L)

  can_override <- isTRUE(custodian_override) && identical(pg$role, "custodian")
  if (!compliance_passed && !can_override) {
    cli::cli_abort(
      c(
        "Staging submission for project {.val {ws_snap$project}} blocked by pre-flight compliance gate ({total_blocking} blocking error{?s}).",
        "x" = "Standards/LMH25/orphan errors: {n_val_errors} (warnings: {n_val_warnings})",
        "x" = "Text length / encoding errors: {n_utf16_errors}",
        "x" = "Vegetation cover (0 to under 100%) errors: {n_cover_errors}",
        "i" = "Inspect violations with {.fn vpro_validate} and resolve errors before calling {.fn vpro_staging_submit}."
      ),
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  combined_issues <- rbind(val$issues, bounds_res$utf16_issues, bounds_res$cover_issues)
  comp_summary <- list(
    validationErrors = n_val_errors,
    validationWarnings = n_val_warnings,
    utf16Errors = n_utf16_errors,
    coverErrors = n_cover_errors,
    envCodeErrors = as.integer(nrow(val$env_codes)),
    unlistedSpecies = as.integer(sum(val$veg_codes$status == "unlisted")),
    synonymWarnings = as.integer(sum(val$veg_codes$status == "synonym")),
    orphanErrors = as.integer(sum(val$orphans$issue != "plot_without_veg")),
    duplicateLayerErrors = as.integer(sum(val$duplicates$same_layer_conflict)),
    lmh25Errors = as.integer(sum(val$lmh25$issues$severity == "error"))
  )
  comp_payload <- list(
    project = ws_snap$project,
    scope = scope,
    passed = compliance_passed,
    blockingCount = total_blocking,
    custodianOverride = isTRUE(!compliance_passed && can_override),
    summary = comp_summary,
    issues = if (nrow(combined_issues) > 500L) combined_issues[seq_len(500L), , drop = FALSE] else combined_issues
  )
  compliance_report_json <- as.character(
    jsonlite::toJSON(comp_payload, dataframe = "rows", auto_unbox = TRUE, null = "null")
  )

  artifacts <- vpro_extract_submission_artifacts(ws_snap, snap_path, scope = scope)

  if (vpro_is_cloud_conn(pg)) {
    return(.vpro_staging_submit_cloud(
      pg = pg,
      ws_snap = ws_snap,
      snap_path = snap_path,
      source_db_sha256 = source_db_sha256,
      submitter_clean = submitter_clean,
      notes_clean = notes_clean,
      scope = scope,
      base_tag_clean = base_tag_clean,
      custodian_override = custodian_override,
      compliance_passed = compliance_passed,
      total_blocking = total_blocking,
      comp_summary = comp_summary,
      comp_payload = comp_payload,
      artifacts = artifacts
    ))
  }

  manifest_json <- as.character(
    jsonlite::toJSON(artifacts$user_manifest, auto_unbox = TRUE, null = "null")
  )
  lump_json <- as.character(
    jsonlite::toJSON(artifacts$lump_records, auto_unbox = TRUE, null = "null")
  )
  su_json <- as.character(
    jsonlite::toJSON(artifacts$su_records, auto_unbox = TRUE, null = "null")
  )

  submission_id <- vpro_uuid_v4()
  plot_count <- as.integer(nrow(artifacts$tables$env))
  veg_row_count <- as.integer(nrow(artifacts$tables$veg))
  proj_id_param <- if (nzchar(artifacts$project_id)) artifacts$project_id else NA_character_

  tx_meta <- vpro_pg_exec_safe(
    function() {
      out_meta <- NULL
      DBI::dbWithTransaction(pg$conn, {
        role_df <- DBI::dbGetQuery(
          pg$conn,
          "SELECT current_user AS db_role, to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS\"Z\"') AS now_utc"
        )
        cur_role <- as.character(role_df$db_role[[1L]])
        now_utc <- as.character(role_df$now_utc[[1L]])

        DBI::dbExecute(
          pg$conn,
          paste(
            "INSERT INTO staging.submissions (",
            "  submission_id, project_name, project_id, submitted_by, db_role, submitted_at,",
            "  status, plot_count, veg_row_count, source_db_sha256, compliance_passed,",
            "  compliance_report, user_species_manifest, lump_rows, su_rows,",
            "  submitter_notes, base_snapshot_tag",
            ") VALUES (",
            "  $1::uuid, $2, $3::text, $4, $5, $6::timestamptz,",
            "  'pending', $7::int, $8::int, $9, $10::boolean,",
            "  $11::jsonb, $12::jsonb, $13::jsonb, $14::jsonb,",
            "  $15::text, $16::text",
            ")"
          ),
          params = list(
            submission_id,
            ws_snap$project,
            proj_id_param,
            submitter_clean,
            cur_role,
            now_utc,
            plot_count,
            veg_row_count,
            source_db_sha256,
            compliance_passed,
            compliance_report_json,
            manifest_json,
            lump_json,
            su_json,
            notes_clean,
            base_tag_clean
          )
        )

        for (pg_tbl in c("env", "admin", "veg", "humus", "mineral", "other", "metadata", "audit")) {
          df_t <- artifacts$tables[[pg_tbl]]
          if (nrow(df_t) == 0L) {
            next
          }
          df_sub <- cbind(
            data.frame(submission_id = rep(submission_id, nrow(df_t)), stringsAsFactors = FALSE),
            df_t
          )
          rownames(df_sub) <- NULL
          DBI::dbAppendTable(
            pg$conn,
            DBI::Id(schema = "staging", table = pg_tbl),
            df_sub
          )
        }

        out_meta <- list(db_role = cur_role, submitted_at = now_utc)
      })
      out_meta
    },
    action = "submit project to PostgreSQL staging"
  )

  list(
    submission_id = submission_id,
    project_name = ws_snap$project,
    project_id = artifacts$project_id,
    submitted_by = submitter_clean,
    db_role = tx_meta$db_role,
    status = "pending",
    plot_count = plot_count,
    veg_row_count = veg_row_count,
    user_species_count = as.integer(artifacts$user_manifest$rowCount),
    source_db_sha256 = source_db_sha256,
    compliance_passed = compliance_passed,
    submitted_at = tx_meta$submitted_at
  )
}
