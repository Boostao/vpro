# Guarded Project Write-Back Validation, Audit & Transaction Helpers ---------

.vpro_protected_db_basenames <- c(
  "vlists.db",
  "vpro64.db",
  "vuser.db",
  "vmetadata.db",
  "vmessageboard.db",
  "vpics.db",
  "vlists.db.gz",
  "vpro64.db.gz",
  "bec.db",
  "working-unit.db",
  "site-codes.db",
  "soil-codes.db",
  "parent-codes.db"
)

.vpro_rsidecar_history_ddl <- paste(
  'CREATE TABLE IF NOT EXISTS main."__VPRO_RSidecarHistory" (',
  '  "ID" INTEGER PRIMARY KEY AUTOINCREMENT,',
  '  "CreatedAt" TEXT NOT NULL,',
  '  "Action" TEXT NOT NULL,',
  '  "DetailsJSON" TEXT NOT NULL',
  ')'
)

.vpro_child_identity_ddl <- paste(
  'CREATE TABLE IF NOT EXISTS main."__VPRO_ChildIdentity" (',
  '  "ChildTable" TEXT NOT NULL,',
  '  "ID" INTEGER NOT NULL,',
  '  PRIMARY KEY ("ChildTable", "ID")',
  ')'
)

vpro_is_protected_support_db <- function(path, con = NULL) {
  if (!is.character(path) || length(path) != 1L || is.na(path) || !nzchar(path)) {
    return(TRUE)
  }
  bname <- tolower(basename(path))
  if (bname %in% .vpro_protected_db_basenames) {
    return(TRUE)
  }
  if (!is.null(con) && is.list(con)) {
    norm_p <- normalizePath(path, winslash = "/", mustWork = FALSE)
    sup_paths <- c(con$vlists_path, con$vpro64_path, con$vuser_path, con$vmetadata_path)
    sup_paths <- sup_paths[!is.na(sup_paths) & nzchar(sup_paths)]
    if (length(sup_paths) > 0L) {
      norm_sup <- normalizePath(sup_paths, winslash = "/", mustWork = FALSE)
      if (norm_p %in% norm_sup) {
        return(TRUE)
      }
    }
  }
  FALSE
}

vpro_is_bundled_package_path <- function(path) {
  if (!is.character(path) || length(path) != 1L || is.na(path) || !nzchar(path)) {
    return(FALSE)
  }
  norm_target <- normalizePath(path, winslash = "/", mustWork = FALSE)
  pkg_dir <- system.file(package = "vpro")
  if (nzchar(pkg_dir)) {
    norm_pkg <- normalizePath(pkg_dir, winslash = "/", mustWork = FALSE)
    if (identical(norm_target, norm_pkg)) {
      return(TRUE)
    }
  }
  roots <- character()
  pkg_ext_dir <- system.file("extdata", package = "vpro")
  if (nzchar(pkg_ext_dir)) {
    roots <- c(roots, normalizePath(pkg_ext_dir, winslash = "/", mustWork = FALSE))
  }
  ext_dir <- vpro_bundled_file("extdata", must_work = FALSE)
  if (nzchar(ext_dir)) {
    roots <- c(roots, normalizePath(ext_dir, winslash = "/", mustWork = FALSE))
  }
  cache_dir <- file.path(tempdir(), "vpro-extdata-cache")
  if (nzchar(cache_dir)) {
    roots <- c(roots, normalizePath(cache_dir, winslash = "/", mustWork = FALSE))
  }
  roots <- unique(roots[nzchar(roots)])
  for (rt in roots) {
    if (identical(norm_target, rt) || startsWith(norm_target, paste0(rt, "/"))) {
      return(TRUE)
    }
  }
  FALSE
}

