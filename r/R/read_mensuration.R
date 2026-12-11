# Tidy FS882 Mensuration Readers (_TreePlot & _Trees) ------------------------

.vpro_tree_plot_schema <- c(
  PlotNumber = "character",
  SubPlot = "character",
  MeasurementID = "integer",
  MensurationID = "character",
  Zone = "character",
  SubZone = "character",
  FIZ = "character",
  TreeSurveyor = "character",
  Date = "character",
  CruisePlot = "logical",
  CWDPlot = "logical",
  WildlifePlot = "logical",
  InformalPlot = "logical",
  SiteIndexPlot = "logical",
  BAF = "double",
  DBHLimit = "double",
  StandAge = "integer",
  PlotSize = "double",
  SeralStage = "character",
  FSRegionDistrict = "character",
  Location = "character",
  BECSiteUnit = "character",
  StandAgeVPro = "integer",
  SiteSeries = "character",
  Comment = "character",
  DataSource = "character"
)

.vpro_trees_schema <- c(
  PlotNumber = "character",
  SubPlot = "character",
  MeasurementID = "integer",
  TreeNum = "integer",
  TreeSpp = "character",
  DBH = "double",
  DBHClass = "double",
  TotalHtCalc = "double",
  HeightClass = "double",
  CountAge = "integer",
  CountHT = "double",
  TotalAge = "integer",
  AgeNote = "character",
  TreeHealth = "integer",
  TreeOrigin = "character",
  Conks = "integer",
  BlindConks = "integer",
  Scars = "integer",
  ForkOrCrook = "integer",
  FrostCrack = "integer",
  Mistletoe = "integer",
  RottenBranch = "integer",
  DeadOrBrokenTop = "integer",
  DamageType = "character",
  DamageSeverity = "character",
  CrownClass = "character",
  Ht2LiveCrown = "double",
  Appearance = "integer",
  CrownCondition = "integer",
  BarkRetention = "integer",
  WoodCondition = "integer",
  LichenLoading = "integer",
  MossLoading = "integer",
  WildLifeUse = "character",
  TreeNotes = "character",
  LiveDead = "character",
  CuVolume = "double",
  SPH = "double",
  BasalArea = "double",
  SiteIndexID = "integer",
  SiteIndex = "double",
  SiteIndex24 = "double",
  SI50 = "double"
)

.vpro_empty_typed_tibble <- function(schema) {
  cols <- lapply(unname(schema), function(tp) {
    switch(
      tp,
      character = character(),
      integer = integer(),
      double = numeric(),
      logical = logical(),
      character()
    )
  })
  names(cols) <- names(schema)
  tibble::as_tibble(cols)
}

.vpro_coerce_mensuration_df <- function(df, schema) {
  if (nrow(df) == 0L) {
    return(.vpro_empty_typed_tibble(schema))
  }
  out <- vector("list", length(schema))
  names(out) <- names(schema)
  for (col_nm in names(schema)) {
    tp <- schema[[col_nm]]
    raw_v <- df[[col_nm]]
    if (is.null(raw_v)) {
      raw_v <- rep(NA, nrow(df))
    }
    out[[col_nm]] <- switch(
      tp,
      character = as.character(raw_v),
      integer = suppressWarnings(as.integer(raw_v)),
      double = suppressWarnings(as.numeric(raw_v)),
      logical = vpro_access_to_logical(raw_v),
      as.character(raw_v)
    )
  }
  tibble::as_tibble(out)
}

