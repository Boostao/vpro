# Tidy VP08 Plot, Site-Unit & Quality Filter Readers -------------------------

#' Test whether a SiteUnit name carries a BEC modifier suffix
#'
#' Detects `.support`, `.poor`, `.nudum` (case-insensitive) and `$`/`?`
#' tentative/questionable unit prefixes/suffixes when `include_tentative = TRUE`.
#'
#' @param site_unit Character vector of site-unit labels.
#' @param include_tentative Logical; if `TRUE`, also flags `$` and `?` markers.
#' @return Logical vector of the same length as `site_unit`.
#' @export
vpro_is_modifier_unit <- function(site_unit, include_tentative = FALSE) {
  su <- ifelse(is.na(site_unit), "", trimws(as.character(site_unit)))
  is_mod <- grepl("\\.(support|poor|nudum)($|[^A-Za-z0-9])", su, ignore.case = TRUE)
  if (isTRUE(include_tentative)) {
    is_mod <- is_mod | grepl("(\\$|\\?)", su)
  }
  is_mod
}

#' Read plot-to-SiteUnit assignments (`*_SU`)
#'
#' @param ws A `vpro_workspace` handle.
#' @param su Optional `*_SU` table name override. Defaults to `ws$su`.
#' @param exclude_modifiers Logical; if `TRUE`, removes `.support`, `.poor`, and
#'   `.nudum` units.
#' @return A tibble with literal character `PlotNumber` and `SiteUnit`.
#' @export
vpro_site_units <- function(ws, su = NULL, exclude_modifiers = FALSE) {
  vpro_assert_workspace(ws)
  su_tbl <- if (is.null(su)) {
    ws$su
  } else {
    tables <- vpro_sqlite_physical_tables(ws$su_path)
    vpro_resolve_table_suffix(tables, su, "SU", default_prefix = ws$project)
  }
  if (is.null(su_tbl)) {
    return(tibble::tibble(PlotNumber = character(), SiteUnit = character()))
  }
  dbc <- vpro_sqlite_ro(ws$su_path)
  on.exit(DBI::dbDisconnect(dbc), add = TRUE)
  df <- DBI::dbGetQuery(
    dbc,
    paste0(
      'SELECT CAST("PlotNumber" AS TEXT) AS "PlotNumber", ',
      'CAST("SiteUnit" AS TEXT) AS "SiteUnit" FROM ',
      vpro_quote_ident(su_tbl),
      ' WHERE typeof("PlotNumber") = \'text\' AND TRIM("PlotNumber") <> \'\'',
      ' AND "SiteUnit" IS NOT NULL AND TRIM(CAST("SiteUnit" AS TEXT)) <> \'\'',
      ' ORDER BY "PlotNumber", "SiteUnit"'
    )
  )
  df <- unique(df)
  if (isTRUE(exclude_modifiers) && nrow(df) > 0L) {
    df <- df[!vpro_is_modifier_unit(df$SiteUnit), , drop = FALSE]
  }
  tibble::as_tibble(df)
}

