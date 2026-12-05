# Cross-OS VPro Desktop Workspace Connection & Switching ---------------------

.vpro_nonempty_cfg_str <- function(val) {
  if (is.null(val)) {
    return(NULL)
  }
  s <- trimws(as.character(val))
  if (nzchar(s)) s else NULL
}

.vpro_existing_cfg_file <- function(val) {
  s <- .vpro_nonempty_cfg_str(val)
  if (!is.null(s) && file.exists(s) && !dir.exists(s)) {
    normalizePath(s, winslash = "/", mustWork = TRUE)
  } else {
    NULL
  }
}

.vpro_apply_cfg_selections <- function(cfg_cur, su, hierarchy, lump) {
  list(
    su = if (is.null(su)) .vpro_nonempty_cfg_str(cfg_cur$CurrPlotlist) else su,
    su_db_override = .vpro_existing_cfg_file(cfg_cur$SUPath),
    hierarchy = if (is.null(hierarchy)) .vpro_nonempty_cfg_str(cfg_cur$CurrHierarchy) else hierarchy,
    hier_db_override = .vpro_existing_cfg_file(cfg_cur$HierarchyPath),
    lump = if (is.null(lump)) .vpro_nonempty_cfg_str(cfg_cur$CurrLump) else lump
  )
}

.vpro_connect_auto_discover <- function(data_dir, config_dir, cfg_cur, su, hierarchy, lump) {
  cfg_prj <- .vpro_nonempty_cfg_str(cfg_cur$CurrProject)
  cfg_prj_path <- .vpro_nonempty_cfg_str(cfg_cur$ProjectPath)
  candidates <- character()
  if (!is.null(cfg_prj_path)) {
    candidates <- c(candidates, cfg_prj_path)
    if (!is.null(cfg_prj)) {
      candidates <- c(candidates, file.path(cfg_prj_path, paste0(cfg_prj, ".db")))
    }
  }
  if (!is.null(cfg_prj)) {
    candidates <- c(
      candidates,
      file.path(data_dir, "projects", paste0(cfg_prj, ".db")),
      file.path(data_dir, paste0(cfg_prj, ".db"))
    )
  }
  existing <- candidates[file.exists(candidates) & !dir.exists(candidates)]
  if (length(existing) > 0L) {
    project_path <- normalizePath(existing[[1L]], winslash = "/", mustWork = TRUE)
    project_name <- cfg_prj
  } else {
    listed <- vpro_list_projects(path = data_dir)
    if (nrow(listed) == 0L) {
      cli::cli_abort(
        .vpro_cli_escape(c(
          "No VPro project database was found in the workspace.",
          "i" = paste0("Checked data_dir: ", data_dir),
          "i" = "Pass an explicit `.db` path or call `vpro_connect(\"Sample\")` for the bundled Sample workspace."
        )),
        class = c("vpro_error_workspace", "vpro_error")
      )
    }
    project_path <- listed$path[[1L]]
    project_name <- listed$project[[1L]]
  }
  sel <- .vpro_apply_cfg_selections(cfg_cur, su, hierarchy, lump)
  list(
    early_return = NULL,
    project_path = project_path,
    project_name = project_name,
    data_dir = data_dir,
    config_dir = config_dir,
    source_kind = "workspace",
    su = sel$su,
    su_db_override = sel$su_db_override,
    hierarchy = sel$hierarchy,
    hier_db_override = sel$hier_db_override,
    lump = sel$lump
  )
}