.vpro_mensuration_resolve_source <- function(project_db, prefix = NULL, plots = NULL, scope = "project") {
  if (!is.null(prefix)) {
    if (!is.character(prefix) || length(prefix) != 1L || is.na(prefix) || !nzchar(trimws(prefix))) {
      cli::cli_abort(
        "`prefix` must be NULL or a single non-empty project name string.",
        class = c("vpro_error_read", "vpro_error")
      )
    }
    prefix <- trimws(prefix)
  }
  if (!is.null(plots)) {
    if (!is.character(plots)) {
      cli::cli_abort(
        "`plots` must be NULL or a character vector of `PlotNumber` values.",
        class = c("vpro_error_read", "vpro_error")
      )
    }
    plots <- unique(plots[!is.na(plots) & nzchar(plots)])
  }

  if (inherits(project_db, "vpro_pg_conn")) {
    cli::cli_abort(
      "`project_db` must be a local `vpro_workspace` handle or `.db` file path, not a cloud connection.",
      class = c("vpro_error_workspace", "vpro_error")
    )
  }
  if (inherits(project_db, "vpro_workspace")) {
    vpro_assert_workspace(project_db)
    db_path <- normalizePath(project_db$project_path, winslash = "/", mustWork = TRUE)
    eff_prefix <- if (is.null(prefix)) project_db$project else prefix
    scoped_plots <- if (identical(scope, "su") && !is.null(project_db$su)) {
      vpro_site_units(project_db)$PlotNumber
    } else {
      NULL
    }
    if (!is.null(plots)) {
      scoped_plots <- if (is.null(scoped_plots)) plots else intersect(scoped_plots, plots)
    }
    return(list(db_path = db_path, prefix = eff_prefix, scoped_plots = scoped_plots))
  }

  if (!is.character(project_db) || length(project_db) != 1L || is.na(project_db) || !nzchar(trimws(project_db))) {
    cli::cli_abort(
      "`project_db` must be a `vpro_workspace` handle or a path to an existing VPro project `.db` file.",
      class = c("vpro_error_workspace", "vpro_error")
    )
  }
  if (identical(scope, "su")) {
    cli::cli_abort(
      '`scope = "su"` requires a `vpro_workspace` handle from `vpro_connect()`.',
      class = c("vpro_error_read", "vpro_error")
    )
  }
  p_clean <- trimws(project_db)
  if (!file.exists(p_clean) || dir.exists(p_clean)) {
    cli::cli_abort(
      .vpro_cli_escape(paste0("VPro project database does not exist: ", p_clean)),
      class = c("vpro_error_workspace", "vpro_error")
    )
  }
  list(
    db_path = normalizePath(p_clean, winslash = "/", mustWork = TRUE),
    prefix = prefix,
    scoped_plots = plots
  )
}

.vpro_mensuration_detect_prefix <- function(tables, db_path, prefix = NULL) {
  if (!is.null(prefix)) {
    return(prefix)
  }
  stem <- tools::file_path_sans_ext(basename(db_path))
  non_sys <- tables[!grepl("^USys", tables, ignore.case = TRUE)]

  m_tbls <- grep("_(TreePlot|Trees)$", non_sys, value = TRUE, ignore.case = TRUE)
  m_prefixes <- unique(sub("_(TreePlot|Trees)$", "", m_tbls, ignore.case = TRUE))

  env_tbls <- grep("^[A-Za-z][A-Za-z0-9_]{0,30}_Env$", non_sys, value = TRUE)
  env_tbls <- setdiff(env_tbls, c("Filtered_Env"))
  env_prefixes <- sub("_Env$", "", env_tbls)

  pick_best <- function(candidates) {
    if (length(candidates) == 0L) {
      return(NA_character_)
    }
    if (stem %in% candidates) {
      return(stem)
    }
    ci <- candidates[tolower(candidates) == tolower(stem)]
    if (length(ci) >= 1L) {
      return(ci[[1L]])
    }
    candidates[[1L]]
  }

  if (length(env_prefixes) > 0L) {
    if (stem %in% env_prefixes) {
      return(stem)
    }
    ci_env <- env_prefixes[tolower(env_prefixes) == tolower(stem)]
    if (length(ci_env) >= 1L) {
      return(ci_env[[1L]])
    }
    with_mens <- env_prefixes[tolower(env_prefixes) %in% tolower(m_prefixes)]
    if (length(with_mens) >= 1L) {
      return(with_mens[[1L]])
    }
    return(env_prefixes[[1L]])
  }

  pick_best(m_prefixes)
}

.vpro_mensuration_find_table <- function(tables, prefix, suffix) {
  if (is.na(prefix) || !nzchar(prefix)) {
    return(NA_character_)
  }
  non_sys <- tables[!grepl("^USys", tables, ignore.case = TRUE)]
  target <- paste0(prefix, "_", suffix)
  if (target %in% non_sys) {
    return(target)
  }
  hit <- non_sys[tolower(non_sys) == tolower(target)]
  if (length(hit) >= 1L) {
    return(hit[[1L]])
  }
  NA_character_
}

