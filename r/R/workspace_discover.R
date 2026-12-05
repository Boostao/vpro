# VPro Project Discovery, Schema Inspection & Table Listing ------------------

vpro_project_name <- function(project) {
  if (!is.character(project) || length(project) != 1L || is.na(project) || !grepl("^[A-Za-z][A-Za-z0-9_]{0,30}$", project)) {
    cli::cli_abort(
      "VPro project names must start with a letter, contain only letters, digits, or underscores, and be at most 31 characters.",
      class = c("vpro_error_workspace", "vpro_error")
    )
  }
  project
}

vpro_sqlite_physical_tables <- function(path) {
  con <- vpro_sqlite_ro(path)
  on.exit(DBI::dbDisconnect(con), add = TRUE)
  DBI::dbGetQuery(
    con,
    "SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name"
  )$name
}

# Discover VPro project families in a SQLite database
.vpro_project_discover <- function(path) {
  tables <- vpro_sqlite_physical_tables(path)
  env_tables <- grep("^[A-Za-z][A-Za-z0-9_]{0,30}_Env$", tables, value = TRUE)
  env_tables <- setdiff(env_tables, c("Filtered_Env", "USysEnv", "UsysEnv"))
  projects <- sub("_Env$", "", env_tables)
  if (length(projects) == 0L) {
    return(tibble::tibble(
      project = character(),
      core_tables = integer(),
      optional_tables = integer(),
      complete = logical(),
      version = character()
    ))
  }

  con <- vpro_sqlite_ro(path)
  on.exit(DBI::dbDisconnect(con), add = TRUE)
  meta_map <- character()
  if ("_table_metadata" %in% tables) {
    md <- DBI::dbGetQuery(con, 'SELECT "table_name", "description" FROM "_table_metadata"')
    if (nrow(md) > 0L) {
      meta_map <- stats::setNames(as.character(md$description), as.character(md$table_name))
    }
  }

  rows <- lapply(projects, function(prj) {
    core <- paste0(prj, "_", .vpro_core_project_suffixes)
    opt <- paste0(prj, "_", .vpro_optional_project_suffixes)
    ver <- unname(meta_map[paste0(prj, "_Env")])
    if (length(ver) == 0L || is.na(ver) || !nzchar(ver)) {
      ver <- "Unknown"
    }
    tibble::tibble(
      project = prj,
      core_tables = as.integer(sum(core %in% tables)),
      optional_tables = as.integer(sum(opt %in% tables)),
      complete = all(core %in% tables),
      version = ver
    )
  })
  do.call(rbind, rows)
}

.vpro_project_validate <- function(path, project) {
  project <- vpro_project_name(project)
  tables <- vpro_sqlite_physical_tables(path)
  expected <- paste0(project, "_", .vpro_core_project_suffixes)
  tibble::tibble(
    suffix = .vpro_core_project_suffixes,
    table = expected,
    present = expected %in% tables
  )
}

#' Inspect a VPro project SQLite database for `VP08` compatibility and schema completeness
#'
#' Validates the required 8-table `VP08` family (`_Admin`, `_Audit`, `_Env`,
#' `_Humus`, `_Metadata`, `_Mineral`, `_Other`, `_Veg`) and `_table_metadata`
#' version tag, returning standard compatibility fields (`path`, `project`,
#' `version`, `compatible`, `validation`).
#'
#' @param path Path to a VPro project SQLite database.
#' @param project Optional project prefix inside `path`. When `NULL`, auto-detects
#'   the primary project in `path`.
#' @return A list with `path`, `project`, `version`, `compatible`, and `validation`.
#' @export
vpro_project_inspect <- function(path, project = NULL) {
  path <- normalizePath(path, winslash = "/", mustWork = FALSE)
  if (!file.exists(path)) {
    cli::cli_abort(
      .vpro_cli_escape(paste0("VPro project database does not exist: ", path)),
      class = c("vpro_error_workspace", "vpro_error")
    )
  }
  if (is.null(project)) {
    disc <- .vpro_project_discover(path)
    if (nrow(disc) == 0L) {
      cli::cli_abort(
        .vpro_cli_escape(paste0("Database contains no `<Project>_Env` table: ", path)),
        class = c("vpro_error_workspace", "vpro_error")
      )
    }
    stem <- tools::file_path_sans_ext(basename(path))
    project <- if (stem %in% disc$project) stem else disc$project[[1L]]
  }
  project <- vpro_project_name(project)
  validation <- .vpro_project_validate(path, project)
  dbc <- vpro_sqlite_ro(path)
  on.exit(DBI::dbDisconnect(dbc), add = TRUE)
  version <- "Unknown"
  if (DBI::dbExistsTable(dbc, "_table_metadata")) {
    res <- DBI::dbGetQuery(
      dbc,
      'SELECT "description" FROM "_table_metadata" WHERE "table_name" = ?',
      params = list(paste0(project, "_Env"))
    )
    if (nrow(res) == 1L && !is.na(res$description[[1L]]) && nzchar(res$description[[1L]])) {
      version <- as.character(res$description[[1L]])
    }
  }
  list(
    path = path,
    project = project,
    version = version,
    compatible = identical(version, "VP08") && all(validation$present),
    validation = validation
  )
}