.vpro_connect_explicit_target <- function(project, data_dir, config_dir, cfg_cur, su, hierarchy, lump) {
  if (!is.character(project) || length(project) != 1L || is.na(project) || !nzchar(trimws(project))) {
    cli::cli_abort(
      "`project` must be NULL or a single non-empty character string.",
      class = c("vpro_error_workspace", "vpro_error")
    )
  }
  req <- trimws(project)
  if (dir.exists(req)) {
    listed <- vpro_list_projects(path = req)
    if (nrow(listed) == 0L) {
      cli::cli_abort(
        .vpro_cli_escape(paste0("No VPro `.db` projects were found in directory: ", req)),
        class = c("vpro_error_workspace", "vpro_error")
      )
    }
    return(list(
      early_return = NULL,
      project_path = listed$path[[1L]],
      project_name = listed$project[[1L]],
      data_dir = normalizePath(req, winslash = "/", mustWork = TRUE),
      config_dir = config_dir,
      source_kind = "directory",
      su = su,
      su_db_override = NULL,
      hierarchy = hierarchy,
      hier_db_override = NULL,
      lump = lump
    ))
  }
  if (file.exists(req)) {
    ext <- tolower(tools::file_ext(req))
    if (ext %in% c("accdb", "mdb")) {
      tmp_db <- tempfile(pattern = "vpro-access-ws-", fileext = ".db")
      imp <- vpro_import_access(req, dest_db = tmp_db)
      return(list(
        early_return = NULL,
        project_path = imp$target_db,
        project_name = imp$target_project,
        data_dir = data_dir,
        config_dir = config_dir,
        source_kind = "access_import",
        su = su,
        su_db_override = NULL,
        hierarchy = hierarchy,
        hier_db_override = NULL,
        lump = lump
      ))
    }
    if (identical(ext, "rds")) {
      return(list(early_return = vpro_import_rds(req, su = su, lump = lump)))
    }
    project_path <- normalizePath(req, winslash = "/", mustWork = TRUE)
    bundled_sample <- normalizePath(vpro_bundled_db("Sample.db"), winslash = "/", mustWork = FALSE)
    return(list(
      early_return = NULL,
      project_path = project_path,
      project_name = NULL,
      data_dir = data_dir,
      config_dir = config_dir,
      source_kind = if (identical(project_path, bundled_sample)) "sample" else "file",
      su = su,
      su_db_override = NULL,
      hierarchy = hierarchy,
      hier_db_override = NULL,
      lump = lump
    ))
  }
  base <- sub("\\.(db|sqlite|sqlite3)$", "", req, ignore.case = TRUE)
  ws_hit <- .vpro_find_workspace_project_db(data_dir, base)
  if (length(ws_hit) > 0L) {
    project_path <- normalizePath(ws_hit, winslash = "/", mustWork = TRUE)
    project_name <- tools::file_path_sans_ext(basename(ws_hit))
    cfg_prj <- .vpro_nonempty_cfg_str(cfg_cur$CurrProject)
    sel <- if (!is.null(cfg_prj) && identical(tolower(cfg_prj), tolower(project_name))) {
      .vpro_apply_cfg_selections(cfg_cur, su, hierarchy, lump)
    } else {
      list(su = su, su_db_override = NULL, hierarchy = hierarchy, hier_db_override = NULL, lump = lump)
    }
    if (is.null(sel$su)) {
      sel$su <- "None"
    }
    return(list(
      early_return = NULL,
      project_path = project_path,
      project_name = project_name,
      data_dir = data_dir,
      config_dir = config_dir,
      source_kind = "workspace",
      su = sel$su,
      su_db_override = sel$su_db_override,
      hierarchy = sel$hierarchy,
      hier_db_override = sel$hier_db_override,
      lump = sel$lump
    ))
  }
  if (identical(tolower(base), "sample")) {
    project_path <- normalizePath(vpro_bundled_db("Sample.db"), winslash = "/", mustWork = TRUE)
    return(list(
      early_return = NULL,
      project_path = project_path,
      project_name = "Sample",
      data_dir = dirname(project_path),
      config_dir = tempdir(),
      source_kind = "sample",
      su = if (is.null(su)) "Sample_SU" else su,
      su_db_override = NULL,
      hierarchy = if (is.null(hierarchy)) "Sample_Hierarchy" else hierarchy,
      hier_db_override = NULL,
      lump = if (is.null(lump)) "Sample_Lump" else lump
    ))
  }
  cli::cli_abort(
    .vpro_cli_escape(paste0("Could not find VPro project `", req, "` as a file or inside `", data_dir, "`.")),
    class = c("vpro_error_workspace", "vpro_error")
  )
}