.vpro_mensuration_read_table <- function(dbc, tbl_name, schema, scoped_plots, kind) {
  if (is.na(tbl_name) || !nzchar(tbl_name)) {
    return(.vpro_empty_typed_tibble(schema))
  }
  if (!is.null(scoped_plots) && length(scoped_plots) == 0L) {
    return(.vpro_empty_typed_tibble(schema))
  }

  actual_fields <- DBI::dbListFields(dbc, tbl_name)
  lower_map <- stats::setNames(actual_fields, tolower(actual_fields))
  if (!("plotnumber" %in% names(lower_map))) {
    return(.vpro_empty_typed_tibble(schema))
  }

  plot_q <- vpro_quote_ident(lower_map[["plotnumber"]])
  tbl_q <- vpro_quote_ident(tbl_name)
  sel_exprs <- vapply(
    names(schema),
    function(col_nm) {
      key <- tolower(col_nm)
      if (key %in% names(lower_map)) {
        act_q <- vpro_quote_ident(lower_map[[key]])
        if (col_nm %in% c("PlotNumber", "SubPlot")) {
          paste0("CAST(", act_q, " AS TEXT) AS ", vpro_quote_ident(col_nm))
        } else {
          paste0(act_q, " AS ", vpro_quote_ident(col_nm))
        }
      } else {
        paste0("NULL AS ", vpro_quote_ident(col_nm))
      }
    },
    character(1)
  )
  sel_sql <- paste(sel_exprs, collapse = ", ")

  if (!is.null(scoped_plots)) {
    u_plots <- unique(as.character(scoped_plots))
    chunks <- split(u_plots, ceiling(seq_along(u_plots) / 450L))
    parts <- lapply(chunks, function(ch) {
      ph_txt <- paste(rep("?", length(ch)), collapse = ",")
      ph_blb <- paste(rep("CAST(? AS BLOB)", length(ch)), collapse = ",")
      q <- paste0(
        "SELECT ",
        sel_sql,
        " FROM ",
        tbl_q,
        " WHERE typeof(",
        plot_q,
        ") = 'text' AND ",
        plot_q,
        " IN (",
        ph_txt,
        ") AND CAST(",
        plot_q,
        " AS BLOB) IN (",
        ph_blb,
        ") ORDER BY rowid"
      )
      DBI::dbGetQuery(dbc, q, params = as.list(c(ch, ch)))
    })
    raw_df <- do.call(rbind, parts)
  } else {
    q <- paste0(
      "SELECT ",
      sel_sql,
      " FROM ",
      tbl_q,
      " WHERE typeof(",
      plot_q,
      ") = 'text' ORDER BY rowid"
    )
    raw_df <- DBI::dbGetQuery(dbc, q)
  }

  res <- .vpro_coerce_mensuration_df(raw_df, schema)
  if (nrow(res) > 1L) {
    if (identical(kind, "tree_plot")) {
      ord <- order(
        res$PlotNumber,
        tolower(res$SubPlot),
        res$SubPlot,
        res$MeasurementID,
        na.last = TRUE,
        method = "radix"
      )
    } else {
      ord <- order(
        res$PlotNumber,
        tolower(res$SubPlot),
        res$SubPlot,
        res$MeasurementID,
        res$TreeNum,
        seq_len(nrow(res)),
        na.last = TRUE,
        method = "radix"
      )
    }
    res <- res[ord, , drop = FALSE]
  }
  tibble::as_tibble(res)
}

#' Read FS882 tree mensuration tables (`_TreePlot` and `_Trees`)
#'
#' Opens a live VPro project file (`.db`) or [vpro_connect()] workspace in
#' read-only mode without file-locking conflicts and reads optional FS882
#' mensuration records: plot-level headers (`<Project>_TreePlot`, 26 columns)
#' and individual tree measurements (`<Project>_Trees`, 43 columns).
#'
#' Preserves literal leading zeroes in `PlotNumber` (such as `"0002801"`),
#' converts the five Access Yes/No plot type flags (`CruisePlot`, `CWDPlot`,
#' `WildlifePlot`, `InformalPlot`, `SiteIndexPlot`) to R `logical` values, and
#' returns empty typed tibbles when mensuration tables are not present in the
#' project.
#'
#' @param project_db A `vpro_workspace` handle from [vpro_connect()] or a path
#'   to an existing VPro project `.db` file (including standalone tree-only
#'   project databases).
#' @param prefix Optional project table prefix override (for example `"SIBEC"`).
#'   When `NULL`, uses `project_db$project` for a workspace handle or
#'   auto-detects the project prefix in the `.db` file.
#' @param plots Optional character vector of `PlotNumber` values to keep
#'   (preserving leading zeroes).
#' @param scope Either `"project"` (all plots in the mensuration tables,
#'   default) or `"su"` (restrict to active Site Unit assignments when
#'   `project_db` is a `vpro_workspace`).
#' @return An S3 object of class `vpro_mensuration` containing `project`,
#'   `path`, `has_tables`, `has_tree_plot`, `has_trees`, `tree_plot_table`,
#'   `trees_table`, `tree_plot` (26-column tibble), and `trees` (43-column
#'   tibble).
#' @export
vpro_read_mensuration <- function(
  project_db,
  prefix = NULL,
  plots = NULL,
  scope = c("project", "su")
) {
  scope <- match.arg(scope)
  src <- .vpro_mensuration_resolve_source(project_db, prefix = prefix, plots = plots, scope = scope)

  dbc <- vpro_sqlite_ro(src$db_path)
  on.exit(DBI::dbDisconnect(dbc), add = TRUE)

  tables <- DBI::dbGetQuery(
    dbc,
    "SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name"
  )$name
  resolved_prefix <- .vpro_mensuration_detect_prefix(tables, src$db_path, prefix = src$prefix)
  tp_tbl <- .vpro_mensuration_find_table(tables, resolved_prefix, "TreePlot")
  t_tbl <- .vpro_mensuration_find_table(tables, resolved_prefix, "Trees")

  has_tp <- !is.na(tp_tbl)
  has_t <- !is.na(t_tbl)
  tp_df <- .vpro_mensuration_read_table(dbc, tp_tbl, .vpro_tree_plot_schema, src$scoped_plots, kind = "tree_plot")
  t_df <- .vpro_mensuration_read_table(dbc, t_tbl, .vpro_trees_schema, src$scoped_plots, kind = "trees")

  structure(
    list(
      project = resolved_prefix,
      path = src$db_path,
      has_tables = has_tp || has_t,
      has_tree_plot = has_tp,
      has_trees = has_t,
      tree_plot_table = tp_tbl,
      trees_table = t_tbl,
      tree_plot = tp_df,
      trees = t_df
    ),
    class = "vpro_mensuration"
  )
}