vpro_resolve_table_suffix <- function(tables, requested, suffix, default_prefix = NULL) {
  pattern <- paste0("_", suffix, "$")
  candidates <- grep(pattern, tables, value = TRUE, ignore.case = TRUE)
  candidates <- candidates[!grepl("^USys", candidates, ignore.case = TRUE)]
  if (is.null(requested) || is.na(requested) || !nzchar(trimws(requested)) || identical(tolower(trimws(requested)), "none")) {
    if (identical(tolower(trimws(as.character(requested))), "none")) {
      return(NULL)
    }
    if (!is.null(default_prefix)) {
      def_tbl <- paste0(default_prefix, "_", suffix)
      hit <- candidates[tolower(candidates) == tolower(def_tbl)]
      if (length(hit) >= 1L) return(hit[[1L]])
    }
    if (length(candidates) >= 1L) {
      return(candidates[[1L]])
    }
    return(NULL)
  }
  req <- trimws(requested)
  req_full <- if (grepl(pattern, req, ignore.case = TRUE)) req else paste0(req, "_", suffix)
  hit <- candidates[tolower(candidates) == tolower(req_full)]
  if (length(hit) == 0L) {
    cli::cli_abort(
      .vpro_cli_escape(paste0(
        "Table `",
        req_full,
        "` was not found. Available `*",
        "_",
        suffix,
        "` tables: ",
        if (length(candidates)) paste(candidates, collapse = ", ") else "<none>"
      )),
      class = c("vpro_error_workspace", "vpro_error")
    )
  }
  hit[[1L]]
}

.vpro_support_db_required_tables <- function(name) {
  switch(
    tolower(basename(as.character(name))),
    "vlists.db" = "USysAllSpecs",
    "vuser.db" = "USysUserSpp",
    "vpro64.db" = "USysEnvTable",
    "vmetadata.db" = "ProjectMetadata",
    "vmessageboard.db" = "tblMessageBoard",
    "vpics.db" = "tblVPics",
    character()
  )
}

.vpro_is_valid_support_db <- function(path, name = basename(path)) {
  if (!is.character(path) || length(path) != 1L || is.na(path) || !nzchar(path)) {
    return(FALSE)
  }
  if (!file.exists(path) || dir.exists(path)) {
    return(FALSE)
  }
  sz <- file.info(path)$size
  if (is.na(sz) || sz <= 0) {
    return(FALSE)
  }
  req_tbls <- .vpro_support_db_required_tables(name)
  tryCatch(
    {
      con <- vpro_sqlite_ro(path)
      on.exit(if (DBI::dbIsValid(con)) DBI::dbDisconnect(con), add = TRUE)
      tbls <- DBI::dbGetQuery(
        con,
        "SELECT name FROM sqlite_master WHERE type = 'table'"
      )$name
      if (length(req_tbls) == 0L) {
        TRUE
      } else {
        all(tolower(req_tbls) %in% tolower(as.character(tbls)))
      }
    },
    error = function(e) FALSE
  )
}

vpro_same_dir <- function(a, b) {
  if (is.null(a) || is.null(b) || !nzchar(a) || !nzchar(b)) {
    return(FALSE)
  }
  na <- normalizePath(a, winslash = "/", mustWork = FALSE)
  nb <- normalizePath(b, winslash = "/", mustWork = FALSE)
  if (.Platform$OS.type == "windows" || identical(tolower(Sys.info()[["sysname"]]), "darwin")) {
    identical(tolower(na), tolower(nb))
  } else {
    identical(na, nb)
  }
}