#' Connect to a live `VPro` workspace, bundled `Sample`, SQLite `.db`, or Access archive
#'
#' Creates a lightweight, read-only-by-default S3 `vpro_workspace` handle.
#' Called with zero arguments (`vpro_connect()`), auto-discovers the user's
#' active `VPro` `config.yml` and VPro Desktop project workspace. Passing `"Sample"`
#' opens the workspace `Sample.db` when present in `data_dir`, or falls back to
#' the bundled read-only 2026 `VP08` `Sample` teaching workspace. Also accepts
#' an explicit project name in `data_dir`, a `.db` / `.sqlite` / `.rds` file
#' path, a directory containing `.db` projects, or an `.accdb` / `.mdb` archive
#' (which is non-destructively converted into a session-temporary `VP08` SQLite
#' file).
#'
#' @param project Optional project name, `"Sample"`, `.db` / `.rds` path,
#'   directory path, or `.accdb`/`.mdb` path. When `NULL`, reads
#'   `Current$CurrProject` from `config.yml` or discovers projects in `data_dir`.
#' @param su Optional site-unit table name (with or without `_SU` suffix), or
#'   `"None"` to disable SU scoping.
#' @param hierarchy Optional hierarchy table name (with or without `_Hierarchy`
#'   suffix).
#' @param lump Optional species lump table name (with or without `_Lump` suffix),
#'   or `"None"`.
#' @param data_dir Workspace data directory (defaults to [vpro_data_dir()]).
#' @param config_dir Workspace configuration directory (defaults to
#'   [vpro_config_dir()]).
#' @return An S3 object of class `vpro_workspace`.
#' @export
vpro_connect <- function(
  project = NULL,
  su = NULL,
  hierarchy = NULL,
  lump = NULL,
  data_dir = vpro_data_dir(),
  config_dir = vpro_config_dir()
) {
  can_fallback_dirs <- !is.null(project) &&
    is.character(project) &&
    length(project) == 1L &&
    !is.na(project) &&
    (file.exists(trimws(project)) || identical(tolower(trimws(project)), "sample"))
  data_dir <- tryCatch(
    vpro_abs_path(data_dir),
    error = function(e) if (missing(data_dir) && can_fallback_dirs) tempdir() else rlang::cnd_signal(e)
  )
  config_dir <- tryCatch(
    vpro_abs_path(config_dir),
    error = function(e) if (missing(config_dir) && can_fallback_dirs) tempdir() else rlang::cnd_signal(e)
  )
  cfg_path <- file.path(config_dir, "config.yml")
  cfg_cur <- list()
  if (file.exists(cfg_path)) {
    parsed <- tryCatch(yaml::read_yaml(cfg_path, readLines.warn = FALSE), error = function(e) NULL)
    if (is.list(parsed) && is.list(parsed$Current)) {
      cfg_cur <- parsed$Current
    }
  }

  target <- if (is.null(project)) {
    .vpro_connect_auto_discover(data_dir, config_dir, cfg_cur, su, hierarchy, lump)
  } else {
    .vpro_connect_explicit_target(project, data_dir, config_dir, cfg_cur, su, hierarchy, lump)
  }
  if (!is.null(target$early_return)) {
    return(target$early_return)
  }

  project_path <- target$project_path
  project_name <- target$project_name
  data_dir <- target$data_dir
  config_dir <- target$config_dir
  source_kind <- target$source_kind

  fams <- .vpro_project_discover(project_path)
  if (nrow(fams) == 0L) {
    cli::cli_abort(
      .vpro_cli_escape(paste0("Database contains no `<Project>_Env` table: ", project_path)),
      class = c("vpro_error_workspace", "vpro_error")
    )
  }
  if (is.null(project_name) || !(project_name %in% fams$project)) {
    stem <- tools::file_path_sans_ext(basename(project_path))
    project_name <- if (stem %in% fams$project) stem else fams$project[[1L]]
  }

  tables <- vpro_sqlite_physical_tables(project_path)
  su_path <- if (!is.null(target$su_db_override)) target$su_db_override else project_path
  su_tables <- if (identical(su_path, project_path)) tables else vpro_sqlite_physical_tables(su_path)
  resolved_su <- tryCatch(
    vpro_resolve_table_suffix(su_tables, target$su, "SU", default_prefix = project_name),
    error = function(e) {
      if (identical(source_kind, "workspace") && is.null(target$su)) NULL else rlang::cnd_signal(e)
    }
  )

  hier_path <- if (!is.null(target$hier_db_override)) target$hier_db_override else project_path
  hier_tables <- if (identical(hier_path, project_path)) tables else vpro_sqlite_physical_tables(hier_path)
  resolved_hier <- tryCatch(
    vpro_resolve_table_suffix(hier_tables, target$hierarchy, "Hierarchy", default_prefix = project_name),
    error = function(e) {
      if (identical(source_kind, "workspace") && is.null(target$hierarchy)) NULL else rlang::cnd_signal(e)
    }
  )

  resolved_lump <- vpro_resolve_table_suffix(tables, target$lump, "Lump", default_prefix = project_name)

  proj_dir <- dirname(project_path)
  structure(
    list(
      project = project_name,
      project_path = project_path,
      su = resolved_su,
      su_path = su_path,
      hierarchy = resolved_hier,
      hierarchy_path = hier_path,
      lump = resolved_lump,
      lump_path = project_path,
      vlists_path = vpro_find_support_db("VLists.db", data_dir, proj_dir),
      vuser_path = vpro_find_support_db("VUser.db", data_dir, proj_dir),
      vpro64_path = vpro_find_support_db("VPro64.db", data_dir, proj_dir),
      vmetadata_path = vpro_find_support_db("VMetaData.db", data_dir, proj_dir),
      data_dir = data_dir,
      config_dir = config_dir,
      source = source_kind
    ),
    class = "vpro_workspace"
  )
}