#' Read plot-level tree mensuration headers (`<Project>_TreePlot`)
#'
#' Extracts the 26-column `<Project>_TreePlot` table from a live VPro workspace
#' or `.db` file with literal character `PlotNumber` values and logical plot
#' type flags (`CruisePlot`, `CWDPlot`, `WildlifePlot`, `InformalPlot`,
#' `SiteIndexPlot`). Returns an empty 26-column typed tibble when the table is
#' absent.
#'
#' @param ws A `vpro_workspace` handle from [vpro_connect()] or a path to an
#'   existing VPro project `.db` file.
#' @param scope Either `"su"` (restrict to active Site Unit assignments when
#'   `ws` is a `vpro_workspace` with an active `*_SU` table, otherwise all
#'   plots) or `"project"` (all plots). Defaults to `"project"` when `ws` is a
#'   file path.
#' @param plots Optional character vector of `PlotNumber` values to keep.
#' @param prefix Optional project table prefix override.
#' @return A 26-column tibble of `<Project>_TreePlot` rows.
#' @export
vpro_tree_plot <- function(ws, scope = c("su", "project"), plots = NULL, prefix = NULL) {
  eff_scope <- if (missing(scope) && !inherits(ws, "vpro_workspace")) "project" else match.arg(scope)
  vpro_read_mensuration(project_db = ws, prefix = prefix, plots = plots, scope = eff_scope)$tree_plot
}

#' Read individual tree mensuration measurements (`<Project>_Trees`)
#'
#' Extracts the 43-column `<Project>_Trees` table (DBH, height, age, pathology,
#' crown condition, volume, stems per hectare, basal area, and site index
#' fields) from a live VPro workspace or `.db` file with literal character
#' `PlotNumber` values. Returns an empty 43-column typed tibble when the table
#' is absent.
#'
#' @inheritParams vpro_tree_plot
#' @return A 43-column tibble of `<Project>_Trees` rows.
#' @export
vpro_trees <- function(ws, scope = c("su", "project"), plots = NULL, prefix = NULL) {
  eff_scope <- if (missing(scope) && !inherits(ws, "vpro_workspace")) "project" else match.arg(scope)
  vpro_read_mensuration(project_db = ws, prefix = prefix, plots = plots, scope = eff_scope)$trees
}

#' @export
print.vpro_mensuration <- function(x, ...) {
  cli::cli_h3("vpro_mensuration: {.val {if (is.na(x$project)) '<none>' else x$project}}")
  if (!isTRUE(x$has_tables)) {
    cli::cli_bullets(c(
      "*" = "Mensuration tables: none present in {.path {x$path}}"
    ))
    return(invisible(x))
  }
  cli::cli_bullets(c(
    "*" = "TreePlot headers: {nrow(x$tree_plot)} row{?s} ({length(unique(x$tree_plot$PlotNumber))} plot{?s})",
    "*" = "Trees measured: {nrow(x$trees)} row{?s} ({length(unique(x$trees$PlotNumber))} plot{?s})"
  ))
  invisible(x)
}

#' @export
as_tibble.vpro_mensuration <- function(x, ...) {
  x$trees
}
