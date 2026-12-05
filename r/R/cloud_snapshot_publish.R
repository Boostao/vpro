# BECMaster Cloud Snapshot Publication & Listing -----------------------------

.vpro_master_publish_snapshot_cloud <- function(
  pg,
  cfg,
  snap_proj_name,
  is_full,
  zones,
  subzones,
  project_ids,
  plots,
  bbox,
  compress,
  overwrite,
  redact_sensitive
) {
  tag <- cfg$tag
  notes_clean <- cfg$notes_clean
  req_formats <- cfg$req_formats

  zones_clean <- vpro_pg_clean_tokens(zones, "zones")
  snap_req <- list(
    snapshotTag = tag,
    includeSensitiveCoordinates = !isTRUE(redact_sensitive)
  )
  if (!is.na(notes_clean)) snap_req$notes <- notes_clean
  if (length(zones_clean) > 0L) snap_req$zoneFilter <- paste(zones_clean, collapse = ",")

  snap_rec <- vpro_cloud_request_auth(
    pg = pg,
    method = "POST",
    path = "/api/cloud/v1/snapshots",
    body = snap_req,
    accept_status = c(200L, 201L),
    action = "Publish BECMaster cloud snapshot",
    simplify_vector = TRUE
  )

  want_sqlite <- "sqlite" %in% req_formats
  if (!want_sqlite) {
    stage_dir <- tempfile(pattern = "vpro-snap-stage-")
    dir.create(stage_dir, recursive = TRUE, showWarnings = FALSE)
    on.exit(unlink(stage_dir, recursive = TRUE, force = TRUE), add = TRUE)
    stage_sqlite_path <- file.path(stage_dir, paste0(snap_proj_name, ".db"))
  } else {
    stage_sqlite_path <- cfg$sqlite_dest
  }

  pull_res <- vpro_master_pull_impl(
    pg = pg,
    dest_path = stage_sqlite_path,
    project_name = snap_proj_name,
    zones = zones,
    subzones = subzones,
    project_ids = project_ids,
    plots = plots,
    bbox = bbox,
    overwrite = if (want_sqlite) overwrite else TRUE,
    allow_full = is_full,
    log_download = TRUE,
    allow_reserved_name = TRUE,
    redact_sensitive = isTRUE(redact_sensitive)
  )

  ws_snap <- pull_res$workspace
  plot_count <- if (!is.null(snap_rec$plotCount)) as.integer(snap_rec$plotCount[[1L]]) else as.integer(pull_res$plot_count)
  veg_count <- if (!is.null(snap_rec$vegCount)) as.integer(snap_rec$vegCount[[1L]]) else as.integer(pull_res$veg_count)
  bec_version <- vpro_auth_scalar_chr(
    snap_rec$becVersion,
    if (!is.null(pull_res$snapshot_meta$bec_version)) pull_res$snapshot_meta$bec_version else .vpro_default_bec_version
  )
  taxonomy_version <- vpro_auth_scalar_chr(
    snap_rec$taxonomyVersion,
    if (!is.null(pull_res$snapshot_meta$taxonomy_version)) pull_res$snapshot_meta$taxonomy_version else .vpro_default_taxonomy_version
  )
  tail_audit_hash <- if (!is.null(pull_res$snapshot_meta$tail_audit_hash)) {
    pull_res$snapshot_meta$tail_audit_hash
  } else {
    .vpro_genesis_audit_hash
  }
  created_at_iso <- vpro_auth_scalar_chr(snap_rec$createdAt, format(Sys.time(), "%Y-%m-%dT%H:%M:%SZ", tz = "UTC"))
  created_by_str <- vpro_auth_scalar_chr(
    snap_rec$createdBy,
    if (!is.na(pg$email) && nzchar(pg$email)) pg$email else "VProCustodian"
  )

  prov_meta <- list(
    snapshot_tag = tag,
    created_at = created_at_iso,
    created_by = created_by_str,
    plot_count = plot_count,
    veg_count = veg_count,
    bec_version = bec_version,
    taxonomy_version = taxonomy_version,
    tail_audit_hash = tail_audit_hash,
    notes = notes_clean
  )

  artifacts_tbl <- .vpro_snap_write_format_artifacts(
    req_formats = req_formats,
    ws_snap = ws_snap,
    pull_res = pull_res,
    tag = tag,
    out_dir_abs = cfg$out_dir_abs,
    rds_dest = cfg$rds_dest,
    gpkg_dest = cfg$gpkg_dest,
    prov_meta = prov_meta,
    compress = compress,
    overwrite = overwrite,
    redact_sensitive = redact_sensitive
  )

  manifest_sha <- vpro_auth_scalar_chr(snap_rec$manifestSha256, "")
  if (!nzchar(manifest_sha)) {
    ord_fmt <- order(artifacts_tbl$format, method = "radix")
    art_sig <- paste(
      paste0(artifacts_tbl$format[ord_fmt], ":", tolower(artifacts_tbl$sha256[ord_fmt])),
      collapse = ","
    )
    manifest_payload <- sprintf(
      "%s|%d|%d|%s|%s|%s|%s",
      tag,
      plot_count,
      veg_count,
      bec_version,
      taxonomy_version,
      tail_audit_hash,
      art_sig
    )
    manifest_sha <- tolower(vpro_sha256_utf8(manifest_payload)[[1L]])
  }

  list(
    snapshot_tag = tag,
    created_at = created_at_iso,
    created_by = created_by_str,
    plot_count = plot_count,
    veg_count = veg_count,
    bec_version = bec_version,
    taxonomy_version = taxonomy_version,
    manifest_sha256 = tolower(manifest_sha),
    notes = vpro_auth_scalar_chr(snap_rec$notes, notes_clean),
    artifacts = artifacts_tbl
  )
}