vpro_assert_workspace <- function(ws) {
  if (inherits(ws, "vpro_pg_conn")) {
    cli::cli_abort(
      c(
        "`ws` is a PostgreSQL `vpro_pg_conn` handle, not a local `vpro_workspace`.",
        "i" = "Use `vpro_master_env(pg, ...)` / `vpro_master_veg(pg, ...)` for direct cloud tibbles, or wrap a filtered cloud subset with `vpro_master_workspace(pg, ...)` / `vpro_master_pull(pg, ...)`."
      ),
      class = c("vpro_error_workspace", "vpro_error")
    )
  }
  if (!inherits(ws, "vpro_workspace") || !is.list(ws) || is.null(ws$project_path) || !file.exists(ws$project_path)) {
    cli::cli_abort(
      "`ws` must be a valid `vpro_workspace` created by `vpro_connect()`.",
      class = c("vpro_error_workspace", "vpro_error")
    )
  }
  invisible(ws)
}

#' Switch active project, SiteUnit (`*_SU`), hierarchy, or lump table on a workspace
#'
#' Returns an updated `vpro_workspace` handle without mutating disk files.
#'
#' @param ws A `vpro_workspace` handle.
#' @param project Optional project prefix inside `ws$project_path`.
#' @param su Optional `*_SU` table name (or `"None"` to clear).
#' @param hierarchy Optional `*_Hierarchy` table name (or `"None"` to clear).
#' @param lump Optional `*_Lump` table name (or `"None"` to clear).
#' @return An updated `vpro_workspace` object.
#' @export
vpro_use <- function(ws, project = NULL, su = NULL, hierarchy = NULL, lump = NULL) {
  vpro_assert_workspace(ws)
  out <- ws
  tables <- vpro_sqlite_physical_tables(out$project_path)
  if (!is.null(project)) {
    fams <- .vpro_project_discover(out$project_path)
    if (!(project %in% fams$project)) {
      cli::cli_abort(
        .vpro_cli_escape(paste0("Project `", project, "` not found in ", out$project_path)),
        class = c("vpro_error_workspace", "vpro_error")
      )
    }
    out$project <- project
  }
  if (!is.null(su)) {
    su_tables <- if (identical(out$su_path, out$project_path)) tables else vpro_sqlite_physical_tables(out$su_path)
    out["su"] <- list(vpro_resolve_table_suffix(su_tables, su, "SU", default_prefix = out$project))
  }
  if (!is.null(hierarchy)) {
    h_tables <- if (identical(out$hierarchy_path, out$project_path)) tables else vpro_sqlite_physical_tables(out$hierarchy_path)
    out["hierarchy"] <- list(vpro_resolve_table_suffix(h_tables, hierarchy, "Hierarchy", default_prefix = out$project))
  }
  if (!is.null(lump)) {
    out["lump"] <- list(vpro_resolve_table_suffix(tables, lump, "Lump", default_prefix = out$project))
  }
  out
}