#' Filter plots by VPro `DataQuality`, lexical `BEC_Use`, and modifier rules
#'
#' Matches VPro Desktop quality-control filtering: ranks `SitePlotQuality`,
#' `VegPlotQuality`, and `SoilPlotQuality` via `USysTableOfLists`
#' (`ListName = 'DataQuality'`), applies case-insensitive lexical
#' `BEC_Use >= bec_min` when `bec_min` is supplied, and optionally drops
#' `.support/.poor/.nudum` units.
#'
#' @param ws A `vpro_workspace` handle.
#' @param site_min,veg_min,soil_min Inclusive minimum `DataQuality` labels
#'   (e.g. `"Poor"`, `"Fair"`, `"Good"`, `"Excellent"`).
#' @param include_site_missing,include_veg_missing,include_soil_missing Whether
#'   missing or unlisted quality values pass each criterion.
#' @param bec_min Optional lexical minimum for `BEC_Use` (`NULL` disables).
#' @param include_bec_missing Whether missing `BEC_Use` values pass when
#'   `bec_min` is supplied.
#' @param exclude_modifiers Logical; if `TRUE`, excludes `.support`, `.poor`,
#'   and `.nudum` units.
#' @param scope Either `"su"` (active SU plots) or `"project"` (all `_Env` plots).
#' @return A list with `selected` tibble, `removed` tibble, and `thresholds`.
#' @export
vpro_filter_plots <- function(
  ws,
  site_min = "Poor",
  veg_min = "Poor",
  soil_min = "Poor",
  include_site_missing = TRUE,
  include_veg_missing = TRUE,
  include_soil_missing = TRUE,
  bec_min = NULL,
  include_bec_missing = TRUE,
  exclude_modifiers = FALSE,
  scope = c("su", "project")
) {
  vpro_assert_workspace(ws)
  scope <- match.arg(scope)

  dbc_vlists <- vpro_sqlite_ro(ws$vlists_path)
  on.exit(DBI::dbDisconnect(dbc_vlists), add = TRUE)
  levels <- DBI::dbGetQuery(
    dbc_vlists,
    paste(
      'SELECT "Item", "ItemOrder" FROM "USysTableOfLists"',
      'WHERE "ListName" = \'DataQuality\' COLLATE NOCASE',
      'AND "Item" IS NOT NULL AND "ItemOrder" IS NOT NULL',
      'ORDER BY "ItemOrder", "Item" COLLATE NOCASE'
    )
  )
  all_items <- tolower(
    DBI::dbGetQuery(
      dbc_vlists,
      'SELECT DISTINCT "Item" FROM "USysTableOfLists" WHERE "Item" IS NOT NULL'
    )$Item
  )
  lvl_keys <- tolower(levels$Item)
  resolve_thresh <- function(val, arg) {
    ix <- match(tolower(trimws(val)), lvl_keys)
    if (is.na(ix)) {
      cli::cli_abort(.vpro_cli_escape(paste0("`", arg, "` is not a configured DataQuality level: ", val)), class = c("vpro_error_read", "vpro_error"))
    }
    list(label = levels$Item[[ix]], order = as.numeric(levels$ItemOrder[[ix]]))
  }
  t_site <- resolve_thresh(site_min, "site_min")
  t_veg <- resolve_thresh(veg_min, "veg_min")
  t_soil <- resolve_thresh(soil_min, "soil_min")

  dbc <- vpro_sqlite_ro(ws$project_path)
  on.exit(DBI::dbDisconnect(dbc), add = TRUE)
  env_q <- vpro_quote_ident(paste0(ws$project, "_Env"))
  adm_tbl <- paste0(ws$project, "_Admin")
  adm_q <- vpro_quote_ident(adm_tbl)
  adm_fields <- DBI::dbListFields(dbc, adm_tbl)
  bec_expr <- if ("BEC_Use" %in% adm_fields) 'CAST(admin."BEC_Use" AS TEXT)' else 'CAST(NULL AS TEXT)'

  if (identical(scope, "su") && !is.null(ws$su)) {
    su_df <- vpro_site_units(ws, exclude_modifiers = exclude_modifiers)
    env_adm <- DBI::dbGetQuery(
      dbc,
      paste0(
        'SELECT CAST(env."PlotNumber" AS TEXT) AS "PlotNumber", ',
        'CAST(admin."SitePlotQuality" AS TEXT) AS "SitePlotQuality", ',
        'CAST(admin."VegPlotQuality" AS TEXT) AS "VegPlotQuality", ',
        'CAST(admin."SoilPlotQuality" AS TEXT) AS "SoilPlotQuality", ',
        bec_expr,
        ' AS "BEC_Use", ',
        'CASE WHEN admin."Plot" IS NOT NULL THEN 1 ELSE 0 END AS "has_admin" ',
        'FROM ',
        env_q,
        ' AS env LEFT JOIN ',
        adm_q,
        ' AS admin ON env."PlotNumber" = admin."Plot" AND typeof(admin."Plot") = \'text\' AND CAST(env."PlotNumber" AS BLOB) = CAST(admin."Plot" AS BLOB) ',
        'WHERE typeof(env."PlotNumber") = \'text\''
      )
    )
    m_ix <- match(su_df$PlotNumber, env_adm$PlotNumber)
    src <- data.frame(
      PlotNumber = su_df$PlotNumber,
      SiteUnit = su_df$SiteUnit,
      SitePlotQuality = env_adm$SitePlotQuality[m_ix],
      VegPlotQuality = env_adm$VegPlotQuality[m_ix],
      SoilPlotQuality = env_adm$SoilPlotQuality[m_ix],
      BEC_Use = env_adm$BEC_Use[m_ix],
      complete_plot = !is.na(m_ix) & !is.na(env_adm$has_admin[m_ix]) & env_adm$has_admin[m_ix] == 1L,
      stringsAsFactors = FALSE
    )
  } else {
    su_df <- vpro_site_units(ws, exclude_modifiers = FALSE)
    su_map <- stats::setNames(su_df$SiteUnit, su_df$PlotNumber)
    src <- DBI::dbGetQuery(
      dbc,
      paste0(
        'SELECT CAST(env."PlotNumber" AS TEXT) AS "PlotNumber", ',
        'CAST(admin."SitePlotQuality" AS TEXT) AS "SitePlotQuality", ',
        'CAST(admin."VegPlotQuality" AS TEXT) AS "VegPlotQuality", ',
        'CAST(admin."SoilPlotQuality" AS TEXT) AS "SoilPlotQuality", ',
        bec_expr,
        ' AS "BEC_Use", ',
        'CASE WHEN admin."Plot" IS NOT NULL THEN 1 ELSE 0 END AS "has_admin" ',
        'FROM ',
        env_q,
        ' AS env LEFT JOIN ',
        adm_q,
        ' AS admin ON env."PlotNumber" = admin."Plot" AND typeof(admin."Plot") = \'text\' AND CAST(env."PlotNumber" AS BLOB) = CAST(admin."Plot" AS BLOB) ',
        'WHERE typeof(env."PlotNumber") = \'text\' ORDER BY env."PlotNumber"'
      )
    )
    src$SiteUnit <- unname(su_map[src$PlotNumber])
    src$complete_plot <- src$has_admin == 1
    if (isTRUE(exclude_modifiers)) {
      src <- src[!vpro_is_modifier_unit(src$SiteUnit), , drop = FALSE]
    }
  }

  qual_pass <- function(vals, thresh_ord, inc_missing) {
    ords <- as.numeric(levels$ItemOrder[match(tolower(vals), lvl_keys)])
    unmatched <- is.na(ords)
    collides <- !is.na(vals) & tolower(vals) %in% all_items
    (!unmatched & ords >= thresh_ord) | (unmatched & !collides & isTRUE(inc_missing))
  }
  s_ok <- qual_pass(src$SitePlotQuality, t_site$order, include_site_missing)
  v_ok <- qual_pass(src$VegPlotQuality, t_veg$order, include_veg_missing)
  so_ok <- qual_pass(src$SoilPlotQuality, t_soil$order, include_soil_missing)
  b_ok <- if (is.null(bec_min)) {
    rep(TRUE, nrow(src))
  } else {
    thr_low <- tolower(enc2utf8(as.character(bec_min)))
    miss <- is.na(src$BEC_Use)
    cmp <- rep(FALSE, nrow(src))
    if (any(!miss)) {
      cmp[!miss] <- vapply(
        src$BEC_Use[!miss],
        function(val) {
          vl <- tolower(enc2utf8(val))
          identical(vl, thr_low) || sort(c(vl, thr_low), method = "radix")[[1L]] == thr_low
        },
        logical(1)
      )
    }
    cmp | (miss & isTRUE(include_bec_missing))
  }

  keep <- src$complete_plot & s_ok & v_ok & so_ok & b_ok
  selected <- tibble::tibble(
    PlotNumber = as.character(src$PlotNumber[keep]),
    SiteUnit = as.character(src$SiteUnit[keep])
  )

  rem_idx <- which(!keep)
  if (length(rem_idx) == 0L) {
    removed <- tibble::tibble(
      PlotNumber = character(),
      SiteUnit = character(),
      SitePlotQuality = character(),
      VegPlotQuality = character(),
      SoilPlotQuality = character(),
      BEC_Use = character(),
      failed_criteria = character()
    )
  } else {
    reasons <- vapply(
      rem_idx,
      function(i) {
        r <- character()
        if (!src$complete_plot[[i]]) {
          r <- c(r, "Project")
        }
        if (src$complete_plot[[i]] && !s_ok[[i]]) {
          r <- c(r, "Site")
        }
        if (src$complete_plot[[i]] && !v_ok[[i]]) {
          r <- c(r, "Veg")
        }
        if (src$complete_plot[[i]] && !so_ok[[i]]) {
          r <- c(r, "Soil")
        }
        if (src$complete_plot[[i]] && !b_ok[[i]]) {
          r <- c(r, "BEC")
        }
        paste(r, collapse = ",")
      },
      character(1)
    )
    removed <- tibble::tibble(
      PlotNumber = as.character(src$PlotNumber[rem_idx]),
      SiteUnit = as.character(src$SiteUnit[rem_idx]),
      SitePlotQuality = as.character(src$SitePlotQuality[rem_idx]),
      VegPlotQuality = as.character(src$VegPlotQuality[rem_idx]),
      SoilPlotQuality = as.character(src$SoilPlotQuality[rem_idx]),
      BEC_Use = as.character(src$BEC_Use[rem_idx]),
      failed_criteria = reasons
    )
  }

  list(
    selected = selected,
    removed = removed,
    thresholds = list(site = t_site, veg = t_veg, soil = t_soil, bec = bec_min)
  )
}