vpro_find_support_db <- function(name, data_dir, project_dir = NULL) {
  candidates <- character()
  has_data_dir <- !is.null(data_dir) && nzchar(data_dir)
  has_proj_dir <- !is.null(project_dir) && nzchar(project_dir)
  if (has_proj_dir && (!has_data_dir || !vpro_same_dir(project_dir, data_dir))) {
    candidates <- c(
      candidates,
      file.path(project_dir, "database-family", name),
      file.path(project_dir, name)
    )
  }
  if (has_data_dir) {
    candidates <- c(
      candidates,
      file.path(data_dir, "database-family", name),
      file.path(data_dir, name)
    )
  }
  for (cand in unique(candidates)) {
    if (.vpro_is_valid_support_db(cand, name)) {
      return(normalizePath(cand, winslash = "/", mustWork = TRUE))
    }
  }
  vpro_bundled_db(name)
}

.vpro_support_db_filenames <- tolower(c(
  "vpro64.db",
  "vlists.db",
  "vlists-lookup.db",
  "vuser.db",
  "vmetadata.db",
  "vmessageboard.db",
  "vpics.db",
  "bec.db",
  "working-unit.db",
  "site-codes.db",
  "soil-codes.db",
  "parent-codes.db",
  "region-codes.db",
  "geology-codes.db",
  "plot-quality-site.db"
))

.vpro_find_workspace_project_db <- function(data_dir, base) {
  if (is.null(data_dir) || !nzchar(data_dir)) {
    return(character())
  }
  target_lower <- tolower(paste0(base, ".db"))
  if (target_lower %in% .vpro_support_db_filenames) {
    return(character())
  }
  direct <- c(
    file.path(data_dir, "projects", paste0(base, ".db")),
    file.path(data_dir, paste0(base, ".db"))
  )
  hits <- direct[file.exists(direct) & !dir.exists(direct)]
  if (length(hits) > 0L) {
    return(hits[[1L]])
  }
  for (d in c(file.path(data_dir, "projects"), data_dir)) {
    if (!dir.exists(d)) {
      next
    }
    entries <- list.files(d, full.names = FALSE)
    m <- entries[tolower(entries) == target_lower]
    if (length(m) > 0L) {
      cand <- file.path(d, m[[1L]])
      if (file.exists(cand) && !dir.exists(cand)) {
        return(cand)
      }
    }
  }
  character()
}

#' Discover and list VPro projects in a workspace, directory, or `.db` file
#'
#' @param ws Optional `vpro_workspace` handle. When supplied (and `path` is not
#'   overridden), inspects `ws$project_path` and scans `ws$data_dir` and
#'   `file.path(ws$data_dir, "projects")` for `.db` project files.
#' @param path Optional directory or single `.db` file path to inspect (defaults
#'   to [vpro_data_dir()]).
#' @return A tibble with `project`, `path`, `version`, `complete`,
#'   `core_tables`, `optional_tables`, and `n_plots`.
#' @export
vpro_list_projects <- function(ws = NULL, path = vpro_data_dir()) {
  empty_tbl <- tibble::tibble(
    project = character(),
    path = character(),
    version = character(),
    complete = logical(),
    core_tables = integer(),
    optional_tables = integer(),
    n_plots = integer()
  )
  db_files <- character()
  if (!is.null(ws) && missing(path)) {
    vpro_assert_workspace(ws)
    db_files <- unique(c(
      ws$project_path,
      Sys.glob(file.path(ws$data_dir, "*.db")),
      Sys.glob(file.path(ws$data_dir, "projects", "*.db"))
    ))
  } else if (is.character(path) && length(path) == 1L && !is.na(path) && nzchar(trimws(path))) {
    p_clean <- trimws(path)
    if (file.exists(p_clean) && !dir.exists(p_clean)) {
      db_files <- p_clean
    } else if (dir.exists(p_clean)) {
      db_files <- unique(c(
        Sys.glob(file.path(p_clean, "*.db")),
        Sys.glob(file.path(p_clean, "projects", "*.db"))
      ))
    }
  }
  support_names <- tolower(c(
    "vpro64.db",
    "vlists.db",
    "vlists-lookup.db",
    "vuser.db",
    "vmetadata.db",
    "vmessageboard.db",
    "vpics.db",
    "bec.db",
    "working-unit.db",
    "site-codes.db",
    "soil-codes.db",
    "parent-codes.db",
    "region-codes.db",
    "geology-codes.db",
    "plot-quality-site.db"
  ))
  db_files <- db_files[file.exists(db_files) & !(tolower(basename(db_files)) %in% support_names)]
  if (length(db_files) == 0L) {
    return(empty_tbl)
  }
  rows <- list()
  for (p in sort(unique(as.character(normalizePath(db_files, winslash = "/", mustWork = TRUE))), method = "radix")) {
    disc <- tryCatch(.vpro_project_discover(p), error = function(e) NULL)
    if (is.null(disc) || nrow(disc) == 0L) {
      next
    }
    dbc <- vpro_sqlite_ro(p)
    tryCatch(
      {
        for (i in seq_len(nrow(disc))) {
          prj <- disc$project[[i]]
          n_plots <- tryCatch(
            as.integer(DBI::dbGetQuery(dbc, paste0("SELECT COUNT(*) AS n FROM ", vpro_quote_ident(paste0(prj, "_Env"))))$n[[1L]]),
            error = function(e) NA_integer_
          )
          rows[[length(rows) + 1L]] <- tibble::tibble(
            project = prj,
            path = p,
            version = disc$version[[i]],
            complete = disc$complete[[i]],
            core_tables = disc$core_tables[[i]],
            optional_tables = disc$optional_tables[[i]],
            n_plots = n_plots
          )
        }
      },
      finally = {
        if (DBI::dbIsValid(dbc)) {
          DBI::dbDisconnect(dbc)
        }
      }
    )
  }
  if (length(rows) == 0L) {
    return(empty_tbl)
  }
  do.call(rbind, rows)
}

