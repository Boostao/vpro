# BECMaster Cloud Snapshot CSV Bundle & Artifact Builders --------------------

vpro_write_snapshot_csv_bundle <- function(ws, snapshot_tag, out_dir_abs, provenance, overwrite = FALSE, redact_sensitive = FALSE) {
  overwrite <- vpro_pg_validate_flag(overwrite, "overwrite")
  redact_sensitive <- vpro_pg_validate_flag(redact_sensitive, "redact_sensitive")
  csv_dir <- file.path(out_dir_abs, paste0(snapshot_tag, "_csv"))
  tar_path <- file.path(out_dir_abs, paste0(snapshot_tag, "_csv.tar.gz"))

  if ((dir.exists(csv_dir) || file.exists(csv_dir) || file.exists(tar_path)) && !isTRUE(overwrite)) {
    cli::cli_abort(
      "Snapshot CSV output already exists (pass {.code overwrite = TRUE} to replace): {.path {tar_path}}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  sens_codes <- if (isTRUE(redact_sensitive)) {
    .vpro_sensitive_species_codes(
      vlists_path = ws$vlists_path,
      extra_codes = attr(ws, "cloud_sensitive_codes", exact = TRUE),
      require_populated = !isTRUE(attr(ws, "cloud_server_redacted", exact = TRUE))
    )
  } else {
    character(0L)
  }

  if (dir.exists(csv_dir) || file.exists(csv_dir)) {
    unlink(csv_dir, recursive = TRUE, force = TRUE)
  }
  if (file.exists(tar_path)) {
    unlink(tar_path, force = TRUE)
  }

  dir.create(csv_dir, recursive = TRUE, showWarnings = FALSE)
  tables <- vpro_extract_workspace_snapshot_tables(ws)
  if (
    isTRUE(redact_sensitive) &&
      length(sens_codes) > 0L &&
      is.data.frame(tables$env) &&
      nrow(tables$env) > 0L &&
      is.data.frame(tables$veg) &&
      nrow(tables$veg) > 0L &&
      "Species" %in% names(tables$veg)
  ) {
    veg_spp <- toupper(trimws(as.character(tables$veg$Species)))
    sens_plots <- unique(as.character(tables$veg$PlotNumber[veg_spp %in% sens_codes]))
    if (length(sens_plots) > 0L) {
      tables$env <- .vpro_redact_coord_df(tables$env, sens_plots)
    }
  }

  csv_targets <- list(
    env = tables$env,
    admin = tables$admin,
    veg = tables$veg,
    humus = tables$humus,
    mineral = tables$mineral,
    other = tables$other,
    metadata = tables$metadata,
    su = tables$su
  )

  file_entries <- vector("list", length(csv_targets))
  nms <- names(csv_targets)
  for (i in seq_along(nms)) {
    nm <- nms[[i]]
    df <- as.data.frame(csv_targets[[nm]], stringsAsFactors = FALSE, check.names = FALSE)
    fname <- paste0(nm, ".csv")
    fpath <- file.path(csv_dir, fname)
    utils::write.csv(
      df,
      file = fpath,
      row.names = FALSE,
      na = "",
      quote = TRUE,
      fileEncoding = "UTF-8"
    )
    f_norm <- normalizePath(fpath, winslash = "/", mustWork = TRUE)
    file_entries[[i]] <- list(
      file = fname,
      rows = as.integer(nrow(df)),
      columns = as.integer(ncol(df)),
      sha256 = tolower(trimws(unname(as.character(vpro_sha256_file(f_norm))))),
      bytes = as.double(file.info(f_norm)$size)
    )
  }

  manifest_obj <- list(
    schema_version = "VP08",
    snapshot_tag = as.character(snapshot_tag),
    project = as.character(ws$project),
    created_at = as.character(provenance$created_at),
    created_by = as.character(provenance$created_by),
    plot_count = as.integer(provenance$plot_count),
    veg_count = as.integer(provenance$veg_count),
    bec_version = as.character(provenance$bec_version),
    taxonomy_version = as.character(provenance$taxonomy_version),
    tail_audit_hash = as.character(provenance$tail_audit_hash),
    notes = if (is.na(provenance$notes)) NULL else as.character(provenance$notes),
    files = file_entries
  )
  manifest_path <- file.path(csv_dir, "manifest.json")
  jsonlite::write_json(
    manifest_obj,
    path = manifest_path,
    auto_unbox = TRUE,
    pretty = TRUE,
    na = "null"
  )

  tmp_tar <- tempfile(pattern = ".vpro-csv-snap-", tmpdir = out_dir_abs, fileext = ".tar.gz")
  published <- FALSE
  on.exit(if (!published) unlink(tmp_tar, force = TRUE), add = TRUE)

  old_wd <- getwd()
  tar_status <- tryCatch(
    {
      setwd(out_dir_abs)
      utils::tar(
        tarfile = tmp_tar,
        files = basename(csv_dir),
        compression = "gzip"
      )
    },
    finally = {
      setwd(old_wd)
    }
  )
  if (!identical(as.integer(tar_status), 0L) || !file.exists(tmp_tar)) {
    cli::cli_abort(
      "Failed to create gzipped CSV snapshot archive {.path {tar_path}}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  if (!file.rename(tmp_tar, tar_path)) {
    if (!file.copy(tmp_tar, tar_path, overwrite = TRUE)) {
      cli::cli_abort(
        "Failed to publish CSV snapshot archive {.path {tar_path}}.",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
    unlink(tmp_tar, force = TRUE)
  }
  published <- TRUE

  tar_final <- normalizePath(tar_path, winslash = "/", mustWork = TRUE)
  list(
    csv_dir = normalizePath(csv_dir, winslash = "/", mustWork = TRUE),
    path = tar_final,
    sha256 = tolower(trimws(unname(as.character(vpro_sha256_file(tar_final))))),
    bytes = file.info(tar_final)$size
  )
}

.vpro_snap_validate_publish_args <- function(
  pg,
  snapshot_tag,
  out_dir,
  formats,
  notes,
  overwrite,
  redact_sensitive
) {
  tag <- vpro_validate_snapshot_tag(snapshot_tag, "snapshot_tag")

  if (!is.null(notes) && (!is.character(notes) || length(notes) != 1L)) {
    cli::cli_abort(
      "{.arg notes} must be {.code NULL} or a single character string.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  notes_clean <- if (is.null(notes) || is.na(notes[[1L]]) || !nzchar(trimws(notes[[1L]]))) {
    NA_character_
  } else {
    trimws(notes[[1L]])
  }

  if (!is.character(formats) || length(formats) == 0L || anyNA(formats)) {
    cli::cli_abort(
      "{.arg formats} must be a non-empty subset of {.or {.val {.vpro_valid_snapshot_formats}}}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  req_formats <- unique(tolower(trimws(formats)))
  bad_fmt <- setdiff(req_formats, .vpro_valid_snapshot_formats)
  if (length(bad_fmt) > 0L || length(req_formats) == 0L) {
    cli::cli_abort(
      "Unsupported snapshot format(s) {.val {bad_fmt}} (expected subset of {.or {.val {.vpro_valid_snapshot_formats}}}).",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  if ("gpkg" %in% req_formats) {
    rlang::check_installed("sf", reason = "to export EPSG:3005 GeoPackage snapshots.")
  }

  if (!is.character(out_dir) || length(out_dir) != 1L || is.na(out_dir) || !nzchar(trimws(out_dir))) {
    cli::cli_abort(
      "{.arg out_dir} must be a single non-empty directory path.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  out_dir_abs <- vpro_abs_path(trimws(out_dir))
  if (file.exists(out_dir_abs) && !dir.exists(out_dir_abs)) {
    cli::cli_abort(
      "{.arg out_dir} points to an existing file rather than a directory: {.path {out_dir_abs}}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  if (vpro_is_bundled_package_path(out_dir_abs)) {
    cli::cli_abort(
      "Refusing to publish snapshots inside installed package path: {.path {out_dir_abs}}.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }
  if (isTRUE(redact_sensitive) && !vpro_is_cloud_conn(pg)) {
    .vpro_sensitive_species_codes(pg = pg, require_populated = TRUE)
  }
  if (!dir.exists(out_dir_abs)) {
    dir.create(out_dir_abs, recursive = TRUE, showWarnings = FALSE)
  }
  out_dir_abs <- normalizePath(out_dir_abs, winslash = "/", mustWork = TRUE)

  rds_dest <- file.path(out_dir_abs, paste0(tag, ".rds"))
  sqlite_dest <- file.path(out_dir_abs, paste0(tag, ".db"))
  gpkg_dest <- file.path(out_dir_abs, paste0(tag, ".gpkg"))
  csv_dir_dest <- file.path(out_dir_abs, paste0(tag, "_csv"))
  csv_tar_dest <- file.path(out_dir_abs, paste0(tag, "_csv.tar.gz"))

  if ("sqlite" %in% req_formats && (file.exists(paste0(sqlite_dest, "-wal")) || file.exists(paste0(sqlite_dest, "-shm")))) {
    cli::cli_abort(
      "Refusing to write {.path {sqlite_dest}} while it is open in another VPro or database session.",
      class = c("vpro_error_cloud", "vpro_error")
    )
  }

  if (!isTRUE(overwrite)) {
    planned <- character()
    if ("rds" %in% req_formats) {
      planned <- c(planned, rds_dest)
    }
    if ("sqlite" %in% req_formats) {
      planned <- c(planned, sqlite_dest)
    }
    if ("gpkg" %in% req_formats) {
      planned <- c(planned, gpkg_dest)
    }
    if ("csv" %in% req_formats) {
      planned <- c(planned, csv_tar_dest, csv_dir_dest)
    }
    existing <- planned[file.exists(planned) | dir.exists(planned)]
    if (length(existing) > 0L) {
      cli::cli_abort(
        "Destination snapshot artifact(s) already exist (pass {.code overwrite = TRUE} to replace): {.path {existing}}.",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
  }

  list(
    tag = tag,
    notes_clean = notes_clean,
    req_formats = req_formats,
    out_dir_abs = out_dir_abs,
    rds_dest = rds_dest,
    sqlite_dest = sqlite_dest,
    gpkg_dest = gpkg_dest
  )
}

.vpro_snap_write_format_artifacts <- function(
  req_formats,
  ws_snap,
  pull_res,
  tag,
  out_dir_abs,
  rds_dest,
  gpkg_dest,
  prov_meta,
  compress,
  overwrite,
  redact_sensitive
) {
  art_rows <- vector("list", length(req_formats))
  for (i in seq_along(req_formats)) {
    fmt <- req_formats[[i]]
    if (identical(fmt, "sqlite")) {
      art_rows[[i]] <- tibble::tibble(
        format = "sqlite",
        path = pull_res$dest_path,
        sha256 = tolower(trimws(as.character(pull_res$sha256))),
        bytes = as.double(file.info(pull_res$dest_path)$size)
      )
    } else if (identical(fmt, "rds")) {
      rds_res <- vpro_export_rds(
        ws = ws_snap,
        path = rds_dest,
        snapshot_tag = tag,
        provenance = prov_meta,
        compress = compress,
        redact_sensitive = isTRUE(redact_sensitive)
      )
      art_rows[[i]] <- tibble::tibble(
        format = "rds",
        path = rds_res$path,
        sha256 = rds_res$sha256,
        bytes = as.double(rds_res$bytes)
      )
    } else if (identical(fmt, "gpkg")) {
      gpkg_written <- vpro_export_gpkg(
        ws_snap,
        path = gpkg_dest,
        crs = 3005,
        scope = "project",
        overwrite = overwrite
      )
      unlink(c(paste0(gpkg_written, "-wal"), paste0(gpkg_written, "-shm")), force = TRUE)
      gpkg_norm <- normalizePath(gpkg_written, winslash = "/", mustWork = TRUE)
      art_rows[[i]] <- tibble::tibble(
        format = "gpkg",
        path = gpkg_norm,
        sha256 = tolower(trimws(unname(as.character(vpro_sha256_file(gpkg_norm))))),
        bytes = as.double(file.info(gpkg_norm)$size)
      )
    } else if (identical(fmt, "csv")) {
      csv_res <- vpro_write_snapshot_csv_bundle(
        ws = ws_snap,
        snapshot_tag = tag,
        out_dir_abs = out_dir_abs,
        provenance = prov_meta,
        overwrite = overwrite,
        redact_sensitive = isTRUE(redact_sensitive)
      )
      art_rows[[i]] <- tibble::tibble(
        format = "csv",
        path = csv_res$path,
        sha256 = csv_res$sha256,
        bytes = as.double(csv_res$bytes)
      )
    }
  }
  do.call(rbind, art_rows)
}
