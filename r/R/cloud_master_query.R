# PostgreSQL & Cloud BECMaster Tidy Ecological Queries (Env & Soil) ----------

.vpro_master_env_cloud <- function(
  pg,
  zones,
  subzones,
  project_ids,
  plots,
  bbox,
  include_admin,
  columns,
  limit,
  allow_full
) {
  filt <- vpro_cloud_subset_filter(
    zones = zones,
    subzones = subzones,
    project_ids = project_ids,
    plots = plots,
    bbox = bbox,
    limit = limit,
    allow_full = allow_full
  )
  payload <- list(
    filter = filt,
    includeAdmin = isTRUE(include_admin),
    maskSensitiveCoordinates = !identical(pg$role, "custodian")
  )
  if (!is.null(columns)) {
    if (!is.character(columns)) {
      cli::cli_abort(
        "{.arg columns} must be {.code NULL} or a character vector of column names.",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
    payload$columns <- I(unique(c("PlotNumber", as.character(columns))))
  }

  resp <- vpro_cloud_request_auth(
    pg = pg,
    method = "POST",
    path = "/api/cloud/v1/query/env",
    body = payload,
    action = "Query BECMaster environment records",
    simplify_vector = FALSE
  )

  df <- vpro_cloud_rows_to_df(resp$columns, resp$rows, resp$types)
  env_spec <- vpro_pg_vp08_specs("Env")
  adm_spec <- vpro_pg_vp08_specs("Admin")
  comb_spec <- rbind(
    env_spec[env_spec$name %in% names(df), , drop = FALSE],
    adm_spec[adm_spec$name %in% setdiff(names(df), env_spec$name), , drop = FALSE]
  )
  if (nrow(comb_spec) > 0L) {
    su_col <- if ("SiteUnit" %in% names(df)) as.character(df$SiteUnit) else rep(NA_character_, nrow(df))
    canon_sub <- vpro_pg_canonicalize_to_tidy(
      df[, intersect(comb_spec$name, names(df)), drop = FALSE],
      comb_spec
    )
    for (nm in names(canon_sub)) {
      df[[nm]] <- canon_sub[[nm]]
    }
    df$SiteUnit <- su_col
  }
  if (!("PlotNumber" %in% names(df))) {
    df$PlotNumber <- character(nrow(df))
  } else {
    df$PlotNumber <- as.character(df$PlotNumber)
  }
  if (!("SiteUnit" %in% names(df))) {
    df$SiteUnit <- rep(NA_character_, nrow(df))
  } else {
    df$SiteUnit <- as.character(df$SiteUnit)
  }

  bool_cols <- unique(c(
    "SpeciesListComplete",
    "Flag",
    "SV_FloodPlain",
    "UpdatedFromCards",
    as.character(comb_spec$name[!is.na(comb_spec$is_bool) & comb_spec$is_bool])
  ))
  for (bc in intersect(bool_cols, names(df))) {
    df[[bc]] <- vpro_access_to_logical(df[[bc]])
  }
  cov_cols <- unique(c(
    grep("^StrataCover", names(df), value = TRUE),
    as.character(comb_spec$name[!is.na(comb_spec$is_cover) & comb_spec$is_cover])
  ))
  for (cc in intersect(cov_cols, names(df))) {
    df[[cc]] <- vpro_narrow_float32(as.numeric(df[[cc]]))
  }

  front <- intersect(c("PlotNumber", "SiteUnit"), names(df))
  df <- df[, c(front, setdiff(names(df), front)), drop = FALSE]
  rownames(df) <- NULL
  tbl <- tibble::as_tibble(df)

  coords_masked <- isTRUE(resp$coordinatesMasked) || !identical(pg$role, "custodian")
  n_masked <- if (!is.null(resp$sensitivePlotsMasked) && length(resp$sensitivePlotsMasked) >= 1L) {
    suppressWarnings(as.integer(resp$sensitivePlotsMasked[[1L]]))
  } else {
    0L
  }
  attr(tbl, "cloud_redacted") <- coords_masked
  attr(tbl, "coordinates_masked") <- coords_masked
  attr(tbl, "sensitive_plots_masked") <- if (is.na(n_masked)) 0L else n_masked
  tbl
}

#' Query tidy plot environment and administration records from `BECMaster`
#'
#' Executes a parameterized push-down query against `becmaster.env` (optionally
#' left-joining `becmaster.admin`), preserving literal leading-zero `PlotNumber`
#' strings, converting VPro yes/no flags to R `logical`, applying VPro
#' single-precision rounding to `StrataCover*` columns, and deriving `SiteUnit`
#' so the returned tibble matches [vpro_env()] column names and types. When connecting
#' as a non-custodian role, coordinates (`Latitude`, `Longitude`, `UTMEasting`,
#' `UTMNorthing`, `XCoord`, `YCoord`) are automatically generalized to ~10 km on plots
#' containing sensitive (`USysSppAttributes.RedBlueList`) species.
#'
#' @param pg A `vpro_pg_conn` handle created by `vpro_master_connect()`.
#' @param zones Optional character vector of BEC zone codes (e.g. `"CWH"`, `"SBS"`).
#' @param subzones Optional character vector of BEC subzone/variant codes (e.g. `"vm1"`).
#' @param project_ids Optional character vector of `ProjectID` values.
#' @param plots Optional character vector of literal `PlotNumber` values
#'   (preserving leading zeroes such as `"00337"`).
#' @param bbox Optional spatial bounding box as `c(min_lon, min_lat, max_lon, max_lat)`
#'   in EPSG:4326 or an `sf` `bbox` object.
#' @param include_admin Logical; if `TRUE` (default), left-joins `becmaster.admin`
#'   and derives `SiteUnit` from `BECSiteUnit` / `UserSiteUnit`.
#' @param columns Optional character vector of `_Env`/`_Admin` column names to
#'   project (`PlotNumber` and `SiteUnit` are always retained).
#' @param limit Optional positive integer row limit.
#' @param allow_full Logical; set `TRUE` to explicitly authorize an unfiltered
#'   full-table query when no filter or `limit` is supplied.
#' @return A tibble of plot environment records ordered by `PlotNumber`.
#' @export
vpro_master_env <- function(
  pg,
  zones = NULL,
  subzones = NULL,
  project_ids = NULL,
  plots = NULL,
  bbox = NULL,
  include_admin = TRUE,
  columns = NULL,
  limit = NULL,
  allow_full = FALSE
) {
  vpro_assert_pg_conn(pg, require_custodian = FALSE)
  include_admin <- vpro_pg_validate_flag(include_admin, "include_admin")
  allow_full <- vpro_pg_validate_flag(allow_full, "allow_full")
  limit_int <- vpro_pg_validate_limit(limit, allow_null = TRUE)

  if (vpro_is_cloud_conn(pg)) {
    return(.vpro_master_env_cloud(
      pg = pg,
      zones = zones,
      subzones = subzones,
      project_ids = project_ids,
      plots = plots,
      bbox = bbox,
      include_admin = include_admin,
      columns = columns,
      limit = limit_int,
      allow_full = allow_full
    ))
  }

  sub <- vpro_pg_subset_where(
    pg = pg,
    zones = zones,
    subzones = subzones,
    project_ids = project_ids,
    plots = plots,
    bbox = bbox,
    table_alias = "e",
    allow_full = allow_full,
    has_limit = !is.null(limit_int)
  )

  env_spec <- vpro_pg_vp08_specs("Env")
  adm_spec <- vpro_pg_vp08_specs("Admin")
  env_fields <- as.character(env_spec$name)

  if (!is.null(columns)) {
    if (!is.character(columns)) {
      cli::cli_abort(
        "{.arg columns} must be {.code NULL} or a character vector of column names.",
        class = c("vpro_error_cloud", "vpro_error")
      )
    }
    req_cols <- unique(c("PlotNumber", as.character(columns)))
    env_fields <- env_fields[tolower(env_fields) %in% tolower(req_cols)]
  }

  env_select <- vapply(
    env_fields,
    function(f) {
      qf <- vpro_quote_ident(f)
      if (identical(f, "PlotNumber")) {
        'CAST(e."PlotNumber" AS TEXT) AS "PlotNumber"'
      } else {
        paste0("e.", qf, " AS ", qf)
      }
    },
    character(1)
  )

  join_sql <- ""
  adm_select <- character()
  adm_fields <- character()
  su_expr <- 'CAST(NULL AS TEXT) AS "SiteUnit"'

  if (isTRUE(include_admin)) {
    join_sql <- ' LEFT JOIN becmaster.admin AS a ON e."PlotNumber" = a."Plot"'
    su_expr <- 'COALESCE(NULLIF(TRIM(a."BECSiteUnit"), \'\'), NULLIF(TRIM(a."UserSiteUnit"), \'\')) AS "SiteUnit"'
    adm_fields <- setdiff(as.character(adm_spec$name), c("Plot", env_fields))
    if (!is.null(columns)) {
      adm_fields <- adm_fields[tolower(adm_fields) %in% tolower(as.character(columns))]
    }
    if (length(adm_fields) > 0L) {
      adm_select <- vapply(
        adm_fields,
        function(f) {
          qf <- vpro_quote_ident(f)
          paste0("a.", qf, " AS ", qf)
        },
        character(1)
      )
    }
  }

  select_parts <- c(env_select[[1L]], su_expr, env_select[-1L], adm_select)
  where_part <- if (nzchar(sub$where_sql)) paste0(" ", sub$where_sql) else ""
  limit_part <- if (!is.null(limit_int)) sprintf(" LIMIT %d", limit_int) else ""
  sql <- paste0(
    "SELECT ",
    paste(select_parts, collapse = ", "),
    " FROM becmaster.env AS e",
    join_sql,
    where_part,
    ' ORDER BY e."PlotNumber"',
    limit_part
  )

  df <- vpro_pg_query(
    pg,
    sql,
    params = if (length(sub$params) > 0L) sub$params else NULL,
    action = "query becmaster.env"
  )

  comb_spec <- rbind(
    env_spec[env_spec$name %in% env_fields, , drop = FALSE],
    adm_spec[adm_spec$name %in% adm_fields, , drop = FALSE]
  )
  if (nrow(comb_spec) > 0L) {
    su_col <- if ("SiteUnit" %in% names(df)) as.character(df$SiteUnit) else rep(NA_character_, nrow(df))
    canon_sub <- vpro_pg_canonicalize_to_tidy(
      df[, intersect(comb_spec$name, names(df)), drop = FALSE],
      comb_spec
    )
    for (nm in names(canon_sub)) {
      df[[nm]] <- canon_sub[[nm]]
    }
    df$SiteUnit <- su_col
  }

  df$PlotNumber <- as.character(df$PlotNumber)
  df$SiteUnit <- if ("SiteUnit" %in% names(df)) as.character(df$SiteUnit) else rep(NA_character_, nrow(df))

  bool_cols <- unique(c(
    "SpeciesListComplete",
    "Flag",
    "SV_FloodPlain",
    "UpdatedFromCards",
    as.character(comb_spec$name[!is.na(comb_spec$is_bool) & comb_spec$is_bool])
  ))
  for (bc in intersect(bool_cols, names(df))) {
    df[[bc]] <- vpro_access_to_logical(df[[bc]])
  }

  cov_cols <- unique(c(
    grep("^StrataCover", names(df), value = TRUE),
    as.character(comb_spec$name[!is.na(comb_spec$is_cover) & comb_spec$is_cover])
  ))
  for (cc in intersect(cov_cols, names(df))) {
    df[[cc]] <- vpro_narrow_float32(as.numeric(df[[cc]]))
  }

  if (!identical(pg$role, "custodian") && nrow(df) > 0L) {
    sens_codes <- .vpro_sensitive_species_codes(pg = pg)
    if (length(sens_codes) > 0L) {
      sens_plots <- .vpro_sensitive_plots_in_pg(pg, df$PlotNumber, sens_codes)
      if (length(sens_plots) > 0L) {
        df <- .vpro_redact_coord_df(df, sens_plots)
      }
    }
  }

  front <- intersect(c("PlotNumber", "SiteUnit"), names(df))
  df <- df[, c(front, setdiff(names(df), front)), drop = FALSE]
  rownames(df) <- NULL
  tibble::as_tibble(df)
}

.vpro_master_soil_cloud <- function(
  pg,
  zones,
  subzones,
  project_ids,
  plots,
  bbox,
  type,
  limit,
  allow_full
) {
  filt <- vpro_cloud_subset_filter(
    zones = zones,
    subzones = subzones,
    project_ids = project_ids,
    plots = plots,
    bbox = bbox,
    limit = limit,
    allow_full = allow_full
  )
  resp <- vpro_cloud_request_auth(
    pg = pg,
    method = "POST",
    path = "/api/cloud/v1/query/soil",
    body = list(filter = filt, horizonType = type),
    action = "Query BECMaster soil horizons",
    simplify_vector = FALSE
  )

  decode_one <- function(part, suffix) {
    spec <- vpro_pg_vp08_specs(suffix)
    raw <- if (is.list(part) && !is.null(part$columns)) {
      vpro_cloud_rows_to_df(part$columns, part$rows, part$types)
    } else {
      data.frame()
    }
    raw <- vpro_pg_canonicalize_to_tidy(raw, spec)
    raw$PlotNumber <- as.character(raw$PlotNumber)
    if ("Flag" %in% names(raw)) {
      raw$Flag <- vpro_access_to_logical(raw$Flag)
    }
    if (nrow(raw) == 0L) {
      raw$HorizonRegime <- character()
      return(tibble::as_tibble(raw))
    }
    vpro_order_soil_df(raw, kind = suffix)
  }

  if (identical(type, "humus")) {
    return(decode_one(resp$humus, "Humus"))
  }
  if (identical(type, "mineral")) {
    return(decode_one(resp$mineral, "Mineral"))
  }
  structure(
    list(
      humus = decode_one(resp$humus, "Humus"),
      mineral = decode_one(resp$mineral, "Mineral")
    ),
    class = "vpro_soil"
  )
}

#' Query tidy `LMH25 (2023)`-ordered soil horizon records from `BECMaster`
#'
#' Pushes plot filtering down into `becmaster.humus` and/or `becmaster.mineral`,
#' normalizes literal character `PlotNumber` and logical `Flag` columns,
#' classifies `HorizonRegime`, and orders horizons per `LMH25 (2023)` (`L/F/H`
#' ordered `UpperDepth DESC`; `Of/Om/Oh` and `A/B/C/R/W` ordered `UpperDepth ASC`).
#'
#' @inheritParams vpro_master_env
#' @param type `"both"` (returns an S3 `vpro_soil` object with `$humus` and
#'   `$mineral` tibbles), `"humus"`, or `"mineral"`.
#' @return A `vpro_soil` object (`type = "both"`) or a tibble (`"humus"` / `"mineral"`).
#' @export
vpro_master_soil <- function(
  pg,
  zones = NULL,
  subzones = NULL,
  project_ids = NULL,
  plots = NULL,
  bbox = NULL,
  type = c("both", "humus", "mineral"),
  limit = NULL,
  allow_full = FALSE
) {
  vpro_assert_pg_conn(pg, require_custodian = FALSE)
  type <- match.arg(type)
  allow_full <- vpro_pg_validate_flag(allow_full, "allow_full")
  limit_int <- vpro_pg_validate_limit(limit, allow_null = TRUE)

  if (vpro_is_cloud_conn(pg)) {
    return(.vpro_master_soil_cloud(
      pg = pg,
      zones = zones,
      subzones = subzones,
      project_ids = project_ids,
      plots = plots,
      bbox = bbox,
      type = type,
      limit = limit_int,
      allow_full = allow_full
    ))
  }

  sub <- vpro_pg_subset_where(
    pg = pg,
    zones = zones,
    subzones = subzones,
    project_ids = project_ids,
    plots = plots,
    bbox = bbox,
    table_alias = "e",
    allow_full = allow_full,
    has_limit = !is.null(limit_int)
  )

  where_part <- if (nzchar(sub$where_sql)) paste0(" ", sub$where_sql) else ""
  limit_part <- if (!is.null(limit_int)) sprintf(" LIMIT %d", limit_int) else ""
  cte_sql <- paste0(
    "WITH matched AS (",
    'SELECT e."PlotNumber" FROM becmaster.env AS e',
    where_part,
    ' ORDER BY e."PlotNumber"',
    limit_part,
    ") "
  )

  read_one <- function(pg_tbl, suffix) {
    spec <- vpro_pg_vp08_specs(suffix)
    sel <- paste(
      vapply(
        as.character(spec$name),
        function(f) {
          qf <- vpro_quote_ident(f)
          if (identical(f, "PlotNumber")) {
            'CAST(s."PlotNumber" AS TEXT) AS "PlotNumber"'
          } else {
            paste0("s.", qf, " AS ", qf)
          }
        },
        character(1)
      ),
      collapse = ", "
    )
    sql <- paste0(
      cte_sql,
      "SELECT ",
      sel,
      " FROM becmaster.",
      vpro_quote_ident(pg_tbl),
      " AS s ",
      'INNER JOIN matched AS m ON s."PlotNumber" = m."PlotNumber"'
    )
    raw <- vpro_pg_query(
      pg,
      sql,
      params = if (length(sub$params) > 0L) sub$params else NULL,
      action = paste0("query becmaster.", pg_tbl)
    )
    raw <- vpro_pg_canonicalize_to_tidy(raw, spec)
    raw$PlotNumber <- as.character(raw$PlotNumber)
    if ("Flag" %in% names(raw)) {
      raw$Flag <- vpro_access_to_logical(raw$Flag)
    }
    if (nrow(raw) == 0L) {
      raw$HorizonRegime <- character()
      return(tibble::as_tibble(raw))
    }
    vpro_order_soil_df(raw, kind = suffix)
  }

  if (identical(type, "humus")) {
    return(read_one("humus", "Humus"))
  }
  if (identical(type, "mineral")) {
    return(read_one("mineral", "Mineral"))
  }

  structure(
    list(
      humus = read_one("humus", "Humus"),
      mineral = read_one("mineral", "Mineral")
    ),
    class = "vpro_soil"
  )
}