vpro_assert_writable_project_db <- function(db_path, con = NULL) {
  if (!is.character(db_path) || length(db_path) != 1L || is.na(db_path) || !nzchar(trimws(db_path))) {
    cli::cli_abort("Target SQLite database path must be a single non-empty string.", class = c("vpro_error_writeback", "vpro_error"))
  }
  if (!file.exists(db_path) || dir.exists(db_path)) {
    cli::cli_abort(.vpro_cli_escape(paste0("Target SQLite database does not exist: ", db_path)), class = c("vpro_error_writeback", "vpro_error"))
  }
  if (vpro_is_protected_support_db(db_path, con = con)) {
    cli::cli_abort(.vpro_cli_escape(paste0(
      "Refusing write-back to protected VPro system/reference database: ",
      basename(db_path)
    )), class = c("vpro_error_writeback", "vpro_error"))
  }
  if (
    vpro_is_bundled_package_path(db_path) ||
      (!is.null(con) &&
        identical(con$source, "sample") &&
        identical(
          normalizePath(db_path, winslash = "/", mustWork = FALSE),
          normalizePath(vpro_bundled_db("Sample.db"), winslash = "/", mustWork = FALSE)
        ))
  ) {
    cli::cli_abort(.vpro_cli_escape(paste0(
      "Refusing write-back to read-only installed `vpro` package database: ",
      db_path,
      ". Copy the database to a user workspace before writing."
    )), class = c("vpro_error_writeback", "vpro_error"))
  }
  normalizePath(db_path, winslash = "/", mustWork = TRUE)
}

vpro_with_immediate_tx <- function(db_path, fn, con = NULL) {
  resolved <- vpro_assert_writable_project_db(db_path, con = con)
  dbc <- vpro_sqlite_rw_immediate(resolved)
  tx_started <- FALSE
  committed <- FALSE
  on.exit(
    {
      if (tx_started && !committed && DBI::dbIsValid(dbc)) {
        tryCatch(DBI::dbExecute(dbc, "ROLLBACK"), error = function(e) NULL)
      }
      if (DBI::dbIsValid(dbc)) {
        DBI::dbDisconnect(dbc)
      }
    },
    add = TRUE
  )

  DBI::dbExecute(dbc, "BEGIN IMMEDIATE")
  tx_started <- TRUE
  out <- fn(dbc)
  DBI::dbExecute(dbc, "COMMIT")
  committed <- TRUE
  out
}

vpro_normalize_actor <- function(actor) {
  if (is.character(actor) && length(actor) >= 1L && !is.na(actor[[1L]]) && nzchar(trimws(actor[[1L]]))) {
    val <- trimws(enc2utf8(actor[[1L]]))
    if (validUTF8(val)) {
      return(val)
    }
  }
  "VProUser"
}