#' Publish a custodian `BECMaster` snapshot and multi-format release artifacts
#'
#' Requires a custodian connection (`pg$role == "custodian"`).
#' Pulls a snapshot-consistent release from `becmaster.*`, writes the
#' requested release artifacts (`"rds"`, `"sqlite"`, `"gpkg"` in `EPSG:3005`,
#' and/or `"csv"` directory + `.tar.gz` bundle) into `out_dir`, computes a
#' deterministic SHA-256 manifest digest across artifact hashes, counts, and
#' active standards versions, and records the release in `becmaster.snapshots`
#' matching VPro Desktop.
#'
#' @param pg A custodian `vpro_pg_conn` connection (`role == "custodian"`).
#' @param snapshot_tag Snapshot release identifier (`1..80` ASCII characters
#'   matching `^[A-Za-z0-9._-]{1,80}$`, e.g. `"BECMaster_2026_11"`).
#' @param out_dir Output directory where snapshot artifact files are written
#'   (created recursively if absent).
#' @param formats Non-empty character subset of `c("rds", "sqlite", "gpkg", "csv")`.
#' @param notes Optional release notes recorded in `becmaster.snapshots`.
#' @param zones Optional BEC zone filter passed to the snapshot pull.
#' @param subzones Optional BEC subzone/variant filter.
#' @param project_ids Optional `ProjectID` filter.
#' @param plots Optional literal character `PlotNumber` filter.
#' @param bbox Optional spatial bounding box (`c(min_lon, min_lat, max_lon, max_lat)`
#'   in `EPSG:4326` or an `sf` `bbox` object).
#' @param compress Compression codec for `.rds` output (`"xz"` or `"gzip"`).
#' @param overwrite Logical; if `TRUE`, replaces existing local artifacts and
#'   updates an existing `snapshot_tag` row in `becmaster.snapshots`.
#' @param redact_sensitive Logical; if `TRUE`, generalizes coordinates to an
#'   ~10 km grid (preserving `UTMZone`) on plots containing Red- or Blue-listed
#'   (`USysSppAttributes.RedBlueList`) species across generated artifacts, and
#'   aborts if conservation status metadata is missing or unpopulated.
#' @return A structured list with `snapshot_tag`, `created_at`, `created_by`,
#'   `plot_count`, `veg_count`, `bec_version`, `taxonomy_version`,
#'   `manifest_sha256`, `notes`, and an `artifacts` tibble (`format`, `path`,
#'   `sha256`, `bytes`).
#' @seealso [vpro_master_list_snapshots()], [vpro_export_rds()],
#'   [vpro_import_rds()], [vpro_export_gpkg()]
#' @export
vpro_master_publish_snapshot <- function(
  pg,
  snapshot_tag,
  out_dir,
  formats = c("rds", "sqlite", "gpkg", "csv"),
  notes = NULL,
  zones = NULL,
  subzones = NULL,
  project_ids = NULL,
  plots = NULL,
  bbox = NULL,
  compress = c("xz", "gzip"),
  overwrite = FALSE,
  redact_sensitive = FALSE
) {
  vpro_assert_pg_conn(pg, require_custodian = TRUE)
  overwrite <- vpro_pg_validate_flag(overwrite, "overwrite")
  redact_sensitive <- vpro_pg_validate_flag(redact_sensitive, "redact_sensitive")
  compress <- match.arg(compress)

  cfg <- .vpro_snap_validate_publish_args(
    pg = pg,
    snapshot_tag = snapshot_tag,
    out_dir = out_dir,
    formats = formats,
    notes = notes,
    overwrite = overwrite,
    redact_sensitive = redact_sensitive
  )
  tag <- cfg$tag
  notes_clean <- cfg$notes_clean
  req_formats <- cfg$req_formats

  snap_proj_name <- vpro_snapshot_project_prefix(
    tag,
    fallback = "Snap_BEC",
    guard_reserved = TRUE
  )

  is_full <- length(vpro_pg_clean_tokens(zones, "zones")) == 0L &&
    length(vpro_pg_clean_tokens(subzones, "subzones")) == 0L &&
    length(vpro_pg_clean_tokens(project_ids, "project_ids")) == 0L &&
    length(vpro_pg_clean_tokens(plots, "plots")) == 0L &&
    is.null(bbox)

  if (vpro_is_cloud_conn(pg)) {
    return(.vpro_master_publish_snapshot_cloud(
      pg = pg,
      cfg = cfg,
      snap_proj_name = snap_proj_name,
      is_full = is_full,
      zones = zones,
      subzones = subzones,
      project_ids = project_ids,
      plots = plots,
      bbox = bbox,
      compress = compress,
      overwrite = overwrite,
      redact_sensitive = redact_sensitive
    ))
  }

  want_sqlite <- "sqlite" %in% req_formats
  if (!want_sqlite) {
    stage_dir <- tempfile(pattern = "vpro-snap-stage-")
    dir.create(stage_dir, recursive = TRUE, showWarnings = FALSE)
    on.exit(unlink(stage_dir, recursive = TRUE, force = TRUE), add = TRUE)
    stage_sqlite_path <- file.path(stage_dir, paste0(snap_proj_name, ".db"))
  } else {
    stage_sqlite_path <- cfg$sqlite_dest
  }

  pull_res <- vpro_master_pull_impl(
    pg = pg,
    dest_path = stage_sqlite_path,
    project_name = snap_proj_name,
    zones = zones,
    subzones = subzones,
    project_ids = project_ids,
    plots = plots,
    bbox = bbox,
    overwrite = if (want_sqlite) overwrite else TRUE,
    allow_full = is_full,
    log_download = TRUE,
    allow_reserved_name = TRUE,
    redact_sensitive = isTRUE(redact_sensitive)
  )

  ws_snap <- pull_res$workspace
  plot_count <- as.integer(pull_res$plot_count)
  veg_count <- as.integer(pull_res$veg_count)

  bec_version <- if (!is.null(pull_res$snapshot_meta$bec_version)) {
    pull_res$snapshot_meta$bec_version
  } else {
    .vpro_default_bec_version
  }
  taxonomy_version <- if (!is.null(pull_res$snapshot_meta$taxonomy_version)) {
    pull_res$snapshot_meta$taxonomy_version
  } else {
    .vpro_default_taxonomy_version
  }
  tail_audit_hash <- if (!is.null(pull_res$snapshot_meta$tail_audit_hash)) {
    pull_res$snapshot_meta$tail_audit_hash
  } else {
    .vpro_genesis_audit_hash
  }

  usr_df <- tryCatch(
    vpro_pg_query(pg, "SELECT current_user AS usr", params = NULL, action = "read current_user"),
    error = function(e) data.frame()
  )
  pg_actor <- if (nrow(usr_df) >= 1L && !is.na(usr_df$usr[[1L]]) && nzchar(trimws(as.character(usr_df$usr[[1L]])))) {
    trimws(as.character(usr_df$usr[[1L]]))
  } else if (!is.null(pg$user) && nzchar(trimws(as.character(pg$user)))) {
    trimws(as.character(pg$user))
  } else {
    "VProCustodian"
  }
  created_at_iso <- format(Sys.time(), "%Y-%m-%dT%H:%M:%SZ", tz = "UTC")

  prov_meta <- list(
    snapshot_tag = tag,
    created_at = created_at_iso,
    created_by = pg_actor,
    plot_count = plot_count,
    veg_count = veg_count,
    bec_version = bec_version,
    taxonomy_version = taxonomy_version,
    tail_audit_hash = tail_audit_hash,
    notes = notes_clean
  )

  artifacts_tbl <- .vpro_snap_write_format_artifacts(
    req_formats = req_formats,
    ws_snap = ws_snap,
    pull_res = pull_res,
    tag = tag,
    out_dir_abs = cfg$out_dir_abs,
    rds_dest = cfg$rds_dest,
    gpkg_dest = cfg$gpkg_dest,
    prov_meta = prov_meta,
    compress = compress,
    overwrite = overwrite,
    redact_sensitive = redact_sensitive
  )

  ord_fmt <- order(artifacts_tbl$format, method = "radix")
  art_sig <- paste(
    paste0(artifacts_tbl$format[ord_fmt], ":", tolower(artifacts_tbl$sha256[ord_fmt])),
    collapse = ","
  )
  manifest_payload <- sprintf(
    "%s|%d|%d|%s|%s|%s|%s",
    tag,
    plot_count,
    veg_count,
    bec_version,
    taxonomy_version,
    tail_audit_hash,
    art_sig
  )
  manifest_sha256 <- tolower(vpro_sha256_utf8(manifest_payload)[[1L]])

  upsert_sql <- paste(
    "INSERT INTO becmaster.snapshots (",
    "  snapshot_tag, created_at, created_by, plot_count, veg_count,",
    "  bec_version, taxonomy_version, manifest_sha256, notes",
    ") VALUES ($1, now(), current_user, $2, $3, $4, $5, $6, $7)",
    "ON CONFLICT (snapshot_tag) DO UPDATE SET",
    "  created_at = EXCLUDED.created_at,",
    "  created_by = EXCLUDED.created_by,",
    "  plot_count = EXCLUDED.plot_count,",
    "  veg_count = EXCLUDED.veg_count,",
    "  bec_version = EXCLUDED.bec_version,",
    "  taxonomy_version = EXCLUDED.taxonomy_version,",
    "  manifest_sha256 = EXCLUDED.manifest_sha256,",
    "  notes = EXCLUDED.notes",
    "RETURNING",
    "  snapshot_tag,",
    "  to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS\"Z\"') AS created_at,",
    "  created_by"
  )

  up_df <- vpro_pg_query(
    pg,
    upsert_sql,
    params = list(
      tag,
      plot_count,
      veg_count,
      bec_version,
      taxonomy_version,
      manifest_sha256,
      notes_clean
    ),
    action = "upsert becmaster.snapshots record"
  )

  final_created_at <- if (nrow(up_df) >= 1L && !is.na(up_df$created_at[[1L]])) {
    as.character(up_df$created_at[[1L]])
  } else {
    created_at_iso
  }
  final_created_by <- if (nrow(up_df) >= 1L && !is.na(up_df$created_by[[1L]])) {
    as.character(up_df$created_by[[1L]])
  } else {
    pg_actor
  }

  list(
    snapshot_tag = tag,
    created_at = final_created_at,
    created_by = final_created_by,
    plot_count = plot_count,
    veg_count = veg_count,
    bec_version = bec_version,
    taxonomy_version = taxonomy_version,
    manifest_sha256 = manifest_sha256,
    notes = notes_clean,
    artifacts = artifacts_tbl
  )
}