#' Read tidy plot environment and administration records (`_Env` + `_Admin`)
#'
#' Preserves literal leading-zero `PlotNumber`s (`typeof("PlotNumber") = 'text'`),
#' joins `_Admin` (`PlotNumber == Plot`) and active `SiteUnit` (`*_SU`), converts
#' Access `-1/0` booleans to R `logical`, and optionally filters by `DataQuality`
#' and modifier suffixes.
#'
#' @param ws A `vpro_workspace` handle.
#' @param scope Either `"su"` (restrict to active `ws$su` when set, else all
#'   project plots) or `"project"` (all `_Env` plots with `SiteUnit` left-joined).
#' @param include_admin Logical; if `TRUE`, joins `_Admin` columns.
#' @param filter_quality Optional quality filter: `NULL`/`FALSE` (none), `TRUE`
#'   (default `"Poor"` thresholds), a single `DataQuality` string (e.g. `"Fair"`),
#'   or a named list of arguments passed to [vpro_filter_plots()].
#' @param exclude_modifiers Logical; if `TRUE`, excludes `.support`, `.poor`, and
#'   `.nudum` site units.
#' @param columns Optional character vector of `_Env`/`_Admin` column names to
#'   project from SQLite (`PlotNumber` is always retained). Defaults to `NULL`
#'   (all columns).
#' @return A tibble of plot environment records.
#' @export
vpro_env <- function(
  ws,
  scope = c("su", "project"),
  include_admin = TRUE,
  filter_quality = NULL,
  exclude_modifiers = FALSE,
  columns = NULL
) {
  vpro_assert_workspace(ws)
  scope <- match.arg(scope)

  dbc <- vpro_sqlite_ro(ws$project_path)
  on.exit(DBI::dbDisconnect(dbc), add = TRUE)

  env_tbl <- paste0(ws$project, "_Env")
  adm_tbl <- paste0(ws$project, "_Admin")
  env_fields <- DBI::dbListFields(dbc, env_tbl)
  if (!is.null(columns)) {
    req_cols <- unique(c("PlotNumber", as.character(columns)))
    env_fields <- env_fields[tolower(env_fields) %in% tolower(req_cols)]
  }
  env_select <- vapply(
    env_fields,
    function(f) {
      qf <- vpro_quote_ident(f)
      if (identical(f, "PlotNumber")) {
        'CAST(env."PlotNumber" AS TEXT) AS "PlotNumber"'
      } else {
        paste0("env.", qf, " AS ", qf)
      }
    },
    character(1)
  )

  join_sql <- ""
  adm_select <- character()
  if (isTRUE(include_admin) && DBI::dbExistsTable(dbc, adm_tbl)) {
    adm_fields <- setdiff(DBI::dbListFields(dbc, adm_tbl), c("Plot", env_fields))
    if (!is.null(columns)) {
      adm_fields <- adm_fields[tolower(adm_fields) %in% tolower(as.character(columns))]
    }
    if (length(adm_fields) > 0L) {
      adm_select <- vapply(
        adm_fields,
        function(f) {
          qf <- vpro_quote_ident(f)
          paste0("admin.", qf, " AS ", qf)
        },
        character(1)
      )
      join_sql <- paste0(
        " LEFT JOIN ",
        vpro_quote_ident(adm_tbl),
        ' AS admin ON env."PlotNumber" = admin."Plot" AND typeof(admin."Plot") = \'text\' AND CAST(env."PlotNumber" AS BLOB) = CAST(admin."Plot" AS BLOB)'
      )
    }
  }

  su_scoped <- identical(scope, "su") && !is.null(ws$su)
  su_df <- vpro_site_units(ws, exclude_modifiers = if (su_scoped) exclude_modifiers else FALSE)

  if (su_scoped) {
    u_plots <- unique(su_df$PlotNumber)
    if (length(u_plots) == 0L) {
      df <- DBI::dbGetQuery(
        dbc,
        paste0("SELECT ", paste(c(env_select, adm_select), collapse = ", "), " FROM ", vpro_quote_ident(env_tbl), " AS env", join_sql, " WHERE 1 = 0")
      )
    } else {
      chunks <- split(u_plots, ceiling(seq_along(u_plots) / 450L))
      parts <- lapply(chunks, function(ch) {
        ph_txt <- paste(rep("?", length(ch)), collapse = ",")
        ph_blb <- paste(rep("CAST(? AS BLOB)", length(ch)), collapse = ",")
        q <- paste0(
          "SELECT ",
          paste(c(env_select, adm_select), collapse = ", "),
          " FROM ",
          vpro_quote_ident(env_tbl),
          " AS env",
          join_sql,
          ' WHERE typeof(env."PlotNumber") = \'text\' AND env."PlotNumber" IN (',
          ph_txt,
          ') AND CAST(env."PlotNumber" AS BLOB) IN (',
          ph_blb,
          ')'
        )
        DBI::dbGetQuery(dbc, q, params = as.list(c(ch, ch)))
      })
      df <- do.call(rbind, parts)
    }
  } else {
    sql <- paste0(
      "SELECT ",
      paste(c(env_select, adm_select), collapse = ", "),
      " FROM ",
      vpro_quote_ident(env_tbl),
      " AS env",
      join_sql,
      ' WHERE typeof(env."PlotNumber") = \'text\''
    )
    df <- DBI::dbGetQuery(dbc, sql)
    if (nrow(df) > 1L) {
      df <- df[order(as.character(df$PlotNumber), method = "radix"), , drop = FALSE]
    }
  }
  df$PlotNumber <- as.character(df$PlotNumber)

  # Normalize Access booleans -> R logical
  for (bc in intersect(c("SpeciesListComplete", "Flag", "SV_FloodPlain", "UpdatedFromCards"), names(df))) {
    df[[bc]] <- vpro_access_to_logical(df[[bc]])
  }

  # Attach SiteUnit and apply scope
  if (su_scoped) {
    keep_ix <- match(su_df$PlotNumber, df$PlotNumber)
    valid <- !is.na(keep_ix)
    df <- df[keep_ix[valid], , drop = FALSE]
    df$SiteUnit <- su_df$SiteUnit[valid]
  } else {
    su_map <- stats::setNames(su_df$SiteUnit, su_df$PlotNumber)
    df$SiteUnit <- unname(su_map[df$PlotNumber])
    if (isTRUE(exclude_modifiers)) {
      df <- df[!vpro_is_modifier_unit(df$SiteUnit), , drop = FALSE]
    }
  }

  # Apply optional quality filter
  if (!is.null(filter_quality) && !identical(filter_quality, FALSE)) {
    q_args <- if (isTRUE(filter_quality)) {
      list(ws = ws, scope = scope, exclude_modifiers = exclude_modifiers)
    } else if (is.character(filter_quality) && length(filter_quality) == 1L) {
      list(
        ws = ws,
        site_min = filter_quality,
        veg_min = filter_quality,
        soil_min = filter_quality,
        scope = scope,
        exclude_modifiers = exclude_modifiers
      )
    } else if (is.list(filter_quality)) {
      utils::modifyList(list(ws = ws, scope = scope, exclude_modifiers = exclude_modifiers), filter_quality)
    } else {
      cli::cli_abort("`filter_quality` must be NULL, logical, a DataQuality label, or a list of arguments.", class = c("vpro_error_read", "vpro_error"))
    }
    qf_res <- do.call(vpro_filter_plots, q_args)
    df <- df[df$PlotNumber %in% qf_res$selected$PlotNumber, , drop = FALSE]
  }

  # Place PlotNumber, SiteUnit first for scientist ergonomics
  front <- intersect(c("PlotNumber", "SiteUnit"), names(df))
  df <- df[, c(front, setdiff(names(df), front)), drop = FALSE]
  rownames(df) <- NULL
  tibble::as_tibble(df)
}