vpro_assert_safe_prefix <- function(raw_name, full_table, project_name, kind = c("candidate_su", "su", "lump")) {
  kind <- match.arg(kind)
  if (!is.character(raw_name) || length(raw_name) != 1L || is.na(raw_name) || !nzchar(trimws(raw_name))) {
    cli::cli_abort("Target table name must be a single non-empty character string.", class = c("vpro_error_writeback", "vpro_error"))
  }
  nm <- trimws(enc2utf8(raw_name))
  ft <- trimws(enc2utf8(full_table))
  if (!validUTF8(nm) || !validUTF8(ft) || grepl("[\r\n]", nm) || grepl("[\r\n]", ft)) {
    cli::cli_abort("Target table name must be valid UTF-8 without control characters.", class = c("vpro_error_writeback", "vpro_error"))
  }

  # Hard refusal guards: Master* / *Master*, USys*, BECSiteUnit, core VP08 tables
  if (grepl("master", nm, ignore.case = TRUE) || grepl("master", ft, ignore.case = TRUE)) {
    cli::cli_abort(.vpro_cli_escape(paste0(
      "Refusing write-back to Master-protected table `",
      ft,
      "` (`Master*` prefixes are read-only)."
    )), class = c("vpro_error_writeback", "vpro_error"))
  }
  if (grepl("^usys", nm, ignore.case = TRUE) || grepl("^usys", ft, ignore.case = TRUE)) {
    cli::cli_abort(.vpro_cli_escape(paste0(
      "Refusing write-back to system table/view `",
      ft,
      "` (`USys*` objects are protected)."
    )), class = c("vpro_error_writeback", "vpro_error"))
  }
  if (
    grepl("^becsiteunit(_su|_lump)?$", nm, ignore.case = TRUE) ||
      grepl("^becsiteunit(_su|_lump)?$", ft, ignore.case = TRUE)
  ) {
    cli::cli_abort(.vpro_cli_escape(paste0(
      "Refusing write-back to custodian-locked table `",
      ft,
      "` (`BECSiteUnit` is protected)."
    )), class = c("vpro_error_writeback", "vpro_error"))
  }

  core_pat <- paste0("_(", paste(.vpro_core_project_suffixes, collapse = "|"), ")$")
  if (grepl(core_pat, nm, ignore.case = TRUE) || grepl(core_pat, ft, ignore.case = TRUE)) {
    cli::cli_abort(.vpro_cli_escape(paste0(
      "Refusing write-back targeting core VP08 table `",
      ft,
      "`."
    )), class = c("vpro_error_writeback", "vpro_error"))
  }
  if (!is.null(project_name) && nzchar(project_name)) {
    core_exact <- tolower(paste0(project_name, "_", .vpro_core_project_suffixes))
    if (tolower(nm) %in% core_exact || tolower(ft) %in% core_exact) {
      cli::cli_abort(.vpro_cli_escape(paste0("Refusing write-back targeting core VP08 table `", ft, "`.")), class = c("vpro_error_writeback", "vpro_error"))
    }
  }

  invisible(TRUE)
}

vpro_validate_plot_numbers_strict <- function(plot_vec, arg = "PlotNumber") {
  if (!is.character(plot_vec)) {
    cli::cli_abort(.vpro_cli_escape(paste0(
      "`",
      arg,
      "` must be a literal `character` vector (never numeric) to preserve leading zeroes such as '00337'."
    )), class = c("vpro_error_writeback", "vpro_error"))
  }
  if (length(plot_vec) == 0L) {
    cli::cli_abort(.vpro_cli_escape(paste0("`", arg, "` must contain at least one plot.")), class = c("vpro_error_writeback", "vpro_error"))
  }
  if (anyNA(plot_vec) || any(!nzchar(trimws(plot_vec)))) {
    cli::cli_abort(.vpro_cli_escape(paste0("`", arg, "` must not contain `NA` or blank values.")), class = c("vpro_error_writeback", "vpro_error"))
  }
  u16 <- vpro_utf16_len(plot_vec)
  if (anyNA(u16)) {
    cli::cli_abort(.vpro_cli_escape(paste0("`", arg, "` contains malformed UTF-8 or unpaired surrogates.")), class = c("vpro_error_writeback", "vpro_error"))
  }
  if (any(u16 > 7L)) {
    bad <- plot_vec[which(u16 > 7L)[[1L]]]
    cli::cli_abort(.vpro_cli_escape(paste0(
      "`",
      arg,
      "` value '",
      bad,
      "' exceeds VPro's 7-character limit."
    )), class = c("vpro_error_writeback", "vpro_error"))
  }
  if (anyDuplicated(plot_vec) > 0L) {
    dup <- plot_vec[duplicated(plot_vec)][[1L]]
    cli::cli_abort(.vpro_cli_escape(paste0("`", arg, "` must be unique; duplicate plot '", dup, "' found.")), class = c("vpro_error_writeback", "vpro_error"))
  }
  plot_vec
}