.vpro_master_list_snapshots_cloud <- function(pg, limit_int) {
  resp <- vpro_cloud_request_auth(
    pg = pg,
    method = "GET",
    path = "/api/cloud/v1/snapshots",
    query = list(limit = limit_int),
    action = "List BECMaster cloud snapshots",
    simplify_vector = FALSE
  )
  snaps <- if (is.list(resp$snapshots)) resp$snapshots else list()
  if (length(snaps) == 0L) {
    return(tibble::tibble(
      snapshot_tag = character(),
      created_at = as.POSIXct(character(), tz = "UTC"),
      created_by = character(),
      plot_count = integer(),
      veg_count = integer(),
      bec_version = character(),
      taxonomy_version = character(),
      manifest_sha256 = character(),
      notes = character()
    ))
  }
  get_c <- function(it, k) vpro_auth_scalar_chr(it[[k]], NA_character_)
  get_d <- function(it, k) {
    v <- it[[k]]
    if (is.null(v) || length(v) == 0L || is.na(v[[1L]])) NA_real_ else suppressWarnings(as.double(v[[1L]]))
  }
  veg_dbl <- vapply(snaps, get_d, numeric(1L), "vegCount")
  veg_col <- if (all(is.na(veg_dbl) | abs(veg_dbl) <= .Machine$integer.max)) {
    as.integer(veg_dbl)
  } else {
    veg_dbl
  }
  ts_chr <- vapply(snaps, get_c, character(1L), "createdAt")
  ts_vec <- do.call(c, lapply(ts_chr, vpro_parse_iso8601_utc))

  tibble::tibble(
    snapshot_tag = vapply(snaps, get_c, character(1L), "snapshotTag"),
    created_at = ts_vec,
    created_by = vapply(snaps, get_c, character(1L), "createdBy"),
    plot_count = as.integer(vapply(snaps, get_d, numeric(1L), "plotCount")),
    veg_count = veg_col,
    bec_version = vapply(snaps, get_c, character(1L), "becVersion"),
    taxonomy_version = vapply(snaps, get_c, character(1L), "taxonomyVersion"),
    manifest_sha256 = vapply(snaps, get_c, character(1L), "manifestSha256"),
    notes = vapply(snaps, get_c, character(1L), "notes")
  )
}

