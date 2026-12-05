# PostgreSQL & Cloud HTTPS BECMaster Standards VLists.db Synchronization -----

vpro_rebuild_vlists_from_standards <- function(pg, base_vlists_path, out_path, bec_version, taxonomy_version) {
  if (!file.copy(base_vlists_path, out_path, overwrite = TRUE)) {
    cli::cli_abort(
      "Failed to stage baseline {.file VLists.db} for relational standards rebuild.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  sq_con <- DBI::dbConnect(RSQLite::SQLite(), out_path)
  on.exit(if (DBI::dbIsValid(sq_con)) DBI::dbDisconnect(sq_con), add = TRUE)
  DBI::dbExecute(sq_con, "PRAGMA journal_mode = DELETE")
  DBI::dbExecute(sq_con, "PRAGMA synchronous = FULL")

  table_map <- list(
    list(pg = "usys_all_specs", sqlite = "USysAllSpecs"),
    list(pg = "usys_table_of_lists", sqlite = "USysTableOfLists"),
    list(pg = "master_site_unit_list", sqlite = "MasterSiteUnitList"),
    list(pg = "usys_zone_list", sqlite = "USysZoneList"),
    # Optional like Go contributor.go: Red/Blue status drives coordinate redaction.
    list(pg = "usys_spp_attributes", sqlite = "USysSppAttributes", optional = TRUE)
  )

  DBI::dbWithTransaction(sq_con, {
    for (item in table_map) {
      if (isTRUE(item$optional)) {
        has_pg <- tryCatch(
          {
            chk <- vpro_pg_query(
              pg,
              "SELECT to_regclass($1) IS NOT NULL AS ok",
              params = list(paste0("standards.", item$pg)),
              action = paste0("check standards.", item$pg)
            )
            nrow(chk) >= 1L && isTRUE(vpro_access_to_logical(chk$ok[[1L]]))
          },
          error = function(e) FALSE
        )
        if (!has_pg || !DBI::dbExistsTable(sq_con, item$sqlite)) next
      }
      spec <- vpro_pg_standards_specs(item$pg)
      col_names <- as.character(spec$name)
      quoted_cols <- paste(vapply(col_names, vpro_quote_ident, character(1)), collapse = ", ")
      df <- vpro_pg_query(
        pg,
        paste0("SELECT ", quoted_cols, " FROM standards.", vpro_quote_ident(item$pg), " ORDER BY row_seq"),
        params = NULL,
        action = paste0("sync standards.", item$pg)
      )
      df <- vpro_pg_canonicalize_to_sqlite(df, spec)
      bool_cols <- as.character(spec$name[
        (!is.na(spec$is_bool) & spec$is_bool) |
          (!is.na(spec$sqlite_type) & toupper(spec$sqlite_type) == "BOOLEAN")
      ])
      for (bc in intersect(bool_cols, names(df))) {
        df[[bc]] <- vpro_logical_to_access(df[[bc]])
      }
      DBI::dbExecute(sq_con, paste0("DELETE FROM ", vpro_quote_ident(item$sqlite)))
      if (nrow(df) > 0L) {
        sq_fields <- DBI::dbListFields(sq_con, item$sqlite)
        keep_c <- intersect(sq_fields, names(df))
        DBI::dbAppendTable(sq_con, item$sqlite, df[, keep_c, drop = FALSE])
      }
    }

    if (DBI::dbExistsTable(sq_con, "_table_metadata")) {
      DBI::dbExecute(
        sq_con,
        'UPDATE "_table_metadata" SET "description" = ? WHERE "table_name" = \'USysAllSpecs\'',
        params = list(as.character(taxonomy_version))
      )
      DBI::dbExecute(
        sq_con,
        'UPDATE "_table_metadata" SET "description" = ? WHERE "table_name" = \'USysTableOfLists\'',
        params = list(as.character(bec_version))
      )
    }
  })

  DBI::dbDisconnect(sq_con)
  invisible(out_path)
}

.vpro_master_standards_sync_cloud <- function(pg, data_dir) {
  cand_fam <- file.path(data_dir, "database-family", "VLists.db")
  cand_top <- file.path(data_dir, "VLists.db")
  if (.vpro_is_valid_support_db(cand_fam, "VLists.db")) {
    target_path <- normalizePath(cand_fam, winslash = "/", mustWork = FALSE)
    target_exists <- TRUE
  } else if (file.exists(cand_fam) && !dir.exists(cand_fam)) {
    target_path <- normalizePath(cand_fam, winslash = "/", mustWork = FALSE)
    target_exists <- FALSE
  } else if (.vpro_is_valid_support_db(cand_top, "VLists.db")) {
    target_path <- normalizePath(cand_top, winslash = "/", mustWork = FALSE)
    target_exists <- TRUE
  } else {
    fam_dir <- file.path(data_dir, "database-family")
    dir.create(fam_dir, recursive = TRUE, showWarnings = FALSE)
    target_path <- normalizePath(cand_fam, winslash = "/", mustWork = FALSE)
    target_exists <- FALSE
  }

  local_sha256 <- if (target_exists) {
    tolower(trimws(unname(as.character(vpro_sha256_file(target_path)))))
  } else {
    tolower(trimws(unname(as.character(vpro_sha256_file(vpro_bundled_db("VLists.db"))))))
  }

  inm_hdr <- if (target_exists && nzchar(local_sha256)) {
    c("If-None-Match" = paste0('"', local_sha256, '"'))
  } else {
    character(0L)
  }

  meta <- vpro_cloud_request_auth(
    pg = pg,
    method = "GET",
    path = "/api/cloud/v1/standards/current",
    headers = inm_hdr,
    accept_status = c(200L, 304L),
    action = "Check current cloud standards release"
  )

  if (isTRUE(meta$.not_modified)) {
    hdrs <- meta$headers
    return(list(
      updated = FALSE,
      already_current = TRUE,
      release_id = vpro_cloud_header_val(hdrs, "x-vpro-release-id"),
      bec_version = vpro_cloud_header_val(hdrs, "x-vpro-bec-version"),
      taxonomy_version = vpro_cloud_header_val(hdrs, "x-vpro-taxonomy-version"),
      local_sha256 = local_sha256,
      cloud_sha256 = local_sha256,
      vlists_path = target_path,
      published_at = NA_character_
    ))
  }

  release_id <- vpro_auth_scalar_chr(meta$releaseId, NA_character_)
  bec_version <- vpro_auth_scalar_chr(meta$becVersion, NA_character_)
  taxonomy_version <- vpro_auth_scalar_chr(meta$taxonomyVersion, NA_character_)
  cloud_sha256 <- tolower(vpro_auth_scalar_chr(meta$vlistsSha256, ""))
  published_at <- vpro_auth_scalar_chr(meta$publishedAt, NA_character_)

  if (target_exists && nzchar(cloud_sha256) && vpro_same_hash(local_sha256, cloud_sha256)) {
    return(list(
      updated = FALSE,
      already_current = TRUE,
      release_id = release_id,
      bec_version = bec_version,
      taxonomy_version = taxonomy_version,
      local_sha256 = local_sha256,
      cloud_sha256 = cloud_sha256,
      vlists_path = target_path,
      published_at = published_at
    ))
  }

  wal_path <- paste0(target_path, "-wal")
  shm_path <- paste0(target_path, "-shm")
  has_wal_activity <- (file.exists(wal_path) && !is.na(file.info(wal_path)$size)) ||
    (file.exists(shm_path) && !is.na(file.info(shm_path)$size))
  if (has_wal_activity) {
    cli::cli_abort(
      "Refusing to overwrite {.path {target_path}} while it is open in another VPro or database session.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  dir.create(dirname(target_path), recursive = TRUE, showWarnings = FALSE)
  tmp_gz <- tempfile(pattern = ".vpro-vlists-sync-", tmpdir = dirname(target_path), fileext = ".db.gz")
  tmp_vlists <- tempfile(pattern = ".vpro-vlists-sync-", tmpdir = dirname(target_path), fileext = ".db")
  published <- FALSE
  on.exit(
    {
      unlink(tmp_gz, force = TRUE)
      if (!published) {
        unlink(tmp_vlists, force = TRUE)
      }
      unlink(c(paste0(tmp_vlists, "-wal"), paste0(tmp_vlists, "-shm")), force = TRUE)
    },
    add = TRUE
  )

  dl <- vpro_cloud_request_auth(
    pg = pg,
    method = "GET",
    path = "/api/cloud/v1/standards/current/vlists.db.gz",
    headers = c(Accept = "application/gzip", inm_hdr),
    dest_file = tmp_gz,
    accept_status = c(200L, 304L),
    timeout = max(120, if (!is.null(pg$timeout)) pg$timeout else 120),
    action = "Download cloud VLists.db archive",
    parse_json = FALSE
  )

  if (isTRUE(dl$.not_modified)) {
    return(list(
      updated = FALSE,
      already_current = TRUE,
      release_id = release_id,
      bec_version = bec_version,
      taxonomy_version = taxonomy_version,
      local_sha256 = local_sha256,
      cloud_sha256 = if (nzchar(cloud_sha256)) cloud_sha256 else local_sha256,
      vlists_path = target_path,
      published_at = published_at
    ))
  }

  vpro_gunzip_file_to(tmp_gz, tmp_vlists)
  hdr_sha <- vpro_cloud_header_val(dl$headers, "x-vpro-sha256")
  exp_sha <- if (nzchar(cloud_sha256)) cloud_sha256 else if (!is.na(hdr_sha)) tolower(hdr_sha) else ""
  if (nzchar(exp_sha)) {
    vpro_verify_file_sha256(tmp_vlists, exp_sha, label = "VLists.db")
  }
  if (!is.na(hdr_sha) && nzchar(hdr_sha) && nzchar(cloud_sha256) && !vpro_same_hash(hdr_sha, cloud_sha256)) {
    cli::cli_abort(
      "Cloud {.file VLists.db} header checksum does not match standards release metadata.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  chk_con <- vpro_sqlite_ro(tmp_vlists)
  staged_check <- tryCatch(
    {
      ic_df <- DBI::dbGetQuery(chk_con, "PRAGMA integrity_check")
      tbl_df <- DBI::dbGetQuery(chk_con, "SELECT name FROM sqlite_master WHERE type = 'table'")
      list(ic = ic_df, tables = as.character(tbl_df$name))
    },
    finally = if (DBI::dbIsValid(chk_con)) DBI::dbDisconnect(chk_con)
  )
  if (nrow(staged_check$ic) == 0L || !identical(tolower(trimws(as.character(staged_check$ic[[1L]][[1L]]))), "ok")) {
    cli::cli_abort(
      "Staged {.file VLists.db} failed database integrity verification.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  req_vlists_tbls <- c("USysAllSpecs", "USysTableOfLists", "MasterSiteUnitList", "USysZoneList")
  missing_vlists_tbls <- req_vlists_tbls[!(tolower(req_vlists_tbls) %in% tolower(staged_check$tables))]
  if (length(missing_vlists_tbls) > 0L) {
    cli::cli_abort(
      "Staged {.file VLists.db} is missing required catalogue table{?s}: {.val {missing_vlists_tbls}}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  if (file.exists(wal_path) || file.exists(shm_path)) {
    cli::cli_abort(
      "Refusing to overwrite {.path {target_path}} while it is open in another VPro or database session.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  if (!file.rename(tmp_vlists, target_path)) {
    if (file.exists(target_path)) {
      unlink(target_path)
    }
    if (!file.rename(tmp_vlists, target_path)) {
      if (!file.copy(tmp_vlists, target_path, overwrite = TRUE)) {
        cli::cli_abort(
          "Failed to atomically install updated {.file VLists.db} at {.path {target_path}}.",
          class = c("vpro_error_cloud", "vpro_error")
        )
      }
      unlink(tmp_vlists, force = TRUE)
    }
  }
  published <- TRUE

  final_path <- normalizePath(target_path, winslash = "/", mustWork = TRUE)
  final_sha <- tolower(trimws(unname(as.character(vpro_sha256_file(final_path)))))
  list(
    updated = TRUE,
    already_current = FALSE,
    release_id = release_id,
    bec_version = bec_version,
    taxonomy_version = taxonomy_version,
    local_sha256 = final_sha,
    cloud_sha256 = if (nzchar(exp_sha)) exp_sha else final_sha,
    vlists_path = final_path,
    published_at = published_at
  )
}

#' Synchronize local `VLists.db` with the active provincial standards release
#'
#' Compares the SHA-256 checksum of the workspace `VLists.db` against the active
#' (`is_current = TRUE`) release in `standards.library_releases`. When absent or
#' outdated, refuses to overwrite `VLists.db` if it is open in an active VPro
#' session, downloads and verifies the compressed cloud release (falling back to
#' rebuilding from `standards.*` tables if needed), checks database integrity,
#' and atomically swaps the staged database onto `VLists.db`.
#'
#' @param pg A `vpro_pg_conn` handle.
#' @param data_dir Target VPro workspace data directory (defaults to
#'   [vpro_data_dir()]).
#' @return A list with `updated`, `already_current`, `release_id`,
#'   `bec_version`, `taxonomy_version`, `local_sha256`, `cloud_sha256`,
#'   `vlists_path`, and `published_at`.
#' @export
vpro_master_standards_sync <- function(pg, data_dir = vpro_data_dir()) {
  vpro_assert_pg_conn(pg, require_custodian = FALSE)
  if (!is.character(data_dir) || length(data_dir) != 1L || is.na(data_dir) || !nzchar(trimws(data_dir))) {
    cli::cli_abort(
      "{.arg data_dir} must be a single non-empty directory path.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  data_dir <- vpro_abs_path(trimws(data_dir))
  if (vpro_is_bundled_package_path(data_dir)) {
    cli::cli_abort(
      "Refusing to write {.file VLists.db} inside the installed {.pkg vpro} package directory.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  if (vpro_is_cloud_conn(pg)) {
    return(.vpro_master_standards_sync_cloud(pg, data_dir))
  }

  rel_df <- vpro_pg_query(
    pg,
    paste(
      "SELECT release_id, bec_version, taxonomy_version, vlists_sha256, published_at, vlists_gzip",
      "FROM standards.library_releases",
      "WHERE is_current = TRUE",
      "ORDER BY published_at DESC",
      "LIMIT 1"
    ),
    params = NULL,
    action = "query active standards.library_releases"
  )
  if (nrow(rel_df) == 0L) {
    cli::cli_abort(
      "No active provincial standards release ({.code is_current = TRUE}) has been published in {.code standards.library_releases}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  release_id <- as.character(rel_df$release_id[[1L]])
  bec_version <- as.character(rel_df$bec_version[[1L]])
  taxonomy_version <- as.character(rel_df$taxonomy_version[[1L]])
  cloud_sha256 <- tolower(trimws(as.character(rel_df$vlists_sha256[[1L]])))
  pub_raw <- rel_df$published_at[[1L]]
  published_at <- if (inherits(pub_raw, "POSIXt")) {
    format(pub_raw, "%Y-%m-%dT%H:%M:%SZ", tz = "UTC")
  } else {
    as.character(pub_raw)
  }

  cand_fam <- file.path(data_dir, "database-family", "VLists.db")
  cand_top <- file.path(data_dir, "VLists.db")
  if (.vpro_is_valid_support_db(cand_fam, "VLists.db")) {
    target_path <- normalizePath(cand_fam, winslash = "/", mustWork = FALSE)
    target_exists <- TRUE
  } else if (file.exists(cand_fam) && !dir.exists(cand_fam)) {
    target_path <- normalizePath(cand_fam, winslash = "/", mustWork = FALSE)
    target_exists <- FALSE
  } else if (.vpro_is_valid_support_db(cand_top, "VLists.db")) {
    target_path <- normalizePath(cand_top, winslash = "/", mustWork = FALSE)
    target_exists <- TRUE
  } else {
    fam_dir <- file.path(data_dir, "database-family")
    dir.create(fam_dir, recursive = TRUE, showWarnings = FALSE)
    target_path <- normalizePath(cand_fam, winslash = "/", mustWork = FALSE)
    target_exists <- FALSE
  }

  if (target_exists) {
    local_sha256 <- tolower(trimws(unname(as.character(vpro_sha256_file(target_path)))))
    if (vpro_same_hash(local_sha256, cloud_sha256)) {
      return(list(
        updated = FALSE,
        already_current = TRUE,
        release_id = release_id,
        bec_version = bec_version,
        taxonomy_version = taxonomy_version,
        local_sha256 = local_sha256,
        cloud_sha256 = cloud_sha256,
        vlists_path = target_path,
        published_at = published_at
      ))
    }
  } else {
    bundled_vlists <- vpro_bundled_db("VLists.db")
    local_sha256 <- tolower(trimws(unname(as.character(vpro_sha256_file(bundled_vlists)))))
  }

  wal_path <- paste0(target_path, "-wal")
  shm_path <- paste0(target_path, "-shm")
  has_wal_activity <- (file.exists(wal_path) && !is.na(file.info(wal_path)$size)) ||
    (file.exists(shm_path) && !is.na(file.info(shm_path)$size))
  if (has_wal_activity) {
    cli::cli_abort(
      "Refusing to overwrite {.path {target_path}} while it is open in another VPro or database session.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  gz_col <- rel_df$vlists_gzip
  raw_vec <- if (is.raw(gz_col)) {
    gz_col
  } else if (is.list(gz_col) && length(gz_col) >= 1L) {
    gz_col[[1L]]
  } else {
    NULL
  }

  dir.create(dirname(target_path), recursive = TRUE, showWarnings = FALSE)
  tmp_vlists <- tempfile(pattern = ".vpro-vlists-sync-", tmpdir = dirname(target_path), fileext = ".db")
  published <- FALSE
  on.exit(
    {
      if (!published) {
        unlink(tmp_vlists, force = TRUE)
      }
      unlink(c(paste0(tmp_vlists, "-wal"), paste0(tmp_vlists, "-shm")), force = TRUE)
    },
    add = TRUE
  )

  if (!is.null(raw_vec) && is.raw(raw_vec) && length(raw_vec) > 0L) {
    db_bytes <- tryCatch(
      memDecompress(raw_vec, type = "gzip"),
      error = function(e) {
        cli::cli_abort(
          paste0("Failed to decompress cloud {.file VLists.db} gzip snapshot: ", .vpro_cli_escape(conditionMessage(e))),
          class = c("vpro_error_cloud", "vpro_error"),
          parent = e
        )
      }
    )
    writeBin(db_bytes, tmp_vlists)
    staged_sha <- tolower(trimws(unname(as.character(vpro_sha256_file(tmp_vlists)))))
    if (!is.na(cloud_sha256) && nzchar(cloud_sha256) && !vpro_same_hash(staged_sha, cloud_sha256)) {
      cli::cli_abort(
        "Cloud {.file VLists.db} SHA-256 mismatch (expected {.val {cloud_sha256}}, got {.val {staged_sha}}).",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
  } else {
    base_vlists <- if (target_exists) target_path else vpro_bundled_db("VLists.db")
    vpro_rebuild_vlists_from_standards(
      pg = pg,
      base_vlists_path = base_vlists,
      out_path = tmp_vlists,
      bec_version = bec_version,
      taxonomy_version = taxonomy_version
    )
  }

  chk_con <- vpro_sqlite_ro(tmp_vlists)
  staged_check <- tryCatch(
    {
      ic_df <- DBI::dbGetQuery(chk_con, "PRAGMA integrity_check")
      tbl_df <- DBI::dbGetQuery(chk_con, "SELECT name FROM sqlite_master WHERE type = 'table'")
      list(ic = ic_df, tables = as.character(tbl_df$name))
    },
    finally = if (DBI::dbIsValid(chk_con)) DBI::dbDisconnect(chk_con)
  )
  ic_df <- staged_check$ic
  if (nrow(ic_df) == 0L || !identical(tolower(trimws(as.character(ic_df[[1L]][[1L]]))), "ok")) {
    cli::cli_abort(
      "Staged {.file VLists.db} failed database integrity verification.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  req_vlists_tbls <- c("USysAllSpecs", "USysTableOfLists", "MasterSiteUnitList", "USysZoneList")
  missing_vlists_tbls <- req_vlists_tbls[!(tolower(req_vlists_tbls) %in% tolower(staged_check$tables))]
  if (length(missing_vlists_tbls) > 0L) {
    cli::cli_abort(
      "Staged {.file VLists.db} is missing required catalogue table{?s}: {.val {missing_vlists_tbls}}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  if (file.exists(wal_path) || file.exists(shm_path)) {
    cli::cli_abort(
      "Refusing to overwrite {.path {target_path}} while it is open in another VPro or database session.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  if (!file.rename(tmp_vlists, target_path)) {
    if (file.exists(target_path)) {
      unlink(target_path)
    }
    if (!file.rename(tmp_vlists, target_path)) {
      if (!file.copy(tmp_vlists, target_path, overwrite = TRUE)) {
        cli::cli_abort(
          "Failed to atomically install updated {.file VLists.db} at {.path {target_path}}.",
          class = c("vpro_error_cloud", "vpro_error")
        )
      }
      unlink(tmp_vlists, force = TRUE)
    }
  }
  published <- TRUE

  final_path <- normalizePath(target_path, winslash = "/", mustWork = TRUE)
  final_sha <- tolower(trimws(unname(as.character(vpro_sha256_file(final_path)))))

  list(
    updated = TRUE,
    already_current = FALSE,
    release_id = release_id,
    bec_version = bec_version,
    taxonomy_version = taxonomy_version,
    local_sha256 = final_sha,
    cloud_sha256 = cloud_sha256,
    vlists_path = final_path,
    published_at = published_at
  )
}