vpro_extract_su_memberships <- function(memberships) {
  df <- NULL
  if (is.data.frame(memberships)) {
    df <- memberships
  } else if (inherits(memberships, "vpro_clusters") || is.list(memberships)) {
    for (cand in c("memberships", "assignments", "plots", "data")) {
      if (!is.null(memberships[[cand]]) && is.data.frame(memberships[[cand]])) {
        df <- memberships[[cand]]
        break
      }
    }
    if (is.null(df) && !is.null(memberships$cluster) && !is.null(names(memberships$cluster))) {
      df <- data.frame(
        PlotNumber = as.character(names(memberships$cluster)),
        SiteUnit = as.character(unname(memberships$cluster)),
        stringsAsFactors = FALSE
      )
    }
    if (is.null(df)) {
      df <- tryCatch(as.data.frame(tibble::as_tibble(memberships)), error = function(e) NULL)
    }
  }
  if (is.null(df) || !is.data.frame(df)) {
    cli::cli_abort(
      "`memberships` must be a `vpro_clusters` object or a `data.frame` containing `PlotNumber` and `SiteUnit` (or `Cluster`).",
      class = c("vpro_error_writeback", "vpro_error")
    )
  }

  nms_low <- tolower(names(df))
  p_ix <- match("plotnumber", nms_low)
  if (is.na(p_ix)) {
    p_ix <- match("plot", nms_low)
  }
  if (is.na(p_ix)) {
    p_ix <- match("plot_number", nms_low)
  }
  u_ix <- NA_integer_
  for (col_cand in c("siteunit", "cluster", "clusterunit", "site_unit", "cluster_unit", "unit")) {
    m <- match(col_cand, nms_low)
    if (!is.na(m)) {
      u_ix <- m
      break
    }
  }
  if (is.na(p_ix) || is.na(u_ix)) {
    cli::cli_abort("`memberships` must contain `PlotNumber` and `SiteUnit` (or `Cluster` / `ClusterUnit`) columns.", class = c("vpro_error_writeback", "vpro_error"))
  }

  raw_plots <- df[[p_ix]]
  vpro_validate_plot_numbers_strict(raw_plots, "PlotNumber")

  raw_units <- df[[u_ix]]
  if (anyNA(raw_units)) {
    cli::cli_abort("`SiteUnit` / `Cluster` must not contain `NA` values.", class = c("vpro_error_writeback", "vpro_error"))
  }
  units_chr <- trimws(as.character(raw_units))
  if (any(!nzchar(units_chr))) {
    cli::cli_abort("`SiteUnit` / `Cluster` must not contain blank strings.", class = c("vpro_error_writeback", "vpro_error"))
  }
  u16_units <- vpro_utf16_len(units_chr)
  if (anyNA(u16_units) || any(u16_units > 50L)) {
    cli::cli_abort("`SiteUnit` values must be valid text up to 50 characters.", class = c("vpro_error_writeback", "vpro_error"))
  }

  tibble::tibble(
    PlotNumber = raw_plots,
    SiteUnit = units_chr
  )
}