vpro_list_suffixed_tables <- function(db_path, suffix, active_name = NULL, count_distinct = NULL) {
  tables <- vpro_sqlite_physical_tables(db_path)
  pat <- paste0("_", suffix, "$")
  hits <- grep(pat, tables, value = TRUE, ignore.case = TRUE)
  hits <- hits[!grepl("^USys", hits, ignore.case = TRUE)]
  if (length(hits) == 0L) {
    return(tibble::tibble(
      name = character(),
      table = character(),
      n_rows = integer(),
      n_distinct = integer(),
      active = logical()
    ))
  }
  dbc <- vpro_sqlite_ro(db_path)
  on.exit(DBI::dbDisconnect(dbc), add = TRUE)
  rows <- lapply(hits, function(tbl) {
    qt <- vpro_quote_ident(tbl)
    n_rows <- as.integer(DBI::dbGetQuery(dbc, paste0("SELECT COUNT(*) AS n FROM ", qt))$n[[1L]])
    n_dist <- if (!is.null(count_distinct) && count_distinct %in% DBI::dbListFields(dbc, tbl)) {
      as.integer(DBI::dbGetQuery(
        dbc,
        paste0("SELECT COUNT(DISTINCT ", vpro_quote_ident(count_distinct), ") AS n FROM ", qt)
      )$n[[1L]])
    } else {
      NA_integer_
    }
    tibble::tibble(
      name = sub(pat, "", tbl, ignore.case = TRUE),
      table = tbl,
      n_rows = n_rows,
      n_distinct = n_dist,
      active = !is.null(active_name) && identical(tolower(tbl), tolower(active_name))
    )
  })
  do.call(rbind, rows)
}

#' List site-unit (`*_SU`) tables in a workspace
#'
#' @param ws A `vpro_workspace` handle.
#' @return A tibble with `name`, `table`, `n_plots`, `n_units`, and `active`.
#' @export
vpro_list_su <- function(ws) {
  vpro_assert_workspace(ws)
  res <- vpro_list_suffixed_tables(ws$su_path, "SU", ws$su, count_distinct = "SiteUnit")
  names(res)[names(res) == "n_rows"] <- "n_plots"
  names(res)[names(res) == "n_distinct"] <- "n_units"
  res
}

#' List classification hierarchy (`*_Hierarchy`) tables in a workspace
#'
#' @param ws A `vpro_workspace` handle.
#' @return A tibble with `name`, `table`, `n_nodes`, and `active`.
#' @export
vpro_list_hierarchies <- function(ws) {
  vpro_assert_workspace(ws)
  res <- vpro_list_suffixed_tables(ws$hierarchy_path, "Hierarchy", ws$hierarchy)
  res$n_distinct <- NULL
  names(res)[names(res) == "n_rows"] <- "n_nodes"
  res
}

#' List species lump (`*_Lump`) tables in a workspace
#'
#' @param ws A `vpro_workspace` handle.
#' @return A tibble with `name`, `table`, `n_rows`, `n_lump_codes`, and `active`.
#' @export
vpro_list_lumps <- function(ws) {
  vpro_assert_workspace(ws)
  res <- vpro_list_suffixed_tables(ws$lump_path, "Lump", ws$lump, count_distinct = "LumpCode")
  names(res)[names(res) == "n_distinct"] <- "n_lump_codes"
  res
}