#' Open an explicit read-only in-memory DuckDB coordinator across workspace SQLite DBs
#'
#' Attaches `<Project>.db` as `project`, `VLists.db` as `vlists`, and `VUser.db`
#' as `vuser` in `READ_ONLY` mode via DuckDB's SQLite scanner. The caller owns
#' the returned `DBI` connection and should close it with `DBI::dbDisconnect()`.
#'
#' @param ws A `vpro_workspace` handle.
#' @return A `DBI` connection to an in-memory `duckdb` instance.
#' @export
vpro_duckdb <- function(ws) {
  vpro_assert_workspace(ws)
  rlang::check_installed("duckdb", reason = "to run cross-database DuckDB SQLite queries.")
  dcon <- DBI::dbConnect(duckdb::duckdb(), dbdir = ":memory:")
  ok <- FALSE
  on.exit(if (!ok && DBI::dbIsValid(dcon)) DBI::dbDisconnect(dcon, shutdown = TRUE), add = TRUE)
  DBI::dbExecute(dcon, paste0("ATTACH ", DBI::dbQuoteString(dcon, ws$project_path), " AS project (TYPE SQLITE, READ_ONLY)"))
  DBI::dbExecute(dcon, paste0("ATTACH ", DBI::dbQuoteString(dcon, ws$vlists_path), " AS vlists (TYPE SQLITE, READ_ONLY)"))
  DBI::dbExecute(dcon, paste0("ATTACH ", DBI::dbQuoteString(dcon, ws$vuser_path), " AS vuser (TYPE SQLITE, READ_ONLY)"))
  ok <- TRUE
  dcon
}

#' @export
print.vpro_workspace <- function(x, ...) {
  dbc <- vpro_sqlite_ro(x$project_path)
  on.exit(DBI::dbDisconnect(dbc), add = TRUE)
  n_env <- tryCatch(
    DBI::dbGetQuery(dbc, paste0("SELECT COUNT(*) AS n FROM ", vpro_quote_ident(paste0(x$project, "_Env"))))$n[[1L]],
    error = function(e) NA_integer_
  )
  n_su <- if (!is.null(x$su)) {
    dbc_su <- if (identical(x$su_path, x$project_path)) dbc else vpro_sqlite_ro(x$su_path)
    if (!identical(x$su_path, x$project_path)) {
      on.exit(DBI::dbDisconnect(dbc_su), add = TRUE)
    }
    tryCatch(
      DBI::dbGetQuery(dbc_su, paste0("SELECT COUNT(*) AS n FROM ", vpro_quote_ident(x$su)))$n[[1L]],
      error = function(e) NA_integer_
    )
  } else {
    NA_integer_
  }
  cli::cli_h3("vpro_workspace: {.val {x$project}} ({x$source})")
  cli::cli_bullets(c(
    "*" = paste0("Database: {.path {x$project_path}} (", n_env, " plots)"),
    "*" = paste0(
      "Active SU: {.val {if (is.null(x$su)) '<none>' else x$su}}",
      if (!is.na(n_su)) paste0(" (", n_su, " assignments)") else ""
    ),
    "*" = "Hierarchy: {.val {if (is.null(x$hierarchy)) '<none>' else x$hierarchy}} | Lump: {.val {if (is.null(x$lump)) '<none>' else x$lump}}"
  ))
  invisible(x)
}

#' @export
summary.vpro_workspace <- function(object, ...) {
  list(
    project = object$project,
    project_path = object$project_path,
    su = object$su,
    hierarchy = object$hierarchy,
    lump = object$lump,
    projects = vpro_list_projects(object),
    su_tables = vpro_list_su(object),
    hierarchies = vpro_list_hierarchies(object),
    lumps = vpro_list_lumps(object)
  )
}