vpro_reserve_next_id_in_tx <- function(dbc, table_name, id_col = "ID") {
  if (!is.character(table_name) || length(table_name) != 1L || is.na(table_name) || !nzchar(trimws(table_name))) {
    cli::cli_abort("`table_name` must be a single non-empty table name.", class = c("vpro_error_writeback", "vpro_error"))
  }
  raw_unquoted <- gsub('""', '"', sub('^"(.*)"$', "\\1", trimws(enc2utf8(table_name))))
  found_tbl <- DBI::dbGetQuery(
    dbc,
    "SELECT name FROM main.sqlite_master WHERE type = 'table' AND name = ? COLLATE NOCASE",
    params = list(raw_unquoted)
  )
  if (nrow(found_tbl) == 0L) {
    cli::cli_abort(.vpro_cli_escape(paste0("Target child table `", raw_unquoted, "` does not exist in SQLite database.")), class = c("vpro_error_writeback", "vpro_error"))
  }
  unquoted <- as.character(found_tbl$name[[1L]])
  qt <- vpro_quote_ident(unquoted)
  qid <- vpro_quote_ident(id_col)

  DBI::dbExecute(dbc, .vpro_child_identity_ddl)

  sql_parts <- c(
    paste0(
      "SELECT CAST(", qid, " AS INTEGER) AS id_val FROM main.", qt,
      " WHERE typeof(", qid, ") = 'integer' AND ", qid, " > 0 AND ", qid, " <= 2147483647"
    ),
    paste(
      'SELECT "ID" AS id_val FROM main."__VPRO_ChildIdentity"',
      'WHERE "ChildTable" COLLATE NOCASE IN (?, ?) AND typeof("ID") = \'integer\' AND "ID" > 0 AND "ID" <= 2147483647'
    )
  )
  sql_params <- list(qt, unquoted)

  last_sep <- regexpr("_[^_]+$", unquoted)
  if (last_sep > 1L) {
    project_pfx <- substr(unquoted, 1L, last_sep - 1L)
    suffix_part <- substr(unquoted, last_sep, nchar(unquoted))
    if (tolower(suffix_part) != "_audit") {
      audit_cand <- paste0(project_pfx, "_Audit")
      audit_found <- DBI::dbGetQuery(
        dbc,
        "SELECT name FROM main.sqlite_master WHERE type = 'table' AND name = ? COLLATE NOCASE",
        params = list(audit_cand)
      )
      if (nrow(audit_found) > 0L) {
        q_audit <- vpro_quote_ident(as.character(audit_found$name[[1L]]))
        plain_sfx <- substring(suffix_part, 2L)
        sql_parts <- c(
          sql_parts,
          paste0(
            'SELECT "ID" AS id_val FROM main.', q_audit,
            ' WHERE "Table" COLLATE NOCASE IN (?, ?, ?) AND typeof("ID") = \'integer\' AND "ID" > 0 AND "ID" <= 2147483647'
          )
        )
        sql_params <- c(sql_params, list(suffix_part, unquoted, plain_sfx))
      }
    }
  }

  used_df <- DBI::dbGetQuery(
    dbc,
    paste0(paste(sql_parts, collapse = " UNION "), " ORDER BY id_val ASC"),
    params = sql_params
  )
  used_num <- if (nrow(used_df) > 0L) as.numeric(used_df$id_val[!is.na(used_df$id_val)]) else numeric()
  used_num <- sort(unique(used_num[is.finite(used_num) & used_num >= 1 & used_num <= .Machine$integer.max]))

  if (length(used_num) == 0L) {
    next_int <- 1L
  } else {
    max_used <- used_num[[length(used_num)]]
    if (max_used < .Machine$integer.max) {
      next_int <- as.integer(max_used + 1)
    } else {
      candidate <- 1
      for (u in used_num) {
        if (u > candidate) {
          break
        }
        if (candidate >= .Machine$integer.max) {
          cli::cli_abort(.vpro_cli_escape(paste0("Child ID space exhausted for table `", unquoted, "`.")), class = c("vpro_error_writeback", "vpro_error"))
        }
        candidate <- candidate + 1
      }
      next_int <- as.integer(candidate)
    }
  }

  DBI::dbExecute(
    dbc,
    paste(
      'INSERT OR IGNORE INTO main."__VPRO_ChildIdentity" ("ChildTable", "ID")',
      "SELECT ?, ? WHERE NOT EXISTS (",
      '  SELECT 1 FROM main."__VPRO_ChildIdentity"',
      '  WHERE "ChildTable" COLLATE NOCASE IN (?, ?) AND "ID" = ?',
      ")"
    ),
    params = list(qt, next_int, qt, unquoted, next_int)
  )
  next_int
}

vpro_append_rsidecar_history_in_tx <- function(dbc, action, details) {
  DBI::dbExecute(dbc, .vpro_rsidecar_history_ddl)
  now_iso <- format(Sys.time(), "%Y-%m-%dT%H:%M:%SZ", tz = "UTC")
  payload <- as.character(jsonlite::toJSON(details, auto_unbox = TRUE, null = "null"))
  DBI::dbExecute(
    dbc,
    'INSERT INTO main."__VPRO_RSidecarHistory" ("CreatedAt", "Action", "DetailsJSON") VALUES (?, ?, ?)',
    params = list(now_iso, as.character(action), payload)
  )
  invisible(TRUE)
}