#' List published `BECMaster` snapshots
#'
#' Queries `becmaster.snapshots` ordered newest-first (`created_at DESC`) and
#' returns a tidy tibble matching `ListBECMasterSnapshots` in `vpro`.
#'
#' @param pg A `vpro_pg_conn` connection handle.
#' @param limit Positive integer maximum number of snapshot rows to return
#'   (defaults to `100L`).
#' @return A tibble with `snapshot_tag`, `created_at`, `created_by`,
#'   `plot_count`, `veg_count`, `bec_version`, `taxonomy_version`,
#'   `manifest_sha256`, and `notes`.
#' @seealso [vpro_master_publish_snapshot()], [vpro_import_rds()]
#' @export
vpro_master_list_snapshots <- function(pg, limit = 100L) {
  vpro_assert_pg_conn(pg, require_custodian = FALSE)
  limit_int <- vpro_pg_validate_limit(limit, allow_null = FALSE)
  if (vpro_is_cloud_conn(pg)) {
    return(.vpro_master_list_snapshots_cloud(pg, limit_int))
  }

  sql <- paste(
    "SELECT",
    "  snapshot_tag,",
    "  created_at,",
    "  created_by,",
    "  plot_count,",
    "  veg_count,",
    "  bec_version,",
    "  taxonomy_version,",
    "  manifest_sha256,",
    "  notes",
    "FROM becmaster.snapshots",
    "ORDER BY created_at DESC, snapshot_tag DESC",
    "LIMIT $1"
  )
  df <- vpro_pg_query(
    pg,
    sql,
    params = list(as.integer(limit_int)),
    action = "list becmaster.snapshots"
  )

  if (nrow(df) == 0L) {
    return(tibble::tibble(
      snapshot_tag = character(),
      created_at = as.POSIXct(character(), tz = "UTC"),
      created_by = character(),
      plot_count = integer(),
      veg_count = integer(),
      bec_version = character(),
      taxonomy_version = character(),
      manifest_sha256 = character(),
      notes = character()
    ))
  }

  veg_dbl <- suppressWarnings(as.double(as.character(df$veg_count)))
  veg_col <- if (all(is.na(veg_dbl) | abs(veg_dbl) <= .Machine$integer.max)) {
    as.integer(veg_dbl)
  } else {
    veg_dbl
  }

  ts_col <- if (inherits(df$created_at, "POSIXt")) {
    as.POSIXct(df$created_at, tz = "UTC")
  } else {
    as.POSIXct(as.character(df$created_at), tz = "UTC")
  }

  tibble::tibble(
    snapshot_tag = as.character(df$snapshot_tag),
    created_at = ts_col,
    created_by = as.character(df$created_by),
    plot_count = suppressWarnings(as.integer(as.character(df$plot_count))),
    veg_count = veg_col,
    bec_version = as.character(df$bec_version),
    taxonomy_version = as.character(df$taxonomy_version),
    manifest_sha256 = as.character(df$manifest_sha256),
    notes = as.character(df$notes)
  )
}