vpro_append_project_audit_in_tx <- function(
  dbc,
  project_name,
  actor,
  table_name,
  edit_field,
  before_val,
  after_val,
  plot_number = NA_character_,
  child_id = NA_integer_
) {
  audit_cand <- paste0(project_name, "_Audit")
  found <- DBI::dbGetQuery(
    dbc,
    "SELECT name FROM main.sqlite_master WHERE type = 'table' AND name = ? COLLATE NOCASE",
    params = list(audit_cand)
  )
  if (nrow(found) == 0L) {
    cli::cli_abort(
      .vpro_cli_escape(paste0("Required project audit table `", audit_cand, "` does not exist; aborting write-back.")),
      class = c("vpro_error_writeback", "vpro_error")
    )
  }
  actual_audit <- as.character(found$name[[1L]])
  q_audit <- vpro_quote_ident(actual_audit)
  flds <- DBI::dbListFields(dbc, actual_audit)

  now_ts <- format(Sys.time(), "%Y-%m-%d %H:%M:%S", tz = "UTC")
  plot_param <- if (is.na(plot_number) || !nzchar(trimws(plot_number))) NA_character_ else as.character(plot_number)

  if ("ID" %in% flds) {
    id_param <- if (is.null(child_id) || length(child_id) == 0L || is.na(child_id[[1L]])) {
      NA_integer_
    } else {
      as.integer(child_id[[1L]])
    }
    DBI::dbExecute(
      dbc,
      paste0(
        "INSERT INTO main.",
        q_audit,
        ' ("Project", "User", "PlotNumber", "Table", "EditField", "EditWhen", "BeforeEdit", "AfterEdit", "Restore", "Flag", "ID") ',
        "VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?)"
      ),
      params = list(
        as.character(project_name),
        vpro_normalize_actor(actor),
        plot_param,
        as.character(table_name),
        as.character(edit_field),
        now_ts,
        as.character(before_val),
        as.character(after_val),
        id_param
      )
    )
  } else {
    DBI::dbExecute(
      dbc,
      paste0(
        "INSERT INTO main.",
        q_audit,
        ' ("Project", "User", "PlotNumber", "Table", "EditField", "EditWhen", "BeforeEdit", "AfterEdit", "Restore", "Flag") ',
        "VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, 0)"
      ),
      params = list(
        as.character(project_name),
        vpro_normalize_actor(actor),
        plot_param,
        as.character(table_name),
        as.character(edit_field),
        now_ts,
        as.character(before_val),
        as.character(after_val)
      )
    )
  }
  invisible(TRUE)
}

vpro_find_existing_table_ci <- function(dbc, table_name) {
  res <- DBI::dbGetQuery(
    dbc,
    "SELECT name, type FROM main.sqlite_master WHERE name = ? COLLATE NOCASE",
    params = list(table_name)
  )
  if (nrow(res) == 0L) {
    return(NULL)
  }
  if (any(tolower(res$type) == "view")) {
    cli::cli_abort(.vpro_cli_escape(paste0("Refusing write-back targeting SQLite view `", res$name[[1L]], "`.")), class = c("vpro_error_writeback", "vpro_error"))
  }
  as.character(res$name[[1L]])
}

vpro_upsert_table_metadata_in_tx <- function(dbc, table_name, version_tag) {
  DBI::dbExecute(
    dbc,
    'CREATE TABLE IF NOT EXISTS main."_table_metadata" ("table_name" TEXT PRIMARY KEY, "description" TEXT)'
  )
  DBI::dbExecute(
    dbc,
    'DELETE FROM main."_table_metadata" WHERE "table_name" = ? COLLATE NOCASE',
    params = list(table_name)
  )
  DBI::dbExecute(
    dbc,
    'INSERT INTO main."_table_metadata" ("table_name", "description") VALUES (?, ?)',
    params = list(table_name, version_tag)
  )
  invisible(TRUE)
}
